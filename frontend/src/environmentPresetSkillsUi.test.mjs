import * as tokenEstimateUi from './tokenEstimateUi.js'
import * as settingFields from './settingFields.js'
import * as dialogFocus from './dialogFocus.js'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import test from 'node:test'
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

const skills = [
  { id: 'review-b', name: 'Review', contentHash: 'fedcba9876543210', description: 'Second review', files: ['SKILL.md', 'checks.js'] },
  { id: 'build', name: 'Build', contentHash: 'bbbbbbbbbbbbbbbb', description: 'Build projects', files: ['SKILL.md'] },
  { id: 'review-a', name: 'Review', contentHash: '1234567890abcdef', description: 'First review', files: ['SKILL.md'] },
]
const elementText = (element) => element.type === '#comment' ? '' : element.text + element.children.map(elementText).join('')
const flush = async () => { for (let n = 0; n < 6; n++) await vue.nextTick() }
const input = (host, name) => host.find((e) => e.type === 'input' && e.props['aria-label'] === name)
const button = (host, name) => host.find((e) => e.type === 'button' && (e.props['aria-label'] === name || elementText(e).trim() === name))
async function click(host, name) {
  assert.ok(button(host, name), `button ${name} exists`)
  await button(host, name).props.onClick()
  await flush()
}

function compile(name, cache = new Map(), external = {}) {
  const url = new URL(`./components/${name}`, import.meta.url)
  if (cache.has(url.href)) return cache.get(url.href)
  assert.ok(fs.existsSync(url), `${name} implements the Skills editor`)
  const source = fs.readFileSync(url, 'utf8')
  const deps = { vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons, '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../tokenEstimateUi.js': tokenEstimateUi, '../../projectEnvironmentUi.js': ui, '../../skillFileBrowser.js': skillFileBrowser, '../../skillDiscoveryPathsUi.js': skillDiscoveryPathsUi, '../../toolPresetUi.js': toolPresetUi, '../../toolPoolUi.js': toolPoolUi, '../../launchEnvPresets.js': launchEnvPresets, '../../../wailsjs/go/main/App': {}, '../../../wailsjs/runtime/runtime': { BrowserOpenURL() {} }, ...external }
  for (const [, path] of source.matchAll(/import \w+ from '([^']+\.vue)'/g)) {
    const childUrl = new URL(path, url)
    deps[path] = compile(childUrl.pathname.split('/components/')[1], cache, external)
  }
  const result = compileComponent(source, deps)
  cache.set(url.href, result)
  return result
}

function mountSkills(selection = ['review-a', 'build'], skillPackages = []) {
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  let host
  const updates = []
  host = mountVueComponent(compile('environments/EnvironmentPresetSkills.vue'), { props: {
    skills, skillPackages, modelValue: [...selection],
    'onUpdate:modelValue': (ids) => { updates.push(ids); host.props.modelValue = ids },
  }, i18n })
  return { host, updates, i18n }
}

function mountManager(selection = ['review-a', 'build'], skillPackages = []) {
  const document = ui.normalizeEnvironmentDocument({ revision: 'rev-7', config: {
    settingFields: settingFields.builtinSettingFields.map(field => ({ ...field, enabled: true })),
    resources: { skills, skillPackages, mcpServers: [{ id: 'context', name: 'Context', description: 'Project context', transport: 'stdio', command: 'context-server' }] },
    pool: { items: [{ id: 'email', adapter: 'git', field: 'user.email', value: 'dev@example.com' }] },
    presets: [{ id: 'work', name: 'Work', git: { 'user.email': { mode: 'set', poolItemId: 'email' } }, codex: { model: { mode: 'clear' } }, skillIds: selection }],
  } })
  const saves = [], clones = []
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(compile('environments/EnvironmentPresetManager.vue'), { props: {
    document, state: { repositories: [] },
    savePreset: async (draft) => { saves.push(JSON.parse(JSON.stringify(draft))); return { ...document, config: { ...document.config, presets: [draft] } } },
    clonePreset: async (id, name) => { clones.push({ id, name }); return { ...document, config: { ...document.config, presets: [{ ...document.config.presets[0], id: 'clone', name }] } } },
    deletePreset: async () => document, savePoolItem: async () => document,
  }, i18n })
  return { host, saves, clones, i18n, document }
}

