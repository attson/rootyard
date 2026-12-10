import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'
import * as helpers from './toolPresetUi.js'
import * as connections from './toolConnections.js'
import { builtinSettingFields } from './settingFields.js'
import en from './i18n/messages/en.js'

const AppButton = compileComponent(await readFile(new URL('./components/ui/AppButton.vue', import.meta.url), 'utf8'), { vue })
const elementText = (e) => e.type === '#comment' ? '' : e.text + e.children.map(elementText).join('')

test('pool references resolve current values and detach only manually edited fields', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers })
  let host
  host = mountVueComponent(component, { props: {
    fixedTool: 'claude',
    poolItems: [
      { id: 'model', adapter: 'claude', field: 'model', value: 'pool-model' },
      { id: 'thinking', adapter: 'claude', field: 'alwaysThinkingEnabled', value: 'false' },
		  { id: 'token', adapter: 'claude', field: 'env.ANTHROPIC_AUTH_TOKEN', value: 'synthetic-token' },
    ],
		modelValue: { claude: { settings: { model: 'cached' }, poolItemIds: { model: 'model', alwaysThinkingEnabled: 'thinking', 'env.ANTHROPIC_AUTH_TOKEN': 'token' } } },
    'onUpdate:modelValue': (value) => { host.props.modelValue = value },
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    assert.equal(JSON.parse(host.state.draft.settingsText).model, 'pool-model')
    assert.equal(JSON.parse(host.state.draft.settingsText).alwaysThinkingEnabled, false)
    host.state.setSetting('model', 'manual-model')
    await vue.nextTick()
		assert.deepEqual(host.props.modelValue.claude.poolItemIds, { alwaysThinkingEnabled: 'thinking', 'env.ANTHROPIC_AUTH_TOKEN': 'token' })
    host.state.draft.settingsText = '{"model":"manual-model","alwaysThinkingEnabled":true}'
    host.state.updateAdvancedSettings()
    await vue.nextTick()
		assert.deepEqual(host.props.modelValue.claude.poolItemIds, { 'env.ANTHROPIC_AUTH_TOKEN': 'token' })
    host.state.draft.connection.token = 'manual-token'
    host.state.updateConnection('token')
    await vue.nextTick()
    assert.deepEqual(host.props.modelValue.claude.poolItemIds, {})
		assert.equal(host.props.modelValue.claude.settings.ANTHROPIC_AUTH_TOKEN, 'manual-token')
    assert.equal(host.props.modelValue.claude.settings.alwaysThinkingEnabled, true)
  } finally { host.unmount() }
})

test('connection rows expose one value control selected by an explicit management mode', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers })
  let host
  host = mountVueComponent(component, { props: {
    fixedTool: 'antigravity',
    poolItems: [
      { id: 'key-pool', adapter: 'antigravity', field: 'GEMINI_API_KEY', value: 'pool-key', name: 'Gemini account' },
      { id: 'url-pool', adapter: 'antigravity', field: 'GOOGLE_GEMINI_BASE_URL', value: 'https://pool.example.com', name: 'Gemini endpoint' },
    ],
    modelValue: { antigravity: {
      settings: { modelProvider: 'gemini', GEMINI_API_KEY: 'manual-key', GOOGLE_GEMINI_BASE_URL: 'https://cached.example.com' },
      poolItemIds: { GOOGLE_GEMINI_BASE_URL: 'url-pool' },
    } },
    'onUpdate:modelValue': (value) => { host.props.modelValue = value },
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    const mode = (field) => host.find((element) => element.type === 'select' && element.props['aria-label'] === `${field} management mode`)
    assert.deepEqual(mode('API Key').options.map((option) => option.props.value), ['inherit', 'set', 'reference'])
    assert.equal(mode('API Key').props.value, 'set')
    assert.ok(host.find((element) => element.type === 'input' && element.props['aria-label'] === 'API Key'))

    assert.equal(mode('Base URL').props.value, 'reference')
    assert.equal(host.find((element) => element.type === 'select' && element.props['aria-label'] === 'Configuration value').props.value, 'url-pool')
  } finally { host.unmount() }
})

