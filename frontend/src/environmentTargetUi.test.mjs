import * as tokenEstimateUi from './tokenEstimateUi.js'
import * as settingFields from './settingFields.js'
import * as dialogFocus from './dialogFocus.js'
import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as icons from 'lucide-vue-next'
import * as ui from './projectEnvironmentUi.js'
import * as skillFileBrowser from './skillFileBrowser.js'
import * as skillDiscoveryPathsUi from './skillDiscoveryPathsUi.js'
import * as toolPoolUi from './toolPoolUi.js'
import * as toolPresetUi from './toolPresetUi.js'
import * as launchEnvPresets from './launchEnvPresets.js'
import en from './i18n/messages/en.js'
import zhCN from './i18n/messages/zh-CN.js'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'

const text = (e) => e.type === '#comment' ? '' : e.text + e.children.map(text).join('')
const flush = async () => { for (let n = 0; n < 16; n++) await vue.nextTick() }
const button = (host, label) => host.find((e) => e.type === 'button' && (e.props['aria-label'] === label || text(e).trim() === label))
const input = (host, label) => host.find((e) => ['input', 'select'].includes(e.type) && e.props['aria-label'] === label)
const click = async (host, label) => { const control = button(host, label); assert.ok(control, `${label} exists`); assert.equal(Boolean(control.props.disabled), false, `${label} is enabled`); await control.props.onClick(); await flush() }
function compile(name, external = {}, cache = new Map()) {
  const url = new URL(`./components/${name}`, import.meta.url)
  assert.ok(fs.existsSync(url), `${name} implements target workflow`)
  if (cache.has(url.href)) return cache.get(url.href)
  const source = fs.readFileSync(url, 'utf8')
  const deps = { vue: { ...vue, Transition: { inheritAttrs: false, setup: (_, { slots }) => () => slots.default?.() } }, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons, '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../tokenEstimateUi.js': tokenEstimateUi, '../../projectEnvironmentUi.js': ui, '../../skillFileBrowser.js': skillFileBrowser, '../../skillDiscoveryPathsUi.js': skillDiscoveryPathsUi, '../../toolPresetUi.js': toolPresetUi, '../../toolPoolUi.js': toolPoolUi, '../../launchEnvPresets.js': launchEnvPresets, '../../../wailsjs/go/main/App': {}, '../../../wailsjs/runtime/runtime': { BrowserOpenURL() {} }, ...external }
  for (const [, path] of source.matchAll(/import \w+ from '([^']+\.vue)'/g)) deps[path] = compile(new URL(path, url).pathname.split('/components/')[1], external, cache)
  const result = compileComponent(source, deps); cache.set(url.href, result); return result
}
const targets = [
  { target: { id: 'z', kind: 'directory', name: 'Zeta', path: '/z' }, capabilities: { available: true, git: true, codex: true, skills: true }, effectivePresetId: 'work', effectiveSource: { kind: 'rule', id: 'deep', name: 'Deep rule' } },
  { target: { id: 'system', kind: 'system', path: '/system/skills' }, capabilities: { available: true, skills: true } },
  { target: { id: 'notes', kind: 'directory', name: 'Notes', path: '/notes', presetId: 'work' }, capabilities: { available: true, codex: true, skills: true }, effectivePresetId: 'work', effectiveSource: { kind: 'target', id: 'notes' } },
  { target: { id: 'user', kind: 'user', path: '/user/skills' }, capabilities: { available: true, skills: true }, locations: [{ path: '/user/skills', role: 'primary' }, { path: '/codex/skills', role: 'discovery' }] },
  { target: { id: 'gone', kind: 'directory', name: 'Gone', path: '/missing' }, capabilities: { available: false } },
]
const document = { revision: 'rev-1', config: { presets: [{ id: 'work', name: 'Work', git: { 'user.name': { mode: 'clear' } }, codex: {}, skillIds: ['review'] }], resources: { skills: [{ id: 'review', name: 'Review', contentHash: 'abc123456789012345', files: ['SKILL.md'] }] }, rules: [{ id: 'deep', name: 'Deep rule', path: '/z' }, { id: 'notes-rule', name: 'Notes rule', path: '/notes' }] } }
const targetPlan = () => ({ id: 'plan-exact', revision: 'rev-1', fingerprint: 'opaque-fingerprint', target: { id: 'notes', kind: 'directory', path: '/notes' }, settingPlans: [{ adapter: 'codex', target: { id: 'codex', configPath: '/notes/.codex/config.toml' }, changes: [{ key: 'model', current: [], desired: { value: 'gpt-6' }, operation: 'set', source: { kind: 'preset', name: 'Work' } }], blockers: [], warnings: [] }], skills: { nativePath: '/notes/.agents/skills', desiredIds: ['review'], changes: [{ name: 'Review', path: '/notes/.agents/skills/Review', resourceId: 'review', linkTarget: '/artifacts/abc', operation: 'add_link' }, { name: 'Build', path: '/notes/.agents/skills/Build', resourceId: 'build', operation: 'replace_link' }, { name: 'Old', path: '/notes/.agents/skills/Old', operation: 'archive_entry' }], blockers: [], warnings: [] }, blockers: [], warnings: [], authorizationRequired: false })

test('repository tree mode preserves filtering, details and collapse state across view switches', async () => {
  const opened = []
  const rows = ['api', 'web'].map(name => ({ target: { id: name, name, path: `/work/team/${name}`, kind: 'directory' }, capabilities: { available: true, git: true, skills: true } }))
  const host = mountVueComponent(compile('environments/EnvironmentTargetManager.vue'), { props: {
    targets: rows, document, directoryOnly: true, inspections: [{ targetId: 'api', issues: [] }],
    pickDirectory: async () => '', addTarget: async () => {}, saveTarget: async () => {}, removeTarget: async () => {}, refreshTargets: async () => {}, loadHistory: async id => { opened.push(id); return [] }, rollback: async () => {},
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } }) })
  try {
    assert.equal(button(host, 'List view')?.props['aria-pressed'], true)
    await click(host, 'Directory tree')
    assert.equal(button(host, 'Directory tree').props['aria-pressed'], true)
    await click(host, 'Collapse /work/team')
    assert.ok(!host.find(e => e.props['data-target-id'] === 'api'))
    await click(host, 'List view'); assert.ok(host.find(e => e.props['data-target-id'] === 'api'))
    await click(host, 'Directory tree'); assert.ok(!host.find(e => e.props['data-target-id'] === 'api'))
    input(host, 'Search directories').props['onUpdate:modelValue']('api'); await flush()
    assert.ok(host.find(e => e.props['data-target-id'] === 'api'))
    assert.ok(!host.find(e => e.props['data-target-id'] === 'web'))
    await click(host, 'View details for api'); assert.deepEqual(opened, ['api'])
    await click(host, 'Close directory')
    input(host, 'Search directories').props['onUpdate:modelValue'](''); await flush()
    assert.ok(!host.find(e => e.props['data-target-id'] === 'api'))
    input(host, 'Filter by status').props['onUpdate:modelValue']('ready'); await flush()
    assert.ok(host.find(e => e.props['data-target-id'] === 'api'))
    assert.ok(!host.find(e => e.props['data-target-id'] === 'web'))
  } finally { host.unmount() }
})

for (const [kind, scope, chinese] of [['user', 'Current user', '当前用户'], ['system', 'All users', '所有用户']]) {
  test(`${kind} rule shows a fixed native scope and previews its exact target`, async () => {
    const requests = []
    const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
    const host = mountVueComponent(compile('environments/EnvironmentRuleApplication.vue'), { props: {
      ruleId: `target_${kind}`, document, state: {}, rollback: async () => {}, preview: async request => requests.push(request),
      targets: [{ Target: { ID: `native-${kind}`, Kind: kind, Path: `/${kind}/skills` }, Locations: [
        { Path: `/${kind}/gitconfig`, Role: 'primary', Provider: 'git' },
        { Path: `/${kind}/config.toml`, Role: 'primary', Provider: 'codex' },
        { Path: `/${kind}/skills`, Role: 'primary' },
        { Path: `/${kind}/discovered-skills`, Role: 'discovery' },
      ] }],
    }, i18n })
    try {
      await flush()
      assert.match(host.visibleText(), new RegExp(scope))
      assert.match(host.visibleText(), /Application scope/)
      assert.match(host.visibleText(), /Git \/ Codex \/ Skills/)
      assert.match(host.visibleText(), /No preset/)
      assert.equal(host.find(e => e.type === 'input' && e.props.type === 'checkbox'), undefined)
      assert.doesNotMatch(host.visibleText(), /gitconfig|config.toml|\/skills|discovered-skills|Unbound/)
      assert.equal(host.find(e => e.type === 'details'), undefined, 'native paths belong only in the editor header')
      await click(host, 'Preview and apply')
      assert.deepEqual(requests, [{ ruleId: `target_${kind}`, targetIds: [`native-${kind}`] }])
      i18n.global.locale.value = 'zh-CN'; await flush()
      assert.match(host.visibleText(), new RegExp(chinese))
      assert.match(host.visibleText(), /应用范围/)
    } finally { host.unmount() }
  })
}