test('switching preset tabs keeps invalid client text and Save remains blocked until repaired', async () => {
  const { host } = mountManager()
  try {
    await click(host, 'Claude Code')
    let editor = host.find((element) => element.type === 'textarea' && element.props['aria-invalid'] !== undefined)
    assert.ok(editor, 'Claude settings are editable without enabling the tool')
    editor.props['onUpdate:modelValue']('{"model":"unfinished",')
    editor.props.onInput()
    await flush()
    assert.equal(button(host, 'Save').props.disabled, true)
    await click(host, 'Skills')
    assert.equal(button(host, 'Save').props.disabled, true)
    await click(host, 'Fields')
    await click(host, 'Claude Code')
    await click(host, 'Show values')
    editor = host.find((element) => element.type === 'textarea' && element.props['aria-invalid'] !== undefined)
    assert.equal(editor.props.value, '{"model":"unfinished",')
    editor.props['onUpdate:modelValue']('{"model":"repaired"}')
    editor.props.onInput()
    await flush()
    assert.equal(button(host, 'Save').props.disabled, false)
  } finally { host.unmount() }
})

test('client field drafts and the MCP matrix save through one preset without materializing viewed clients', async () => {
  const { host, saves } = mountManager()
  try {
    await click(host, 'Claude Code')
    assert.equal(host.state.fieldTab, 'claude')
    const editor = host.find((e) => e.type === 'textarea' && e.props['aria-invalid'] !== undefined)
    assert.ok(editor)
    editor.props['onUpdate:modelValue']('{"model":"sonnet","language":"zh-CN"}')
    editor.props.onInput()
    await flush()
    await click(host, 'Antigravity (agy)')
    assert.equal(host.state.fieldTab, 'antigravity')
    assert.doesNotMatch(host.visibleText(), /MCP servers/)
    await click(host, 'MCP')
    assert.match(host.visibleText(), /Context/)
    const choice = host.find((element) => element.type === 'input' && element.props['aria-label'] === 'Codex uses Context')
    choice.props.onChange({ target: { checked: true } })
    await flush()
    await click(host, 'Fields')
    await click(host, 'Claude Code')
    assert.equal(host.find((e) => e.type === 'textarea' && e.props['aria-invalid'] !== undefined).props.value, '{"model":"sonnet","language":"zh-CN"}')
    await click(host, 'Save')
    assert.deepEqual(saves[0].tools.claude.settings, { model: 'sonnet', language: 'zh-CN' })
    assert.deepEqual(saves[0].tools.codex, { settings: {}, mcpServerIds: ['context'] })
    assert.equal(saves[0].git['user.email'].poolItemId, 'email')
    assert.equal(saves[0].tools.antigravity, undefined, 'viewing a tool does not create configuration')
  } finally { host.unmount() }
})

test('Preset manager separates MCP and removes duplicate Codex connection rows', async () => {
  const { host } = mountManager()
  try {
    assert.ok(button(host, 'MCP'))
    assert.equal(button(host, 'AI tools / MCP'), undefined)
    await click(host, 'Codex')
    assert.ok(host.find((element) => element.type === 'input' && element.props['aria-label'] === 'API Key'))
    for (const field of ['OPENAI_API_KEY', 'auth.OPENAI_API_KEY', 'config.experimental_bearer_token', 'OPENAI_BASE_URL', 'config.base_url']) {
      assert.equal(host.find((element) => element.props['aria-label'] === `${field} management mode`), undefined, `${field} is not duplicated in the legacy Codex editor`)
    }
    assert.doesNotMatch(host.visibleText(), /MCP servers/)
  } finally { host.unmount() }
})

const packages = [{
  id: 'toolchain', name: 'Toolchain', source: 'test:toolchain', version: '2.0.0',
  members: [
    { name: 'Review', skillId: 'review-b' },
    { name: 'Build', skillId: 'build' },
    { name: 'Missing', skillId: '' },
  ],
}]

