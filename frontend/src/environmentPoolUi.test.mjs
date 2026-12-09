import * as tokenEstimateUi from './tokenEstimateUi.js'
import * as settingFields from './settingFields.js'
import * as dialogFocus from './dialogFocus.js'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import test from 'node:test'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as icons from 'lucide-vue-next'
import * as projectEnvironmentUi from './projectEnvironmentUi.js'
import * as skillFileBrowser from './skillFileBrowser.js'
import * as skillDiscoveryPathsUi from './skillDiscoveryPathsUi.js'
import * as toolPoolUi from './toolPoolUi.js'
import * as toolPresetUi from './toolPresetUi.js'
import * as launchEnvPresets from './launchEnvPresets.js'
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
const scanDialog = compileComponent(read('./components/environments/EnvironmentPoolScanDialog.vue'), {
  vue,
  '../../skillDiscoveryPathsUi.js': skillDiscoveryPathsUi,
  '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../../toolPoolUi.js': toolPoolUi,
    '../../toolPresetUi.js': toolPresetUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': {},
  'vue-i18n': { useI18n },
  'lucide-vue-next': icons,
  '../ui/AppButton.vue': appButton,
  '../ui/AppIcon.vue': appIcon,
})

test('resource scan dialog persists discovery paths before starting the scan', async () => {
  const calls = []
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(scanDialog, {
    props: {
      open: true,
      resourceMode: true,
      targets: [{ id: 'target', kind: 'directory' }],
      loadRoots: async () => [{ path: '/workspace', selected: true, available: true }],
      saveRoots: async () => { calls.push('roots') },
      deleteRoot: async () => {},
      pickDirectory: async () => '',
      loadSkillDiscoveryPaths: async () => ({
        revision: 'rev-paths',
        builtInPaths: ['.agents/skills', '.claude/skills'],
        customPaths: ['tools/agent-skills'],
      }),
      saveSkillDiscoveryPaths: async (paths) => { calls.push(['paths', paths]) },
      onScan: (request) => calls.push(['scan', request]),
    },
    i18n,
  })
  try {
    for (let index = 0; index < 6; index += 1) await vue.nextTick()
    host.state.advancedOpen = true
    await vue.nextTick()
    assert.match(host.visibleText(), /\.agents\/skills/)
    assert.match(host.visibleText(), /\.claude\/skills/)
    assert.equal(host.find((element) => element.type === 'input' && element.props['aria-label'] === 'Custom Skill discovery path 1')?.props.value, 'tools/agent-skills')

    host.state.customSkillPaths = [' tools\\release-skills ']
    await host.state.submit()
    await vue.nextTick()
    assert.deepEqual(calls, [
      'roots',
      ['paths', ['tools/release-skills']],
      ['scan', { includeUser: true, includeSystem: false, targetIds: ['target'], roots: ['/workspace'], sources: [], maxDepth: 3 }],
    ])
  } finally { host.unmount() }
})

