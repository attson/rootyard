import * as settingFields from '../settingFields.js'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as icons from 'lucide-vue-next'
import * as environmentUi from '../projectEnvironmentUi.js'
import * as toolPoolUi from '../toolPoolUi.js'
import * as toolPresetUi from '../toolPresetUi.js'
import * as launchEnvPresets from '../launchEnvPresets.js'
import en from './messages/en.js'
import zhCN from './messages/zh-CN.js'
import { compileComponent, mountVueComponent } from '../testUtils/vueComponentHarness.mjs'

const read = (file) => readFileSync(new URL(`../components/${file}`, import.meta.url), 'utf8')
const flush = async () => { await new Promise((resolve) => setImmediate(resolve)); await vue.nextTick() }
function mountEnvironment(file, props, native = {}, runtime = {}) {
  const dependencies = {
    vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons,
    '../../settingFields.js': settingFields,
    '../../projectEnvironmentUi.js': environmentUi,
    '../../toolPresetUi.js': toolPresetUi, '../../toolPoolUi.js': toolPoolUi,
    '../../launchEnvPresets.js': launchEnvPresets,
    '../../../wailsjs/go/main/App': native,
    '../../../wailsjs/runtime/runtime': { EventsOn() {}, EventsOff() {}, ...runtime },
  }
  for (const name of ['AppButton', 'AppIcon']) {
    dependencies[`../ui/${name}.vue`] = compileComponent(read(`ui/${name}.vue`), dependencies)
  }
  for (const name of ['EnvironmentFieldEditor', 'CodexEnvironmentFieldEditor', 'EnvironmentDiffPanel', 'EnvironmentOverview', 'EnvironmentPoolItemDialog', 'EnvironmentPresetFieldEditor', 'EnvironmentToolPresetEditor', 'EnvironmentPresetManager', 'EnvironmentRepositoryManager', 'EnvironmentTargetHistory', 'EnvironmentRuleApplication', 'EnvironmentRuleManager']) {
    dependencies[`./${name}.vue`] = compileComponent(read(`environments/${name}.vue`), dependencies)
  }
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  return { ...mountVueComponent(compileComponent(read(`environments/${file}`), dependencies), { props, i18n }), i18n }
}

const raw = '  原始 @ {name}|literal /srv/项目\n'

test('choosing a rule preset displays inherited Git and Codex values without copying them into the saved override', async () => {
  const document = environmentUi.normalizeEnvironmentDocument({ revision: 'rev', config: {
    resources: { settings: [
      { id: 'name', adapter: 'git', field: 'user.name', value: 'Company' },
      { id: 'model', adapter: 'codex', field: 'model', value: 'work-model' },
    ] }, presets: [{ id: 'work', name: 'Work', git: { 'user.name': { mode: 'set', poolItemId: 'name' } }, codex: { model: { mode: 'set', poolItemId: 'model' } } }],
  } })
  const saves = []
  const host = mountEnvironment('EnvironmentRuleManager.vue', { document, state: {},
    saveDefaults: async () => document, saveRule: async (draft) => { saves.push(structuredClone(vue.toRaw(draft))); return document },
    deleteRule: async () => {}, pickDirectory: async () => '', scanRule: async () => {},
  })
  try {
    host.state.createRule()
    host.state.draft.name = 'Rule'; host.state.draft.path = '/work'
    host.state.draft.presetId = 'work'
    await flush()
    assert.match(host.visibleText(), /Company/)
    assert.match(host.visibleText(), /Inherited from preset Work/)
    assert.deepEqual(host.state.draft.git, {})
    host.state.fieldTab = 'codex'; await flush()
    assert.match(host.visibleText(), /work-model/)
    host.state.draft.codex = { model: { mode: 'clear' } }; await flush()
    assert.doesNotMatch(host.visibleText(), /work-model/)
    await host.state.save()
    assert.deepEqual(saves[0].git, {})
    assert.deepEqual(saves[0].codex, { model: { mode: 'clear' } })
    host.state.createRule(); host.state.draft.presetId = 'work'; host.state.fieldTab = 'git'; await flush()
    host.state.draft.presetId = ''; await flush()
    assert.doesNotMatch(host.visibleText(), /Company|Inherited from preset Work/)
  } finally { host.unmount() }
})
const plan = () => ({
  adapter: 'codex', target: { id: 'target-raw', worktreePath: '/srv/项目', configPath: '/srv/项目/.codex/config.toml' },
  changes: [{ key: 'sandbox_mode', operation: 'replace', current: [{ value: raw }], desired: { mode: 'set', value: 'danger-full-access' }, source: { name: raw } }],
  warnings: [{ code: 'dangerous_codex_permissions', message: raw, detail: 'warning detail @ {value}|原始' }],
  blockers: [], nativeDiff: ['-sandbox_mode = "read-only"', '+sandbox_mode = "danger-full-access" # 原始 @ {x}|'],
})