test('ENV is a field tab in the shared preset and saving retains its other configuration', async () => {
  const { host, saves } = mountManager()
  try {
    await click(host, 'ENV')
    let editor = host.find((e) => e.type === 'textarea' && e.props['aria-label'] === 'Environment variables')
    assert.ok(editor)
    editor.props['onUpdate:modelValue']('APP_ENV=test\nEMPTY=\nTOKEN=a=b')
    editor.props.onInput()
    await flush()
    await click(host, 'Codex')
    await click(host, 'ENV')
    editor = host.find((e) => e.type === 'textarea' && e.props['aria-label'] === 'Environment variables')
    assert.equal(editor.props.value, 'APP_ENV=test\nEMPTY=\nTOKEN=a=b')
    await click(host, 'Save')
    assert.deepEqual(saves[0].launchEnv, { APP_ENV: 'test', EMPTY: '', TOKEN: 'a=b' })
    assert.equal(saves[0].git['user.email'].poolItemId, 'email')
    assert.equal(saves[0].git['user.email'].mode, 'set')
    assert.deepEqual(saves[0].skillIds, ['review-a', 'build'])
  } finally { host.unmount() }
})

test('invalid ENV stays editable across preset tabs and blocks saving until repaired', async () => {
  const { host, saves } = mountManager()
  try {
    await click(host, 'ENV')
    const editor = () => host.find((e) => e.type === 'textarea' && e.props['aria-label'] === 'Environment variables')
    editor().props['onUpdate:modelValue']('APP_ENV=test\nAPP_ENV=duplicate')
    await flush()
    assert.equal(button(host, 'Save').props.disabled, true)
    await click(host, 'Skills')
    await host.state.save()
    assert.deepEqual(saves, [])
    await click(host, 'Fields')
    assert.equal(editor().props.value, 'APP_ENV=test\nAPP_ENV=duplicate')
    editor().props['onUpdate:modelValue']('APP_ENV=valid')
    await flush()
    assert.equal(button(host, 'Save').props.disabled, false)
  } finally { host.unmount() }
})

// Production break: a package checkbox can lose native indeterminate state,
// persist a package ID, retain an old same-name version, or remove unrelated IDs.
test('Skill Package selection emits only exact installed member IDs', async () => {
  const { host, updates, i18n } = mountSkills(['build', 'unrelated'], packages)
  try {
    const packageInput = input(host, 'Include package Toolchain')
    assert.ok(packageInput)
    assert.equal(packageInput.props.type, 'checkbox')
    assert.equal(packageInput.props.checked, false)
    assert.equal(packageInput.props.indeterminate, true)
    const missing = input(host, 'Include Missing')
    assert.equal(missing.props.disabled, true)
    assert.match(host.visibleText(), /Not installed/)

    packageInput.props.onChange({ target: { checked: true } }); await flush()
    assert.deepEqual(updates.at(-1), ['build', 'review-b', 'unrelated'])
    assert.equal(input(host, 'Include package Toolchain').props.checked, true)
    assert.equal(input(host, 'Include package Toolchain').props.indeterminate, false)
    assert.equal(input(host, 'Review · fedcba987654').props.checked, true)

    input(host, 'Include package Toolchain').props.onChange({ target: { checked: false } }); await flush()
    assert.deepEqual(updates.at(-1), ['unrelated'])
    assert.match(host.visibleText(), /Toolchain/)

    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.ok(input(host, '包含技能包 Toolchain'))
  } finally { host.unmount() }
})

// Production break: persisted Codex package names remain in English and expose obsolete system terminology.
test('Codex built-in Skill Package name follows the active locale', async () => {
  const codexPackage = [{ ...packages[0], name: 'Codex System Skills', source: 'codex:system' }]
  const { host, i18n } = mountSkills(['build'], codexPackage)
  try {
    assert.ok(input(host, 'Include package Codex Built-in Skills'))
    assert.match(host.visibleText(), /Codex Built-in Skills/)
    assert.doesNotMatch(host.visibleText(), /Codex System Skills/)
    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.ok(input(host, '包含技能包 Codex 内置 Skills'))
    assert.match(host.visibleText(), /Codex 内置 Skills/)
    assert.doesNotMatch(host.visibleText(), /Codex System Skills/)
  } finally { host.unmount() }
})