test('resource scan dialog blocks invalid discovery path drafts', async () => {
  let writes = 0
  const host = mountVueComponent(scanDialog, {
    props: {
      open: true,
      resourceMode: true,
      loadRoots: async () => [],
      saveRoots: async () => { writes += 1 },
      deleteRoot: async () => {},
      pickDirectory: async () => '',
      loadSkillDiscoveryPaths: async () => ({ builtInPaths: ['.agents/skills', '.claude/skills'], customPaths: ['../outside'] }),
      saveSkillDiscoveryPaths: async () => { writes += 1 },
      onScan: () => { writes += 1 },
    },
    i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }),
  })
  try {
    for (let index = 0; index < 6; index += 1) await vue.nextTick()
    host.state.advancedOpen = true
    await vue.nextTick()
    assert.equal(host.state.canScan, false)
    assert.match(host.visibleText(), /parent directory|relative/i)
    await host.state.submit()
    assert.equal(writes, 0)
  } finally { host.unmount() }
})
const dialog = compileComponent(read('./components/environments/EnvironmentPoolItemDialog.vue'), {
  vue,
  'vue-i18n': { useI18n },
  'lucide-vue-next': icons,
  '../ui/AppButton.vue': appButton,
  '../ui/AppIcon.vue': appIcon,
  '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../../toolPoolUi.js': toolPoolUi,
    '../../toolPresetUi.js': toolPresetUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': {},
})
const manager = compileComponent(read('./components/environments/EnvironmentPoolManager.vue'), {
  vue,
  'vue-i18n': { useI18n },
  'lucide-vue-next': icons,
  '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../../toolPoolUi.js': toolPoolUi,
    '../../toolPresetUi.js': toolPresetUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': {},
  '../ui/AppButton.vue': appButton,
  '../ui/AppIcon.vue': appIcon,
  './EnvironmentSettingFieldsDrawer.vue': compileComponent(read('./components/environments/EnvironmentSettingFieldsDrawer.vue'), { vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons, '../ui/AppButton.vue': appButton, '../ui/AppIcon.vue': appIcon, '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../toolPoolUi.js': toolPoolUi }),
  './EnvironmentPoolItemDialog.vue': dialog,
  './EnvironmentPoolScanDialog.vue': scanDialog,
  './EnvironmentPoolReplaceDialog.vue': compileComponent(read('./components/environments/EnvironmentPoolReplaceDialog.vue'), {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../../toolPoolUi.js': toolPoolUi,
    '../../toolPresetUi.js': toolPresetUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': {},
    '../ui/AppButton.vue': appButton,
    '../ui/AppIcon.vue': appIcon,
  }),
  './EnvironmentPoolAddToPresetDialog.vue': compileComponent(read('./components/environments/EnvironmentPoolAddToPresetDialog.vue'), {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../../toolPoolUi.js': toolPoolUi,
    '../../toolPresetUi.js': toolPresetUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': {},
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
      loadScanRoots: async () => [],
      saveScanRoots: async () => undefined,
      deleteScanRoot: async () => undefined,
      pickScanRoot: async () => '',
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
    assert.deepEqual(calls.restore, [{ revision: 'rev-1', adapter: 'git', field: 'user.email', value: 'old@example.com', source: undefined }])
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
    host.state.selectEntry(host.state.entries.find((entry) => entry.id === 'pool-email'))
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
    '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../../toolPoolUi.js': toolPoolUi,
    '../../toolPresetUi.js': toolPresetUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': {},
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
    '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../../toolPoolUi.js': toolPoolUi,
    '../../toolPresetUi.js': toolPresetUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': {},
    '../ui/AppButton.vue': appButton,
    '../ui/AppIcon.vue': appIcon,
  })
  const presetManager = compileComponent(read('./components/environments/EnvironmentPresetManager.vue'), {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../../toolPoolUi.js': toolPoolUi,
    '../../toolPresetUi.js': toolPresetUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': {},
    '../ui/AppButton.vue': appButton,
    '../ui/AppIcon.vue': appIcon,
    './EnvironmentPresetFieldEditor.vue': presetFieldEditor,
    './EnvironmentSettingFieldsDrawer.vue': compileComponent(read('./components/environments/EnvironmentSettingFieldsDrawer.vue'), { vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons, '../ui/AppButton.vue': appButton, '../ui/AppIcon.vue': appIcon, '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../toolPoolUi.js': toolPoolUi }),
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
    '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../../toolPoolUi.js': toolPoolUi,
    '../../toolPresetUi.js': toolPresetUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': {},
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
    '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../../toolPoolUi.js': toolPoolUi,
    '../../toolPresetUi.js': toolPresetUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': {},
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

test('pool manager keeps relationship usage in list rows and opens details in a drawer', async () => {
  const document = poolDocument({ used: true })
  const host = mountPoolManager(document)
  try {
    assert.equal(host.find((element) => element.props.role === 'dialog' && element.props['aria-label'] === 'Configuration item details'), undefined)
    assert.ok(host.find((element) => element.props['aria-label'] === 'Preset references: 1; Company preset'))
    assert.ok(host.find((element) => element.props['aria-label'] === 'Directory references: 1; /work/company'))

    host.state.selectEntry(host.state.entries.find((entry) => entry.id === 'pool-email'))
    await vue.nextTick()
    assert.ok(host.find((element) => element.props.role === 'dialog' && element.props['aria-label'] === 'Configuration item details'))
    assert.match(host.visibleText(), /Work rule/)

    host.state.closeDetails()
    await vue.nextTick()
    assert.equal(host.find((element) => element.props.role === 'dialog' && element.props['aria-label'] === 'Configuration item details'), undefined)
    assert.ok(host.find((element) => element.props['aria-label'] === 'Directory references: 1; /work/company'))
  } finally { host.unmount() }
})

test('pool manager exposes keyboard-accessible column resize separators', () => {
  const host = mountPoolManager(poolDocument())
  try {
    for (const label of [
      'Adjust Configuration column width',
      'Adjust Value column width',
      'Adjust Presets column width',
    ]) {
      const separator = host.find((element) => element.props.role === 'separator' && element.props['aria-label'] === label)
      assert.ok(separator, `missing separator: ${label}`)
      assert.equal(separator.props.tabindex, 0)
      assert.equal(separator.props['aria-orientation'], 'vertical')
      assert.equal(separator.props['aria-valuemin'], 0)
      assert.equal(separator.props['aria-valuemax'], 100)
      assert.ok(separator.props['aria-valuenow'] >= 0 && separator.props['aria-valuenow'] <= 100)
    }
  } finally { host.unmount() }
})

test('used pool items disable delete and ignore actions', async () => {
  const document = poolDocument({ used: true })
  const host = mountPoolManager(document)
  try {
    host.state.selectEntry(host.state.entries.find((entry) => entry.id === 'pool-email'))
    await vue.nextTick()
    const deleteButton = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Delete pool item')
    const ignoreButton = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Ignore pool item')
    assert.equal(deleteButton?.props.disabled, true)
    assert.equal(ignoreButton?.props.disabled, true)
  } finally { host.unmount() }
})

test('pool scan opens scope chooser and starts only with confirmed roots', async () => {
  const calls = []
  const host = mountPoolManager(poolDocument(), { startScan: async (roots) => { calls.push(roots) } })
  try {
    await host.state.scanPool()
    assert.equal(host.state.scanScopeOpen, true)
    assert.deepEqual(calls, [])
    await host.state.startPoolScan(['/workspace', '/one-time'])
    assert.deepEqual(calls, [['/workspace', '/one-time']])
    assert.equal(host.state.scanScopeOpen, false)
    host.props.scanSummary = { addedItemIds: ['one', 'two'], existing: 3, ignored: 1, invalid: 2 }
    await vue.nextTick()
    assert.match(host.visibleText(), /2 added/)
    assert.match(host.visibleText(), /3 existing/)
    assert.match(host.visibleText(), /1 ignored/)
    assert.match(host.visibleText(), /2 invalid/)
  } finally { host.unmount() }
})

test('pool scan scope persists selections, manages custom records, and skips unavailable folders', async () => {
  const scans = []
  const saves = []
  const deletes = []
  let picks = 0
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(scanDialog, {
    props: {
      open: true,
      scanning: false,
      loadRoots: async () => [
        { path: '/workspace', selected: false, workspace: true, available: true },
        { path: '/team', selected: true, workspace: false, available: true },
        { path: '/missing', selected: true, workspace: false, available: false },
        { path: ' /folder with spaces ', selected: false, workspace: false, available: true },
      ],
      saveRoots: async (roots) => { saves.push(roots) },
      deleteRoot: async (path) => { deletes.push(path) },
      pickDirectory: async () => { picks++; return '/one-time' },
      onScan: (roots) => scans.push(roots),
      onClose: () => {},
    },
    i18n,
  })
  try {
    await vue.nextTick()
    await vue.nextTick()
    assert.deepEqual(host.state.roots.map((root) => root.path), ['/workspace', '/team', '/missing', ' /folder with spaces '])
    assert.deepEqual([...host.state.selectedRoots].sort(), ['/missing', '/team'])
    assert.ok(host.find((element) => element.type === 'input' && element.props['aria-label'] === 'Scan /workspace'))
    const missingInput = host.find((element) => element.type === 'input' && element.props['aria-label'] === 'Scan /missing')
    assert.equal(missingInput?.props.disabled, true)
    assert.match(host.visibleText(), /Unavailable/)
    await host.state.removeRoot(host.state.roots.find((root) => root.path === '/workspace'))
    assert.deepEqual(deletes, [])
    await host.state.removeRoot(host.state.roots.find((root) => root.path === '/missing'))
    assert.deepEqual(deletes, [])
    await host.state.addFolder()
    await host.state.addFolder()
    assert.equal(picks, 2)
    assert.deepEqual(host.state.roots.map((root) => root.path), ['/workspace', '/team', ' /folder with spaces ', '/one-time'])
    await host.state.submit()
    assert.deepEqual(saves, [[
      { path: '/workspace', selected: false },
      { path: '/team', selected: true },
      { path: ' /folder with spaces ', selected: false },
      { path: '/one-time', selected: true },
    ]])
    assert.deepEqual(scans, [{ roots: ['/team', '/one-time'], sources: [] }])

    host.state.toggleRoot('/team')
    host.state.toggleRoot('/one-time')
    await vue.nextTick()
    assert.equal(host.state.canScan, false)
    const start = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Start scan')
    assert.equal(start?.props.disabled, true)
  } finally { host.unmount() }
})

test('pool scan sources default off, load persisted selection, and save before scanning', async () => {
  const calls = []
  const host = mountVueComponent(scanDialog, {
    props: {
      open: true,
      loadRoots: async () => [{ path: '/workspace', selected: true, available: true }],
      saveRoots: async () => { calls.push('roots') },
      loadSources: async () => ['process-env', 'cc-switch'],
      saveSources: async (sources) => { calls.push(['sources', sources]) },
      deleteRoot: async () => {},
      pickDirectory: async () => '',
      onScan: (request) => calls.push(['scan', request]),
    },
    i18n: createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } }),
  })
  try {
    for (let index = 0; index < 4; index += 1) await vue.nextTick()
    assert.deepEqual([...host.state.selectedSources], ['process-env', 'cc-switch'])
    assert.equal(zhCN.environments.pool.scanDialog.processEnv, '读取当前进程、zsh 与 bash ENV')
    const source = host.find((element) => element.type === 'input' && element.props['aria-label'] === 'Read current process, zsh, and bash ENV')
    assert.equal(source?.props.checked, true)
    const ccSwitch = host.find((element) => element.type === 'input' && element.props['aria-label'] === 'Read CC Switch providers')
    assert.equal(ccSwitch?.props.checked, true)
    await host.state.submit()
    assert.deepEqual(calls, [
      ['sources', ['cc-switch', 'process-env']],
      'roots',
      ['scan', { roots: ['/workspace'], sources: ['cc-switch', 'process-env'] }],
    ])
  } finally { host.unmount() }
})

test('pool scan source load and save failures block scanning', async () => {
  for (const failure of ['load', 'save']) {
    const scans = []
    const host = mountVueComponent(scanDialog, {
      props: {
        open: true,
        loadRoots: async () => [{ path: '/workspace', selected: true, available: true }],
        saveRoots: async () => {},
        loadSources: async () => {
          if (failure === 'load') throw new Error('source load failed')
          return []
        },
        saveSources: async () => {
          if (failure === 'save') throw new Error('source save failed')
        },
        deleteRoot: async () => {},
        pickDirectory: async () => '',
        onScan: (request) => scans.push(request),
      },
      i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }),
    })
    try {
      for (let index = 0; index < 4; index += 1) await vue.nextTick()
      if (failure === 'load') assert.equal(host.state.canScan, false)
      await host.state.submit()
      assert.deepEqual(scans, [])
      assert.match(host.visibleText(), new RegExp(`source ${failure} failed`))
    } finally { host.unmount() }
  }
})

