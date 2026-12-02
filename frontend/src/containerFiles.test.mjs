import assert from 'node:assert/strict'
import test from 'node:test'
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