test('Preset Save expands package selection without sending package identifiers', async () => {
  const { host, saves } = mountManager(['build'], packages)
  try {
    await click(host, 'Skills')
    input(host, 'Include package Toolchain').props.onChange({ target: { checked: true } }); await flush()
    await click(host, 'Save')
    assert.deepEqual(saves[0].skillIds, ['build', 'review-b'])
    assert.equal(Object.hasOwn(saves[0], 'skillPackageIds'), false)
    assert.equal(Object.hasOwn(saves[0], 'skillPackages'), false)
  } finally { host.unmount() }
})

// Production break: grouping/search can hide one version or match descriptions instead of the Skill name.
test('Skills editor groups versions by name and searches complete name groups', async () => {
  const { host } = mountSkills()
  try {
    assert.match(host.visibleText(), /Build/)
    assert.match(host.visibleText(), /Review/)
    assert.equal(host.find((e) => e.type === 'fieldset' && e.props['aria-label'] === 'Review').children.filter((e) => e.type === 'legend').length, 1)
    input(host, 'Search Skills').props['onUpdate:modelValue'](' REVIEW ')
    await flush()
    assert.doesNotMatch(host.visibleText(), /Build projects/)
    assert.match(host.visibleText(), /First review/)
    assert.match(host.visibleText(), /Second review/)
    assert.doesNotMatch(host.visibleText(), /1234567890ab|fedcba987654/)
    assert.match(host.visibleText(), /2 files/)
    input(host, 'Search Skills').props['onUpdate:modelValue']('Second review')
    await flush()
    assert.equal(host.find((e) => e.type === 'fieldset'), undefined)
  } finally { host.unmount() }
})

// Production break: custom controls or missing checked/name bindings lose native keyboard and exact-version semantics.
test('keyboard radio selection exposes exact version checked state and full accessible names', async () => {
  const { host, updates } = mountSkills()
  try {
    const first = input(host, 'Review · 1234567890ab')
    const second = input(host, 'Review · fedcba987654')
    assert.ok(first); assert.ok(second)
    assert.equal(first.props.type, 'radio')
    assert.equal(first.props.name, second.props.name)
    assert.ok(!input(host, 'Build · bbbbbbbbbbbb'), 'single-version Skills need only one checkbox')
    assert.equal(first.props.checked, true)
    assert.equal(second.props.checked, false)
    assert.equal(second.props.disabled, false)
    // Native radio keyboard activation dispatches change; no custom key handler overrides it.
    second.props.onChange({ target: { checked: true } })
    await flush()
    assert.deepEqual(updates.at(-1), ['build', 'review-b'])
    assert.equal(first.props.checked, false)
    assert.equal(second.props.checked, true)
    assert.match(host.visibleText(), /Second review/)
  } finally { host.unmount() }
})

test('single-version Skills use one compact row while content conflicts have a warning and version choices', async () => {
  const { host, i18n } = mountSkills()
  try {
    const build = input(host, 'Include Build')
    assert.equal(build.props.type, 'checkbox')
    assert.ok(!input(host, 'Build · bbbbbbbbbbbb'))
    assert.doesNotMatch(host.visibleText(), /bbbbbbbbbbbb/)
    assert.match(host.visibleText(), /Build projects/)
    const warning = host.find((e) => e.props.title === 'Review has 2 versions with different content. Select one version.')
    assert.ok(warning)
    assert.equal(warning.props.tabindex, '0', 'the conflict tooltip must also be available to keyboard users')
    assert.ok(input(host, 'Review · 1234567890ab'))
    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.ok(host.find((e) => e.props.title === 'Review 存在 2 个内容不同的版本，请选择其中一个。'))
  } finally { host.unmount() }
})

