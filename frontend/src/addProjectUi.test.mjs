import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as icons from 'lucide-vue-next'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'
import en from './i18n/messages/en.js'
import zhCN from './i18n/messages/zh-CN.js'

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')
const flush = async () => { await vue.nextTick(); await vue.nextTick() }
const nodeText = (node) => node.type === '#comment' ? '' : node.text + node.children.map(nodeText).join('')
const i18n = () => createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
const uiDependencies = {
  vue: { ...vue, Transition: vue.BaseTransition },
  'vue-i18n': { useI18n },
  'lucide-vue-next': icons,
  '../../wailsjs/go/main/App': { PickDirectory: async () => '' },
  './ui/AppButton.vue': compileComponent(read('./components/ui/AppButton.vue'), { vue }),
  './ui/AppIcon.vue': compileComponent(read('./components/ui/AppIcon.vue'), { vue }),
}
const dialog = compileComponent(read('./components/AddProjectDialog.vue'), uiDependencies)

async function mountApp(add) {
  const source = read('./App.vue').replace(/<Teleport\b[^>]*>/g, '<div>').replaceAll('</Teleport>', '</div>')
  const native = { AddProject: add, ListProjects: async () => [], ListGroups: async () => [], ListMissingProjectIDs: async () => [] }
  const dependencies = {}
  for (const [, name] of source.matchAll(/from ['"]([^'"]+)['"]/g)) {
    if (name === 'vue') dependencies[name] = { ...vue, onMounted() {}, onUnmounted() {} }
    else if (name === 'vue-i18n') dependencies[name] = { useI18n }
    else if (name === 'lucide-vue-next') dependencies[name] = icons
    else if (name.endsWith('.vue')) dependencies[name] = name.endsWith('/AddProjectDialog.vue') ? dialog : { render: () => null }
    else if (name.includes('wailsjs/go/main/App')) dependencies[name] = native
    else if (name.includes('wailsjs/runtime')) dependencies[name] = { EventsOn: () => () => {}, EventsOff() {} }
    else if (name === './i18n/index.js') dependencies[name] = { setLanguagePreference() {} }
    else dependencies[name] = await import(new URL(/\.\w+$/.test(name) ? name : `${name}.js`, new URL('./App.vue', import.meta.url)))
  }
  return mountVueComponent(compileComponent(source, dependencies), { props: { embedded: true }, i18n: i18n() })
}

test('failed project addition keeps the dialog open with the backend error and allows retry', async () => {
  let fail = true
  const raw = 'open /.dev.tmp: read-only file system'
  const host = await mountApp(async () => { if (fail) throw new Error(raw) })
  try {
    host.state.showAddProject = true
    await flush()
    await assert.doesNotReject(() => host.state.onAddProject('/workspace/app'))
    await flush()
    assert.equal(host.state.showAddProject, true)
    assert.equal(host.state.addProjectSaving, false)
    assert.ok(host.visibleText().includes(raw))
    assert.ok(host.find((node) => node.props.role === 'alert'))
    fail = false
    await host.state.onAddProject('/workspace/app')
    await flush()
    assert.equal(host.state.showAddProject, false)
    assert.equal(host.state.addProjectError, '')
  } finally { host.unmount() }
})

test('pending project addition disables repeated submission and closing', async () => {
  let finish
  let calls = 0
  const response = new Promise((resolve) => { finish = resolve })
  const host = await mountApp(() => { calls++; return response })
  try {
    host.state.showAddProject = true
    const pending = host.state.onAddProject('/workspace/app')
    await flush()
    host.state.onAddProject('/workspace/app')
    assert.equal(calls, 1)
    assert.equal(host.state.addProjectSaving, true)
    const buttons = []
    for (const label of ['Cancel', 'Adding…']) {
      const button = host.find((node) => node.type === 'button' && nodeText(node).trim() === label)
      assert.ok(button, `${label}: ${host.visibleText()}`)
      buttons.push(button)
    }
    assert.ok(buttons.every((button) => button.props.disabled))
    finish()
    await pending
    assert.equal(host.state.addProjectSaving, false)
  } finally { finish?.(); host.unmount() }
})

test('the add dialog displays raw failures in both locales without losing the entered path', async () => {
  const locale = i18n()
  const raw = 'permission denied: /private/项目/config.json'
  const host = mountVueComponent(dialog, { props: { show: true, error: raw, saving: false }, i18n: locale })
  try {
    host.state.path = '/workspace/项目'
    await flush()
    assert.ok(host.visibleText().includes(raw))
    locale.global.locale.value = 'zh-CN'
    await flush()
    assert.ok(host.visibleText().includes(raw))
    assert.equal(host.find((node) => node.type === 'input').value, '/workspace/项目')
  } finally { host.unmount() }
})
