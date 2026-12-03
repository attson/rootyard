import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as icons from 'lucide-vue-next'
import * as containerFiles from './containerFiles.js'
import * as paths from './components/fileExplorer/pathOps.js'
import en from './i18n/messages/en.js'
import zhCN from './i18n/messages/zh-CN.js'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'
import { compileFileTree, compileFileTreeHeader, compileFileSearchResults } from './testUtils/fileTreeHarness.mjs'

const read = (name) => readFileSync(new URL(`./components/${name}.vue`, import.meta.url), 'utf8')
const flush = async () => { await new Promise((r) => setImmediate(r)); await vue.nextTick() }

function mountContainer(native = {}) {
  let editorProps
  let saveResult = false
  let mounts = 0
  const dependencies = {
    vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons,
    '../containerFiles.js': containerFiles,
    './fileExplorer/pathOps.js': paths,
    '../composables/useTheme': { useTheme: () => ({ resolvedTheme: vue.ref('dark') }) },
    '../../wailsjs/go/main/App': {
      ListContainerFiles: async () => [{ name: 'a.conf', path: '/a.conf' }, { name: 'b.conf', path: '/b.conf' }],
      UploadContainerFile: async () => { throw new Error('read-only file system') },
      DownloadContainerFile: async () => ({ cancelled: true }),
      ...native,
    },
    './fileExplorer/CodeEditor.vue': {
      props: ['fs', 'path', 'prefs', 'theme'],
      setup(props, { expose }) { mounts++; editorProps = props; expose({ save: async () => saveResult }); return () => vue.h('div', props.path) },
    },
  }
  for (const name of ['AppButton', 'AppIcon']) dependencies[`./ui/${name}.vue`] = compileComponent(read(`ui/${name}`), dependencies)
  dependencies['./fileExplorer/FileTree.vue'] = compileFileTree()
  dependencies['./fileExplorer/FileTreeHeader.vue'] = compileFileTreeHeader()
  dependencies['./fileExplorer/FileSearchResults.vue'] = compileFileSearchResults()
  dependencies['./fileExplorer/FileConfirmDialog.vue'] = compileComponent(read('fileExplorer/FileConfirmDialog'), dependencies)
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const originalWindow = globalThis.window
  const originalStyle = globalThis.getComputedStyle
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' })
  globalThis.window = new EventTarget()
  const host = mountVueComponent(compileComponent(read('ContainerFiles'), dependencies), { props: { containerId: 'abc', containerState: 'running' }, i18n, beforeMount({ document }) { document.documentElement = { getAttribute: () => 'dark' } } })
  return { ...host, i18n, counts: () => ({ mounts }), editorProps: () => editorProps, setSaveResult(value) { saveResult = value },
    row: path => host.find(e => e.props['data-path'] === path),
    unmount() { host.unmount(); globalThis.window = originalWindow; globalThis.getComputedStyle = originalStyle } }
}

test('container files keep dirty selection on cancel or failed save and show transfer errors in both locales', async () => {
  const host = mountContainer()
  const decide = async (id) => { host.find((e) => e.props['data-test'] === `btn-${id}`).props.onClick(); await flush() }
  try {
    await flush()
    await host.state.openEntry({ name: 'a.conf', path: '/a.conf' })
    await flush()
    host.state.dirty = true
    const selection = host.state.openEntry({ name: 'b.conf', path: '/b.conf' })
    await flush()
    await decide('cancel')
    await selection
    assert.equal(host.editorProps().path, '/a.conf')
    assert.equal(host.counts().mounts, 1)
    const leaving = host.state.beforeLeave()
    await flush()
    await decide('save')
    assert.equal(await leaving, false, 'failed save cannot discard changes')
    assert.equal(host.state.dirty, true)
    host.setSaveResult(true)
    const saved = host.state.beforeLeave()
    await flush()
    await decide('save')
    assert.equal(await saved, true)
    await host.state.upload()
    await flush()
    assert.match(host.visibleText(), /read-only file system/)
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.match(host.visibleText(), /上传/)
    assert.match(host.visibleText(), /read-only file system/)
  } finally { host.unmount() }
})