test('application scope terminology is global and scan depth is an advanced option', () => {
  assert.equal(en.environments.views.targets, 'Repository Status')
  assert.equal(zhCN.environments.views.targets, '仓库状态')
  assert.equal(en.environments.targets.target, 'Effective location')
  assert.equal(zhCN.environments.targets.target, '生效位置')
  assert.equal(en.environments.targets.primaryLocation, 'Primary effective location')
  assert.equal(zhCN.environments.targets.primaryLocation, '主生效位置')
  assert.equal(en.environments.targets.discoveryLocation, 'Discovery source')
  assert.equal(zhCN.environments.targets.discoveryLocation, '发现来源')
  assert.equal(en.environments.pool.scanDialog.advanced, 'Advanced options')
  assert.equal(zhCN.environments.pool.scanDialog.advanced, '高级选项')
})

test('Skill Package presentation labels have English and Chinese parity', () => {
  assert.equal(en.environments.resources.skillPackage, 'Skill package')
  assert.equal(zhCN.environments.resources.skillPackage, '技能包')
  assert.equal(en.environments.resources.packageSource, 'Package source')
  assert.equal(zhCN.environments.resources.packageSource, '技能包来源')
  assert.equal(en.environments.resources.packageVersion, 'Package version')
  assert.equal(zhCN.environments.resources.packageVersion, '技能包版本')
  assert.equal(en.environments.resources.missingPackageMember, 'Not installed')
  assert.equal(zhCN.environments.resources.missingPackageMember, '未安装')
  assert.equal(en.environments.resources.codexBuiltInSkills, 'Codex Built-in Skills')
  assert.equal(zhCN.environments.resources.codexBuiltInSkills, 'Codex 内置 Skills')
})

test('preview known issues follow locale and preserve native details and unknown messages', async () => {
  const nativeDetail = '/tmp/recovery <native> @ {detail}|原始'
  const rawUnknown = 'Native provider error @ {code}| 原样'
  const target = { id: 'target', target: { id: 'target', kind: 'system', path: '/system/skills' }, settingPlans: [],
    skills: { changes: [{ name: 'Review', path: '/system/skills/review', operation: 'add_snapshot' }] },
    blockers: [{ code: 'skill_artifact_unavailable', message: 'Untranslated artifact text', detail: nativeDetail }],
    warnings: [{ Code: 'dangerous_codex_permissions', Message: 'Untranslated warning text', Detail: nativeDetail }, { code: 'native_future_issue', message: rawUnknown }] }
  const host = mountEnvironment('EnvironmentDiffPanel.vue', { plans: [target], results: [{ targetId: 'target', status: 'failed', issues: [{ Code: 'authorization_denied', Message: 'Untranslated result text', Detail: nativeDetail }] }] })
  try {
    assert.match(host.visibleText(), /Skill artifact is unavailable or has changed/)
    assert.match(host.visibleText(), /System authorization was denied/)
    assert.match(host.visibleText(), /Add snapshot/)
    assert.ok(host.visibleText().includes(rawUnknown)); assert.ok(host.visibleText().includes(nativeDetail))
    host.i18n.global.locale.value = 'zh-CN'; await vue.nextTick()
    assert.match(host.visibleText(), /Skill 制品不可用或已更改/)
    assert.match(host.visibleText(), /已拒绝系统授权/)
    assert.match(host.visibleText(), /Codex 将在禁用沙箱和审批的情况下运行/)
    assert.match(host.visibleText(), /添加快照/)
    assert.ok(host.visibleText().includes(rawUnknown)); assert.ok(host.visibleText().includes(nativeDetail))
    assert.doesNotMatch(host.visibleText(), /Untranslated/)
    assert.equal(host.find((element) => element.type === 'native'), undefined)
  } finally { host.unmount() }
})

