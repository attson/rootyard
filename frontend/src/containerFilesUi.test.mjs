import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as icons from 'lucide-vue-next'
import * as containerFiles from './containerFiles.js'
import en from './i18n/messages/en.js'
import zhCN from './i18n/messages/zh-CN.js'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'

const read = (name) => readFileSync(new URL(`./components/${name}.vue`, import.meta.url), 'utf8')
const flush = async () => { await new Promise((r) => setImmediate(r)); await vue.nextTick() }

test('container files keep dirty selection on cancel or failed save and show transfer errors in both locales', async () => {
  let editorProps
  let saveResult = false
  let mounts = 0
  const dependencies = {
    vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons,
    '../containerFiles.js': containerFiles,
    '../composables/useTheme': { useTheme: () => ({ resolvedTheme: vue.ref('dark') }) },
    '../../wailsjs/go/main/App': {
      ListContainerFiles: async () => [{ name: 'a.conf', path: '/a.conf' }, { name: 'b.conf', path: '/b.conf' }],
      UploadContainerFile: async () => { throw new Error('read-only file system') },
      DownloadContainerFile: async () => ({ cancelled: true }),
    },
    './fileExplorer/CodeEditor.vue': {
      props: ['fs', 'path', 'prefs', 'theme'],
      setup(props, { expose }) { mounts++; editorProps = props; expose({ save: async () => saveResult }); return () => vue.h('div', props.path) },
    },
  }
  for (const name of ['AppButton', 'AppIcon']) dependencies[`./ui/${name}.vue`] = compileComponent(read(`ui/${name}`), dependencies)
  dependencies['./fileExplorer/FileConfirmDialog.vue'] = compileComponent(read('fileExplorer/FileConfirmDialog'), dependencies)
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const originalWindow = globalThis.window
  globalThis.window = new EventTarget()
  const host = mountVueComponent(compileComponent(read('ContainerFiles'), dependencies), { props: { containerId: 'abc', containerState: 'running' }, i18n })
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
    assert.equal(editorProps.path, '/a.conf')
    assert.equal(mounts, 1)
    const leaving = host.state.beforeLeave()
    await flush()
    await decide('save')
    assert.equal(await leaving, false, 'failed save cannot discard changes')
    assert.equal(host.state.dirty, true)
    saveResult = true
    const saved = host.state.beforeLeave()
    await flush()
    await decide('save')
    assert.equal(await saved, true)
    await host.state.upload()
    await flush()
    assert.match(host.visibleText(), /read-only file system/)
    i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.match(host.visibleText(), /上传/)
    assert.match(host.visibleText(), /read-only file system/)
  } finally { host.unmount(); globalThis.window = originalWindow }
})