test('connection management switches between references, manual values and unmanaged state', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers })
  const validities = []
  let host
  host = mountVueComponent(component, { props: {
    fixedTool: 'antigravity',
    poolItems: [
      { id: 'first-key', adapter: 'antigravity', field: 'GEMINI_API_KEY', value: 'first-secret' },
      { id: 'second-key', adapter: 'antigravity', field: 'GEMINI_API_KEY', value: 'second-secret' },
    ],
    modelValue: { antigravity: { settings: { modelProvider: 'gemini', GEMINI_API_KEY: 'cached' }, poolItemIds: { GEMINI_API_KEY: 'first-key' } } },
    'onUpdate:modelValue': (value) => { host.props.modelValue = value },
    onValidity: (value) => validities.push(value),
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    const mode = () => host.find((element) => element.type === 'select' && element.props['aria-label'] === 'API Key management mode')
    mode().props.onChange({ target: { value: 'set' } })
    await vue.nextTick()
    assert.equal(host.props.modelValue.antigravity.settings.GEMINI_API_KEY, 'first-secret')
    assert.deepEqual(host.props.modelValue.antigravity.poolItemIds, {})
    assert.equal(host.find((element) => element.type === 'input' && element.props['aria-label'] === 'API Key').props.disabled, false)

    mode().props.onChange({ target: { value: 'inherit' } })
    await vue.nextTick()
    assert.equal(Object.hasOwn(host.props.modelValue.antigravity.settings, 'GEMINI_API_KEY'), false)
    assert.equal(host.find((element) => element.type === 'input' && element.props['aria-label'] === 'API Key').props.disabled, true)

    mode().props.onChange({ target: { value: 'set' } })
    await vue.nextTick()
    assert.equal(validities.at(-1), false)
    const manual = host.find((element) => element.type === 'input' && element.props['aria-label'] === 'API Key')
    manual.props['onUpdate:modelValue']('manual-secret')
    manual.props.onInput()
    await vue.nextTick()
    assert.equal(validities.at(-1), true)
    assert.equal(host.props.modelValue.antigravity.settings.GEMINI_API_KEY, 'manual-secret')

    manual.props['onUpdate:modelValue']('')
    manual.props.onInput()
    await vue.nextTick()
    assert.equal(mode().props.value, 'set')
    assert.equal(validities.at(-1), false)
    assert.equal(host.find((element) => element.type === 'input' && element.props['aria-label'] === 'API Key').props.disabled, false)

    mode().props.onChange({ target: { value: 'inherit' } })
    await vue.nextTick()
    mode().props.onChange({ target: { value: 'reference' } })
    await vue.nextTick()
    assert.equal(validities.at(-1), false)
    const pool = host.find((element) => element.type === 'select' && element.props['aria-label'] === 'Configuration value')
    assert.equal(pool.props.value, '')
    pool.props.onChange({ target: { value: 'second-key' } })
    await vue.nextTick()
    assert.equal(validities.at(-1), true)
    assert.equal(host.props.modelValue.antigravity.settings.GEMINI_API_KEY, 'second-secret')
    assert.deepEqual(host.props.modelValue.antigravity.poolItemIds, { GEMINI_API_KEY: 'second-key' })
  } finally { host.unmount() }
})