test('open preview and both confirmations follow locale while exact plans and native diff remain raw', async () => {
  const plans = [plan()]
  const snapshot = structuredClone(plans)
  const applied = []
  const host = mountEnvironment('EnvironmentDiffPanel.vue', { plans, results: [{ target: { id: 'target-raw' }, status: 'stale' }], onApply: (value) => applied.push(value) })
  try {
    // Use the real AppButton's rendered disabled state and the exposed reactive checks.
    const button = () => host.find((element) => element.type === 'button' && element.props.class?.includes('variant-primary') && element.props.disabled !== undefined)
    assert.match(host.visibleText(), /Application preview/)
    assert.match(host.visibleText(), /I reviewed these exact native environment changes/)
    assert.equal(button().props.disabled, true)
    host.state.confirmed = true
    await vue.nextTick()
    assert.equal(button().props.disabled, true)
    host.state.dangerousConfirmed = true
    await vue.nextTick()
    assert.equal(button().props.disabled, false)
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.match(host.visibleText(), /应用预览/)
    assert.match(host.visibleText(), /我已检查这些确切的原生环境更改/)
    assert.match(host.visibleText(), /我了解这会同时禁用沙箱和审批/)
    assert.match(host.visibleText(), /替换/)
    assert.match(host.visibleText(), /已过期/)
    assert.equal(host.find((element) => element.props['aria-label'] === '关闭预览')?.type, 'button')
    assert.equal(host.state.confirmed, true)
    assert.equal(host.state.dangerousConfirmed, true)
    assert.equal(button().props.disabled, false)
    for (const value of [raw, 'codex', 'sandbox_mode', 'danger-full-access', '.codex/config.toml', ...plans[0].nativeDiff]) assert.ok(host.visibleText().includes(value), value)
    button().props.onClick({})
    assert.equal(applied[0], host.props.plans)
    assert.deepEqual(plans, snapshot)
    host.props.plans = [{ ...plan(), blockers: [{ message: raw }] }]
    await vue.nextTick()
    assert.equal(host.state.confirmed, false)
    assert.equal(host.state.dangerousConfirmed, false)
    host.state.confirmed = true
    host.state.dangerousConfirmed = true
    await vue.nextTick()
    assert.equal(button().props.disabled, true)
    assert.ok(host.visibleText().includes(raw))
    host.i18n.global.locale.value = 'en'
    await vue.nextTick()
    assert.ok(host.visibleText().includes(raw))
    host.props.plans = [{ ...plan(), changes: [{ ...plan().changes[0], operation: 'future-operation' }] }]
    host.props.results = [{ target: { id: 'raw' }, status: 'future-status' }]
    await vue.nextTick()
    assert.ok(host.visibleText().includes('future-operation'))
    assert.ok(host.visibleText().includes('future-status'))
  } finally { host.unmount() }
})

test('Codex controls translate labels and accessibility while enum changes round-trip native values', async () => {
  const updates = []
  const host = mountEnvironment('CodexEnvironmentFieldEditor.vue', {
    modelValue: { sandbox_mode: { mode: 'set', value: 'read-only' }, model: { mode: 'set', value: raw } },
    modelSuggestions: [raw], 'onUpdate:modelValue': (value) => updates.push(value),
  })
  try {
    assert.ok(host.find((element) => element.props['aria-label'] === 'Sandbox management mode'))
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.match(host.visibleText(), /沙箱/)
    assert.match(host.visibleText(), /仅限读取/)
    assert.ok(host.find((element) => element.props['aria-label'] === '沙箱管理方式'))
    assert.ok(host.find((element) => element.props['aria-label'] === '沙箱值'))
    assert.ok(host.find((element) => element.type === 'option' && element.props.value === 'danger-full-access'))
    host.state.setValue('sandbox_mode', 'danger-full-access')
    assert.equal(updates[0].sandbox_mode.value, 'danger-full-access')
    assert.equal(host.props.modelValue.model.value, raw)
    assert.ok(host.find((element) => element.type === 'input' && element.props.value === raw))
  } finally { host.unmount() }
})