// Production break: exclusion can retain hidden IDs, and reinclusion can select multiple versions.
test('group inclusion clears a name and reinclusion selects exactly one version', async () => {
  const { host, updates } = mountSkills()
  try {
    const include = input(host, 'Include Review')
    assert.equal(include.props.type, 'checkbox')
    assert.equal(include.props.checked, true)
    include.props.onChange({ target: { checked: false } }); await flush()
    assert.deepEqual(updates.at(-1), ['build'])
    assert.equal(include.props.checked, false)
    assert.equal(input(host, 'Review · fedcba987654').props.disabled, true)
    include.props.onChange({ target: { checked: true } }); await flush()
    assert.deepEqual(updates.at(-1), ['build', 'review-a'])
  } finally { host.unmount() }
})

// Production break: Skills edits can save separately, omit empty selections, or replace existing Git/Codex intents.
test('one Save sends fields and changed exact versions together and clearing sends explicit skillIds []', async () => {
  const { host, saves, document } = mountManager()
  try {
    host.find((e) => e.type === 'select' && e.props['aria-label'] === 'user.name management mode').props.onChange({ target: { value: 'clear' } })
    await flush()
    await click(host, 'Codex')
    host.find((e) => e.type === 'select' && e.props['aria-label'] === 'Model management mode').props.onChange({ target: { value: 'inherit' } })
    await flush()
    await click(host, 'Skills')
    input(host, 'Review · fedcba987654').props.onChange({ target: { checked: true } }); await flush()
    assert.equal(saves.length, 0)
    await click(host, 'Save')
    assert.deepEqual(saves[0].skillIds, ['build', 'review-b'])
    assert.deepEqual(saves[0].git, { 'user.email': { mode: 'set', value: '', poolItemId: 'email' }, 'user.name': { mode: 'clear' } })
    assert.deepEqual(saves[0].codex, { model: { mode: 'inherit' } })
    assert.deepEqual(document.config.presets[0].skillIds, ['review-a', 'build'])
    for (const name of ['Include Review', 'Include Build']) {
      input(host, name).props.onChange({ target: { checked: false } }); await flush()
    }
    await click(host, 'Save')
    assert.deepEqual(saves[1].skillIds, [])
    assert.ok(Object.hasOwn(saves[1], 'skillIds'))
  } finally { host.unmount() }
})

// Production break: missing IDs silently disappear or allow an invalid draft to be saved.
test('missing IDs remain diagnostic across search and block Save until explicitly removed', async () => {
  const { host, saves } = mountManager(['review-a', 'gone-resource'])
  try {
    assert.equal(button(host, 'Save').props.disabled, true)
    await host.state.save()
    assert.equal(saves.length, 0)
    await click(host, 'Skills')
    assert.match(host.visibleText(), /gone-resource/)
    input(host, 'Search Skills').props['onUpdate:modelValue']('absent'); await flush()
    assert.match(host.visibleText(), /gone-resource/)
    await click(host, 'Remove unavailable Skill gone-resource')
    assert.equal(button(host, 'Save').props.disabled, false)
    await click(host, 'Save')
    assert.deepEqual(saves[0].skillIds, ['review-a'])
  } finally { host.unmount() }
})

// Production break: row counts omit resources, or creating/cloning drafts loses the explicit exact-ID contract.
test('preset rows show both resource counts and new/clone drafts preserve explicit Skill arrays', async () => {
  const { host, clones } = mountManager()
  try {
    const row = host.find((e) => e.type === 'button' && e.props.class?.includes('manager-list-row'))
    assert.match(elementText(row), /2 settings/)
    assert.match(elementText(row), /2 Skills/)
    await click(host, 'Clone preset')
    assert.equal(clones[0].id, 'work')
    assert.deepEqual(host.state.draft.skillIds, ['review-a', 'build'])
    await click(host, 'New preset')
    assert.deepEqual(host.state.draft.skillIds, [])
  } finally { host.unmount() }
})