test('choosing one auth source resets the conflicting connection management mode', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers })
  const validities = []
  let host
  host = mountVueComponent(component, { props: {
    fixedTool: 'claude',
    poolItems: [{ id: 'api-key', adapter: 'claude', field: 'ANTHROPIC_API_KEY', value: 'referenced-key' }],
    modelValue: {},
    'onUpdate:modelValue': (value) => { host.props.modelValue = value },
    onValidity: (value) => validities.push(value),
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    const mode = (field) => host.find((element) => element.type === 'select' && element.props['aria-label'] === `${field} management mode`)
    mode('Token').props.onChange({ target: { value: 'set' } })
    await vue.nextTick()
    const token = host.find((element) => element.type === 'input' && element.props['aria-label'] === 'Token')
    token.props['onUpdate:modelValue']('manual-token')
    token.props.onInput()
    await vue.nextTick()

    mode('API Key').props.onChange({ target: { value: 'reference' } })
    await vue.nextTick()
    host.find((element) => element.type === 'select' && element.props['aria-label'] === 'Configuration value').props.onChange({ target: { value: 'api-key' } })
    await vue.nextTick()

    assert.equal(mode('Token').props.value, 'inherit')
    assert.equal(validities.at(-1), true)
    assert.deepEqual(host.props.modelValue.claude.settings, { ANTHROPIC_API_KEY: 'referenced-key' })
    assert.deepEqual(host.props.modelValue.claude.poolItemIds, { ANTHROPIC_API_KEY: 'api-key' })
  } finally { host.unmount() }
})

test('client connection fields mask credentials and export an independent launch ENV snapshot', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers, '../../toolConnections.js': connections })
  const environments = []
  let host
  host = mountVueComponent(component, { props: { modelValue: {}, servers: [], fixedTool: 'antigravity', launchEnvEnabled: true,
    'onUpdate:modelValue': (value) => { host.props.modelValue = value }, onConnectionEnv: (value) => environments.push(value),
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    const key = host.find((e) => e.type === 'input' && e.props['aria-label'] === 'API Key')
    assert.ok(key)
    assert.equal(key.props.type, 'password')
    key.props['onUpdate:modelValue']('private-key')
    key.props.onInput()
    await vue.nextTick()
    assert.equal(host.props.modelValue.antigravity.settings.modelProvider, 'gemini')
		assert.equal(host.props.modelValue.antigravity.settings.GEMINI_API_KEY, 'private-key')
    const exportButton = host.find((e) => e.type === 'button' && elementText(e) === 'Use in launch ENV')
    assert.ok(exportButton)
    exportButton.props.onClick()
    await vue.nextTick()
    assert.deepEqual(environments, [{ GEMINI_API_KEY: 'private-key' }])
    assert.ok(!host.visibleText().includes('private-key'))
  } finally { host.unmount() }
})

test('clearing Antigravity provider in form or advanced settings blocks both ENV actions until restored', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers })
  for (const [action, label] of [['useLaunchEnv', 'Use in launch ENV'], ['copyEnvironment', 'Copy launch ENV']]) {
    const environments = []
    let host
    host = mountVueComponent(component, { props: {
		  modelValue: { antigravity: { settings: { modelProvider: 'gemini', GEMINI_API_KEY: 'synthetic-key' } } },
      fixedTool: 'antigravity', launchEnvEnabled: true, connectionActionLabel: action,
      'onUpdate:modelValue': (value) => { host.props.modelValue = value }, onConnectionEnv: (value) => environments.push(value),
    }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
    try {
      for (const edit of [() => host.state.setSettingMode({ key: 'modelProvider', options: ['gemini'] }, 'inherit'), () => { host.state.draft.settingsText = '{}'; host.state.update() }]) {
        edit()
        await vue.nextTick()
        const button = host.find((element) => element.type === 'button' && elementText(element) === label)
        assert.equal(button.props.disabled, true)
        assert.ok(host.find((element) => element.props.role === 'alert' && element.text.includes('Gemini')))
        button.props.onClick()
        assert.equal(environments.length, 0)
        host.state.setSetting('modelProvider', 'gemini')
        await vue.nextTick()
        assert.equal(host.find((element) => element.type === 'button' && elementText(element) === label).props.disabled, false)
      }
      host.find((element) => element.type === 'button' && elementText(element) === label).props.onClick()
      assert.deepEqual(environments, [{ GEMINI_API_KEY: 'synthetic-key' }])
    } finally { host.unmount() }
  }
})

