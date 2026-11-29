import assert from 'node:assert/strict'
import fs from 'node:fs'
import test from 'node:test'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as icons from 'lucide-vue-next'
import * as projectEnvironmentUi from './projectEnvironmentUi.js'
import en from './i18n/messages/en.js'
import zhCN from './i18n/messages/zh-CN.js'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'

const read = (name) => fs.readFileSync(new URL(name, import.meta.url), 'utf8')

function poolDocument({ used = false } = {}) {
  return projectEnvironmentUi.normalizeEnvironmentDocument({ config: {
    version: 2,
    pool: {
      items: [
        { id: 'pool-email', adapter: 'git', field: 'user.email', value: 'dev@example.com', name: 'Company' },
        { id: 'pool-name', adapter: 'git', field: 'user.name', value: 'Ada' },
      ],
      ignored: [{ adapter: 'git', field: 'user.email', value: 'old@example.com', ignoredAt: '2026-11-28T09:00:00Z' }],
    },
    defaults: { presetId: used ? 'preset' : '' },
    presets: used
      ? [{ id: 'preset', name: 'Company preset', git: { 'user.email': { mode: 'set', poolItemId: 'pool-email' } }, codex: {} }]
      : [],
    rules: used
      ? [{ id: 'rule', name: 'Work rule', path: '/work/company', presetId: 'preset', git: {}, codex: {} }]
      : [],
  }, revision: 'rev-1' })
}

const appButton = compileComponent(read('./components/ui/AppButton.vue'), { vue })
const appIcon = compileComponent(read('./components/ui/AppIcon.vue'), { vue })
const dialog = compileComponent(read('./components/environments/EnvironmentPoolItemDialog.vue'), {
  vue,
  'vue-i18n': { useI18n },
  'lucide-vue-next': icons,
  '../ui/AppButton.vue': appButton,
  '../ui/AppIcon.vue': appIcon,
  '../../projectEnvironmentUi.js': projectEnvironmentUi,
})
const manager = compileComponent(read('./components/environments/EnvironmentPoolManager.vue'), {
  vue,
  'vue-i18n': { useI18n },
  'lucide-vue-next': icons,
  '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../ui/AppButton.vue': appButton,
  '../ui/AppIcon.vue': appIcon,
  './EnvironmentPoolItemDialog.vue': dialog,
  './EnvironmentPoolReplaceDialog.vue': compileComponent(read('./components/environments/EnvironmentPoolReplaceDialog.vue'), {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../../projectEnvironmentUi.js': projectEnvironmentUi,
    '../ui/AppButton.vue': appButton,
    '../ui/AppIcon.vue': appIcon,
  }),
  './EnvironmentPoolAddToPresetDialog.vue': compileComponent(read('./components/environments/EnvironmentPoolAddToPresetDialog.vue'), {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../../projectEnvironmentUi.js': projectEnvironmentUi,
    '../ui/AppButton.vue': appButton,
    '../ui/AppIcon.vue': appIcon,
  }),
})

function mountPoolManager(document, callbacks = {}) {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(manager, {
    props: {
      document,
      saveItem: async () => document,
      deleteItem: async () => document,
      ignoreItem: async () => document,
      restoreItem: async () => document,
      replaceItem: async () => document,
      savePreset: async () => document,
      startScan: async () => undefined,
      scanSummary: null,
      scanning: false,
      ...callbacks,
    },
    i18n,
  })
  return { ...host, i18n }
}

test('pool manager creates, ignores, and restores through revisioned callbacks', async () => {
  const calls = { save: [], ignore: [], restore: [] }
  const document = poolDocument()
  const host = mountPoolManager(document, {
    saveItem: async (request) => { calls.save.push(request); return document },
    ignoreItem: async (request) => { calls.ignore.push(request); return document },
    restoreItem: async (request) => { calls.restore.push(request); return document },
  })
  try {
    host.state.openCreate()
    await host.state.saveItem({ adapter: 'git', field: 'user.email', value: 'new@example.com', name: 'New' })
    await host.state.ignoreItem('pool-email')
    await host.state.restoreItem({ adapter: 'git', field: 'user.email', value: 'old@example.com' })
    assert.deepEqual(calls.save, [{ revision: 'rev-1', adapter: 'git', field: 'user.email', value: 'new@example.com', name: 'New' }])
    assert.deepEqual(calls.ignore, [{ revision: 'rev-1', id: 'pool-email' }])
    assert.deepEqual(calls.restore, [{ revision: 'rev-1', adapter: 'git', field: 'user.email', value: 'old@example.com' }])
  } finally { host.unmount() }
})