test('open preset delete confirmation and save feedback follow locale while backend errors stay raw', async () => {
  const preset = { id: 'p', name: raw, description: raw, git: {}, codex: {} }
  let failure
  const document = { revision: 'rev', config: { version: 2, pool: { items: [], ignored: [] }, defaults: {}, presets: [preset], rules: [] } }
  const host = mountEnvironment('EnvironmentPresetManager.vue', {
    document,
    state: {},
    savePreset: async () => { if (failure) throw failure; return document },
    savePoolItem: async () => document,
    clonePreset() {},
    deletePreset() {},
  })
  try {
    await host.state.remove()
    await vue.nextTick()
    assert.match(host.visibleText(), /Confirm delete/)
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.match(host.visibleText(), /确认删除/)
    assert.equal(host.state.confirmDelete, true)
    await host.state.save()
    await vue.nextTick()
    assert.match(host.visibleText(), /已保存/)
    host.i18n.global.locale.value = 'en'
    await vue.nextTick()
    assert.match(host.visibleText(), /Saved/)
    failure = raw
    await host.state.save()
    await vue.nextTick()
    assert.ok(host.visibleText().includes(raw))
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.ok(host.visibleText().includes(raw))
    assert.equal(host.state.draft.name, raw)
    assert.equal(host.state.draft.description, raw)
  } finally { host.unmount() }
})

test('repository filters localize display statuses while selection and raw diagnostic messages stay unchanged', async () => {
  const repositories = [
    { targetId: 'eligible', aliases: [{ path: '/srv/原始 @ {x}|', ruleIds: ['rule'] }], adapters: { codex: { status: 'drifted', blockers: [] } } },
    { targetId: 'blocked', aliases: [{ path: '/srv/blocked' }], adapters: { git: { status: 'consistent', blockers: [{ message: raw }] } } },
  ]
  const selections = []
  const previews = []
  const host = mountEnvironment('EnvironmentRepositoryManager.vue', {
    state: { repositories }, rules: [{ id: 'rule', name: raw }], selection: new Set(['eligible']),
    doctorIssues: [{ code: 'native_issue', message: raw }],
    'onUpdate:selection': (value) => selections.push(value), onPreview: (paths) => previews.push(paths),
  })
  try {
    host.state.status = 'drifted'
    await vue.nextTick()
    assert.match(host.visibleText(), /Drifted/)
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.match(host.visibleText(), /有偏差/)
    assert.equal(host.state.status, 'drifted')
    assert.ok(host.find((element) => element.type === 'option' && element.props.value === 'blocked' && element.text === '已阻止'))
    assert.ok(host.find((element) => element.props.placeholder === '搜索仓库'))
    assert.ok(host.find((element) => element.text === raw))
    host.state.preview()
    assert.deepEqual(previews, [['/srv/原始 @ {x}|']])
    host.state.status = 'all'
    await vue.nextTick()
    assert.equal(host.find((element) => element.props['aria-label'] === '选择 blocked').props.disabled, true)
    host.state.toggleAll()
    assert.deepEqual([...selections[0]], [])
    host.state.toggle(repositories[1])
    assert.deepEqual([...selections[1]], ['eligible'])
    host.i18n.global.locale.value = 'en'
    await vue.nextTick()
    assert.ok(host.find((element) => element.text === raw))
    assert.deepEqual([...host.props.selection], ['eligible'])
  } finally { host.unmount() }
})