test('tools show MCP choices directly and only edits create configurations while preserving other clients', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers })
  const original = { claude: { settings: { model: 'original' }, mcpServerIds: ['context'] } }
  const updates = []
  let host
  host = mountVueComponent(component, { props: {
    modelValue: structuredClone(original), servers: [{ id: 'context', name: 'Context', command: 'demo', transport: 'stdio' }],
    'onUpdate:modelValue': (value) => { updates.push(JSON.parse(JSON.stringify(value))); host.props.modelValue = value },
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    for (const name of helpers.environmentTools) {
      host.state.tool = name
      await vue.nextTick()
      assert.ok(host.visibleText().includes('Context'), `${name} shows MCP choices immediately`)
      assert.ok(!host.visibleText().includes('Configure '))
    }
    assert.deepEqual(updates, [], 'viewing tools leaves the preset unchanged')
    const choice = host.find((element) => element.type === 'input' && element.props.type === 'checkbox')
    choice.props['onUpdate:modelValue'](['context'])
    choice.props.onChange()
    await vue.nextTick()
    assert.deepEqual(updates.at(-1), { ...original, antigravity: { settings: {}, mcpServerIds: ['context'] } })
    host.state.tool = 'codex'
    await vue.nextTick()
    host.state.tool = 'antigravity'
    await vue.nextTick()
    assert.deepEqual(host.state.draft.mcpServerIds, ['context'])
    const selected = host.find((element) => element.type === 'input' && element.props.type === 'checkbox')
    selected.props['onUpdate:modelValue']([])
    selected.props.onChange()
    await vue.nextTick()
    assert.deepEqual(updates.at(-1).antigravity, { settings: {}, mcpServerIds: [] })
    assert.deepEqual(updates.at(-1).claude, original.claude)
  } finally { host.unmount() }
})

test('invalid Claude settings survive tool switches and keep the whole preset invalid until repaired', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers })
  const validities = []
  let host
  host = mountVueComponent(component, { props: {
    settingFields: builtinSettingFields.map(field => ({ ...field, enabled: true })),
    modelValue: { claude: { settings: { model: 'original' }, mcpServerIds: [] }, codex: { settings: {}, mcpServerIds: [] } }, servers: [],
    'onUpdate:modelValue': (value) => { host.props.modelValue = value }, onValidity: (value) => validities.push(value),
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    host.state.draft.settingsText = '{"model":"intended",'
    host.state.update()
    await vue.nextTick()
    assert.equal(validities.at(-1), false)
    host.state.tool = 'codex'
    await vue.nextTick()
    assert.equal(validities.at(-1), false)
    host.state.tool = 'claude'
    await vue.nextTick()
    assert.equal(host.state.draft.settingsText, '{"model":"intended",')
    host.state.showCredentials = true; await vue.nextTick()
    assert.equal(host.find((element) => element.type === 'textarea').props.value, '{"model":"intended",')
    host.state.draft.settingsText = '{"model":"intended"}'
    host.state.update()
    await vue.nextTick()
    assert.equal(validities.at(-1), true)
    assert.equal(host.props.modelValue.claude.settings.model, 'intended')
  } finally { host.unmount() }
})