test('native rules read current configuration on entry without adopting it into saved fields', async () => {
  const inspected = []
  const { host, calls } = await workspace({ InspectEnvironmentTargets: async ({ targetIds }) => {
    inspected.push(targetIds)
    return targetIds.map(id => ({ targetId: id, settings: [
      { target: { adapter: 'git', configPath: `/${id}/gitconfig` }, values: id === 'user' ? { 'user.name': [{ value: 'Existing local name', origin: '/user/gitconfig' }] } : { 'user.email': [{ value: 'system@example.com', origin: '/system/gitconfig' }] } },
      { target: { adapter: 'codex', configPath: `/${id}/config.toml` }, values: { model: [{ value: `${id}-native-model`, origin: `/${id}/config.toml` }] } },
    ], skills: [{ name: `${id}-installed-skill`, scope: id, path: `/${id}/skills/installed`, description: 'Already installed' }], issues: [] }))
  } })
  try {
    await click(host, 'Directory Rules')
    assert.deepEqual(inspected, [['user', 'system']])
    assert.equal(input(host, 'user.name value').props.value, 'Existing local name')
    assert.equal(Boolean(input(host, 'user.name value').props.readonly), true)
    assert.equal(input(host, 'user.email value').props.value, 'system@example.com')
    assert.match(host.visibleText(), /From system configuration/)
    assert.equal(input(host, 'user.name management mode').props.value, 'inherit')
    await click(host, 'Codex'); assert.equal(input(host, 'Model value').props.value, 'user-native-model')
    await click(host, 'Skills'); assert.match(host.visibleText(), /Current installed skills/)
    assert.match(host.visibleText(), /user-installed-skill/)
    assert.doesNotMatch(host.visibleText(), /system-installed-skill/)
    await click(host, 'System rule'); await click(host, 'Git')
    assert.deepEqual(inspected.at(-1), ['system'])
    assert.doesNotMatch(host.visibleText(), /Existing local name|From system configuration/)
    assert.equal(input(host, 'user.email value').props.value, 'system@example.com')
    assert.deepEqual(calls.updates, []); assert.deepEqual(calls.plans, []); assert.deepEqual(calls.applies, [])
  } finally { host.unmount() }
})

test('native inspection ignores an older scope response and refresh preserves an edited draft', async () => {
  let finishUser, fail = false, systemName = 'System before refresh'
  const { host, calls } = await workspace({ InspectEnvironmentTargets: ({ targetIds }) => {
    if (targetIds.includes('user')) return new Promise(resolve => { finishUser = resolve })
    if (fail) throw new Error('Native read denied')
    return Promise.resolve([{ targetId: 'system', settings: [{ target: { adapter: 'git', configPath: '/system/gitconfig' }, values: { 'user.name': [{ value: systemName, origin: '/system/gitconfig' }] } }], skills: [], issues: [] }])
  } })
  try {
    await click(host, 'Directory Rules')
    assert.match(host.visibleText(), /Checking native configuration/)
    await click(host, 'System rule')
    assert.equal(input(host, 'user.name value').props.value, 'System before refresh')
    finishUser([{ targetId: 'user', settings: [{ target: { adapter: 'git' }, values: { 'user.name': [{ value: 'Outdated user' }] } }], skills: [], issues: [] }]); await flush()
    assert.doesNotMatch(host.visibleText(), /Outdated user/)
    input(host, 'user.name management mode').props.onChange({ target: { value: 'set' } }); await flush()
    input(host, 'user.name value').props.onInput({ target: { value: 'Unsaved draft' } }); await flush()
    systemName = 'System after refresh'; await click(host, 'Refresh current configuration')
    assert.match(host.visibleText(), /System after refresh/)
    assert.equal(input(host, 'user.name value').props.value, 'Unsaved draft')
    fail = true; await click(host, 'Refresh current configuration')
    assert.match(host.visibleText(), /Native read denied/)
    assert.doesNotMatch(host.visibleText(), /System after refresh/)
    assert.equal(input(host, 'user.name value').props.value, 'Unsaved draft')
    fail = false; await click(host, 'Refresh current configuration')
    assert.match(host.visibleText(), /System after refresh/)
    assert.deepEqual(calls.updates, []); assert.deepEqual(calls.applies, [])
  } finally { host.unmount() }
})

for (const [component, key, label] of [['EnvironmentFieldEditor', 'user.name', 'user.name'], ['CodexEnvironmentFieldEditor', 'model', 'Model'], ['CodexEnvironmentFieldEditor', 'sandbox_mode', 'Sandbox']]) {
  test(`${component} ${key} displays the native value read-only and adopts it only on explicit Set`, async () => {
    const updates = []
    const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
    const currentFields = { [key]: { status: 'set', value: key === 'sandbox_mode' ? 'workspace-write' : 'Existing value', scope: 'local', origin: '/native/config' } }
    const host = mountVueComponent(compile(`environments/${component}.vue`), { props: { modelValue: {}, settingFields: settingFields.builtinSettingFields.map(field => ({ ...field, enabled: true })), currentFields, 'onUpdate:modelValue': value => updates.push(value) }, i18n })
    try {
      await flush()
      assert.equal(input(host, `${label} value`).props.value, currentFields[key].value)
      assert.equal(Boolean(input(host, `${label} value`).props.readonly), true)
      assert.equal(input(host, `${label} management mode`).props.value, 'inherit')
      assert.deepEqual(updates, [])
      assert.doesNotMatch(host.visibleText(), /Existing value/)
      assert.doesNotMatch(host.visibleText(), /Set in this scope|\/native\/config/)
      host.props.currentFields = { [key]: { ...currentFields[key], scope: 'system' } }; await flush()
      const source = host.find(e => e.type === 'small' && e.props.title === '/native/config')
      assert.ok(source, 'inherited source is available on hover')
      assert.match(text(source), /From system configuration/)
      assert.doesNotMatch(host.visibleText(), /\/native\/config/)
      input(host, `${label} management mode`).props.onChange({ target: { value: 'set' } }); await flush()
      assert.deepEqual(updates[0][key], { mode: 'set', value: currentFields[key].value })
      host.props.modelValue = updates[0]; await flush()
      assert.equal(Boolean(input(host, `${label} value`).props.readonly), false)
      assert.match(host.visibleText(), new RegExp(currentFields[key].value))
      host.props.modelValue = {}; host.props.inheritedFields = { [key]: { intent: { mode: 'set', value: 'Preset value' }, source: { kind: 'preset', name: 'Work' } } }; await flush()
      input(host, `${label} management mode`).props.onChange({ target: { value: 'set' } }); await flush()
      assert.equal(updates.at(-1)[key].value, 'Preset value')
      host.props.modelValue = { [key]: { mode: 'set', value: 'My existing draft' } }; await flush()
      input(host, `${label} management mode`).props.onChange({ target: { value: 'set' } }); await flush()
      assert.equal(updates.at(-1)[key].value, 'My existing draft')
    } finally { host.unmount() }
  })
}

test('resource pool remains the default with native tool and launch ENV destinations', async () => {
  const { host } = await workspace()
  try {
    assert.equal(host.state.activeView, 'pool')
    assert.equal(Boolean(host.find((e) => e.props.class === 'resource-summary')), false)
    const nav = host.find((e) => e.type === 'aside' && e.props['aria-label'] === 'Environment views')
    assert.deepEqual(nav.children.filter((e) => e.type === 'button').map((e) => e.props['aria-label']), ['Resource Pool', 'Presets', 'Directory Rules', 'Repository Status'])
    await click(host, 'Repository Status')
    assert.equal(host.find((e) => e.props['data-target-id'] === 'user'), undefined)
    assert.equal(host.find((e) => e.props['data-target-id'] === 'system'), undefined)
  } finally { host.unmount() }
})

test('repository configuration cannot apply a rule without an explicit rule preview', async () => {
  const exact = [targetPlan()]
  const { host, calls } = await workspace()
  try {
    await click(host, 'Repository Status'); await click(host, 'View details for Notes')
    assert.equal(button(host, 'Apply changes'), undefined)
    assert.equal(input(host, 'I reviewed these exact native environment changes'), undefined)
    await host.state.applyDisplayedPlans(exact)
    assert.deepEqual(calls.applies, [])
    assert.equal(host.state.plans.length, 0)
  } finally { host.unmount() }
})

test('repository status reads actual configuration without planning unapplied rules', async () => {
 let planned = 0
 const { host, calls, i18n } = await workspace({
  PlanEnvironmentTargets: async () => { planned++; throw new Error('must not plan rules here') },
  InspectEnvironmentTargets: async () => [{ targetId: 'notes', settings: [{ target: { adapter: 'git', configPath: '/notes/.git/config' }, values: { 'user.name': [{ value: 'Actual local user', origin: '/notes/.git/config' }] } }], skills: [{ name: 'installed-review', path: '/notes/.agents/skills/installed-review' }], issues: [] }],
 })
 try {
  await click(host, 'Repository Status')
  assert.equal(planned, 0)
  const row = host.find((e) => e.props['data-target-id'] === 'notes')
  assert.doesNotMatch(text(row), /Work|Notes rule|Drifted|Pending/)
  await click(host, 'View details for Notes')
  assert.match(host.visibleText(), /Actual local user/)
  assert.match(host.visibleText(), /installed-review/)
  assert.doesNotMatch(host.visibleText(), /gpt-6|Preset binding|Preview changes|Apply changes/)
  assert.equal(input(host, 'Preset binding'), undefined)
  assert.deepEqual(calls.applies, [])
  i18n.global.locale.value = 'zh-CN'; await flush()
  assert.match(host.visibleText(), /当前配置/)
 } finally { host.unmount() }
})

test('rule application preview occupies an independent modal and retains explicit confirmation', async () => {
 const { host } = await workspace()
 try {
  await previewNotesRule(host)
  const dialog = host.find((e) => e.props.role === 'dialog' && e.props['aria-modal'] === 'true' && e.props.class.includes('diff-panel'))
  assert.ok(dialog, 'preview is a modal dialog')
  assert.equal(button(host, 'Apply changes').props.disabled, true)
  assert.ok(input(host, 'I reviewed these exact native environment changes'))
  await click(host, 'Close preview')
  assert.equal(host.state.plans.length, 0)
 } finally { host.unmount() }
})

