import assert from 'node:assert/strict'
import test from 'node:test'
import * as containerFiles from './containerFiles.js'
import { createDirectoryNavigator, createContainerEditorBridge, containerParentPath } from './containerFiles.js'

test('directory navigation ignores late requests and retains the last successful listing on failure', async () => {
  const pending = new Map()
  const state = { path: '/', entries: [], loading: false, error: '' }
  const nav = createDirectoryNavigator((path) => new Promise((resolve, reject) => pending.set(path, { resolve, reject })), state)
  const old = nav.load('/old')
  const recent = nav.load('/new')
  pending.get('/new').resolve([{ name: 'current', path: '/new/current' }])
  assert.equal(await recent, true)
  pending.get('/old').resolve([{ name: 'outdated' }])
  assert.equal(await old, false)
  assert.equal(state.path, '/new')
  assert.deepEqual(state.entries, [{ name: 'current', path: '/new/current' }])
  const failed = nav.load('/denied')
  pending.get('/denied').reject(new Error('permission denied'))
  assert.equal(await failed, false)
  assert.equal(state.path, '/new')
  assert.equal(state.entries[0].name, 'current')
  assert.equal(state.error, 'permission denied')
  assert.equal(state.loading, false)
})

test('disposing a directory navigator prevents completion from changing the view', async () => {
  let resolve
  const state = { path: '/', entries: [], loading: false, error: '' }
  const nav = createDirectoryNavigator(() => new Promise((done) => { resolve = done }), state)
  const request = nav.load('/later')
  nav.dispose()
  resolve([{ name: 'late' }])
  assert.equal(await request, false)
  assert.equal(state.path, '/')
})

test('container paths navigate root, Unicode and trailing separators without traversing outside root', () => {
  assert.equal(containerParentPath('/'), '/')
  assert.equal(containerParentPath('/etc/config/'), '/etc')
  assert.equal(containerParentPath('/配置'), '/')
})

test('container editor bridge reuses byte metadata and forwards full content versions on every save', async () => {
  const calls = []
  const initial = { data: [107, 61, 49], size: 3, isBinary: false, modTime: 7, version: 'a'.repeat(64) }
  const api = {
    ReadContainerFile: async (...args) => { calls.push(['read', ...args]); return initial },
    WriteContainerFile: async (...args) => { calls.push(['write', ...args]); return { modTime: 9, version: 'b'.repeat(64) } },
  }
  const fs = createContainerEditorBridge(api, 'abc')
  assert.equal((await fs.fileMeta('/etc/config')).size, 3)
  assert.equal((await fs.readBytes('/etc/config', 2 * 1024 * 1024)).version, initial.version)
  assert.equal(calls.length, 1, 'metadata and bytes must describe the same snapshot')
  const saved = await fs.writeBytes('/etc/config', new Uint8Array([107, 61, 50]), 7, false, initial.version)
  assert.deepEqual(saved, { modTime: 9, version: 'b'.repeat(64) })
  assert.deepEqual(calls[1], ['write', 'abc', '/etc/config', [107, 61, 50], initial.version])
})


test('container tree bridge consumes navigation snapshots once and disables links and special files', async () => {
  const calls = []
  assert.equal(typeof containerFiles.createContainerTreeBridge, 'function')
  const fs = containerFiles.createContainerTreeBridge({ ListContainerFiles: async (...args) => { calls.push(args); return [{ name: 'fresh', path: '/etc/fresh' }] } }, 'abc')
  fs.prime('/etc', [{ name: 'link', isSymlink: true }, { name: 'socket', isSpecial: true }, { name: 'config' }])
  assert.equal(fs.browseOnly, true)
  assert.deepEqual((await fs.listDir('/etc')).map(e => [e.name, e.disabled]), [['link', true], ['socket', true], ['config', false]])
  assert.deepEqual(calls, [])
  assert.equal((await fs.listDir('/etc'))[0].name, 'fresh')
  assert.deepEqual(calls, [['abc', '/etc']])
  assert.equal(fs.projectId, undefined)
  assert.equal(fs.watchDir, undefined)
})

test('container filename search ignores stale queries, root changes and cleared searches', async () => {
  assert.equal(typeof containerFiles.createContainerFileSearch, 'function')
  const pending = new Map()
  const state = { matches: [], loading: false, error: '', truncated: false }
  const search = containerFiles.createContainerFileSearch({ SearchContainerFiles: (_id,root,query) => new Promise((resolve,reject)=>pending.set(root+query,{resolve,reject})) },'abc',state)
  const first=search.load('/app','conf')
  const second=search.load('/etc','conf')
  pending.get('/etcconf').resolve({matches:[{path:'/etc/config'}],truncated:true})
  await second
  pending.get('/appconf').resolve({matches:[{path:'/app/old'}]})
  await first
  assert.deepEqual(state.matches,[{path:'/etc/config',disabled:false}])
  assert.equal(state.truncated,true)
  const last=search.load('/etc','later')
  search.clear()
  pending.get('/etclater').resolve({matches:[{path:'/etc/late'}]})
  await last
  assert.deepEqual(state.matches,[])
  assert.equal(state.loading,false)
  const error=search.load('/denied','a')
  pending.get('/denieda').reject(new Error('permission denied'))
  await error
  assert.equal(state.error,'permission denied')
  search.dispose()
})