// Regression: common settings must expose explicit management state rather than an ambiguous Default value.
test('client field management removes only the selected managed key and preserves false and advanced settings', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers })
  let host
  host = mountVueComponent(component, { props: { fixedTool: 'claude', settingFields: builtinSettingFields.map(field => ({ ...field, enabled: true })), modelValue: { claude: {
		settings: { model: 'saved-model', alwaysThinkingEnabled: false, permissions: { allow: ['Read'] }, ANTHROPIC_AUTH_TOKEN: 'synthetic-token' },
		mcpServerIds: ['context'],
  } }, 'onUpdate:modelValue': (next) => { host.props.modelValue = next } },
    i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }),
  })
  try {
    const mode = (field) => host.find(e => e.type === 'select' && e.props['aria-label'] === `${field} management mode`)
    assert.ok(mode('Model'), 'a separate management control is accessible')
    assert.equal(mode('Thinking').props.value, 'set', 'false is an explicit managed value')
    assert.deepEqual(mode('Model').options.map(option => option.props.value), ['inherit', 'set'], 'native deletion is not offered')
    mode('Model').props.onChange({ target: { value: 'inherit' } })
    await vue.nextTick()
    assert.equal(Object.hasOwn(host.props.modelValue.claude.settings, 'model'), false)
    assert.deepEqual(host.props.modelValue.claude.settings.permissions, { allow: ['Read'] })
    assert.equal(host.props.modelValue.claude.settings.alwaysThinkingEnabled, false)
    assert.deepEqual(host.props.modelValue.claude.mcpServerIds, ['context'])
		assert.equal(host.props.modelValue.claude.settings.ANTHROPIC_AUTH_TOKEN, 'synthetic-token')
    const value = host.find(e => e.type === 'input' && e.props['aria-label'] === 'Model value')
    assert.equal(value.props.readonly, true)
    assert.match(host.visibleText(), /native values unchanged/)
    mode('Model').props.onChange({ target: { value: 'set' } })
    await vue.nextTick()
    assert.equal(host.props.modelValue.claude.settings.model, 'saved-model', 'switching modes retains the last edited value')
    const editable = host.find(e => e.type === 'input' && e.props['aria-label'] === 'Model value')
    editable.props.onInput({ target: { value: '' } })
    await vue.nextTick()
    assert.equal(mode('Model').props.value, 'set', 'empty editing must not silently switch management mode')
    assert.equal(host.props.modelValue.claude.settings.model, '')
    host.state.setSetting('model', 'previous-source-value')
    await vue.nextTick()
    mode('Model').props.onChange({ target: { value: 'inherit' } })
    await vue.nextTick()
    host.props.modelValue = { claude: { settings: {} } }
    await vue.nextTick()
    mode('Model').props.onChange({ target: { value: 'set' } })
    await vue.nextTick()
    assert.equal(host.props.modelValue.claude.settings.model, '', 'another source must not restore a previous source’s cached value')
  } finally { host.unmount() }
})

test('custom native editors use typed values, retain configured disabled fields and detach only the edited exact reference', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers })
  let host
  host = mountVueComponent(component, { props: {
    fixedTool: 'codex', settingFields: [
      { adapter: 'codex', key: 'features.fast', type: 'boolean', custom: true, enabled: false },
      { adapter: 'codex', key: 'limits.tokens', type: 'number', custom: true, enabled: true },
      { adapter: 'codex', key: 'private.options', type: 'json', custom: true, sensitive: true, enabled: true },
      { adapter: 'codex', key: 'hidden.field', type: 'string', custom: true, enabled: false },
    ],
    poolItems: [{ id: 'fast', adapter: 'codex', field: 'features.fast', value: 'false' }],
    modelValue: { codex: { poolItemIds: { 'features.fast': 'fast' }, settings: { 'features.fast': true, 'private.options': { syntheticSecret: 'hidden' } } } },
    'onUpdate:modelValue': (value) => { host.props.modelValue = value },
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    assert.equal(JSON.parse(host.state.draft.settingsText)['features.fast'], false)
    assert.ok(host.find(e => e.type === 'select' && e.props['aria-label'] === 'features.fast value'))
    assert.equal(host.find(e => e.props['aria-label'] === 'hidden.field management mode'), undefined)
    assert.equal(host.find(e => e.type === 'input' && e.props['aria-label'] === 'private.options value').props.type, 'password')
    host.state.setSettingMode({ key: 'limits.tokens', type: 'number' }, 'set')
    host.state.setTypedSetting({ key: 'limits.tokens', type: 'number' }, '120')
    await vue.nextTick()
    assert.equal(host.props.modelValue.codex.settings['limits.tokens'], 120)
    assert.equal(host.props.modelValue.codex.poolItemIds['features.fast'], 'fast')
    host.state.setSetting('features.fast', true)
    await vue.nextTick()
    assert.deepEqual(host.props.modelValue.codex.poolItemIds, {})
    host.state.setTypedSetting({ key: 'private.options', type: 'json' }, '{invalid')
    await vue.nextTick()
    assert.equal(host.state.error, true)
  } finally { host.unmount() }
})