test('preview navigates changed directories and filters unchanged ones without changing the exact application plans', async () => {
  const empty = { ...targetPlan(), id: 'empty', target: { id: 'empty', kind: 'directory', path: '/work/unchanged' }, settingPlans: [], skills: { changes: [] } }
  const first = targetPlan(), second = targetPlan()
  first.id = 'first'; first.target.path = '/work/api'; first.settingPlans[0].changes[0].desired.value = 'api-model'
  second.id = 'second'; second.target.path = '/work/web'; second.settingPlans[0].changes[0].desired.value = 'web-model'
  const exact = [empty, first, second], original = structuredClone(exact), applied = []
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(compile('environments/EnvironmentDiffPanel.vue'), { props: { plans: vue.markRaw(exact), modal: true, onApply: (plans) => applied.push(plans) }, i18n })
  try {
    await flush()
    assert.match(host.visibleText(), /api-model/); assert.doesNotMatch(host.visibleText(), /web-model/)
    assert.equal(button(host, 'Preview directory /work/unchanged'), undefined)
    await click(host, 'Preview directory /work/web')
    assert.match(host.visibleText(), /web-model/); assert.doesNotMatch(host.visibleText(), /api-model/)
    assert.match(host.visibleText(), /Current value/); assert.match(host.visibleText(), /After application/)
    input(host, 'Only directories with changes').props['onUpdate:modelValue'](false); await flush()
    await click(host, 'Preview directory /work/unchanged')
    assert.match(host.visibleText(), /No changes in this directory/)
    input(host, 'I reviewed these exact native environment changes').props['onUpdate:modelValue'](true); await flush()
    await click(host, 'Apply changes')
    assert.equal(applied[0], exact); assert.deepEqual(exact, original)
  } finally { host.unmount() }
})

test('unnamed discovered repositories show their folder name above the full path', async () => {
  const views = structuredClone(targets)
  views.find((view) => view.target.id === 'z').target = { id: 'z', kind: 'directory', path: '/work/atlas-api/' }
  const { host } = await workspace({ GetEnvironmentTargets: async () => views })
  try {
    await click(host, 'Repository Status')
    const row = host.find((e) => e.props['data-target-id'] === 'z')
    assert.equal(row.children[0].children[0].text, 'atlas-api')
    assert.equal(row.children[0].children[1].text, '/work/atlas-api/')
  } finally { host.unmount() }
})