for (const [shape, repository] of [
  ['legacy', { id: 'native', status: 'future-status @ {native}|原始\n ' }],
  ['Go legacy', { ID: 'native', Status: 'future-status @ {native}|原始\n ' }],
  ['per-adapter', { targetId: 'native', adapters: { codex: { status: 'future-status @ {native}|原始\n ' } } }],
  ['Go per-adapter', { TargetID: 'native', Adapters: { codex: { Status: 'future-status @ {native}|原始\n ' } } }],
  ['unknown adapter with an unspecified peer', { targetId: 'native', adapters: { codex: { status: 'future-status @ {native}|原始\n ' }, git: {} } }],
]) {
  test(`${shape} repository preserves an unknown native display status in both locales`, async () => {
    const snapshot = structuredClone(repository)
    const host = mountEnvironment('EnvironmentRepositoryManager.vue', { state: { repositories: [repository] }, selection: new Set() })
    try {
      const status = () => host.find((element) => element.props.class?.includes('repository-status'))
      for (const locale of ['en', 'zh-CN', 'en']) {
        host.i18n.global.locale.value = locale
        await vue.nextTick()
        assert.equal(status()?.text, `${locale === 'zh-CN' ? '待处理' : 'Pending'} · future-status @ {native}|原始\n `)
        assert.ok(status().props.class.includes('pending'), 'severity stays pending')
        assert.equal(host.find((element) => element.type === 'input' && element.props.type === 'checkbox').props.disabled, false)
      }
      host.state.status = 'pending'
      await vue.nextTick()
      assert.ok(status(), 'filtering continues to use the existing pending safety status')
      host.state.status = 'consistent'
      await vue.nextTick()
      assert.equal(status(), undefined)
      assert.deepEqual(repository, snapshot)
    } finally { host.unmount() }
  })
}

test('known mixed adapter statuses retain aggregate severity and raw unknown codes', async () => {
  const host = mountEnvironment('EnvironmentRepositoryManager.vue', {
    state: { repositories: [{ targetId: 'mixed', adapters: { git: { status: 'consistent' }, codex: { status: 'future-status' } } }] },
    selection: new Set(),
  })
  try {
    for (const [known, english, chinese] of [
      ['failed', 'Failed', '失败'], ['blocked', 'Blocked', '已阻止'],
      ['drifted', 'Drifted', '有偏差'], ['pending', 'Pending', '待处理'], ['consistent', 'Consistent', '一致'],
    ]) {
      host.props.state.repositories[0].adapters.git.status = known
      for (const [locale, expected] of [['en', english], ['zh-CN', chinese]]) {
        host.i18n.global.locale.value = locale
        await vue.nextTick()
        const status = host.find((element) => element.props.class?.includes('repository-status'))
        assert.equal(status.text, `${expected} · future-status`)
        assert.ok(status.props.class.includes(known))
      }
    }
    host.props.state.repositories[0].adapters = { codex: { status: 'future-status', blockers: [{ message: raw }] } }
    for (const [locale, expected] of [['en', 'Blocked · future-status'], ['zh-CN', '已阻止 · future-status']]) {
      host.i18n.global.locale.value = locale
      await vue.nextTick()
      assert.equal(host.find((element) => element.props.class?.includes('repository-status')).text, expected)
      assert.equal(host.find((element) => element.type === 'input' && element.props.type === 'checkbox').props.disabled, true)
    }
  } finally { host.unmount() }
})

test('repository display deduplicates unknown native codes and never interprets them as translation keys', async () => {
  const nativeCode = 'environments.status.failed @ {raw}|原始\n '
  const repository = {
    TargetID: 'mixed',
    Adapters: {
      git: { Status: 'consistent' }, codex: { Status: nativeCode },
      external: { Status: nativeCode }, future: { Status: 'environments.status.failed' },
    },
  }
  const snapshot = structuredClone(repository)
  const host = mountEnvironment('EnvironmentRepositoryManager.vue', { state: { repositories: [repository] }, selection: new Set() })
  try {
    for (const [locale, aggregate] of [['en', 'Consistent'], ['zh-CN', '一致'], ['en', 'Consistent']]) {
      host.i18n.global.locale.value = locale
      await vue.nextTick()
      const status = host.find((element) => element.props.class?.includes('repository-status'))
      assert.equal(status.text, `${aggregate} · environments.status.failed @ {raw}|原始\n  · environments.status.failed`)
      assert.ok(status.props.class.includes('consistent'))
    }
    assert.deepEqual(repository, snapshot)
  } finally { host.unmount() }
})