test('sensitive native settings require explicit reveal in advanced editing and reset reveal on source replacement', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers })
  let host
  host = mountVueComponent(component, { props: { fixedTool: 'codex', settingFields: [
    { adapter: 'codex', key: 'private.options', type: 'json', enabled: true, sensitive: true, custom: true },
    { adapter: 'codex', key: 'private.enabled', type: 'boolean', enabled: true, sensitive: true, custom: true },
  ], modelValue: { codex: { settings: { 'private.options': { synthetic: 'secret' }, 'private.enabled': true }, connection: { baseUrl: 'https://synthetic.example' } } }, 'onUpdate:modelValue': (value) => { host.props.modelValue = value } }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    assert.ok(!host.find(e => e.type === 'textarea'), 'opening Advanced must not expose sensitive native values')
    assert.equal(host.find(e => e.type === 'input' && e.props['aria-label'] === 'Base URL').props.type, 'password')
    host.state.setTypedSetting({ key: 'private.enabled', type: 'boolean' }, 'false'); await vue.nextTick()
    assert.equal(host.props.modelValue.codex.settings['private.enabled'], false)
    host.state.setTypedSetting({ key: 'private.enabled', type: 'boolean' }, 'bad'); await vue.nextTick()
    assert.equal(host.state.error, true)
    assert.equal(host.props.modelValue.codex.settings['private.enabled'], false)
    host.state.setTypedSetting({ key: 'private.enabled', type: 'boolean' }, 'true'); await vue.nextTick()
    host.state.showCredentials = true; await vue.nextTick()
    assert.ok(host.find(e => e.type === 'textarea'))
    host.state.setSetting('private.enabled', false); await vue.nextTick()
    assert.equal(host.state.showCredentials, true, 'own edit echo keeps the active reveal')
    host.props.modelValue = { codex: { settings: { 'private.options': { synthetic: 'other' }, 'private.enabled': true } } }; await vue.nextTick()
    assert.equal(host.state.showCredentials, false)
    assert.ok(!host.find(e => e.type === 'textarea'))
  } finally { host.unmount() }
})

test('direct custom numeric edits retain unsafe drafts and never publish rounded values', async () => {
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolPresetEditor.vue', import.meta.url), 'utf8'), { '../ui/AppButton.vue': AppButton, vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers })
  let host
  host = mountVueComponent(component, { props: { fixedTool: 'claude', modelValue: { claude: { settings: { 'custom.limit': 100 } } }, settingFields: [{ adapter: 'claude', key: 'custom.limit', type: 'number', custom: true, enabled: true }], 'onUpdate:modelValue': value => { host.props.modelValue = value } }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }) })
  try {
    for (const [type, text] of [['number', '9007199254740993'], ['json', '{"limit":9007199254740993}'], ['number', '1e-400'], ['json', '{"limit":1e-400}'], ['number', '0.100000000000000005']]) {
      host.state.setTypedSetting({ key: 'custom.limit', type }, text); await vue.nextTick()
      assert.equal(host.state.error, true)
      assert.equal(host.props.modelValue.claude.settings['custom.limit'], 100)
      assert.equal(host.state.settingText({ key: 'custom.limit', type }), text)
    }
  } finally { host.unmount() }
})