test('container files use the shared tree, retain branches on refresh and upload into the chosen directory', async () => {
  const reads = [], uploads = []
  let uploaded = false
  const host = mountContainer({
    ListContainerFiles: async (id, path) => {
      reads.push([id, path])
      if (path === '/denied') throw new Error('Permission denied')
      if (path === '/') return [{ name: 'app', path: '/app', isDir: true }, { name: 'etc', path: '/etc', isDir: true }, { name: 'link', path: '/link', isSymlink: true }]
      return [{ name: 'config.conf', path: `${path}/config.conf` }, ...(uploaded ? [{ name: 'new.txt', path: `${path}/new.txt` }] : [])]
    },
    UploadContainerFile: async (id, dir) => { uploads.push([id, dir]); uploaded = true; return { cancelled: false } },
  })
  try {
    await flush()
    assert.deepEqual(reads, [['abc', '/']], 'initial root listing is consumed once')
    assert.ok(host.find(e => e.props['data-test'] === 'file-tree'))
    host.row('/app').props.onClick({})
    host.row('/etc').props.onClick({})
    await flush()
    assert.ok(host.row('/app/config.conf'))
    assert.ok(host.row('/etc/config.conf'))
    host.row('/app/config.conf').props.onClick({})
    await flush()
    assert.equal(host.editorProps().path, '/app/config.conf')
    assert.equal(host.state.pathInput, '/app')
    await host.state.upload()
    await flush()
    assert.deepEqual(uploads, [['abc', '/app']])
    assert.ok(host.row('/app/new.txt'))
    assert.ok(host.row('/etc/config.conf'))
    await host.state.refresh()
    await flush()
    assert.ok(host.row('/app/config.conf'))
    assert.ok(host.row('/etc/config.conf'))
    assert.equal(host.editorProps().path, '/app/config.conf')
    assert.equal(host.counts().mounts, 1)
    assert.equal(host.row('/link').props['aria-disabled'], true)
    await host.state.navigate('/denied')
    await flush()
    assert.match(host.visibleText(), /Permission denied/)
    assert.ok(host.row('/app/config.conf'), 'failed path jump preserves the existing tree')
    assert.equal(host.state.pathInput, '/app')
  } finally { host.unmount() }
})

test('successful root jumps consume their validated listing before the next live refresh', async () => {
  const reads = []
  let revision = 'initial'
  const host = mountContainer({
    ListContainerFiles: async (_id, path) => {
      reads.push(path)
      return path === '/' ? [] : [{ name: `${revision}.conf`, path: `${path}/${revision}.conf` }]
    },
  })
  try {
    await flush()
    await host.state.navigate('/etc')
    await flush()
    assert.deepEqual(reads, ['/', '/etc'], 'a validated path jump must not list its root twice')
    assert.ok(host.row('/etc/initial.conf'))
    revision = 'changed'
    await host.state.refresh()
    await flush()
    assert.deepEqual(reads, ['/', '/etc', '/etc'], 'the first refresh after a jump must reread the backend')
    assert.ok(host.row('/etc/changed.conf'))
    assert.equal(host.row('/etc/initial.conf'), undefined)
  } finally { host.unmount() }
})