for (const [shape, repository] of [
  ['legacy', { id: 'blocked-native', status: 'future-status', blockers: [{ message: raw }] }],
  ['Go per-adapter', { TargetID: 'blocked-native', Adapters: { codex: { Status: 'future-status', Blockers: [{ Message: raw }] } } }],
]) {
  test(`${shape} unknown status remains raw alongside the localized blocked aggregate`, async () => {
    const host = mountEnvironment('EnvironmentRepositoryManager.vue', { state: { repositories: [repository] }, selection: new Set() })
    try {
      for (const [locale, expected] of [['en', 'Blocked · future-status'], ['zh-CN', '已阻止 · future-status']]) {
        host.i18n.global.locale.value = locale
        await vue.nextTick()
        const status = host.find((element) => element.props.class?.includes('repository-status'))
        assert.equal(status.text, expected)
        assert.ok(status.props.class.includes('blocked'))
        assert.equal(host.find((element) => element.type === 'input' && element.props.type === 'checkbox').props.disabled, true)
      }
      host.state.status = 'blocked'
      await vue.nextTick()
      assert.ok(host.find((element) => element.props.class?.includes('repository-status')))
      host.state.status = 'pending'
      await vue.nextTick()
      assert.equal(host.find((element) => element.props.class?.includes('repository-status')), undefined)
    } finally { host.unmount() }
  })
}

test('rule defaults, open delete confirmation and save feedback follow locale without rewriting rule data', async () => {
  const rule = { id: 'rule', name: raw, path: '/srv/原始 @ {x}|', git: {}, codex: {}, presetId: '', recursive: true, autoDiscover: false }
  const document = { revision: 'rev', config: { defaults: { git: {}, codex: {} }, presets: [], rules: [rule] } }
  let failure
  const host = mountEnvironment('EnvironmentRuleManager.vue', {
    document, state: {}, saveDefaults: async () => document,
    saveRule: async () => { if (failure) throw failure; return document }, deleteRule() {}, pickDirectory() {}, scanRule() {},
  })
  try {
    host.state.selectDefaults(); await vue.nextTick()
    assert.equal(host.find((element) => element.type === 'input' && element.props['aria-label'] === 'Rule name').props.value, 'Global Defaults')
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.equal(host.find((element) => element.type === 'input' && element.props['aria-label'] === '规则名称').props.value, '全局默认值')
    host.state.selectRule(rule)
    await host.state.remove()
    await vue.nextTick()
    assert.match(host.visibleText(), /确认删除/)
    host.i18n.global.locale.value = 'en'
    await vue.nextTick()
    assert.match(host.visibleText(), /Confirm delete/)
    assert.equal(host.state.confirmDelete, true)
    await host.state.save()
    await vue.nextTick()
    assert.match(host.visibleText(), /Saved/)
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.match(host.visibleText(), /已保存/)
    failure = raw
    await host.state.save()
    await vue.nextTick()
    assert.ok(host.find((element) => element.props.class === 'rule-message' && element.text === raw))
    host.i18n.global.locale.value = 'en'
    await vue.nextTick()
    assert.ok(host.find((element) => element.props.class === 'rule-message' && element.text === raw))
    assert.equal(host.state.draft.name, raw)
    assert.equal(host.state.draft.path, rule.path)
  } finally { host.unmount() }
})

test('overview scan progress translates counts and fallbacks while native scan paths remain raw', async () => {
  const host = mountEnvironment('EnvironmentOverview.vue', { document: {}, state: {}, scanning: true, progress: { repositories: 2, warnings: 1 } })
  try {
    assert.match(host.visibleText(), /Preparing scan/)
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.match(host.visibleText(), /正在准备扫描/)
    assert.match(host.visibleText(), /2 个仓库/)
    assert.match(host.visibleText(), /1 条警告/)
    host.props.progress = { path: raw, repositories: 2, warnings: 1 }
    await vue.nextTick()
    assert.ok(host.find((element) => element.props.title === raw && element.text === raw))
    host.i18n.global.locale.value = 'en'
    await vue.nextTick()
    assert.ok(host.find((element) => element.props.title === raw && element.text === raw))
  } finally { host.unmount() }
})