test('pool manager blocks conflicting selections and opens add-to-preset for compatible fields', () => {
  const document = poolDocument()
  document.config.pool.items.push({
    id: 'pool-email-other',
    adapter: 'git',
    field: 'user.email',
    value: 'other@example.com',
    name: '',
    description: '',
    createdAt: '',
    updatedAt: '',
  })
  const host = mountPoolManager(document)
  try {
    host.state.toggleSelection('pool-email')
    host.state.toggleSelection('pool-email-other')
    assert.equal(host.state.selectionConflicts.length, 1)
    host.state.openAddToPreset()
    assert.equal(host.state.addToPresetOpen, false)

    host.state.toggleSelection('pool-email-other')
    host.state.toggleSelection('pool-name')
    assert.equal(host.state.selectionConflicts.length, 0)
    host.state.openAddToPreset()
    assert.equal(host.state.addToPresetOpen, true)
  } finally { host.unmount() }
})

test('pool manager opens replacement for used items and submits each relationship mutation once with revision', async () => {
  const document = poolDocument({ used: true })
  const replacements = []
  const presets = []
  const host = mountPoolManager(document, {
    replaceItem: async (request) => { replacements.push(request); return document },
    savePreset: async (request) => { presets.push(request); return document },
  })
  try {
    host.state.openEdit()
    assert.equal(host.state.replaceOpen, true)

    await host.state.saveReplacement({
      id: 'pool-email',
      adapter: 'git',
      field: 'user.email',
      value: 'new@example.com',
      presetIds: ['preset'],
      deleteSource: false,
    })
    await host.state.saveSelectedToPreset({
      id: 'preset',
      name: 'Company preset',
      git: { 'user.name': { mode: 'set', poolItemId: 'pool-name' } },
      codex: {},
    })

    assert.equal(replacements.length, 1)
    assert.equal(replacements[0].revision, 'rev-1')
    assert.equal(presets.length, 1)
    assert.equal(presets[0].revision, 'rev-1')
  } finally { host.unmount() }
})

function mountPresetFieldEditor(props) {
  let emitted = {}
  const component = compileComponent(read('./components/environments/EnvironmentPresetFieldEditor.vue'), {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../../projectEnvironmentUi.js': projectEnvironmentUi,
    '../ui/AppButton.vue': appButton,
    '../ui/AppIcon.vue': appIcon,
  })
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(component, {
    props: {
      keys: projectEnvironmentUi.environmentGitKeys,
      metadata: {},
      ...props,
      modelValue: props.fields,
      'onUpdate:modelValue': (value) => { emitted = value },
      onCreateItem: props.onCreateItem || (() => {}),
    },
    i18n,
  })
  return { ...host, emitted: () => emitted }
}

test('preset field editor emits pool references and clears both payloads for non-set modes', () => {
  const creates = []
  const items = [
    { id: 'pool-email', adapter: 'git', field: 'user.email', value: 'dev@example.com' },
    { id: 'pool-name', adapter: 'git', field: 'user.name', value: 'Ada' },
    { id: 'codex-model', adapter: 'codex', field: 'model', value: 'gpt-6' },
  ]
  const host = mountPresetFieldEditor({ adapter: 'git', fields: {}, poolItems: items, onCreateItem: (request) => creates.push(request) })
  try {
    assert.deepEqual(host.state.optionsFor('user.email').map((item) => item.id), ['pool-email'])
    host.state.setMode('user.email', 'set')
    host.state.selectPoolItem('user.email', 'pool-email')
    assert.deepEqual(host.emitted(), { 'user.email': { mode: 'set', poolItemId: 'pool-email' } })
    host.props.modelValue = host.emitted()
    host.state.setMode('user.email', 'clear')
    assert.deepEqual(host.emitted(), { 'user.email': { mode: 'clear' } })
    host.props.modelValue = { 'user.email': { mode: 'set', poolItemId: 'pool-email', value: 'stale' } }
    host.state.setMode('user.email', 'inherit')
    assert.deepEqual(host.emitted(), { 'user.email': { mode: 'inherit' } })
    host.state.createItem('user.email')
    assert.deepEqual(creates, [{ adapter: 'git', field: 'user.email' }])
  } finally { host.unmount() }
})