test('pool scan scope stages custom root removal until a confirmed scan', async () => {
  let persistedRoots = [
    { path: '/workspace', selected: true, workspace: true, available: true },
    { path: '/custom', selected: true, workspace: false, available: true },
  ]
  const deletes = []
  const saves = []
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(scanDialog, {
    props: {
      open: true,
      scanning: false,
      loadRoots: async () => persistedRoots.map((root) => ({ ...root })),
      saveRoots: async (roots) => {
        saves.push(roots)
        persistedRoots = roots.map((root) => ({ ...root, workspace: root.path === '/workspace', available: true }))
      },
      deleteRoot: async (path) => {
        deletes.push(path)
        persistedRoots = persistedRoots.filter((root) => root.path !== path)
      },
      pickDirectory: async () => '',
      onScan: () => {},
      onClose: () => {},
    },
    i18n,
  })
  try {
    await vue.nextTick()
    await vue.nextTick()
    await host.state.removeRoot(host.state.roots.find((root) => root.path === '/custom'))
    assert.deepEqual(deletes, [])
    assert.deepEqual(host.state.roots.map((root) => root.path), ['/workspace'])

    host.props.open = false
    await vue.nextTick()
    host.props.open = true
    await vue.nextTick()
    await vue.nextTick()
    assert.deepEqual(host.state.roots.map((root) => root.path), ['/workspace', '/custom'])

    await host.state.removeRoot(host.state.roots.find((root) => root.path === '/custom'))
    await host.state.submit()
    assert.deepEqual(deletes, [])
    assert.deepEqual(saves, [[{ path: '/workspace', selected: true }]])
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

test('pool item copy requires a different adapter field or value and exposes adapter-specific fields', async () => {
  const saves = []
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(dialog, {
    props: {
      open: true,
      mode: 'copy',
      settingFields: settingFields.builtinSettingFields.map(field => ({ ...field, enabled: true })),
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
    host.state.draft.value = 'other@example.com'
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

function compileResourceComponent(name, extras = {}) {
  const path = `./components/environments/${name}.vue`
  assert.ok(fs.existsSync(new URL(path, import.meta.url)), `${name} must exist for the Resource Pool surface`)
  return compileComponent(read(path), {
    vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons,
    '../../tokenEstimateUi.js': tokenEstimateUi,
    '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi,
  '../../toolPoolUi.js': toolPoolUi,
    '../../toolPresetUi.js': toolPresetUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': {},
    '../../skillFileBrowser.js': skillFileBrowser,
    '../../../wailsjs/runtime/runtime': { BrowserOpenURL() {} },
    '../ui/AppButton.vue': appButton, '../ui/AppIcon.vue': appIcon,
    './EnvironmentPoolManager.vue': manager, './EnvironmentPoolScanDialog.vue': scanDialog,
    './EnvironmentTokenEstimate.vue': name === 'EnvironmentSkillDrawer' ? compileResourceComponent('EnvironmentTokenEstimate', extras) : null,
    './EnvironmentMCPManager.vue': name === 'EnvironmentResourcePoolManager' ? compileResourceComponent('EnvironmentMCPManager', extras) : null,
    ...extras,
  })
}

function resourceDocument() {
  return projectEnvironmentUi.normalizeEnvironmentDocument({ revision: 'latest', config: {
    resources: { settings: poolDocument().config.pool.items, skills: [{ id: 'skill', name: 'Review', description: 'Review code',
      contentHash: '0123456789abcdef'.repeat(4), artifact: 'skills/immutable', files: ['references/z.md', 'assets/icon.png', 'scripts/run.sh', 'SKILL.md', 'LICENSE', 'references/a.md'] }] },
    presets: [{ id: 'preset', name: 'Work', skillIds: ['skill'] }],
    targets: [{ id: 'target', kind: 'directory', path: '/work', presetId: 'preset' }],
  } })
}

function packagedResourceDocument() {
  return projectEnvironmentUi.normalizeEnvironmentDocument({ revision: 'packaged', config: {
    resources: {
      settings: [],
      skills: [
        { id: 'lark-task', name: 'lark-task', description: 'Manage tasks', contentHash: 'a'.repeat(64), artifact: 'skills/lark-task', files: ['SKILL.md'] },
        { id: 'build', name: 'Build', description: 'Build projects', contentHash: 'b'.repeat(64), artifact: 'skills/build', files: ['SKILL.md'] },
        { id: 'openai-docs', name: 'openai-docs', description: 'OpenAI documentation', contentHash: 'c'.repeat(64), artifact: 'skills/openai-docs', files: ['SKILL.md'] },
      ],
      skillPackages: [
        {
          id: 'lark-package', name: 'Lark CLI', source: 'cli:lark-cli', version: '1.0.100',
          members: [{ name: 'lark-task', skillId: 'lark-task' }, { name: 'lark-missing', skillId: '' }],
        },
        {
          id: 'codex-package', name: 'Codex System Skills', source: 'codex:system', version: '',
          members: [{ name: 'openai-docs', skillId: 'openai-docs' }],
        },
      ],
    },
    presets: [{ id: 'work', name: 'Work', skillIds: ['lark-task'] }],
    targets: [{ id: 'target', kind: 'directory', path: '/work', presetId: 'work' }],
  } })
}

function mountResourceManager(callbacks = {}) {
  const drawer = compileResourceComponent('EnvironmentSkillDrawer')
  const component = compileResourceComponent('EnvironmentResourcePoolManager', { './EnvironmentSkillDrawer.vue': drawer })
  const document = resourceDocument()
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  return { ...mountVueComponent(component, {
    props: { document, saveItem: async () => document, deleteItem: async () => document,
      ignoreItem: async () => document, restoreItem: async () => document, replaceItem: async () => document,
      savePreset: async () => document, startScan: async () => {},
      loadScanRoots: async () => [], saveScanRoots: async () => {}, deleteScanRoot: async () => {}, pickScanRoot: async () => '',
      loadSkillDiscoveryPaths: async () => ({ builtInPaths: ['.agents/skills', '.claude/skills'], customPaths: [] }), saveSkillDiscoveryPaths: async () => {},
      readSkillFile: async () => '# Review\nRaw <script>example</script>', openSkillArtifact: async () => {},
      acceptCandidate: async () => document, resourceScanResult: null, settingsScanResult: null,
      scanProgress: {}, scanPhases: { setting: 'idle', skill: 'idle' }, ...callbacks },
    i18n,
  }), i18n }
}

test('MCP management is available inside the resource pool', async () => {
  const host = mountResourceManager()
  try {
    const tab = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'MCP')
    assert.ok(tab)
    tab.props.onClick()
    await vue.nextTick()
    const manager = host.find((element) => String(element.props.class).includes('mcp-manager'))
    assert.equal(manager?.type, 'section')
    const containsScan = (element) => element?.props?.['aria-label'] === 'Scan resources' || (element?.children || []).some(containsScan)
    assert.ok(containsScan(manager), 'MCP panel must expose its own unified scan button')
    assert.ok(host.find((element) => element.type === 'input' && element.props['aria-label'] === en.environmentTools.search))
    assert.ok(host.find((element) => element.props.role === 'table' && element.props['aria-label'] === en.environmentTools.resources))
    assert.equal(host.find((element) => element.props.role === 'dialog'), undefined, 'editing must not permanently consume the list')
    assert.doesNotMatch(host.visibleText(), /Import native MCP/)
  } finally { host.unmount() }
})

test('MCP rows open an editor drawer and save preserves the selected resource arguments', async () => {
  const document = resourceDocument()
  const server = { id: 'mcp-test', name: 'context', description: 'Local context', transport: 'stdio', command: 'node', args: ['', 'line1\nline2'], env: { TOKEN: 'private' } }
  document.config.resources.mcpServers = [server]
  document.config.presets[0].tools = { claude: { mcpServerIds: [server.id], settings: {} } }
  const requests = []
  const component = compileResourceComponent('EnvironmentMCPManager', {
    '../../../wailsjs/go/main/App': { SaveEnvironmentMCPServer: async (request) => {
      requests.push(request)
      return { ...document, config: { ...document.config, resources: { ...document.config.resources, mcpServers: [request.server] } } }
    } },
  })
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(component, { props: { document }, i18n })
  try {
    assert.equal(host.find((element) => element.props.role === 'dialog'), undefined)
    assert.doesNotMatch(host.visibleText(), /private|Import native MCP/)
    const open = host.find((element) => element.type === 'button' && element.text === 'context')
    assert.ok(open)
    open.props.onClick({ stopPropagation() {} })
    await vue.nextTick()
    assert.ok(host.find((element) => element.props.role === 'dialog' && element.props['aria-modal'] === 'true'))
    assert.equal(host.state.references.length, 1)
    assert.ok(host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Remove').props.disabled)
    host.state.draft.description = 'Edited description'
    await host.state.save()
    assert.deepEqual(requests[0].server.args, server.args)
    assert.equal(requests[0].server.description, 'Edited description')
    assert.equal(server.description, 'Local context')
    host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Close').props.onClick()
    await vue.nextTick()
    assert.equal(host.find((element) => element.props.role === 'dialog'), undefined)
  } finally { host.unmount() }
})

test('MCP Add opens an empty drawer and failed saves retain the entered values', async () => {
  const component = compileResourceComponent('EnvironmentMCPManager', {
    '../../../wailsjs/go/main/App': { SaveEnvironmentMCPServer: async () => { throw new Error('Unable to save') } },
  })
  const host = mountVueComponent(component, { props: { document: resourceDocument() }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    const add = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Add')
    assert.ok(add)
    add.props.onClick()
    await vue.nextTick()
    assert.ok(host.find((element) => element.props.role === 'dialog'))
    host.state.draft.name = 'new-context'
    host.state.draft.command = 'node'
    await host.state.save()
    assert.match(host.visibleText(), /Unable to save/)
    assert.equal(host.state.draft.name, 'new-context')
    assert.ok(host.find((element) => element.props.role === 'dialog'))
  } finally { host.unmount() }
})

// Production break: scan behavior follows the visible segment, forcing users to scan Settings and Skills separately.
test('resource pool uses one full-scope scan action from settings, skills and MCP', async () => {
  const scans = []
  const host = mountResourceManager({
    startScan: async (request) => { scans.push(request) },
    loadScanRoots: async () => [{ path: '/workspace', selected: true, workspace: true, available: true }],
  })
  const flush = async () => { for (let i = 0; i < 6; i++) await vue.nextTick() }
  const openAndSubmit = async () => {
    const scanButton = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Scan resources')
    assert.ok(scanButton, 'the active segment must expose the unified scan action')
    scanButton.props.onClick()
    await flush()
    assert.equal(host.find((element) => element.props['aria-label'] === 'User-level Skills'), undefined)
    assert.equal(host.find((element) => element.props['aria-label'] === 'System-level Skills'), undefined)
    assert.ok(host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Advanced options'))
    const start = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Start scan')
    assert.ok(start)
    start.props.onClick()
    await flush()
  }
  try {
    await openAndSubmit()
    assert.deepEqual(scans, [{ includeUser: true, includeSystem: false, targetIds: ['target'], roots: ['/workspace'], sources: [], maxDepth: 3 }])
    host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Skills').props.onClick()
    await flush()
    await openAndSubmit()
    assert.equal(scans.length, 2)
    assert.deepEqual(scans[1], scans[0])
    host.find((element) => element.type === 'button' && element.props['aria-label'] === 'MCP').props.onClick()
    await flush()
    await openAndSubmit()
    assert.equal(scans.length, 3)
    assert.deepEqual(scans[2], scans[0])
  } finally { host.unmount() }
})

// Production break: the scan scope closes immediately, hiding both live work and the resources written by the scan.
test('resource scan dialog transitions from phase progress to a written-result preview', async () => {
  const host = mountResourceManager({
    startScan: async () => {},
    loadScanRoots: async () => [{ path: '/workspace', selected: true, workspace: true, available: true }],
  })
  const flush = async () => { for (let i = 0; i < 6; i++) await vue.nextTick() }
  try {
    host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Scan resources').props.onClick()
    await flush()
    host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Start scan').props.onClick()
    await flush()

    host.props.scanning = true
    host.props.scanPhases = { setting: 'running', skill: 'pending' }
    host.props.scanProgress = { path: '/workspace/repository', repositories: 2, warnings: 1 }
    await flush()
    assert.match(host.visibleText(), /Scanning Settings/)
    assert.match(host.visibleText(), /Skills pending/)
    assert.match(host.visibleText(), /\/workspace\/repository/)
    assert.match(host.visibleText(), /2 processed/)
    assert.match(host.visibleText(), /1 warning/)

    host.props.scanning = false
    host.props.scanPhases = { setting: 'complete', skill: 'complete' }
    host.props.settingsScanResult = {
      poolImport: { addedItemIds: ['pool-email'], existing: 3, ignored: 1, invalid: 1 },
      warnings: [{ message: 'Unreadable config', path: '/workspace/broken' }],
    }
    host.props.resourceScanResult = {
      imported: [{ id: 'new-skill', name: 'New Skill', description: 'Newly imported', contentHash: 'a'.repeat(64), files: ['SKILL.md'] }],
      existing: [{ id: 'existing-skill', name: 'Existing Skill', description: 'Already present', contentHash: 'b'.repeat(64), files: ['SKILL.md'] }],
      candidates: [{ id: 'candidate', path: '/unregistered', skills: [{ path: '/unregistered/.agents/skills/review', name: 'Candidate Skill', description: 'Needs registration', contentHash: 'c'.repeat(64), files: ['SKILL.md'] }] }],
      warnings: [{ message: 'Invalid Skill', path: '/workspace/invalid' }],
      mcpImported: [{ id: 'mcp-new', name: 'Scanned MCP', transport: 'stdio', command: 'never-run', env: { TOKEN: 'must-not-display-in-summary' } }],
      mcpExisting: [{ id: 'mcp-old', name: 'Existing MCP', transport: 'http', url: 'https://example.test/mcp' }],
      mcpWarnings: [{ message: 'MCP name conflict; kept existing resource', path: '/workspace/.mcp.json' }],
    }
    await flush()
    assert.match(host.visibleText(), /Scan results/)
    assert.match(host.visibleText(), /dev@example\.com/)
    assert.match(host.visibleText(), /3 existing/)
    assert.match(host.visibleText(), /New Skill/)
    assert.match(host.visibleText(), /Newly imported/)
    assert.match(host.visibleText(), /Existing Skill/)
    assert.match(host.visibleText(), /Candidate Skill/)
    assert.match(host.visibleText(), /Unreadable config/)
    assert.match(host.visibleText(), /Invalid Skill/)
    assert.match(host.visibleText(), /Scanned MCP/)
    assert.match(host.visibleText(), /Existing MCP/)
    assert.match(host.visibleText(), /MCP name conflict/)
    assert.doesNotMatch(host.visibleText(), /must-not-display-in-summary/)
  } finally { host.unmount() }
})

// Production break: Skill descriptions are searchable and visible in details but absent from the scannable list.
test('skill list includes the description column and full-value tooltip', async () => {
  const host = mountResourceManager()
  try {
    host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Skills').props.onClick()
    await vue.nextTick()
    assert.ok(host.find((element) => element.props.role === 'columnheader' && element.text === 'Description'))
    const description = host.find((element) => element.props.role === 'cell' && element.props.title === 'Review code')
    assert.ok(description)
    assert.equal(description.text, 'Review code')
  } finally { host.unmount() }
})

// Production break: verified packages can be persisted but remain invisible,
// hide missing members, or consume the detail pane as a second fixed column.
test('skill list presents collapsible packages and package metadata in the drawer', async () => {
  const host = mountResourceManager({ document: packagedResourceDocument() })
  try {
    host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Skills').props.onClick()
    await vue.nextTick()
    assert.match(host.visibleText(), /Lark CLI/)
    assert.match(host.visibleText(), /Codex Built-in Skills/)
    assert.doesNotMatch(host.visibleText(), /Codex System Skills/)
    assert.match(host.visibleText(), /cli:lark-cli/)
    assert.match(host.visibleText(), /1\.0\.100/)
    assert.match(host.visibleText(), /1\/2 installed/)
    assert.match(host.visibleText(), /lark-task/)
    assert.match(host.visibleText(), /lark-missing/)
    assert.match(host.visibleText(), /Not installed/)
    assert.match(host.visibleText(), /Build/)

    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.match(host.visibleText(), /Codex 内置 Skills/)
    assert.doesNotMatch(host.visibleText(), /Codex System Skills/)
    host.i18n.global.locale.value = 'en'
    await vue.nextTick()

    const collapse = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Collapse Lark CLI')
    assert.ok(collapse)
    collapse.props.onClick()
    await vue.nextTick()
    assert.doesNotMatch(host.visibleText(), /lark-task/)
    assert.doesNotMatch(host.visibleText(), /lark-missing/)
    assert.match(host.visibleText(), /Build/)
    const expand = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Expand Lark CLI')
    assert.ok(expand)
    expand.props.onClick()
    await vue.nextTick()

    host.find((element) => element.type === 'button' && element.props.title === 'lark-task').props.onClick()
    await vue.nextTick(); await vue.nextTick()
    assert.ok(host.find((element) => element.props.role === 'dialog' && element.props['aria-label'] === 'Skill details'))
    assert.match(host.visibleText(), /Skill package/)
    assert.match(host.visibleText(), /Lark CLI/)
    assert.match(host.visibleText(), /Package source/)
    assert.match(host.visibleText(), /cli:lark-cli/)
    assert.match(host.visibleText(), /Package version/)

    host.state.search = 'missing'
    await vue.nextTick()
    assert.match(host.visibleText(), /lark-missing/)
    host.state.search = 'build projects'
    await vue.nextTick()
    assert.match(host.visibleText(), /Build/)
  } finally { host.unmount() }
})

// Production break: the pool has no in-page kind control; Settings actions must survive a round trip.
test('resource pool switches settings and skills without navigation', async () => {
  const host = mountResourceManager()
  try {
    assert.match(host.visibleText(), /dev@example.com/)
    const skills = host.find((e) => e.type === 'button' && e.props['aria-label'] === 'Skills')
    assert.ok(skills)
    skills.props.onClick()
    await vue.nextTick()
    assert.match(host.visibleText(), /Review/)
    assert.match(host.visibleText(), /0123456789ab/)
    assert.equal(host.state.rows[0].files.length, 6)
    assert.equal(host.state.rows[0].usage.presets.length, 1)
    assert.equal(host.state.rows[0].usage.targets.length, 1)
    host.state.search = 'missing'
    await vue.nextTick()
    assert.doesNotMatch(host.visibleText(), /0123456789ab/)
    host.find((e) => e.type === 'button' && e.props['aria-label'] === 'Settings').props.onClick()
    await vue.nextTick()
    assert.ok(host.find((e) => e.props['aria-label'] === 'Create pool item'))
    host.props.document = projectEnvironmentUi.normalizeEnvironmentDocument({ config: {} })
    await vue.nextTick()
    assert.doesNotMatch(host.visibleText(), /dev@example.com/)
  } finally { host.unmount() }
})

// Production break: Skill metadata, file inventory and raw markdown cannot be inspected.
test('skill drawer browses nested files and renders source without executing HTML', async () => {
  const reads = [], opens = []
  const document = resourceDocument()
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(compileResourceComponent('EnvironmentSkillDrawer'), {
    props: { skill: document.config.resources.skills[0], usage: projectEnvironmentUi.skillResourceUsage(document, 'skill'),
      readSkillFile: async (request) => { reads.push(request); return '# Review\nRaw <script>example</script>' },
      openSkillArtifact: async (request) => { opens.push(request) }, onClose: () => {} },
    i18n,
  })
  try {
    await vue.nextTick(); await vue.nextTick()
    assert.deepEqual(reads, [{ skillId: 'skill', path: 'SKILL.md' }])
    assert.match(host.visibleText(), /Review code/)
    assert.match(host.visibleText(), /0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef/)
    const folder = host.find((e) => e.type === 'button' && e.props.title === 'references')
    assert.equal(folder.props['aria-expanded'], false)
    assert.equal(host.find((e) => e.type === 'button' && e.props.title === 'references/a.md'), undefined)
    folder.props.onClick()
    await vue.nextTick()
    assert.equal(folder.props['aria-expanded'], true)
    assert.ok(host.visibleText().indexOf('a.md') < host.visibleText().indexOf('z.md'))
    const preview = host.find((e) => e.props.class === 'skill-markdown')
    assert.match(preview?.props.innerHTML || '', /<h1>Review<\/h1>/)
    assert.match(preview.props.innerHTML, /&lt;script&gt;/)
    assert.equal(host.find((e) => e.type === 'pre'), undefined)
    host.find((e) => e.type === 'button' && e.props['aria-label'] === 'View source').props.onClick()
    await vue.nextTick()
    assert.match(host.find((e) => e.type === 'pre')?.text || '', /Raw <script>example<\/script>/)
    assert.equal(host.find((e) => e.type === 'script'), undefined)
    await host.find((e) => e.type === 'button' && e.props.title === 'references/a.md').props.onClick()
    await vue.nextTick()
    assert.deepEqual(reads.at(-1), { skillId: 'skill', path: 'references/a.md' })
    assert.ok(host.find((e) => e.props.class === 'skill-markdown'), 'each Markdown file defaults to preview')
    assert.equal(host.find((e) => e.type === 'button' && e.props.title === 'references/a.md').props['aria-pressed'], true)
    assert.match(host.visibleText(), /Work/)
    assert.match(host.visibleText(), /\/work/)
    await host.find((e) => e.type === 'button' && e.props['aria-label'] === 'Open in file manager').props.onClick()
    assert.deepEqual(opens, [{ skillId: 'skill' }])
    i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.ok(host.find((e) => e.props['aria-label'] === '在文件管理器中打开'))
    assert.match(host.visibleText(), /文件浏览器/)
    assert.match(host.visibleText(), /只读/)
    assert.equal(host.state.selectedPath, 'references/a.md')
  } finally { host.unmount() }
})

function mountSkillDrawer(readSkillFile, skill = resourceDocument().config.resources.skills[0]) {
  return mountVueComponent(compileResourceComponent('EnvironmentSkillDrawer'), {
    props: { skill, readSkillFile, openSkillArtifact: async () => {}, onClose: () => {} },
    i18n: createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } }),
  })
}

const flushSkillDrawer = async () => { for (let i = 0; i < 5; i++) await vue.nextTick() }

test('skill browser skips known binary files and detects binary text responses', async () => {
  const reads = []
  const host = mountSkillDrawer(async (request) => {
    reads.push(request)
    return request.path === 'LICENSE' ? 'binary\u0000data' : '# Skill'
  })
  try {
    await flushSkillDrawer()
    host.find((e) => e.type === 'button' && e.props.title === 'assets').props.onClick()
    await vue.nextTick()
    await host.find((e) => e.type === 'button' && e.props.title === 'assets/icon.png').props.onClick()
    await flushSkillDrawer()
    assert.equal(reads.length, 1)
    assert.match(host.visibleText(), /Preview unavailable/)
    assert.equal(host.find((e) => e.type === 'pre'), undefined)
    await host.find((e) => e.type === 'button' && e.props.title === 'LICENSE').props.onClick()
    await flushSkillDrawer()
    assert.equal(reads.length, 2)
    assert.match(host.visibleText(), /Preview unavailable/)
    assert.doesNotMatch(host.visibleText(), /binary\u0000data/)
  } finally { host.unmount() }
})

test('skill browser ignores stale file and skill reads and pending reads after unmount', async () => {
  const pending = []
  const host = mountSkillDrawer((request) => new Promise((resolve, reject) => pending.push({ request, resolve, reject })))
  await flushSkillDrawer()
  const license = host.find((e) => e.type === 'button' && e.props.title === 'LICENSE')
  license.props.onClick()
  await flushSkillDrawer()
  assert.match(host.visibleText(), /Loading/)
  assert.equal(host.find((e) => e.type === 'pre'), undefined)
  pending[1].resolve('current license')
  await flushSkillDrawer()
  pending[0].reject(new Error('stale error'))
  await flushSkillDrawer()
  assert.match(host.visibleText(), /current license/)
  assert.doesNotMatch(host.visibleText(), /stale error/)
  host.props.skill = { ...host.props.skill, id: 'other' }
  await flushSkillDrawer()
  assert.equal(host.state.selectedPath, 'SKILL.md')
  assert.deepEqual(pending[2].request, { skillId: 'other', path: 'SKILL.md' })
  license.props.onClick()
  await flushSkillDrawer()
  pending[2].resolve('stale skill content')
  await flushSkillDrawer()
  assert.doesNotMatch(host.visibleText(), /stale skill content/)
  host.unmount()
  pending[3].resolve('unmounted content')
  await flushSkillDrawer()
  assert.equal(host.state.fileContent, '')
})

test('skill browser shows read errors, retries and clears errors on selection', async () => {
  let attempts = 0
  const host = mountSkillDrawer(async () => {
    if (++attempts === 1) throw new Error('read denied')
    return 'retried source'
  })
  try {
    await flushSkillDrawer()
    assert.match(host.visibleText(), /read denied/)
    await host.find((e) => e.type === 'button' && e.props['aria-label'] === 'Retry').props.onClick()
    await flushSkillDrawer()
    assert.match(host.find((e) => e.props.class === 'skill-markdown').props.innerHTML, /retried source/)
    assert.doesNotMatch(host.visibleText(), /read denied/)
    await host.find((e) => e.type === 'button' && e.props.title === 'LICENSE').props.onClick()
    await flushSkillDrawer()
    assert.equal(host.state.selectedPath, 'LICENSE')
    assert.match(host.visibleText(), /retried source/)
  } finally { host.unmount() }
})

// Production break: candidate discovery currently has no explicit registration/dismissal completion flow.
test('scan completion exposes register and ignore candidate actions', async () => {
  const accepts = []
  const host = mountResourceManager({ acceptCandidate: async (request) => { accepts.push(request); return resourceDocument() },
    resourceScanResult: { Candidates: [
      { ID: 'candidate', Path: '/new', Skills: [
        { Path: '/new/review', Name: 'Review', ContentHash: 'abcdef', Files: ['SKILL.md'] },
        { Path: '/new/broken', Name: 'Broken', Files: [] },
      ] },
      { ID: 'ignored', Path: '/ignored', Skills: [] },
    ] } })
  try {
    host.state.kind = 'skill'; await vue.nextTick()
    assert.match(host.visibleText(), /Import selected Skills/)
    assert.match(host.visibleText(), /Ignore/)
    assert.equal(host.find((e) => e.type === 'input' && e.props['aria-label'] === 'Import Broken')?.props.disabled, true)
    host.state.dismissCandidate('ignored')
    await vue.nextTick()
    assert.doesNotMatch(host.visibleText(), /\/ignored/)
    assert.equal(accepts.length, 0)
    await host.state.registerCandidate(host.state.candidates[0])
    assert.deepEqual(accepts, [{ candidateId: 'candidate', skillPaths: ['/new/review'] }])
    await vue.nextTick()
    assert.doesNotMatch(host.visibleText(), /\/new/)
  } finally { host.unmount() }
})

// Production break: native and registered Skill sources can be omitted, while the depth control dominates the primary scan flow.
test('skill scan scope automatically includes native and registered sources with depth in advanced options', async () => {
  const scans = [], saves = []
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(scanDialog, {
    props: { open: true, resourceMode: true, targets: [
      { id: 'known', kind: 'directory', path: '/known', name: 'Known' },
      { id: 'target_user', kind: 'user', path: '/home' },
    ], loadRoots: async () => [{ path: '/saved', selected: true, available: true }, { path: '/missing', selected: true, available: false }],
    saveRoots: async (roots) => { saves.push(roots) }, deleteRoot: async () => {}, pickDirectory: async () => '/temporary',
    onScan: (request) => scans.push(request), onClose: () => {} }, i18n,
  })
  try {
    await vue.nextTick(); await vue.nextTick()
    assert.equal(host.find((e) => e.type === 'input' && e.props['aria-label'] === 'User-level Skills'), undefined)
    assert.equal(host.find((e) => e.type === 'input' && e.props['aria-label'] === 'System-level Skills'), undefined)
    assert.equal(host.find((e) => e.type === 'input' && e.props['aria-label'] === 'Scan application scope /known'), undefined)
    assert.equal(host.find((e) => e.type === 'input' && e.props['aria-label'] === 'Skills / MCP maximum depth'), undefined)
    const advanced = host.find((e) => e.type === 'button' && e.props['aria-label'] === 'Advanced options')
    assert.ok(advanced)
    advanced.props.onClick()
    await vue.nextTick()
    assert.ok(host.find((e) => e.type === 'input' && e.props['aria-label'] === 'Skills / MCP maximum depth'))
    assert.equal(host.find((e) => e.type === 'input' && e.props['aria-label'] === 'Scan /missing')?.props.disabled, true)
    host.state.maxDepth = 99
    await host.state.addOneTimeFolder()
    await host.state.submit()
    assert.deepEqual(scans, [{ includeUser: true, includeSystem: false, targetIds: ['known'], roots: ['/saved', '/temporary'], sources: [], maxDepth: 6 }])
    assert.deepEqual(saves, [[{ path: '/saved', selected: true }, { path: '/missing', selected: true }]])
    host.state.toggleRoot('/saved'); host.state.toggleRoot('/temporary')
    await vue.nextTick()
    assert.equal(host.state.canScan, true)
    host.state.maxDepth = -3
    await host.state.submit()
    assert.deepEqual(scans[1], { includeUser: true, includeSystem: false, targetIds: ['known'], roots: [], sources: [], maxDepth: 1 })
    assert.equal(scans[1].maxDepth, 1)
    i18n.global.locale.value = 'zh-CN'; await vue.nextTick()
    assert.ok(host.find((e) => e.props['aria-label'] === '高级选项'))
    assert.match(host.visibleText(), /单次目录/)
  } finally { host.unmount() }
})

// Production break: Vue forwards undeclared template attributes in kebab case, losing scan-root callbacks.
test('resource pool forwards template-style scan root bindings into Skill scope', async () => {
  const drawer = compileResourceComponent('EnvironmentSkillDrawer')
  const component = compileResourceComponent('EnvironmentResourcePoolManager', { './EnvironmentSkillDrawer.vue': drawer })
  const loads = []
  const host = mountVueComponent(component, { props: {
    document: resourceDocument(), saveItem: async () => {}, deleteItem: async () => {}, ignoreItem: async () => {}, restoreItem: async () => {}, replaceItem: async () => {}, savePreset: async () => {}, startScan: async () => {},
    'load-scan-roots': async () => { loads.push(true); return [{ path: '/saved-template-root', selected: true, available: true }] },
    'save-scan-roots': async () => {}, 'delete-scan-root': async () => {}, 'pick-scan-root': async () => '',
    'load-skill-discovery-paths': async () => ({ builtInPaths: [], customPaths: [] }), 'save-skill-discovery-paths': async () => {},
    acceptCandidate: async () => {}, readSkillFile: async () => '', openSkillArtifact: async () => {},
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } }) })
  try {
    host.state.kind = 'skill'; host.state.scanOpen = true
    await vue.nextTick(); await vue.nextTick(); await vue.nextTick()
    assert.deepEqual(loads, [true])
    assert.match(host.visibleText(), /\/saved-template-root/)
  } finally { host.unmount() }
})


test('pool adapters default to AI connections and expose native settings after opting in', async () => {
  const host = mountVueComponent(dialog, { props: { open: true }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    const adapter = host.find((element) => element.type === 'select' && element.props['aria-label'] === 'Adapter')
    assert.deepEqual(adapter.options.map((option) => option.props.value), ['git', 'codex', 'claude', 'antigravity'])
    for (const [client, field] of Object.entries({ codex: 'OPENAI_API_KEY', claude: 'ANTHROPIC_API_KEY', antigravity: 'GEMINI_API_KEY' })) {
      host.state.draft.adapter = client
      await vue.nextTick()
      assert.ok(host.state.fieldOptions.includes(field))
      assert.ok(!host.state.fieldOptions.includes('model'))
    }
    host.props.settingFields = settingFields.builtinSettingFields.map(field => ({ ...field, enabled: true }))
    for (const client of ['codex', 'claude', 'antigravity']) {
      host.state.draft.adapter = client
      await vue.nextTick()
      assert.ok(host.state.fieldOptions.includes('model'))
    }
  } finally { host.unmount() }
})

test('pool secrets stay masked in table, accessible props, drawer and edit dialog until explicit reveal', async () => {
  const secret = 'synthetic-private-key'
  const item = { id: 'private', adapter: 'claude', field: 'ANTHROPIC_API_KEY', value: secret }
  const document = projectEnvironmentUi.normalizeEnvironmentDocument({ config: { resources: { settings: [item] } } })
  const host = mountPoolManager(document)
  try {
    assert.ok(!host.visibleText().includes(secret))
    assert.equal(host.find((element) => Object.entries(element.props).some(([key, value]) => /title|aria|data-/.test(key) && String(value).includes(secret))), undefined)
    host.state.selectEntry(host.state.entries[0])
    await vue.nextTick()
    assert.ok(!host.visibleText().includes(secret))
    const reveal = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Show value')
    assert.ok(reveal)
    reveal.props.onClick()
    await vue.nextTick()
    assert.ok(host.visibleText().includes(secret))
    host.state.closeDetails()
    host.state.selectEntry(host.state.entries[0])
    await vue.nextTick()
    assert.ok(!host.visibleText().includes(secret))
  } finally { host.unmount() }
  const editor = mountVueComponent(dialog, { props: { open: true, mode: 'edit', item }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    assert.equal(editor.find((element) => element.type === 'input' && element.props['aria-label'] === 'Value').props.type, 'password')
    assert.ok(!editor.visibleText().includes(secret))
  } finally { editor.unmount() }
})

test('tool pool references protect delete and ignore and open replacement', async () => {
  const document = projectEnvironmentUi.normalizeEnvironmentDocument({ config: {
    settingFields: settingFields.builtinSettingFields.map(field => ({ ...field, enabled: true })),
    resources: { settings: [{ id: 'model', adapter: 'claude', field: 'model', value: 'sonnet' }] },
    presets: [{ id: 'preset', name: 'Claude preset', tools: { claude: { poolItemIds: { model: 'model' } } } }],
  } })
  const host = mountPoolManager(document)
  try {
    host.state.selectEntry(host.state.entries[0])
    await vue.nextTick()
    assert.equal(host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Delete pool item').props.disabled, true)
    assert.equal(host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Ignore pool item').props.disabled, true)
    host.state.openEdit()
    assert.equal(host.state.replaceOpen, true)
  } finally { host.unmount() }
})

test('replacement and add-to-preset dialogs mask structured values and protect inline owners', async () => {
  const secret = 'structured-private-value'
  const item = { id: 'env', adapter: 'claude', field: 'env', value: JSON.stringify({ PRIVATE: secret }) }
  const dependencies = { vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons,
    '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi, '../../toolPoolUi.js': toolPoolUi,
    '../ui/AppButton.vue': appButton, '../ui/AppIcon.vue': appIcon }
  const replacement = compileComponent(read('./components/environments/EnvironmentPoolReplaceDialog.vue'), dependencies)
  const host = mountVueComponent(replacement, { props: { open: true, source: item,
    usage: { presets: [{ id: 'preset' }], rules: [{ id: 'direct' }], targets: [], directReferences: 1 } },
    i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    assert.ok(!host.visibleText().includes(secret))
    assert.equal(host.find((element) => element.type === 'input' && element.props['aria-label'] === 'Value').props.type, 'password')
    host.state.togglePreset('preset')
    assert.equal(host.state.canDeleteSource, false)
    host.state.draft.value = '{"PRIVATE":"other"}'
    host.state.submit()
  } finally { host.unmount() }
  const add = compileComponent(read('./components/environments/EnvironmentPoolAddToPresetDialog.vue'), dependencies)
  const picker = mountVueComponent(add, { props: { open: true, items: [item], presets: [] },
    i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    assert.ok(!picker.visibleText().includes(secret))
    assert.ok(picker.visibleText().includes('••••'))
    picker.state.newName = 'Private preset'
    picker.state.submit()
    assert.deepEqual(picker.state.pending.preset.tools.claude.settings.env, { PRIVATE: secret })
    assert.equal(picker.state.pending.preset.tools.claude.poolItemIds.env, 'env')
  } finally { picker.unmount() }
})

test('inline-only pool references open protected replacement rather than editing the shared resource', () => {
  const document = projectEnvironmentUi.normalizeEnvironmentDocument({ config: {
    settingFields: settingFields.builtinSettingFields.map(field => ({ ...field, enabled: true })),
    resources: { settings: [{ id: 'model', adapter: 'claude', field: 'model', value: 'sonnet' }] },
    defaults: { tools: { claude: { poolItemIds: { model: 'model' } } } },
  } })
  const host = mountPoolManager(document)
  try {
    host.state.selectEntry(host.state.entries[0])
    host.state.openEdit()
    assert.equal(host.state.replaceOpen, true)
  } finally { host.unmount() }
})

test('scan result settings hide credential and structured values from text and title attributes', async () => {
  const secret = 'scan-private-value'
  const settings = [
    { id: 'key', adapter: 'codex', field: 'OPENAI_API_KEY', value: secret },
    { id: 'env', adapter: 'claude', field: 'env', value: JSON.stringify({ PRIVATE: secret }) },
    { id: 'url', adapter: 'antigravity', field: 'GOOGLE_GEMINI_BASE_URL', value: `https://example.com/?token=${secret}` },
    { id: 'model', adapter: 'claude', field: 'model', value: 'visible-model' },
  ]
  const host = mountVueComponent(scanDialog, { props: {
    open: true, resourceMode: true, runStarted: true, scanning: false, settings,
    settingsResult: { poolImport: { addedItemIds: settings.map((item) => item.id) } },
    loadRoots: async () => [], saveRoots: async () => {}, deleteRoot: async () => {}, pickDirectory: async () => '',
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    await vue.nextTick()
    assert.ok(!host.visibleText().includes(secret))
    assert.ok(host.visibleText().includes('visible-model'))
    assert.equal(host.find((element) => String(element.props.title || '').includes(secret)), undefined)
  } finally { host.unmount() }
})

test('add-to-preset confirms manual tool replacement without exposing the prior credential', () => {
  const secret = 'manual-credential-private'
  const component = compileComponent(read('./components/environments/EnvironmentPoolAddToPresetDialog.vue'), {
    vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons,
    '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi, '../../toolPoolUi.js': toolPoolUi,
    '../ui/AppButton.vue': appButton, '../ui/AppIcon.vue': appIcon,
  })
  const host = mountVueComponent(component, { props: { open: true,
    items: [{ id: 'pool-key', adapter: 'claude', field: 'ANTHROPIC_API_KEY', value: 'pool-private-key' }],
    presets: [{ id: 'preset', name: 'Manual connection', tools: { claude: { settings: { ANTHROPIC_API_KEY: secret } } } }],
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    assert.equal(host.state.conflicts.length,1)
    assert.equal(host.state.valid,false)
    assert.ok(!host.visibleText().includes(secret))
    assert.ok(!host.visibleText().includes('pool-private-key'))
    host.state.confirmReplacements = true
    assert.equal(host.state.valid,true)
    assert.equal(host.state.pending.preset.tools.claude.poolItemIds.ANTHROPIC_API_KEY,'pool-key')
  } finally { host.unmount() }
})

test('pool item dialog can save native empty Antigravity model and provider values', async () => {
  for (const field of ['model', 'modelProvider', 'agentMode']) {
    const saved = []
    const host = mountVueComponent(dialog, { props: { open: true, item: { adapter: 'antigravity', field, value: '' }, onSave: (item) => saved.push(item) },
      i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
    try {
      assert.equal(host.state.valid,true)
      host.state.submit()
      assert.equal(saved.length,1)
      assert.equal(saved[0].field,field)
      assert.equal(saved[0].value,'')
    } finally { host.unmount() }
  }
})

test('field drawer keeps the draft on revision errors and blocks pending dismissal', async () => {
  const component = compileComponent(read('./components/environments/EnvironmentSettingFieldsDrawer.vue'), { vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons, '../ui/AppButton.vue': appButton, '../ui/AppIcon.vue': appIcon, '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../toolPoolUi.js': toolPoolUi })
  let finish, request, closed = 0
  const host = mountVueComponent(component, { props: { open: true, document: poolDocument(), saveFields: (value) => { request = value; return new Promise((resolve, reject) => { finish = reject }) }, onClose: () => { closed++ } }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    host.state.key = 'core.autocrlf'; host.state.type = 'boolean'; host.state.add()
    assert.equal(host.state.fields.find(field => field.key === 'core.autocrlf').custom, true)
    const pending = host.state.save()
    host.state.close(); assert.equal(closed, 0)
    assert.equal(request.revision, 'rev-1')
    finish(new Error('stale revision')); await pending; await vue.nextTick()
    assert.match(host.visibleText(), /stale revision/)
    assert.equal(host.state.fields.find(field => field.key === 'core.autocrlf').type, 'boolean')
    host.state.close(); assert.equal(closed, 1)
  } finally { host.unmount() }
})

test('metadata-only saves retain custom JSON numeric text for the backend canonicalizer', () => {
  const raw = '{"limit":9007199254740993}'
  const fields = [{ adapter: 'claude', key: 'custom.limit', type: 'json', enabled: true, custom: true }]
  const host = mountVueComponent(dialog, { props: { open: true, mode: 'edit', settingFields: fields, item: { id: 'large', adapter: 'claude', field: 'custom.limit', value: raw }, onSave: (value) => { assert.equal(value.value, raw) } }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try { host.state.draft.name = 'New label'; host.state.submit() } finally { host.unmount() }
})