test('workspace navigation and native failure surface react to locale without translating the error', async () => {
  let failure = false
  const host = mountEnvironment('EnvironmentWorkspace.vue', {}, {
    GetEnvironmentDocument: async () => { if (failure) throw raw; return {} },
    GetEnvironmentState: async () => ({}), GetEnvironmentTargets: async () => [],
  })
  try {
    await flush()
    assert.ok(host.find((element) => element.props.title === 'Directory Rules' && element.props['aria-label'] === 'Directory Rules'))
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.ok(host.find((element) => element.props.title === '目录规则' && element.props['aria-label'] === '目录规则'))
    failure = true
    await host.state.refreshEnvironmentData()
    await vue.nextTick()
    assert.equal(host.find((element) => element.props.role === 'alert').text, raw)
    host.i18n.global.locale.value = 'en'
    await vue.nextTick()
    assert.equal(host.find((element) => element.props.role === 'alert').text, raw)
  } finally { host.unmount() }
})

function scanWorkspace(start, native = {}) {
  const events = new Map()
  const host = mountEnvironment('EnvironmentWorkspace.vue', {}, {
    GetEnvironmentDocument: async () => ({}),
    GetEnvironmentState: async () => ({}), GetEnvironmentTargets: async () => [],
    GetEnvironmentRuleScopes: async () => [],
    GetEnvironmentGlobalRedistributionHistory: async () => [],
    StartEnvironmentScan: start,
    CancelEnvironmentScan() {},
    ...native,
  }, {
    EventsOn: (name, callback) => events.set(name, callback),
    EventsOff: (name) => events.delete(name),
  })
  return { ...host, complete: (payload) => events.get('projectenv:scan-complete')(payload) }
}

test('a completion delivered before the scan ID settles the mounted workspace and allows another scan', async () => {
  let resolveStart
  const host = scanWorkspace(() => new Promise((resolve) => { resolveStart = resolve }))
  const scanButton = () => ({ props: { disabled: host.state.scanStarting || Boolean(host.state.scanID), onClick: () => host.state.startScan() } })
  try {
    await flush()
    scanButton().props.onClick({})
    await host.complete({ scanId: 'unrelated', result: {} })
    await host.complete({ scanId: 'fast-scan', result: {} })
    resolveStart('fast-scan')
    await flush()
    assert.equal(scanButton().props.disabled, false, 'the completed scan must not remain in progress')
    assert.equal(host.state.activeView, 'pool')
    scanButton().props.onClick({})
    await flush()
    assert.equal(scanButton().props.disabled, true, 'startup itself prevents duplicate scans')
    resolveStart('next-scan')
    await flush()
    assert.equal(scanButton().props.disabled, true)
    await host.complete({ scanId: 'fast-scan', result: {} })
    await flush()
    assert.equal(scanButton().props.disabled, true, 'an old completion cannot end the current scan')
    await host.complete({ scanId: 'next-scan', result: {} })
    await flush()
    assert.equal(scanButton().props.disabled, false)
  } finally { host.unmount() }
})

test('a failed scan completion stays visible after successful state refresh in either locale', async () => {
  const host = scanWorkspace(async () => 'failed-scan')
  try {
    await flush()
    await host.state.startScan()
    await host.complete({ scanId: 'failed-scan', error: raw, result: {} })
    await flush()
    assert.equal(host.find((element) => element.props.role === 'alert')?.text, raw)
    host.i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.equal(host.find((element) => element.props.role === 'alert')?.text, raw)
  } finally { host.unmount() }
})

for (const shape of ['native', 'Go']) {
  test(`${shape} preview localizes built-in source kinds and preserves custom names`, async () => {
    const host = mountEnvironment('EnvironmentDiffPanel.vue', { plans: [plan()] })
    try {
      for (const [locale, defaults, session] of [['en', 'Global Defaults', 'Session overrides'], ['zh-CN', '全局默认值', '会话覆盖']]) {
        host.i18n.global.locale.value = locale
        for (const [kind, name, expected] of [
          ['default', 'Global Defaults', defaults], ['session', 'Session overrides', session],
          ['preset', raw, raw], ['rule', 'Global Defaults', 'Global Defaults'],
          ['future-kind', 'Session overrides', 'Session overrides'], ['', raw, raw],
        ]) {
          const source = shape === 'Go' ? { Kind: kind, Name: name } : { kind, name }
          host.props.plans = [{ ...plan(), changes: [{ ...plan().changes[0], source }] }]
          await vue.nextTick()
          assert.equal(host.find((element) => element.props.class === 'change-source')?.text, host.i18n.global.t('environments.diff.fromPreset', { name: expected }))
          assert.deepEqual(source, shape === 'Go' ? { Kind: kind, Name: name } : { kind, name })
        }
      }
    } finally { host.unmount() }
  })
}

