import assert from 'node:assert/strict'
import test from 'node:test'
import * as vue from 'vue'
import { createI18n } from 'vue-i18n'
import en from '../../i18n/messages/en.js'
import { compileFileTree } from '../../testUtils/fileTreeHarness.mjs'
import { mountVueComponent } from '../../testUtils/vueComponentHarness.mjs'
import { fileClipboard } from './fileClipboard.js'

const flush = async () => { await new Promise(r => setImmediate(r)); await vue.nextTick() }
const event = (key, extra = {}) => ({ key, preventDefault() {}, stopPropagation() {}, ...extra })
function mountTree(listDir, options = {}) {
  const original = globalThis.getComputedStyle
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' })
  const host = mountVueComponent(compileFileTree(), {
    props: { fs: { browseOnly: true, identity: 'container:abc', listDir }, root: '/', showHidden: true, ...options },
    i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }),
    beforeMount({ document }) { document.documentElement = {} },
  })
  return { ...host, row: path => host.find(e => e.props['data-path'] === path),
    unmount() { host.unmount(); globalThis.getComputedStyle = original } }
}

test('browse-only shared tree lazily expands absolute paths and refresh preserves both branches and selection', async () => {
  const reads = []
  let revision = false
  const host = mountTree(async path => {
    reads.push(path)
    return path === '/' ? [{ name: 'etc', isDir: true }, { name: 'app', isDir: true }]
      : [{ name: 'config.conf', isDir: false }, ...(revision ? [{ name: 'new.conf', isDir: false }] : [])]
  })
  try {
    await flush()
    assert.deepEqual(reads, ['/'])
    host.row('/etc').props.onClick(event())
    host.row('/app').props.onClick(event())
    await flush()
    assert.ok(host.row('/etc/config.conf'))
    assert.ok(host.row('/app/config.conf'))
    host.row('/etc/config.conf').props.onClick(event())
    revision = true
    await host.state.refresh()
    await flush()
    assert.ok(host.row('/etc/new.conf'))
    assert.ok(host.row('/app/new.conf'))
    assert.equal(host.state.focusedPath, '/etc/config.conf')
    assert.equal(host.row('/etc').props['aria-expanded'], true)
    assert.equal(host.row('/app/new.conf').props.draggable, false)
  } finally { host.unmount() }
})

test('browse-only tree reports expansion failures and disables unsafe entries and project mutations', async () => {
  const reads = []
  const host = mountTree(async path => {
    reads.push(path)
    if (path !== '/') throw new Error('Permission denied: /private')
    return [{ name: 'private', isDir: true }, { name: 'link', isDir: true, disabled: true }, { name: 'config', isDir: false }]
  })
  try {
    await flush()
    host.row('/private').props.onClick(event())
    await flush()
    assert.match(host.visibleText(), /Permission denied/)
    host.row('/link').props.onClick(event())
    host.state.selectOnly('/link')
    host.state.onTreeKeydown(event('Enter'))
    await flush()
    assert.deepEqual(reads, ['/', '/private'])
    assert.equal(host.row('/link').props['aria-disabled'], true)
    host.state.selectOnly('/config')
    fileClipboard.copy('local-project', [{ path: 'original.txt', isDir: false }])
    const previous = fileClipboard.read()
    for (const key of ['c', 'x', 'v', 'd']) host.state.onTreeKeydown(event(key, { metaKey: true }))
    for (const key of ['Delete', 'F2']) host.state.onTreeKeydown(event(key))
    host.state.startNewAtRoot('newFile')
    await host.state.doPaste('/')
    host.state.onDragStart(event(), host.state.rootNodes[0])
    host.state.openMenuFromBlank(event())
    await flush()
    assert.deepEqual(fileClipboard.read(), previous)
    assert.equal(host.state.inlineIntent, null)
    assert.equal(host.state.deleteConfirm, null)
    assert.equal(host.state.menu, null)
    assert.equal(host.find(e => e.props['data-test'] === 'file-tree-error').text, 'Permission denied: /private')
  } finally { fileClipboard.clear(); host.unmount() }
})

test('late directory expansions cannot appear after changing the tree root', async () => {
  let resolve
  const host = mountTree(path => path === '/' ? Promise.resolve([{ name: 'app', isDir: true }])
    : path === '/app' ? new Promise(r => { resolve = r }) : Promise.resolve([{ name: 'safe', isDir: false }]))
  try {
    await flush()
    host.row('/app').props.onClick(event())
    host.props.root = '/etc'
    await flush()
    resolve([{ name: 'stale', isDir: false }])
    await flush()
    assert.ok(host.row('/etc/safe'))
    assert.equal(host.row('/app/stale'), undefined)
  } finally { host.unmount() }
})