test('preset manager inline creation selects the newly saved pool item', async () => {
  const presetFieldEditor = compileComponent(read('./components/environments/EnvironmentPresetFieldEditor.vue'), {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../../projectEnvironmentUi.js': projectEnvironmentUi,
    '../ui/AppButton.vue': appButton,
    '../ui/AppIcon.vue': appIcon,
  })
  const presetManager = compileComponent(read('./components/environments/EnvironmentPresetManager.vue'), {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../../projectEnvironmentUi.js': projectEnvironmentUi,
    '../ui/AppButton.vue': appButton,
    '../ui/AppIcon.vue': appIcon,
    './EnvironmentPresetFieldEditor.vue': presetFieldEditor,
    './EnvironmentPoolItemDialog.vue': dialog,
  })
  const original = poolDocument({ used: true })
  const added = projectEnvironmentUi.normalizeEnvironmentDocument(JSON.parse(JSON.stringify(original)))
  added.config.pool.items.push({ id: 'pool-new', adapter: 'git', field: 'user.email', value: 'new@example.com', name: '', description: '', createdAt: '', updatedAt: '' })
  added.revision = 'rev-2'
  const calls = []
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(presetManager, {
    props: {
      document: original,
      state: { repositories: [] },
      savePreset: async () => original,
      clonePreset: async () => original,
      deletePreset: async () => original,
      savePoolItem: async (item) => { calls.push(item); return added },
      modelSuggestions: [],
    },
    i18n,
  })
  try {
    host.state.openInlineCreate({ adapter: 'git', field: 'user.email' })
    await host.state.saveInlineItem({ adapter: 'git', field: 'user.email', value: 'new@example.com' })
    assert.equal(calls.length, 1)
    assert.deepEqual(host.state.draft.git['user.email'], { mode: 'set', poolItemId: 'pool-new' })
  } finally { host.unmount() }
})

test('replacement dialog enables source deletion only after every referencing preset is selected', async () => {
  const component = compileComponent(read('./components/environments/EnvironmentPoolReplaceDialog.vue'), {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../../projectEnvironmentUi.js': projectEnvironmentUi,
    '../ui/AppButton.vue': appButton,
    '../ui/AppIcon.vue': appIcon,
  })
  const requests = []
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(component, {
    props: {
      open: true,
      source: { id: 'pool-email', adapter: 'git', field: 'user.email', value: 'old@example.com' },
      usage: { presets: [{ id: 'one', name: 'One' }, { id: 'two', name: 'Two' }], defaults: false, rules: [], total: 2 },
      saving: false,
      onSave: (request) => requests.push(request),
      onClose: () => {},
    },
    i18n,
  })
  try {
    host.state.draft.value = 'new@example.com'
    host.state.togglePreset('one')
    assert.equal(host.state.canDeleteSource, false)
    host.state.deleteSource = true
    await vue.nextTick()
    assert.equal(host.state.deleteSource, false)
    host.state.togglePreset('two')
    assert.equal(host.state.canDeleteSource, true)
    host.state.deleteSource = true
    host.state.submit()
    assert.deepEqual(requests[0].presetIds.sort(), ['one', 'two'])
    assert.equal(requests[0].deleteSource, true)
  } finally { host.unmount() }
})