test('user Skill source remains visible in preview when unmanaged has no changes', async () => {
  const plan = {
    id: 'user-unmanaged', revision: 'rev-1', fingerprint: 'fingerprint', effectivePresetId: 'work',
    target: { id: 'target_user', kind: 'user', path: '/home/skills', presetId: 'work', skillSource: { mode: 'unmanaged', resourceIds: [] } },
    settingPlans: [], skills: { nativePath: '/home/skills', desiredIds: [], changes: [], blockers: [], warnings: [] },
    blockers: [], warnings: [], authorizationRequired: false,
  }
  const host = mountVueComponent(compile('environments/EnvironmentDiffPanel.vue'), { props: {
    plans: [plan], presets: [{ id: 'work', name: 'Work' }],
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    assert.match(host.visibleText(), /Skill source/)
    assert.match(host.visibleText(), /Not managed/)
    assert.match(host.visibleText(), /Existing user Skills will not be changed/)
    assert.doesNotMatch(host.visibleText(), /No directory changes/)

    host.props.plans = [{ ...plan, id: 'user-inherit', target: { id: 'target_user', kind: 'user', path: '/home/skills', presetId: 'work' } }]
    await flush()
    assert.match(host.visibleText(), /Inherit preset/)
    assert.match(host.visibleText(), /Work/)

    host.props.plans = [{ ...plan, id: 'user-custom', target: { id: 'target_user', kind: 'user', path: '/home/skills', presetId: 'work', skillSource: { mode: 'custom', resourceIds: ['review'] } } }]
    await flush()
    assert.match(host.visibleText(), /Custom/)
    assert.match(host.visibleText(), /1 Skill selected/)
  } finally { host.unmount() }
})

test('user-global preset is edited in directory rules and saving does not apply it', async () => {
  const { host, calls } = await workspace()
  try {
    await click(host, 'Directory Rules')
    assert.match(host.visibleText(), /User rule/)
    input(host, 'Preset').props['onUpdate:modelValue']('work'); await flush()
    await click(host, 'Save')
    assert.deepEqual(calls.updates, [{revision:'rev-1',id:'user',presetId:'work',git:{},codex:{},tools:{},skillSource:{mode:'inherit',resourceIds:[]},mcpSources:{}}])
    assert.deepEqual(calls.applies, [])
  } finally { host.unmount() }
})

test('directory rule previews and applies its exact plans without visiting repository status', async () => {
  const exact = [targetPlan()]; exact[0].target = {id:'z',kind:'directory',path:'/z'}
  const requests = [], applied = []
  const { host } = await workspace({
    PlanEnvironmentRule: async (request) => { requests.push(request); return exact },
    ApplyEnvironmentRulePlans: async (request) => { applied.push(request); return [{targetId:'z',applyId:'one',status:'success'}] },
  })
  try {
    await click(host, 'Directory Rules')
    host.find((e) => e.type === 'button' && e.props['data-rule-id'] === 'deep').props.onClick(); await flush()
    await click(host, 'Preview and apply')
    assert.equal(requests[0].ruleId, 'deep')
    assert.equal(host.state.activeView, 'rules')
    assert.deepEqual(applied, [])
    input(host, 'I reviewed these exact native environment changes').props['onUpdate:modelValue'](true); await flush()
    await click(host, 'Apply changes')
    assert.equal(applied[0].plans, exact)
    assert.equal(applied[0].ruleId, 'deep')
  } finally { host.unmount() }
})

test('changing a rule destination selection invalidates the displayed preview and cannot apply an old plan', async () => {
  const exact = [targetPlan()]; exact[0].target = { id: 'z', kind: 'directory', path: '/z' }
  const applied = []
  const { host } = await workspace({ PlanEnvironmentRule: async () => exact, ApplyEnvironmentRulePlans: async (request) => { applied.push(request); return [] } })
  try {
    await click(host, 'Directory Rules')
    host.find((e) => e.props['data-rule-id'] === 'deep').props.onClick(); await flush()
    await click(host, 'Preview and apply')
    assert.equal(host.state.plans, exact)
    input(host, 'Select /z').props.onChange({ target: { checked: false } }); await flush()
    assert.equal(host.state.plans.length, 0)
    assert.equal(button(host, 'Preview and apply').props.disabled, true)
    await host.state.applyDisplayedPlans(exact)
    assert.deepEqual(applied, [])
  } finally { host.unmount() }
})

test('an unsaved rule edit invalidates preview and requires saving before preparing another plan', async () => {
  const exact = [targetPlan()]; exact[0].target = { id: 'z', kind: 'directory', path: '/z' }
  const { host } = await workspace({ PlanEnvironmentRule: async () => exact })
  try {
    await click(host, 'Directory Rules')
    host.find((e) => e.props['data-rule-id'] === 'deep').props.onClick(); await flush()
    await click(host, 'Preview and apply')
    host.find((e) => e.type === 'input' && e.props.placeholder === 'Enter a rule name').props['onUpdate:modelValue']('Unsaved name'); await flush()
    assert.equal(host.state.plans.length, 0)
    assert.equal(button(host, 'Preview and apply').props.disabled, true)
    assert.match(host.visibleText(), /Save/)
  } finally { host.unmount() }
})

test('application scope locations normalize from JavaScript and Go response casing', () => {
  assert.deepEqual(ui.normalizeTargetView({
    target: { id: 'user', kind: 'user', path: '/agents' },
    locations: [{ path: '/agents', role: 'primary' }, { path: '/codex', role: 'discovery' }],
  }).locations, [{ path: '/agents', role: 'primary' }, { path: '/codex', role: 'discovery' }])
  assert.deepEqual(ui.normalizeTargetView({
    Target: { ID: 'user', Kind: 'user', Path: '/agents' },
    Locations: [{ Path: '/agents', Role: 'primary' }, { Path: '/codex', Role: 'discovery' }],
  }).locations, [{ path: '/agents', role: 'primary' }, { path: '/codex', role: 'discovery' }])
})

test('application scope navigation and drawer expose effective and discovery locations', async () => {
  const { host } = await workspace()
  try {
    await click(host, 'Directory Rules')
    assert.match(host.visibleText(), /Primary effective location/)
    assert.equal(input(host, 'Primary effective location').props.value, '/user/skills')
    assert.match(host.visibleText(), /Discovery source/)
    assert.equal(input(host, 'Discovery source').props.value, '/codex/skills')
    assert.notEqual(input(host, 'Discovery source').props.readonly, undefined)
  } finally { host.unmount() }
})

test('workspace reports resource counts and active operations to the shell header', async () => {
  const { host } = await workspace()
  const summaries = []
  host.props.onSummary = (summary) => summaries.push(summary)
  try {
    host.state.applying = true; await flush()
    assert.equal(summaries.at(-1)?.phase, 'applying')
    assert.equal(summaries.at(-1)?.skills, 1)
    assert.equal(summaries.at(-1)?.presets, 1)
    host.state.applying = false
    host.state.previewRuleId = 'notes-rule'; host.state.plans = [targetPlan()]; await flush()
    assert.equal(summaries.at(-1)?.changes, 4)
    assert.equal(summaries.at(-1)?.phase, 'ready')
  } finally { host.unmount() }
})

async function workspace(overrides = {}) {
  const calls = { adds: [], updates: [], deletes: [], plans: [], applies: [], history: [], rollbacks: [] }
  let current = structuredClone(document)
  current.config.settingFields = settingFields.builtinSettingFields.map(field => ({ ...field, enabled: true }))
  const wails = {
    GetEnvironmentDocument: async () => current, GetEnvironmentState: async () => ({}), GetEnvironmentTargets: async () => structuredClone(targets),
    InspectEnvironmentTargets: async ({ targetIds }) => targets.filter((view) => targetIds.includes(view.target.id)).map((view) => ({ targetId: view.target.id, settings: [], skills: [], skillCount: 0, entryTokens: 0, issues: [] })),
    PickEnvironmentTargetDirectory: async () => '/new/ordinary-folder',
    AddEnvironmentTarget: async (request) => { calls.adds.push(request); return current = { ...current, revision: 'rev-2' } },
    UpdateEnvironmentTarget: async (request) => { calls.updates.push(request); return current = { ...current, revision: 'rev-3' } },
    DeleteEnvironmentTarget: async (request) => { calls.deletes.push(request); return current },
    PlanEnvironmentTargets: async (request) => { calls.plans.push(request); return [targetPlan()] },
    ApplyEnvironmentTargetPlans: async (plans) => { calls.applies.push(plans); return [{ targetId: 'notes', applyId: 'apply-1', status: 'stale', issues: [] }] },
    GetEnvironmentTargetHistory: async (request) => { calls.history.push(request); return [{ targetId: request.targetId, applyId: 'apply-old', status: 'success', createdAt: '2026-11-30', archive: '/archive/old', issues: [] }] },
    RollbackEnvironmentTarget: async (request) => { calls.rollbacks.push(request); return { targetId: request.targetId, applyId: 'rollback', status: 'rolled_back', rollbackOf: request.applyId, issues: [] } },
    PlanEnvironmentRule: (request) => wails.PlanEnvironmentTargets({ targetIds: request.targetIds }),
    ApplyEnvironmentRulePlans: (request) => wails.ApplyEnvironmentTargetPlans(request.plans),
    ...overrides,
  }
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(compile('environments/EnvironmentWorkspace.vue', { '../../../wailsjs/go/main/App': wails, '../../../wailsjs/runtime/runtime': { EventsOn() {}, EventsOff() {} } }), { props: {}, i18n })
  await flush(); return { host, calls, i18n }
}

async function previewNotesRule(host) {
  await click(host, 'Directory Rules')
  host.find((e) => e.props['data-rule-id'] === 'notes-rule').props.onClick(); await flush()
  await click(host, 'Preview and apply')
}

// Production break: repository-only navigation prevents registering non-Git folders or omits repository metrics.
test('targets view replaces repositories navigation and exposes repository Skill and Token metrics', async () => {
  const { host } = await workspace()
  try {
    const nav = host.find((e) => e.type === 'aside' && e.props['aria-label'] === 'Environment views')
    assert.deepEqual(nav.children.filter((e) => e.type === 'button').map((e) => e.props['aria-label']), ['Resource Pool', 'Presets', 'Directory Rules', 'Repository Status'])
    await click(host, 'Repository Status')
    const table = host.find((e) => e.props.role === 'table')
    assert.deepEqual(table.children.filter((e) => e.props['data-target-id']).map((e) => e.props['data-target-id']), ['gone', 'notes', 'z'])
    const notes = host.find((e) => e.props['data-target-id'] === 'notes')
    assert.match(text(notes), /No application recorded0≈ 0View details/)
    assert.doesNotMatch(text(notes), /Codex|Skills|Git|Ready/)
    assert.ok(button(host, 'Sort by Skill count'))
    assert.ok(button(host, 'Sort by Token estimate'))
    await click(host, 'Directory Rules')
    assert.match(host.visibleText(), /User rule/)
    assert.equal(input(host, 'Directory name'), undefined)
    assert.equal(button(host, 'Remove directory'), undefined)
  } finally { host.unmount() }
})

test('repository status publishes lightweight metrics before the full native inspection finishes', async () => {
  const requests = []
  let finishFull
  const inspection = (id, count, tokens) => ({ targetId: id, settings: [], skills: Array.from({ length: count }, (_, index) => ({ name: `${id}-${index}`, description: 'Observed', scope: 'project', path: `/${id}/${index}` })), skillCount: count, entryTokens: tokens, issues: [] })
  const metrics = [inspection('gone', 0, 0), inspection('notes', 3, 42), inspection('z', 2, 24)]
  const { host } = await workspace({ InspectEnvironmentTargets: request => {
    requests.push(structuredClone(request))
    if (request.metricsOnly) return Promise.resolve(metrics)
    return new Promise(resolve => { finishFull = resolve })
  } })
  try {
    await click(host, 'Repository Status')
    assert.deepEqual(requests, [
      { targetIds: ['z', 'notes', 'gone'], metricsOnly: true },
      { targetIds: ['z', 'notes', 'gone'] },
    ])
    const notes = host.find((e) => e.props['data-target-id'] === 'notes')
    assert.match(text(notes), /No application recorded3≈ 42View details/)
    assert.equal(host.state.inspecting, true)
    finishFull(metrics.map(item => ({ ...item, settings: [{ target: { adapter: 'codex' }, values: {} }] })))
    await flush()
    assert.equal(host.state.inspecting, false)
    assert.match(text(host.find((e) => e.props['data-target-id'] === 'notes')), /No application recorded3≈ 42View details/)
  } finally { host.unmount() }
})

// Production break: picker selection registers immediately or binding updates leak rule fallback / built-in names.
test('folder registration requires confirmation and repository details show no unapplied preset resources', async () => {
  const { host, calls } = await workspace()
  try {
    await click(host, 'Repository Status'); await click(host, 'Add directory')
    assert.match(host.visibleText(), /\/new\/ordinary-folder/); assert.deepEqual(calls.adds, [])
    await click(host, 'Cancel'); assert.deepEqual(calls.adds, [])
    await click(host, 'Add directory'); input(host, 'Directory name').props['onUpdate:modelValue']('Ordinary'); await flush()
    await click(host, 'Confirm')
    assert.deepEqual(calls.adds, [{ revision: 'rev-1', path: '/new/ordinary-folder', name: 'Ordinary' }])
    await click(host, 'View details for Notes')
    assert.equal(input(host, 'Preset binding'), undefined)
    assert.equal(button(host, 'Save'), undefined)
    assert.doesNotMatch(host.visibleText(), /Manual binding|Deep rule|abc123456789012345/)
    await host.state.saveTarget({ id: 'notes', name: 'Notes', presetId: '' }); await flush()
    assert.deepEqual(calls.updates, [{ revision: 'rev-2', id: 'notes', name: 'Notes', presetId: '' }]); assert.deepEqual(calls.applies, [])
    await click(host, 'Close directory'); await click(host, 'Directory Rules'); await click(host, 'System rule'); await click(host, 'Save')
    assert.deepEqual(calls.updates.at(-1), { revision: 'rev-3', id: 'system', presetId: '', git: {}, codex: {}, tools: {} })
  } finally { host.unmount() }
})

// Production break: rebuilding plans before apply loses fingerprints and absent confirmation permits native writes.
test('apply sends displayed plan object identity and payload unchanged after confirmation; stale retains preview', async () => {
  const exact = [targetPlan()], snapshot = structuredClone(exact)
  const { host, calls } = await workspace({ PlanEnvironmentTargets: async (request) => { calls.plans.push(request); return exact } })
  try {
    await previewNotesRule(host)
    assert.deepEqual(calls.plans, [{ targetIds: ['notes'] }])
    assert.match(host.visibleText(), /Settings/); assert.match(host.visibleText(), /Skills/)
    for (const operation of ['Add link', 'Replace link', 'Archive entry']) assert.match(host.visibleText(), new RegExp(operation))
    assert.equal(button(host, 'Apply changes').props.disabled, true); assert.deepEqual(calls.applies, [])
    const review = input(host, 'I reviewed these exact native environment changes'); review.props['onUpdate:modelValue'](true); await flush()
    await click(host, 'Apply changes')
    assert.equal(calls.applies[0], exact); assert.equal(calls.applies[0][0], exact[0]); assert.deepEqual(exact, snapshot)
    assert.equal(calls.plans.length, 1); assert.match(host.visibleText(), /Stale/); assert.match(host.visibleText(), /Review/)
    assert.equal(button(host, 'Apply changes').props.disabled, true)
    await click(host, 'Re-preview stale directories'); assert.equal(calls.plans.length, 2)
    assert.equal(button(host, 'Apply changes').props.disabled, true)
  } finally { host.unmount() }
})

// Production break: blocked/unavailable targets can apply, or system authorization is suppressed/bypassed.
test('blocked and unavailable targets cannot apply and system authorization remains a visible backend issue', async () => {
  const plan = targetPlan(); plan.target = { id: 'system', kind: 'system', path: '/system/skills' }; plan.authorizationRequired = true
  const { host, calls } = await workspace({ PlanEnvironmentRule: async () => [plan], ApplyEnvironmentRulePlans: async ({plans}) => { calls.applies.push(plans); return [{ targetId: 'system', status: 'blocked', issues: [{ code: 'authorization_required', message: 'System authorization required', blocking: true }] }] } })
  try {
    await click(host, 'Repository Status')
    assert.equal(Boolean(button(host, 'View details for Gone').props.disabled), false)
    await click(host, 'Directory Rules'); await click(host, 'System rule'); await click(host, 'Preview and apply'); assert.match(host.visibleText(), /System authorization required/)
    input(host, 'I reviewed these exact native environment changes').props['onUpdate:modelValue'](true); await flush(); await click(host, 'Apply changes')
    assert.equal(calls.applies.length, 1); assert.match(host.visibleText(), /authorization_required/)
    await click(host, 'Close preview')
    plan.blockers = [{ code: 'target_unavailable', message: 'Missing target', blocking: true }]
    await click(host, 'Preview and apply'); input(host, 'I reviewed these exact native environment changes').props['onUpdate:modelValue'](true); await flush()
    assert.equal(button(host, 'Apply changes').props.disabled, true)
  } finally { host.unmount() }
})

// Production break: history rollback executes on row click without a fresh explicit confirmation.
test('history rollback and target removal require explicit confirmation and history shows rollback result', async () => {
  const { host, calls } = await workspace()
  try {
    await click(host, 'Repository Status'); await click(host, 'View details for Notes'); await click(host, 'Application history')
    assert.deepEqual(calls.history, [{ targetId: 'notes' }]); assert.match(host.visibleText(), /apply-old/)
    await click(host, 'Rollback apply-old'); assert.deepEqual(calls.rollbacks, [])
    await click(host, 'Cancel'); assert.deepEqual(calls.rollbacks, [])
    await click(host, 'Rollback apply-old'); await click(host, 'Confirm rollback')
    assert.deepEqual(calls.rollbacks, [{ targetId: 'notes', applyId: 'apply-old' }]); assert.match(host.visibleText(), /Rolled back/)
    assert.doesNotMatch(text(host.find((e) => e.props['data-target-id'] === 'notes')), /Drifted|Pending/)
    await click(host, 'Remove directory'); assert.deepEqual(calls.deletes, [])
    await click(host, 'Confirm removal'); assert.deepEqual(calls.deletes, [{ revision: 'rev-1', id: 'notes' }])
  } finally { host.unmount() }
})

// Production break: source fallback text or translated actions freeze when locale changes while a drawer is open.
test('repository configuration labels follow locale without exposing rule drafts', async () => {
  const { host, calls, i18n } = await workspace()
  try {
    await click(host, 'Repository Status'); await click(host, 'View details for Zeta')
    assert.equal(input(host, 'Preset binding'), undefined)
    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.equal(input(host, '预设绑定'), undefined)
    assert.match(host.visibleText(), /当前配置/)
    assert.doesNotMatch(host.visibleText(), /Deep rule/)
    assert.deepEqual(calls.updates, [])
  } finally { host.unmount() }
})

// Production break: failed rollback compensation can hide its restored status and diagnostic details in history.
test('history preserves failed rollback details and reports native compensation', async () => {
  const { host } = await workspace({ RollbackEnvironmentTarget: async () => ({ targetId: 'notes', applyId: 'failed-rollback', status: 'failed', rolledBack: true, rollbackOf: 'apply-old', issues: [{ code: 'apply_failed', message: 'Native write failed', detail: 'Native write failed: permission denied' }] }) })
  try {
    await click(host, 'Repository Status'); await click(host, 'View details for Notes'); await click(host, 'Application history'); await click(host, 'Rollback apply-old'); await click(host, 'Confirm rollback')
    const history = host.find((e) => e.type === 'section' && e.props['aria-label'] === 'History')
    assert.match(text(history), /Failed/); assert.match(text(history), /Environment transaction failed/); assert.match(text(history), /Native write failed: permission denied/); assert.match(text(history), /Rolled back/)
  } finally { host.unmount() }
})

// Production break: a failed re-preview clears the current diff/results or replaces the whole workspace with an error.
test('failed stale re-preview retains exact plans, results and usable localized controls', async () => {
  let attempts = 0
  const { host, i18n } = await workspace({ PlanEnvironmentTargets: async () => { if (++attempts > 1) throw { code: 'environment_stale' }; return [targetPlan()] } })
  try {
    await previewNotesRule(host)
    input(host, 'I reviewed these exact native environment changes').props['onUpdate:modelValue'](true); await flush(); await click(host, 'Apply changes')
    const displayed = host.state.plans
    await click(host, 'Re-preview stale directories')
    assert.equal(host.state.plans, displayed); assert.match(host.visibleText(), /Configuration changed/)
    assert.match(host.visibleText(), /Archive entry/); assert.match(host.visibleText(), /Stale/)
    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.match(host.visibleText(), /配置已更改/); assert.ok(button(host, '重新预览已过期的目录'))
    assert.equal(button(host, '应用更改').props.disabled, true)
  } finally { host.unmount() }
})

// Production break: a failed list refresh after a successful mutation leaves registration/rollback pending and invites a duplicate write.
test('authoritative registration and rollback results survive a following list refresh failure', async () => {
  let reads = 0
  const { host, calls } = await workspace({ GetEnvironmentTargets: async () => { if (++reads > 1) throw 'Target refresh failed'; return structuredClone(targets) } })
  try {
    await click(host, 'Repository Status'); await click(host, 'Add directory'); await click(host, 'Confirm')
    assert.equal(calls.adds.length, 1); assert.equal(host.state.document.revision, 'rev-2')
    assert.equal(Boolean(host.find((e) => e.props.role === 'dialog' && e.props['aria-label'] === 'Add directory')), false)
    assert.match(host.visibleText(), /Target refresh failed/)
    await click(host, 'View details for Notes'); await click(host, 'Application history'); await click(host, 'Rollback apply-old'); await click(host, 'Confirm rollback')
    assert.equal(calls.rollbacks.length, 1); assert.match(host.visibleText(), /Rolled back/)
  } finally { host.unmount() }
})

// Production break: structured stale registration errors become [object Object], freeze localization, or discard the folder/name draft.
test('stale registration keeps the draft, localizes its error and retries with the refreshed revision', async () => {
  let reads = 0
  const requests = []
  const { host, i18n } = await workspace({
    GetEnvironmentDocument: async () => ({ ...structuredClone(document), revision: ++reads === 1 ? 'rev-1' : 'rev-refreshed' }),
    AddEnvironmentTarget: async (request) => { requests.push(request); if (requests.length === 1) throw { Code: 'environment_stale' }; return { ...structuredClone(document), revision: 'rev-saved' } },
  })
  try {
    await click(host, 'Repository Status'); await click(host, 'Add directory')
    input(host, 'Directory name').props['onUpdate:modelValue']('Ordinary'); await flush(); await click(host, 'Confirm')
    assert.match(host.visibleText(), /Configuration changed/); assert.match(host.visibleText(), /\/new\/ordinary-folder/)
    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.match(host.visibleText(), /配置已更改/); assert.equal(input(host, '目录名称').props.value, 'Ordinary')
    await click(host, '确认')
    assert.deepEqual(requests, [{ revision: 'rev-1', path: '/new/ordinary-folder', name: 'Ordinary' }, { revision: 'rev-refreshed', path: '/new/ordinary-folder', name: 'Ordinary' }])
  } finally { host.unmount() }
})

// Production break: an older rescan overwrites a mutation's newer target views and makes the next save restore the removed binding.
test('superseded rescan cannot restore a binding after an authoritative unbind refresh', async () => {
  let resolveOldRead
  const oldRead = new Promise((resolve) => { resolveOldRead = resolve })
  const oldViews = structuredClone(targets)
  let currentViews = structuredClone(targets), reads = 0
  const requests = []
  const { host } = await workspace({
    GetEnvironmentTargets: async () => ++reads === 3 ? oldRead : structuredClone(currentViews),
    UpdateEnvironmentTarget: async (request) => {
      requests.push(request)
      currentViews = currentViews.map((view) => view.target.id !== 'notes' ? view : {
        ...view, target: { ...view.target, name: request.name, presetId: request.presetId },
        effectivePresetId: '', effectiveSource: {},
      })
      return { ...structuredClone(document), revision: requests.length === 1 ? 'rev-unbound' : 'rev-renamed' }
    },
  })
  try {
    await click(host, 'Repository Status'); await click(host, 'Refresh directory status'); assert.equal(reads, 3)
    await click(host, 'View details for Notes')
    await host.state.saveTarget({ id: 'notes', name: 'Notes', presetId: '' }); await flush()
    assert.equal(reads, 4); assert.equal(host.state.document.revision, 'rev-unbound')
    assert.equal(host.state.targets.find((view) => view.target.id === 'notes').effectivePresetId, '')
    resolveOldRead(oldViews); await flush()
    const row = text(host.find((e) => e.props['data-target-id'] === 'notes'))
    assert.equal(host.state.targets.find((view) => view.target.id === 'notes').effectivePresetId, ''); assert.doesNotMatch(row, /Manual binding/)
    await click(host, 'Close directory'); await click(host, 'View details for Notes')
    await host.state.saveTarget({ id: 'notes', name: 'Renamed', presetId: '' }); await flush()
    assert.deepEqual(requests, [
      { revision: 'rev-1', id: 'notes', name: 'Notes', presetId: '' },
      { revision: 'rev-unbound', id: 'notes', name: 'Renamed', presetId: '' },
    ])
  } finally { resolveOldRead(oldViews); host.unmount() }
})

// Production break: a target that becomes unavailable after preview remains eligible through the button or direct apply handler.
test('current availability disables Apply without replacing displayed plans and re-availability permits the same plans', async () => {
  let currentViews = structuredClone(targets), planCalls = 0
  const exact = [targetPlan(), { ...targetPlan(), id: 'plan-z', target: { id: 'z', kind: 'directory', path: '/z' } }]
  const snapshot = structuredClone(exact)
  const { host, calls } = await workspace({
    GetEnvironmentTargets: async () => structuredClone(currentViews),
    PlanEnvironmentTargets: async () => { planCalls++; return exact },
  })
  try {
    await previewNotesRule(host)
    input(host, 'I reviewed these exact native environment changes').props['onUpdate:modelValue'](true); await flush()
    assert.equal(button(host, 'Apply changes').props.disabled, false)
    currentViews.find((view) => view.target.id === 'z').capabilities.available = false
    await host.state.inspectRepositories(); await flush()
    assert.equal(host.state.targets.find((view) => view.target.id === 'z').capabilities.available, false)
    assert.equal(button(host, 'Apply changes').props.disabled, true)
    assert.ok(input(host, 'I reviewed these exact native environment changes'))
    assert.equal(host.state.plans, exact); assert.deepEqual(exact, snapshot)
    await host.state.applyDisplayedPlans(exact); await flush()
    assert.equal(calls.applies.length, 0)
    currentViews.find((view) => view.target.id === 'z').capabilities.available = true
    await host.state.inspectRepositories(); await flush()
    assert.equal(button(host, 'Apply changes').props.disabled, false)
    await click(host, 'Apply changes')
    assert.equal(calls.applies.length, 1); assert.equal(calls.applies[0], exact)
    assert.equal(calls.applies[0][0], exact[0]); assert.equal(calls.applies[0][1], exact[1])
    assert.deepEqual(exact, snapshot); assert.equal(planCalls, 1)
  } finally { host.unmount() }
})

// Production break: request sequencing only at refresh time still lets a pre-mutation read publish while the write is pending.
test('starting a target mutation invalidates earlier reads before its refresh begins', async () => {
  let resolveOldRead, resolveMutation, reads = 0
  const oldRead = new Promise((resolve) => { resolveOldRead = resolve })
  const mutation = new Promise((resolve) => { resolveMutation = resolve })
  const staleViews = structuredClone(targets)
  staleViews.find((view) => view.target.id === 'notes').target.name = 'Obsolete Notes'
  const nextViews = structuredClone(targets)
  const unbound = nextViews.find((view) => view.target.id === 'notes')
  unbound.target.presetId = ''; unbound.effectivePresetId = ''; unbound.effectiveSource = {}
  const saved = { ...structuredClone(document), revision: 'rev-unbound' }
  const requests = []
  const { host } = await workspace({
    GetEnvironmentTargets: async () => ++reads === 3 ? oldRead : structuredClone(reads > 2 ? nextViews : targets),
    UpdateEnvironmentTarget: (request) => { requests.push(request); return mutation },
  })
  try {
    await click(host, 'Repository Status'); await click(host, 'Refresh directory status'); await click(host, 'View details for Notes')
    const saving = host.state.saveTarget({ id: 'notes', name: 'Notes', presetId: '' }); await flush()
    assert.equal(requests.length, 1); assert.equal(reads, 3)
    resolveOldRead(staleViews); await flush()
    assert.match(text(host.find((e) => e.props['data-target-id'] === 'notes')), /^Notes\/notes/)
    resolveMutation(saved); await saving; await flush()
    assert.equal(reads, 4); assert.equal(host.state.document.revision, 'rev-unbound')
    assert.equal(host.state.targets.find((view) => view.target.id === 'notes').effectivePresetId, '')
  } finally { resolveOldRead(staleViews); resolveMutation(saved); await flush(); host.unmount() }
})

// Break: a drawer already open when apply completes keeps its stale history.
test('open target drawer merges a newly completed apply into visible history', async () => {
  const result = { targetId: 'notes', applyId: 'apply-new', status: 'success', createdAt: '2026-12-01', archive: 'archives/new', issues: [] }
  const { host } = await workspace({ ApplyEnvironmentTargetPlans: async () => [result] })
  try {
    await click(host, 'Repository Status'); await click(host, 'View details for Notes')
    host.state.applyResults = [result]; await flush()
    const history = host.find((e) => e.type === 'section' && e.props['aria-label'] === 'History')
    assert.ok(history); assert.match(text(history), /apply-new/)
  } finally { host.unmount() }
})

// Break: an incomplete compensation has a verified archive but no recovery
// action, and its administrator recovery path disappears from history.
test('failed published history exposes confirmed recovery and safe diagnostic detail', async () => {
  const recoveryPath = '/system/.rootyard-transaction-raw <recovery> @ {path}|'
  const records = [
    { ApplyID: 'recoverable', Status: 'failed', Archive: 'archives/recoverable', RolledBack: false, ProviderResults: [{ PublicationStarted: true }], Issues: [{ Code: 'apply_failed', Message: 'Administrator recovery retained', Detail: recoveryPath }] },
    { applyId: 'not-started', status: 'failed', archive: 'archives/not-started', providerResults: [{ publicationStarted: false }] },
    { applyId: 'compensated', status: 'failed', archive: 'archives/compensated', rolledBack: true, providerResults: [{ publicationStarted: true }] },
    { applyId: 'no-archive', status: 'failed', providerResults: [{ publicationStarted: true }] },
  ]
  const { host, calls } = await workspace({ GetEnvironmentTargetHistory: async () => records })
  try {
    await click(host, 'Repository Status'); await click(host, 'View details for Notes'); await click(host, 'Application history')
    assert.ok(host.visibleText().includes(recoveryPath))
    assert.equal(host.find((e) => e.type === 'recovery'), undefined)
    for (const id of ['not-started', 'compensated', 'no-archive']) assert.equal(button(host, `Rollback ${id}`), undefined)
    await click(host, 'Rollback recoverable'); assert.deepEqual(calls.rollbacks, [])
    await click(host, 'Cancel'); assert.deepEqual(calls.rollbacks, [])
    await click(host, 'Rollback recoverable'); await click(host, 'Confirm rollback')
    assert.deepEqual(calls.rollbacks, [{ targetId: 'notes', applyId: 'recoverable' }])
    assert.equal(button(host, 'Rollback recoverable'), undefined)
    assert.ok(host.visibleText().includes(recoveryPath))
  } finally { host.unmount() }
})

test('target folder picker receives the current effective locale on each open', async () => {
  const locales = []
  const { host, i18n } = await workspace({ PickEnvironmentTargetDirectory: async (locale) => { locales.push(locale); return '/folder' } })
  try {
    await click(host, 'Repository Status'); await click(host, 'Add directory'); await click(host, 'Cancel')
    i18n.global.locale.value = 'zh-CN'; await flush()
    await click(host, '添加目录'); await click(host, '取消')
    assert.deepEqual(locales, ['en', 'zh-CN'])
  } finally { host.unmount() }
})

test('recovery history translates known issues reactively and preserves raw detail and unknown messages', async () => {
  const detail = '/system/.rootyard-transaction <raw> @ {path}| 原生详情'
  const nativeMessage = 'Unknown native diagnosis @ {value}| 原样'
  const { host, i18n } = await workspace({ GetEnvironmentTargetHistory: async () => [{
    ApplyID: 'failed-publication', Status: 'failed', Archive: 'archives/recovery', ProviderResults: [{ PublicationStarted: true }],
    Issues: [{ Code: 'apply_failed', Message: 'Untranslated known application issue', Detail: detail }, { code: 'native_unknown', message: nativeMessage }],
  }] })
  try {
    await click(host, 'Repository Status'); await click(host, 'View details for Notes'); await click(host, 'Application history')
    assert.match(host.visibleText(), /Environment transaction failed\. Review the diagnostic details\./)
    assert.ok(host.visibleText().includes(detail)); assert.ok(host.visibleText().includes(nativeMessage))
    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.match(host.visibleText(), /环境事务失败。请查看诊断详情。/)
    assert.doesNotMatch(host.visibleText(), /Environment transaction failed|Untranslated known application issue/)
    assert.ok(host.visibleText().includes(detail)); assert.ok(host.visibleText().includes(nativeMessage))
    assert.equal(host.find((e) => e.type === 'raw'), undefined)
  } finally { host.unmount() }
})

test('repository details list skills from every native scope without a phantom installation path', async () => {
 const inspection = { targetId: 'notes', skillPath: '/missing/local/.agents/skills', settings: [], issues: [], skills: [
  { name: 'project-review', description: 'Project review instructions', scope: 'project', path: '/notes/.agents/skills/review' },
  { name: 'user-review', description: 'Shared user instructions', scope: 'user', path: '/home/.codex/skills/review' },
  { name: 'system-review', description: 'Machine instructions', scope: 'system', path: '/etc/codex/skills/review' },
  { name: 'builtin-review', description: 'Bundled instructions', scope: 'builtin', path: '/home/.codex/skills/.system/review' },
 ] }
 const { host, i18n } = await workspace({ InspectEnvironmentTargets: async () => [inspection] })
 try {
  await click(host, 'Repository Status'); await click(host, 'View details for Notes')
  const current = host.find((e) => e.props.class === 'current-configuration')
  assert.doesNotMatch(text(current), /\/missing\/local/)
  for (const label of ['Available skills', 'Project', 'User', 'System', 'Codex built-in', ...inspection.skills.map((skill) => skill.description)]) assert.ok(text(current).includes(label), label)
  for (const skill of inspection.skills) assert.ok(text(current).includes(skill.path))
  i18n.global.locale.value = 'zh-CN'; await flush()
  for (const label of ['可用技能', '项目级', '用户级', '系统级', 'Codex 内置']) assert.ok(text(current).includes(label), label)
 } finally { host.unmount() }
})

test('native skill grouping retains distinct same-name sources and normalizes Go casing', () => {
 const result = ui.currentTargetSkillGroups({ Skills: [
  { Name: 'shared', Description: 'System copy', Scope: 'system', Path: '/system/shared' },
  { name: 'shared', description: 'User copy', scope: 'user', path: '/user/shared' },
  { name: 'shared', description: 'Another user copy', scope: 'user', path: '/codex/shared' },
 ] })
 assert.deepEqual(result.map((group) => [group.scope, group.skills.length]), [['user', 2], ['system', 1]])
 assert.deepEqual(result[1].skills[0], { name: 'shared', description: 'System copy', path: '/system/shared' })
 assert.deepEqual(ui.currentTargetSkillGroups({}), [])
})

test('repository rows offer details while configuration and history remain available', async () => {
 const { host } = await workspace()
 try {
  await click(host, 'Repository Status')
  const row = host.find((e) => e.props['data-target-id'] === 'notes')
  const actions = row.children.find((e) => e.props.class === 'target-actions')
  assert.equal(actions.children.filter((e) => e.type === 'button').length, 1)
  assert.ok(!button(host, 'Estimate tokens for Notes'))
  await click(host, 'View details for Notes')
  assert.equal(button(host, 'Current configuration').props['aria-selected'], true)
  assert.equal(host.find((e) => e.props.id === 'target-notes-history').style.display, 'none')
  await click(host, 'Application history')
  assert.equal(button(host, 'Application history').props['aria-selected'], true)
  assert.match(host.visibleText(), /apply-old/)
  assert.equal(host.find((e) => e.type === 'input' && e.props['aria-label'] === 'Preset binding'), undefined)
  await click(host, 'Current configuration')
  assert.equal(host.find((e) => e.props.id === 'target-notes-history').style.display, 'none')
 } finally { host.unmount() }
})

test('long native skill descriptions can be expanded and collapsed without losing their source', async () => {
 const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
 const description = 'Detailed skill instructions. '.repeat(12)
 const host = mountVueComponent(compile('environments/EnvironmentCurrentConfiguration.vue'), { props: { inspection: { settings: [], issues: [], skills: [{ name: 'review', scope: 'user', path: '/user/skills/review', description }] } }, i18n })
 try {
  assert.equal(button(host, 'Expand description for review').props['aria-expanded'], false)
  await click(host, 'Expand description for review')
  assert.equal(button(host, 'Collapse description for review').props['aria-expanded'], true)
  assert.ok(host.find((e) => e.type === 'p' && e.props.class?.includes('expanded')))
  await click(host, 'Collapse description for review')
  assert.equal(button(host, 'Expand description for review').props['aria-expanded'], false)
  assert.match(host.visibleText(), /\/user\/skills\/review/)
 } finally { host.unmount() }
})

test('native configuration uses a vertical type selector and groups only verified packages within each scope', async () => {
 const inspection = { targetId: 'notes', settings: [{ target: { adapter: 'git', configPath: '/notes/.git/config' }, values: { 'user.name': [{ value: 'Native user' }] } }, { target: { adapter: 'codex' }, values: {} }], skills: [
  { name: 'lark-apps', description: 'Apps', scope: 'user', path: '/user/apps', packageId: 'lark' },
  { name: 'lark-task', description: 'Tasks', scope: 'user', path: '/user/task', packageId: 'lark' },
  { name: 'lark-unverified', description: 'Keep standalone', scope: 'user', path: '/user/other' },
 ], skillPackages: [{ id: 'lark', name: 'Lark CLI', source: 'cli:lark-cli', version: '1.0', members: [{name:'lark-apps'}, {name:'lark-task'}, {name:'missing'}] }], issues: [] }
 const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
 const host = mountVueComponent(compile('environments/EnvironmentCurrentConfiguration.vue'), { props: { inspection }, i18n })
 try {
  assert.ok(host.find((e) => e.props.role === 'tablist' && e.props['aria-orientation'] === 'vertical'))
  assert.equal(button(host, 'Git').props['aria-selected'], true)
  await click(host, 'Skills')
  assert.equal(button(host, 'Skills').props['aria-selected'], true)
  const pkg = host.find((e) => e.type === 'details' && e.props['data-skill-package'] === 'lark')
  assert.ok(pkg); assert.equal(Boolean(pkg.props.open), false)
  assert.match(text(pkg), /Lark CLI/); assert.match(text(pkg), /lark-apps/); assert.doesNotMatch(text(pkg), /missing|lark-unverified/)
  assert.match(host.visibleText(), /Keep standalone/)
  const groups = ui.currentTargetSkillGroups(inspection)
  assert.equal(groups[0].packages[0].skills.length, 2)
  assert.deepEqual(groups[0].ungrouped.map((skill) => skill.name), ['lark-unverified'])
 } finally { host.unmount() }
})

test('built-in and ordinary rules share one list and protected editors retain the same form structure', async () => {
 const { host } = await workspace()
 try {
  await click(host, 'Directory Rules')
  assert.equal(host.find((e) => e.type === 'details' && e.props.class === 'rule-advanced'), undefined)
  for (const [label, id] of [['User rule', 'target_user'], ['System rule', 'target_system']]) {
   await click(host, label)
   const row = host.find((e) => e.props['data-rule-id'] === id)
   assert.ok(row); assert.equal(row.props['aria-current'], 'true')
   const name = input(host, 'Rule name')
   assert.ok(name); assert.equal(name.props.readonly, true)
   assert.equal(button(host, 'Delete'), undefined)
   assert.ok(input(host, 'Preset')); assert.ok(button(host, 'Save'))
  }
  await click(host, 'Deep rule')
  assert.equal(Boolean(input(host, 'Rule name').props.readonly), false)
  assert.ok(button(host, 'Delete'))
 } finally {host.unmount()}
})

test('native rule editor exposes Git and Codex overrides and saves them with its preset', async () => {
 const document=ui.normalizeEnvironmentDocument({revision:'native-revision',config:{presets:[],rules:[],targets:[{id:'target_user',kind:'user',path:'/home/skills',git:{'user.name':{mode:'set',value:'Before'}},codex:{model:{mode:'set',value:'native-model'}}}]}})
 const calls=[]
 const host=mountVueComponent(compile('environments/EnvironmentRuleManager.vue'),{props:{document,state:{},targets:[{target:document.config.targets[0],locations:[]}],saveDefaults:async()=>{},saveRule:async()=>{},deleteRule:async()=>{},pickDirectory:async()=>'',scanRule:async()=>{},saveTarget:async draft=>{calls.push(draft)}},i18n:createI18n({legacy:false,locale:'en',messages:{en}})})
 try {
  assert.ok(button(host,'Git'));assert.ok(button(host,'Codex'))
  assert.equal(host.state.draft.git['user.name'].value,'Before')
  host.state.draft.git={'user.name':{mode:'set',value:'After'}}
  await flush();await click(host,'Save')
  assert.equal(calls.length,1)
  assert.equal(calls[0].id,'target_user')
  assert.equal(calls[0].git['user.name'].value,'After')
  assert.equal(calls[0].codex.model.value,'native-model')
 } finally {host.unmount()}
})

test('user rule edits an independent Skill source without changing other draft fields', async () => {
  const document = ui.normalizeEnvironmentDocument({ revision: 'skill-source-r1', config: {
    resources: { skills: [{ id: 'review', name: 'Review', description: 'Review changes', contentHash: '1234567890abcdef', files: ['SKILL.md'] }] },
    presets: [{ id: 'work', name: 'Work', skillIds: ['review'] }],
    targets: [
      { id: 'target_user', kind: 'user', path: '/home/skills', presetId: 'work', git: { 'user.name': { mode: 'set', value: 'Ada' } }, codex: { model: { mode: 'set', value: 'gpt-6' } }, tools: { claude: { settings: { model: 'sonnet' } } } },
      { id: 'target_system', kind: 'system', path: '/system/skills', presetId: 'work' },
    ],
  } })
  const calls = []
  const host = mountVueComponent(compile('environments/EnvironmentRuleManager.vue'), { props: {
    document, state: {}, targets: document.config.targets.map((target) => ({ target, locations: [] })),
    saveDefaults: async () => document, saveRule: async () => document, deleteRule: async () => {},
    pickDirectory: async () => '', scanRule: async () => {}, saveTarget: async (draft) => { calls.push(JSON.parse(JSON.stringify(draft))) },
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    await click(host, 'Skills')
    assert.ok(button(host, 'Inherit preset'))
    assert.ok(button(host, 'Custom'))
    assert.ok(button(host, 'Not managed'))
    assert.match(host.visibleText(), /Inherited from Preset Work · 1 Skill/)

    await click(host, 'Custom')
    const review = input(host, 'Include Review')
    assert.ok(review)
    assert.equal(review.props.checked, true)
    review.props.onChange({ target: { checked: false } }); await flush()
    assert.match(host.visibleText(), /Applying will archive all managed user Skills/)
    await click(host, 'Save')
    assert.deepEqual(calls[0], {
      id: 'target_user', presetId: 'work',
      git: { 'user.name': { mode: 'set', value: 'Ada', poolItemId: '' } },
      codex: { model: { mode: 'set', value: 'gpt-6', poolItemId: '' } },
      tools: { claude: { settings: { model: 'sonnet' } } },
      skillSource: { mode: 'custom', resourceIds: [] },
      mcpSources: {},
    })

    await click(host, 'Not managed')
    assert.match(host.visibleText(), /will not change the existing user Skill directory/)
    await click(host, 'Save')
    assert.deepEqual(calls[1].skillSource, { mode: 'unmanaged', resourceIds: [] })
    assert.equal(calls[1].presetId, 'work')
    assert.deepEqual(calls[1].tools, calls[0].tools)

    await click(host, 'System rule')
    await click(host, 'Skills')
    assert.equal(button(host, 'Inherit preset'), undefined)
    assert.equal(button(host, 'Custom'), undefined)
    assert.equal(button(host, 'Not managed'), undefined)
  } finally { host.unmount() }
})

test('user rule edits independent per-client MCP sources without materializing inherited tools', async () => {
  const document = ui.normalizeEnvironmentDocument({ revision: 'mcp-source-r1', config: {
    settingFields: settingFields.builtinSettingFields.map(field => ({ ...field, enabled: true })),
    resources: { mcpServers: [
      { id: 'context', name: 'Context', description: 'Preset context', transport: 'stdio', command: 'context' },
      { id: 'metrics', name: 'Metrics', description: 'Legacy metrics', transport: 'stdio', command: 'metrics' },
    ] },
    presets: [{ id: 'work', name: 'Work', tools: { claude: { settings: { model: 'sonnet' }, mcpServerIds: ['context'] } } }],
    targets: [
      { id: 'target_user', kind: 'user', path: '/home/skills', presetId: 'work', tools: { claude: { settings: { model: 'opus' }, mcpServerIds: ['metrics'] } } },
      { id: 'target_system', kind: 'system', path: '/system/skills' },
    ],
  } })
  const calls = []
  const historyTools = []
  const bindings = { GetEnvironmentToolHistory: async (_target, tool) => { historyTools.push(tool); return [] }, PlanEnvironmentTool: async () => ({ files: [], blockers: [] }), ApplyEnvironmentToolPlan: async () => ({}), RollbackEnvironmentTool: async () => ({}) }
  const host = mountVueComponent(compile('environments/EnvironmentRuleManager.vue', { '../../../wailsjs/go/main/App': bindings }), { props: {
    document, state: {}, targets: document.config.targets.map((target) => ({ target, locations: [] })),
    saveDefaults: async () => document, saveRule: async () => document, deleteRule: async () => {},
    pickDirectory: async () => '', scanRule: async () => {}, saveTarget: async (draft) => { calls.push(JSON.parse(JSON.stringify(draft))) },
    previewRule: async () => [], rollback: async () => {},
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    await click(host, 'Claude Code')
    assert.match(host.visibleText(), /Legacy MCP source/)
    await click(host, 'Custom')
    const metrics = input(host, 'Include Metrics')
    assert.ok(metrics)
    assert.equal(metrics.props.checked, true)
    metrics.props.onChange({ target: { checked: false } }); await flush()
    assert.match(host.visibleText(), /Applying will remove all native MCP servers/)
    await click(host, 'Save')
    assert.deepEqual(calls[0].mcpSources, { claude: { mode: 'custom', resourceIds: [] } })
    assert.deepEqual(calls[0].tools.claude, { settings: { model: 'opus' }, mcpServerIds: ['metrics'] })

    await click(host, 'Codex')
    assert.ok(button(host, 'Preview changes'))
    assert.equal(button(host, 'Preview and apply'), undefined, 'Codex shows one application surface')
    await click(host, 'Not managed')
    await click(host, 'Save')
    assert.deepEqual(calls[1].mcpSources, {
      claude: { mode: 'custom', resourceIds: [] },
      codex: { mode: 'unmanaged', resourceIds: [] },
    })
    assert.deepEqual(calls[1].tools, calls[0].tools)

    await click(host, 'Skills')
    assert.ok(button(host, 'Preview and apply'), 'the whole-rule application remains available outside client tabs')
    assert.equal(historyTools.includes('git') || historyTools.includes('skills'), false, 'hidden non-client tabs do not load tool history')

    await click(host, 'System rule')
    await click(host, 'Claude Code')
    assert.doesNotMatch(host.visibleText(), /MCP source/)
  } finally { host.unmount() }
})

test('MCP-only user source can preview and displays resolved source evidence', async () => {
  const requests = []
  const document = ui.normalizeEnvironmentDocument({ revision: 'mcp-only-r1', config: {
    resources: { mcpServers: [{ id: 'context', name: 'Context', transport: 'stdio', command: 'context' }] },
    targets: [{ id: 'target_user', kind: 'user', path: '/home/skills', mcpSources: { codex: { mode: 'unmanaged', resourceIds: [] } } }],
  } })
  const bindings = {
    GetEnvironmentToolHistory: async () => [],
    PlanEnvironmentTool: async (request) => {
      requests.push(request)
      return { id: 'plan-mcp-only', mcpSource: { mode: 'unmanaged', resourceIds: [], managed: false, exact: false }, files: [], blockers: [] }
    },
    ApplyEnvironmentToolPlan: async () => ({}),
    RollbackEnvironmentTool: async () => ({}),
  }
  const host = mountVueComponent(compile('environments/EnvironmentToolApply.vue', { '../../../wailsjs/go/main/App': bindings }), { props: {
    document, ruleId: 'target_user', fixedTool: 'codex',
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    await flush()
    assert.equal(Boolean(button(host, 'Preview changes').props.disabled), false)
    await click(host, 'Preview changes')
    assert.deepEqual(requests, [{ targetId: 'target_user', ruleId: 'target_user', tool: 'codex' }])
    assert.match(host.visibleText(), /MCP source/)
    assert.match(host.visibleText(), /Not managed/)
    assert.match(host.visibleText(), /0 MCP servers selected/)
    assert.match(host.visibleText(), /Native MCP servers are left unchanged/)

    host.state.plan = { id: 'plan-exact', mcpSource: { mode: 'custom', resourceIds: ['context'], managed: true, exact: true }, files: [], blockers: [] }
    await flush()
    assert.match(host.visibleText(), /Custom/)
    assert.match(host.visibleText(), /1 MCP server selected/)
    assert.match(host.visibleText(), /Exact replacement/)
  } finally { host.unmount() }
})

test('user MCP source save adopts backend-cleared legacy IDs and becomes previewable', async () => {
  const initial = ui.normalizeEnvironmentDocument({ revision: 'mcp-save-r1', config: {
    settingFields: settingFields.builtinSettingFields.map(field => ({ ...field, enabled: true })),
    resources: { mcpServers: [{ id: 'legacy', name: 'Legacy', transport: 'stdio', command: 'legacy' }] },
    targets: [{ id: 'target_user', kind: 'user', path: '/home/skills', tools: { claude: { settings: { model: 'opus' }, mcpServerIds: ['legacy'] } } }],
  } })
  const bindings = { GetEnvironmentToolHistory: async () => [], PlanEnvironmentTool: async () => ({ files: [], blockers: [] }), ApplyEnvironmentToolPlan: async () => ({}), RollbackEnvironmentTool: async () => ({}) }
  let host
  const saveTarget = async (request) => {
    const saved = structuredClone(initial)
    saved.revision = 'mcp-save-r2'
    const target = saved.config.targets[0]
    target.mcpSources = JSON.parse(JSON.stringify(request.mcpSources))
    target.tools = JSON.parse(JSON.stringify(request.tools))
    target.tools.claude.mcpServerIds = []
    host.props.document = saved
    host.props.targets = [{ target, locations: [] }]
    return saved
  }
  host = mountVueComponent(compile('environments/EnvironmentRuleManager.vue', { '../../../wailsjs/go/main/App': bindings }), { props: {
    document: initial, state: {}, targets: initial.config.targets.map(target => ({ target, locations: [] })),
    saveDefaults: async () => initial, saveRule: async () => initial, deleteRule: async () => {},
    pickDirectory: async () => '', scanRule: async () => {}, saveTarget,
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    await click(host, 'Claude Code')
    await click(host, 'Custom')
    await click(host, 'Save')
    assert.deepEqual(host.state.draft.tools.claude, { settings: { model: 'opus' }, mcpServerIds: [] })
    assert.equal(host.state.dirty, false)
    assert.equal(Boolean(button(host, 'Preview changes').props.disabled), false)
  } finally { host.unmount() }
})

test('Claude and Antigravity rule tabs inherit preset tools and save independent inline overrides', async () => {
  const document = ui.normalizeEnvironmentDocument({ revision: 'tools-r1', config: {
    settingFields: settingFields.builtinSettingFields.map(field => ({ ...field, enabled: true })),
    resources: { mcpServers: [{ id: 'context', name: 'Context', transport: 'stdio', command: 'demo' }] },
    presets: [{ id: 'work', name: 'Work', tools: { claude: { settings: { model: 'sonnet' }, mcpServerIds: ['context'] } } }],
    rules: [{ id: 'work-rule', name: 'Work rule', path: '/work', presetId: 'work' }],
    targets: [{ id: 'target_user', kind: 'user', path: '/home/skills' }, { id: 'inside', kind: 'directory', path: '/work' }],
  } })
  const calls = []
  const bindings = { GetEnvironmentToolHistory: async () => [], PlanEnvironmentTool: async () => ({}), ApplyEnvironmentToolPlan: async () => ({}), RollbackEnvironmentTool: async () => ({}) }
  const host = mountVueComponent(compile('environments/EnvironmentRuleManager.vue', { '../../../wailsjs/go/main/App': bindings }), { props: {
    document, state: {}, targets: document.config.targets.map((target) => ({ target, locations: [] })),
    saveDefaults: async () => document, saveRule: async (draft) => { calls.push(JSON.parse(JSON.stringify(draft))); return { ...document, config: { ...document.config, rules: [draft] } } },
    deleteRule: async () => {}, pickDirectory: async () => '', scanRule: async () => {}, saveTarget: async (draft) => { calls.push(JSON.parse(JSON.stringify(draft))) },
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    await click(host, 'Work rule')
    await click(host, 'Claude Code')
    const settings = host.find((e) => e.type === 'textarea' && e.props['aria-invalid'] !== undefined)
    assert.match(settings.props.value, /sonnet/)
    settings.props['onUpdate:modelValue']('{"model":"opus"}')
    settings.props.onInput()
    await flush()
    await click(host, 'Antigravity (agy)')
    assert.match(host.visibleText(), /Context/)
    await click(host, 'Save')
    assert.deepEqual(calls[0].tools.claude, { settings: { model: 'opus' }, mcpServerIds: ['context'] })
    assert.equal(calls[0].tools.antigravity, undefined)
    assert.equal(document.config.presets[0].tools.claude.settings.model, 'sonnet')
    await click(host, 'User rule')
    await click(host, 'Claude Code')
    const userSettings = host.find((e) => e.type === 'textarea' && e.props['aria-invalid'] !== undefined)
    userSettings.props['onUpdate:modelValue']('{"language":"zh-CN"}')
    userSettings.props.onInput()
    await flush()
    await click(host, 'Save')
    assert.equal(calls.at(-1).id, 'target_user')
    assert.deepEqual(calls.at(-1).tools.claude.settings, { language: 'zh-CN' })
  } finally { host.unmount() }
})

test('registered sensitive native observations and exact diffs hide values until reveal', async () => {
  const definition = { adapter: 'git', key: 'custom.note', type: 'string', enabled: true, sensitive: true, custom: true }
  const settingFieldsValue = [...settingFields.effectiveSettingFields(), definition]
  const inspection = { targetId: 'target_user', settings: [{ target: { adapter: 'git', configPath: '/demo/.gitconfig' }, values: {
    'custom.note': [{ value: 'synthetic-native-private', origin: '/demo/.gitconfig', mainConfig: true }],
    'http.unregisteredToken': [{ value: 'unregistered-private', origin: '/demo/.gitconfig', mainConfig: true }],
  } }], issues: [], skills: [] }
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en } })
  const current = mountVueComponent(compile('environments/EnvironmentCurrentConfiguration.vue'), { props: { inspection, settingFields: settingFieldsValue }, i18n })
  try {
    assert.ok(current.visibleText().includes('custom.note'))
    assert.ok(!current.visibleText().includes('synthetic-native-private'))
    assert.ok(!current.visibleText().includes('unregistered'))
    await click(current, 'Show value')
    assert.ok(current.visibleText().includes('synthetic-native-private'))
    assert.ok(!current.visibleText().includes('unregistered'))
  } finally { current.unmount() }
  const plans = [{ adapter: 'git', target: { id: 'git-demo', worktreePath: '/demo' }, repoPath: '/demo', changes: [{ key: 'custom.note', operation: 'replace', current: [{ value: 'synthetic-before-private' }], desired: { mode: 'set', value: 'synthetic-after-private' } }], blockers: [], warnings: [] }]
  const diff = mountVueComponent(compile('environments/EnvironmentDiffPanel.vue'), { props: { plans, settingFields: settingFieldsValue }, i18n })
  try {
    assert.ok(!diff.visibleText().includes('synthetic-before-private'))
    assert.ok(!diff.visibleText().includes('synthetic-after-private'))
    await click(diff, 'Show value')
    assert.ok(diff.visibleText().includes('synthetic-before-private'))
    assert.ok(diff.visibleText().includes('synthetic-after-private'))
    diff.props.plans = structuredClone(plans)
    await flush()
    assert.ok(!diff.visibleText().includes('synthetic-before-private'))
  } finally { diff.unmount() }
})