// Production break: count labels can render plural English nouns for a single resource.
test('single resource and file counts render singular English labels', async () => {
  const { host } = mountManager(['review-a'])
  try {
    host.props.document.config.presets[0].codex = {}
    await flush()
    const counts = host.find((e) => e.props.class === 'preset-row-counts')
    assert.equal(elementText(counts), '1 setting · 1 Skill')
    await click(host, 'Skills')
    const versionRow = input(host, 'Review · 1234567890ab').parent
    assert.equal(elementText(versionRow.children.find((e) => e.props.class === 'skill-file-count')), '1 file')
  } finally { host.unmount() }
})

// Production break: translated labels freeze after setup or changing locale clears an unsaved exact selection.
test('Skills controls and counts react to locale changes without losing draft selections', async () => {
  const { host, i18n } = mountManager()
  try {
    await click(host, 'Skills')
    input(host, 'Review · fedcba987654').props.onChange({ target: { checked: true } }); await flush()
    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.ok(input(host, '搜索技能'))
    assert.ok(input(host, '包含 Review'))
    assert.match(host.visibleText(), /2 个配置项/)
    assert.match(host.visibleText(), /2 个技能/)
    assert.equal(input(host, 'Review · fedcba987654').props.checked, true)
    assert.deepEqual(host.state.draft.skillIds, ['build', 'review-b'])
  } finally { host.unmount() }
})

// Production break: the real manager/workspace boundary can omit an empty selection, use a stale revision, or imply apply.
test('real workspace saves selected and empty Skill arrays with fields in one revision-checked request', async () => {
  let document = { revision: 'rev-7', config: {
    settingFields: settingFields.builtinSettingFields.map(field => ({ ...field, enabled: true })),
    resources: { skills }, presets: [{ id: 'work', name: 'Work', git: {}, codex: {}, skillIds: ['review-a'] }],
  } }
  const requests = [], applies = []
  const component = compile('environments/EnvironmentWorkspace.vue', new Map(), {
    '../../../wailsjs/go/main/App': {
      GetEnvironmentDocument: async () => document, GetEnvironmentState: async () => ({ repositories: [] }), GetEnvironmentTargets: async () => [],
      GetEnvironmentRuleScopes: async () => [], GetEnvironmentGlobalRedistributionHistory: async () => [],
      PrepareEnvironmentGlobalRedistribution: async () => ({}), ApplyEnvironmentGlobalRedistribution: async () => ({}), RecoverEnvironmentGlobalRedistribution: async () => ({}),
      SaveEnvironmentPreset: async (request) => {
        requests.push(JSON.parse(JSON.stringify(request)))
        document = { revision: `rev-${7 + requests.length}`, config: { ...document.config, presets: [request] } }
        return document
      },
      ApplyEnvironmentPlans: (...args) => applies.push(args),
    },
    '../../../wailsjs/runtime/runtime': { EventsOn() {}, EventsOff() {} },
  })
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(component, { props: {}, i18n })
  try {
    await flush()
    await click(host, 'Presets')
    host.find((e) => e.type === 'select' && e.props['aria-label'] === 'user.name management mode').props.onChange({ target: { value: 'clear' } })
    await flush()
    await click(host, 'Codex')
    host.find((e) => e.type === 'select' && e.props['aria-label'] === 'Model management mode').props.onChange({ target: { value: 'clear' } })
    await flush()
    await click(host, 'Skills')
    input(host, 'Review · fedcba987654').props.onChange({ target: { checked: true } }); await flush()
    assert.deepEqual(requests, [])
    await click(host, 'Save')
    assert.deepEqual(requests, [{ revision: 'rev-7', id: 'work', name: 'Work', description: '', skillIds: ['review-b'], git: { 'user.name': { mode: 'clear' } }, codex: { model: { mode: 'clear' } }, tools: {} }])
    input(host, 'Include Review').props.onChange({ target: { checked: false } }); await flush()
    assert.equal(requests.length, 1)
    await click(host, 'Save')
    assert.equal(requests.length, 2)
    assert.equal(requests[1].revision, 'rev-8')
    assert.deepEqual(requests[1].skillIds, [])
    assert.deepEqual(applies, [])
  } finally { host.unmount() }
})