for (const olderRefresh of ['resolved data', 'rejected read']) {
  test(`a newer successful scan stays authoritative after an older completion's ${olderRefresh}`, async () => {
    let finishOlderRefresh
    const olderRead = new Promise((resolve, reject) => {
      finishOlderRefresh = olderRefresh === 'resolved data' ? resolve : () => reject('older raw refresh error')
    })
    const olderDocument = { revision: 'older revision', config: { rules: [], presets: [], defaults: {} } }
    const newerDocument = { revision: 'newer revision', config: { rules: [
      { id: 'rule-a', name: raw, path: '/srv/a' }, { id: 'rule-b', name: 'raw second rule', path: '/srv/b' },
    ], presets: [], defaults: {} } }
    const olderState = { version: 1, ruleScans: [], repositories: [] }
    const newerState = { version: 1, ruleScans: [], repositories: [
      { targetId: 'new-target', aliases: [{ path: '/srv/a' }], adapters: { git: { status: 'consistent' } } },
    ] }
    let phase = 'initial'
    const scanIDs = ['older-scan', 'newer-scan', 'another-scan']
    const host = scanWorkspace(async () => scanIDs.shift(), {
      GetEnvironmentDocument: async () => phase === 'older' ? olderRead : phase === 'newer' ? newerDocument : {},
      GetEnvironmentState: async () => phase === 'newer' ? newerState : olderState, GetEnvironmentTargets: async () => [],
    })
    const scanButton = () => ({ props: { disabled: host.state.scanStarting || Boolean(host.state.scanID), onClick: () => host.state.startScan() } })
    const metric = (label) => host.find((element) => element.props.class === 'environment-metric' &&
      element.children.some((child) => child.type === 'span' && child.text === label))
      ?.children.find((child) => child.type === 'strong')?.text
    try {
      await flush()
      scanButton().props.onClick({})
      await flush()
      phase = 'older'
      const olderCompletion = host.complete({ scanId: 'older-scan', result: {},
        ...(olderRefresh === 'resolved data' ? { error: 'older raw scan error' } : {}),
      })
      await flush()
      assert.equal(scanButton().props.disabled, false, 'a pending refresh must not serialize the next scan')
      phase = 'newer'
      scanButton().props.onClick({})
      await flush()
      assert.equal(scanButton().props.disabled, true)
      await host.complete({ scanId: 'newer-scan', result: {} })
      await flush()
      assert.equal(host.state.document.config.rules.length, 2)
      assert.equal(host.state.state.repositories.length, 1)
      assert.equal(scanButton().props.disabled, false)

      finishOlderRefresh(olderDocument)
      await olderCompletion
      await flush()
      assert.equal(host.find((element) => element.props.role === 'alert')?.text, undefined,
        'an older completion must not replace newer success with a stale raw error')
      assert.equal(host.state.document.config.rules.length, 2, 'older document data must not overwrite the newer rules')
      assert.equal(host.state.state.repositories.length, 1, 'older state must not overwrite the newer repositories')
      assert.equal(host.state.document.revision, 'newer revision')
      assert.equal(scanButton()?.props.disabled, false, 'scan controls remain available after the older refresh finishes')
      scanButton().props.onClick({})
      await flush()
      assert.equal(scanButton().props.disabled, true)
      await host.complete({ scanId: 'another-scan', result: {} })
      await flush()
      assert.equal(scanButton().props.disabled, false, 'another scan still completes normally')
    } finally { host.unmount() }
  })
}

test('a canceled current scan suppresses its cancellation error and keeps scan controls usable', async () => {
  const host = scanWorkspace(async () => 'canceled-scan')
  try {
    await flush()
    await host.state.startScan()
    await host.complete({ scanId: 'canceled-scan', error: raw, result: { canceled: true } })
    await flush()
    assert.equal(host.find((element) => element.props.role === 'alert')?.text, undefined)
    assert.equal(host.state.scanStarting || Boolean(host.state.scanID), false)
  } finally { host.unmount() }
})