test('container directories reread on reopening because remote trees have no filesystem watchers', async () => {
  let added = false
  const host = mountTree(async path => path === '/' ? [{ name: 'app', isDir: true }]
    : [{ name: added ? 'new.txt' : 'old.txt', isDir: false }])
  try {
    await flush()
    host.row('/app').props.onClick(event())
    await flush()
    assert.ok(host.row('/app/old.txt'))
    host.row('/app').props.onClick(event())
    added = true
    host.row('/app').props.onClick(event())
    await flush()
    assert.ok(host.row('/app/new.txt'))
    assert.equal(host.row('/app/old.txt'), undefined)
  } finally { host.unmount() }
})

test('project tree retains watchers, drag, create and clipboard actions through the shared component', async () => {
  const watched = [], released = [], created = []
  let notify
  let added = false
  const fs = {
    identity: 'local:project', projectId: 'project',
    listDir: async path => path === '' ? [{ name: 'src', isDir: true }] : [{ name: added ? 'new.js' : 'main.js', isDir: false }],
    onDirChanged: callback => { notify = callback; return () => { notify = null } },
    watchDir: async path => { watched.push(path); return watched.length },
    unwatchDir: async id => released.push(id),
    createFile: async path => created.push(path),
  }
  const host = mountTree(fs.listDir, { fs, root: '' })
  try {
    await flush()
    host.row('src').props.onClick(event())
    await flush()
    assert.deepEqual(watched, ['', 'src'])
    assert.equal(host.row('src/main.js').props.draggable, true)
    host.row('src/main.js').props.onClick(event())
    host.state.onTreeKeydown(event('c', { metaKey: true }))
    assert.equal(fileClipboard.read().projectId, 'project')
    host.state.startNewAtRoot('newFile')
    await host.state.submitInline('hello.txt')
    assert.deepEqual(created, ['hello.txt'])
    added = true
    notify('src')
    await flush()
    assert.ok(host.row('src/new.js'))
    assert.equal(host.row('src').props['aria-expanded'], true)
  } finally { fileClipboard.clear(); host.unmount() }
  assert.deepEqual(released.sort(), [1, 2])
  assert.equal(notify, null)
})

test('container tree actions use remote operations and an isolated clipboard with permanent deletion', async () => {
  const remoteClipboard = (await import('./fileClipboard.js')).containerFileClipboard
  const entries=new Map([['/config',{name:'config',isDir:false}],['/app',{name:'app',isDir:true}]])
  const ops=[]
  const fs={browseOnly:true,identity:'container:abc',
    listDir:async path=>[...entries].filter(([p])=>(p.slice(0,p.lastIndexOf('/'))||'/')===path).map(([,entry])=>entry),
    createFile:async path=>{ops.push(['create',path]);entries.set(path,{name:path.split('/').pop(),isDir:false})},
    mkdir:async path=>{ops.push(['mkdir',path]);entries.set(path,{name:path.split('/').pop(),isDir:true})},
    rename:async(from,to)=>{ops.push(['rename',from,to]);const item=entries.get(from);entries.delete(from);entries.set(to,{...item,name:to.split('/').pop()})},
    remove:async path=>{ops.push(['remove',path]);entries.delete(path)},
    copyFrom:async(id,from,to)=>{ops.push(['copy',id,from,to]);entries.set(to,{...entries.get(from),name:to.split('/').pop()});return to},
    moveFrom:async(id,from,to)=>{ops.push(['move',id,from,to]);entries.set(to,{...entries.get(from),name:to.split('/').pop()});entries.delete(from);return to},
  }
  const host=mountTree(fs.listDir,{fs})
  try {
    await flush()
    fileClipboard.copy('local-project',[{path:'keep.txt'}])
    host.state.selectOnly('/config')
    host.state.doCopy()
    assert.equal(remoteClipboard.read()?.projectId,'container:abc')
    assert.equal(fileClipboard.read()?.projectId,'local-project')
    host.row('/app').props.onClick(event())
    await flush()
    await host.state.doPaste('/app')
    await flush()
    assert.ok(host.row('/app/config'))
    assert.deepEqual(ops[0],['copy','container:abc','/config','/app/config'])
    host.state.inlineIntent={kind:'rename',node:host.state.findNode(host.state.rootNodes,'/config'),level:0}
    await host.state.submitInline('renamed')
    await flush()
    assert.ok(host.row('/renamed'))
    host.state.requestDelete([host.state.findNode(host.state.rootNodes,'/renamed')],false)
    assert.equal(host.state.deleteConfirm.mode,'hard')
    await host.state.resolveDeleteConfirm('hard')
    await flush()
    assert.equal(host.row('/renamed'),undefined)
    host.props.beforeMutation=async()=>false
    await vue.nextTick()
    host.state.inlineIntent={kind:'rename',node:host.state.findNode(host.state.rootNodes,'/app/config'),level:1}
    await host.state.submitInline('blocked')
    assert.equal(ops.some(op=>op.includes('/app/blocked')),false)
  } finally {remoteClipboard.clear();fileClipboard.clear();host.unmount()}
})