test('container file sidebar exposes project toolbar actions, creates entries and keeps its tree during search and collapse', async () => {
  const entries = [{name:'folder',path:'/folder',isDir:true}]
  const calls=[]
  const host=mountContainer({
    ListContainerFiles:async()=>entries.map(entry=>({...entry})),
    CreateContainerFile:async(id,path)=>{calls.push(['file',id,path]);entries.push({name:path.slice(1),path})},
    MkdirContainer:async(id,path)=>{calls.push(['folder',id,path]);entries.push({name:path.slice(1),path,isDir:true})},
    SearchContainerFiles:async(id,root,query,limit)=>{calls.push(['search',id,root,query,limit]);return {matches:entries.filter(entry=>entry.name.includes(query)),truncated:false}},
  })
  const button=id=>host.find(e=>e.props['data-test']===id)
  try {
    await flush()
    assert.ok(button('tree-new-file'),'container must reuse the project file toolbar')
    button('tree-new-file').props.onClick()
    await flush()
    let input=button('inline-edit-input')
    input.props['onUpdate:modelValue']('new.conf'); input.props.onKeydown({key:'Enter'})
    await flush()
    assert.deepEqual(calls[0],['file','abc','/new.conf'])
    assert.ok(host.row('/new.conf'))
    assert.equal(host.editorProps().path,'/new.conf')
    button('tree-new-folder').props.onClick()
    await flush()
    input=button('inline-edit-input')
    input.props['onUpdate:modelValue']('config');input.props.onKeydown({key:'Enter'})
    await flush()
    assert.deepEqual(calls[1],['folder','abc','/config'])
    assert.ok(host.row('/config'))
    const tree=button('file-tree')
    button('file-search-input').props.onInput({target:{value:'new'}})
    await new Promise(resolve=>setTimeout(resolve,180));await flush()
    assert.match(host.visibleText(),/new.conf/)
    assert.ok(button('file-search-results'))
    assert.deepEqual(calls[2],['search','abc','/','new',100])
    button('file-search-clear').props.onClick()
    await flush()
    assert.equal(button('file-tree'),tree,'search must retain expanded tree state')
    button('tree-collapse').props.onClick()
    await vue.nextTick()
    assert.ok(button('tree-expand'))
    assert.equal(host.counts().mounts,1,'collapse must retain editor')
    button('tree-expand').props.onClick()
    await vue.nextTick()
    assert.equal(button('file-tree'),tree)
  } finally {host.unmount()}
})

test('container rename protects dirty text and locks the live editor until the operation settles', async () => {
  let finishRename, renameCalls = 0
  const host = mountContainer({ RenameContainerPath: () => { renameCalls++; return new Promise((resolve, reject) => { finishRename = { resolve, reject } }) } })
  const event = { preventDefault() {}, stopPropagation() {}, clientX: 0, clientY: 0 }
  const rename = async () => {
    host.row('/a.conf').props.onContextmenu(event)
    await flush()
    host.find(e => e.props['data-test'] === 'menu-rename').props.onClick()
    await flush()
    const input = host.find(e => e.props['data-test'] === 'inline-edit-input')
    input.props['onUpdate:modelValue']('renamed.conf')
    input.props.onKeydown({ key: 'Enter' })
    await flush()
  }
  try {
    await flush()
    await host.state.openEntry({ path: '/a.conf' })
    await flush()
    host.state.dirty = true
    await rename()
    host.find(e => e.props['data-test'] === 'btn-cancel').props.onClick()
    await flush()
    assert.equal(renameCalls, 0)
    assert.equal(host.state.dirty, true)
    await rename()
    host.find(e => e.props['data-test'] === 'btn-discard').props.onClick()
    await flush()
    assert.equal(renameCalls, 1)
    assert.equal(host.find(e => e.props.class === 'editor-body').props.inert, true, 'pending rename must prevent new edits')
    assert.equal(await host.state.beforeLeave(), false)
    assert.equal(host.counts().mounts, 1)
    finishRename.reject(new Error('Read-only file system'))
    await flush()
    assert.equal(host.find(e => e.props.class === 'editor-body').props.inert, undefined)
    assert.equal(host.editorProps().path, '/a.conf')
    assert.equal(host.state.dirty, true, 'failed mutation retains the discarded document for recovery')
    assert.match(host.visibleText(), /Read-only file system/)
  } finally { host.unmount() }
})