test('add-to-preset dialog requires confirmation before replacing an existing reference', () => {
  const component = compileComponent(read('./components/environments/EnvironmentPoolAddToPresetDialog.vue'), {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../../projectEnvironmentUi.js': projectEnvironmentUi,
    '../ui/AppButton.vue': appButton,
    '../ui/AppIcon.vue': appIcon,
  })
  const saves = []
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(component, {
    props: {
      open: true,
      items: [
        { id: 'email-new', adapter: 'git', field: 'user.email', value: 'new@example.com' },
        { id: 'name', adapter: 'git', field: 'user.name', value: 'Ada' },
      ],
      presets: [{ id: 'preset', name: 'Company', git: { 'user.email': { mode: 'set', poolItemId: 'email-old' } }, codex: {} }],
      saving: false,
      onSave: (preset) => saves.push(preset),
      onClose: () => {},
    },
    i18n,
  })
  try {
    host.state.selectedPresetID = 'preset'
    assert.equal(host.state.conflicts.length, 1)
    assert.equal(host.state.valid, false)
    host.state.confirmReplacements = true
    assert.equal(host.state.valid, true)
    host.state.submit()
    assert.equal(saves[0].git['user.email'].poolItemId, 'email-new')
    assert.equal(saves[0].git['user.name'].poolItemId, 'name')
  } finally { host.unmount() }
})

test('pool manager filters statuses and shows live preset and directory usage', async () => {
  const host = mountPoolManager(poolDocument({ used: true }))
  try {
    assert.match(host.visibleText(), /Company preset/)
    assert.match(host.visibleText(), /Work rule/)
    assert.match(host.visibleText(), /\/work\/company/)
    host.state.statusFilter = 'ignored'
    await vue.nextTick()
    assert.match(host.visibleText(), /old@example\.com/)
    assert.doesNotMatch(host.visibleText(), /dev@example\.com/)
    host.state.statusFilter = 'active'
    host.state.search = 'Ada'
    await vue.nextTick()
    assert.match(host.visibleText(), /Ada/)
    assert.doesNotMatch(host.visibleText(), /dev@example\.com/)
  } finally { host.unmount() }
})

test('used pool items disable delete and ignore actions', () => {
  const host = mountPoolManager(poolDocument({ used: true }))
  try {
    const deleteButton = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Delete pool item')
    const ignoreButton = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Ignore pool item')
    assert.equal(deleteButton?.props.disabled, true)
    assert.equal(ignoreButton?.props.disabled, true)
  } finally { host.unmount() }
})

test('pool scan starts explicitly and renders completion counts', async () => {
  const calls = []
  const host = mountPoolManager(poolDocument(), { startScan: async (ruleIDs) => { calls.push(ruleIDs) } })
  try {
    await host.state.scanPool()
    assert.deepEqual(calls, [[]])
    host.props.scanSummary = { addedItemIds: ['one', 'two'], existing: 3, ignored: 1, invalid: 2 }
    await vue.nextTick()
    assert.match(host.visibleText(), /2 added/)
    assert.match(host.visibleText(), /3 existing/)
    assert.match(host.visibleText(), /1 ignored/)
    assert.match(host.visibleText(), /2 invalid/)
  } finally { host.unmount() }
})

test('pool accessible names follow locale changes and stale errors are localized', async () => {
  const host = mountPoolManager(poolDocument(), {
    saveItem: async () => { throw { code: 'environment_stale' } },
  })
  try {
    assert.ok(host.find((element) => element.props['aria-label'] === 'Create pool item'))
    await host.state.saveItem({ adapter: 'git', field: 'user.name', value: 'Ada' })
    await vue.nextTick()
    assert.match(host.visibleText(), /Configuration changed/)
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.ok(host.find((element) => element.props['aria-label'] === '新建配置项'))
    assert.match(host.visibleText(), /配置已更改/)
  } finally { host.unmount() }
})

test('pool item copy requires a changed identity and exposes adapter-specific fields', async () => {
  const saves = []
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(dialog, {
    props: {
      open: true,
      mode: 'copy',
      item: { id: 'pool-email', adapter: 'git', field: 'user.email', value: 'dev@example.com', name: 'Company' },
      saving: false,
      onSave: (item) => saves.push(item),
      onClose: () => {},
    },
    i18n,
  })
  try {
    assert.equal(host.state.valid, false)
    assert.ok(host.state.fieldOptions.includes('user.email'))
    host.state.draft.value = 'copy@example.com'
    await vue.nextTick()
    assert.equal(host.state.valid, true)
    host.state.submit()
    assert.equal(saves[0].id, '')
    host.state.draft.adapter = 'codex'
    await vue.nextTick()
    assert.ok(host.state.fieldOptions.includes('sandbox_mode'))
    assert.ok(!host.state.fieldOptions.includes('user.email'))
  } finally { host.unmount() }
})
