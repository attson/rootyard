import assert from 'node:assert/strict'
import test from 'node:test'
import { applyPoolItemsToPreset, poolItemUsage, normalizeEnvironmentDocument } from './projectEnvironmentUi.js'

test('pool selection writes typed tool snapshots and exact references without mutating the preset', () => {
  const original = { tools: { claude: { settings: { language: 'zh' }, mcpServerIds: ['context'] } } }
  const items = [
    { id: 'thinking', adapter: 'claude', field: 'alwaysThinkingEnabled', value: 'false' },
    { id: 'env', adapter: 'claude', field: 'env', value: '{"KEY":"private"}' },
    { id: 'key', adapter: 'codex', field: 'OPENAI_API_KEY', value: 'secret' },
    { id: 'model', adapter: 'antigravity', field: 'model', value: 'gemini-3' },
  ]
  const { preset } = applyPoolItemsToPreset(original, items)
  assert.deepEqual(preset.tools.claude, { settings: { language: 'zh', alwaysThinkingEnabled: false, env: { KEY: 'private' } }, mcpServerIds: ['context'], poolItemIds: { alwaysThinkingEnabled: 'thinking', env: 'env' } })
  assert.deepEqual(preset.tools.codex.settings, { OPENAI_API_KEY: 'secret' })
  assert.deepEqual(preset.tools.codex.poolItemIds, { OPENAI_API_KEY: 'key' })
  assert.equal(preset.tools.antigravity.settings.model, 'gemini-3')
  assert.deepEqual(original, { tools: { claude: { settings: { language: 'zh' }, mcpServerIds: ['context'] } } })
})

test('tool references require replacement confirmation', () => {
  const original = { tools: { claude: { settings: { model: 'old' }, poolItemIds: { model: 'old-id' } } } }
  const item = { id: 'new-id', adapter: 'claude', field: 'model', value: 'new' }
  const pending = applyPoolItemsToPreset(original, [item])
  assert.equal(pending.conflicts.length, 1)
  assert.equal(pending.preset.tools.claude.poolItemIds.model, 'old-id')
  assert.equal(applyPoolItemsToPreset(original, [item], true).preset.tools.claude.poolItemIds.model, 'new-id')
})

test('tool usage honors whole-client overrides and direct rule/default/target references', () => {
  const doc = normalizeEnvironmentDocument({ config: {
    resources: { settings: [{ id: 'model', adapter: 'claude', field: 'model', value: 'sonnet' }] },
    presets: [{ id: 'preset', name: 'Preset', tools: { claude: { settings: { model: 'sonnet' }, poolItemIds: { model: 'model' } } } }],
    defaults: { presetId: 'preset', tools: { claude: { mcpServerIds: [] } } },
    rules: [
      { id: 'inherited', presetId: 'preset' },
      { id: 'overridden', presetId: 'preset', tools: { claude: { settings: { language: 'en' } } } },
      { id: 'direct', tools: { claude: { poolItemIds: { model: 'model' } } } },
    ],
    targets: [{ id: 'target', tools: { claude: { poolItemIds: { model: 'model' } } } }],
  } })
  const usage = poolItemUsage(doc, 'model')
  assert.equal(usage.defaults, false)
  assert.deepEqual(usage.rules.map((rule) => rule.id), ['inherited', 'direct'])
  assert.deepEqual(usage.targets.map((target) => target.id), ['target'])
  assert.equal(usage.directReferences, 2)
  assert.equal(usage.total, 4)
})

test('API key and token pool selections conflict and confirmed switches detach the prior auth reference', () => {
  const apiKey = { id: 'api', adapter: 'claude', field: 'env.ANTHROPIC_API_KEY', value: 'key' }
  const token = { id: 'token', adapter: 'claude', field: 'ANTHROPIC_AUTH_TOKEN', value: 'token' }
  const duplicate = applyPoolItemsToPreset({}, [apiKey, token], true)
  assert.equal(duplicate.conflicts.length, 1)
  assert.equal(duplicate.preset.tools?.claude, undefined)
  const preset = { tools: { claude: { settings: { ANTHROPIC_API_KEY: 'old', ANTHROPIC_BASE_URL: 'https://example.com' }, poolItemIds: { ANTHROPIC_API_KEY: 'old', ANTHROPIC_BASE_URL: 'url' } } } }
  assert.equal(applyPoolItemsToPreset(preset, [token]).conflicts.length, 1)
  const switched = applyPoolItemsToPreset(preset, [token], true).preset.tools.claude
  assert.deepEqual(switched.settings, { ANTHROPIC_BASE_URL: 'https://example.com', ANTHROPIC_AUTH_TOKEN: 'token' })
  assert.deepEqual(switched.poolItemIds, { ANTHROPIC_BASE_URL: 'url', ANTHROPIC_AUTH_TOKEN: 'token' })
})

test('pool display masks structured and connection values while retaining ordinary model and boolean text', async () => {
  const { poolDisplayValue, poolToolValue, validToolPoolValue } = await import('./toolPoolUi.js')
  for (const [adapter, field] of [['codex', 'OPENAI_API_KEY'], ['claude', 'env.ANTHROPIC_AUTH_TOKEN'], ['antigravity', 'GOOGLE_GEMINI_BASE_URL'], ['claude', 'env'], ['claude', 'permissions'], ['claude', 'hooks']]) {
    const item = { adapter, field, value: 'private' }
    assert.equal(poolDisplayValue(item), '••••')
    assert.equal(poolDisplayValue(item, true), 'private')
  }
  assert.equal(poolDisplayValue({ field: 'model', value: 'sonnet' }), 'sonnet')
  assert.equal(poolDisplayValue({ field: 'notifications', value: 'false' }), 'false')
  assert.equal(poolToolValue('model', '"literal-quoted-model"'), '"literal-quoted-model"')
  assert.equal(validToolPoolValue({ field: 'notifications', value: '"false"' }), false)
  assert.equal(validToolPoolValue({ field: 'env', value: '[]' }), false)
})

test('preset resource counts include tool setting and connection fields once beside legacy fields', async () => {
  const { presetResourceCounts } = await import('./projectEnvironmentUi.js')
  assert.deepEqual(presetResourceCounts({ git: { 'user.name': { mode: 'set' } }, tools: {
    claude: { settings: { model: 'sonnet', env: { PRIVATE: 'secret' }, ANTHROPIC_API_KEY: 'secret' }, poolItemIds: { model: 'model', env: 'env', ANTHROPIC_API_KEY: 'key', language: 'language' } },
    codex: { settings: { OPENAI_BASE_URL: 'https://example.com' } },
  } }), { settings: 6, skills: 0 })
})

test('tool pool selections require confirmation before replacing manual setting or connection values', () => {
  const preset = { tools: { claude: { settings: { model: 'manual-model', alwaysThinkingEnabled: false, ANTHROPIC_API_KEY: 'manual-secret' } } } }
  for (const item of [
    { id: 'model', adapter: 'claude', field: 'model', value: 'pool-model' },
    { id: 'thinking', adapter: 'claude', field: 'alwaysThinkingEnabled', value: 'true' },
    { id: 'token', adapter: 'claude', field: 'ANTHROPIC_AUTH_TOKEN', value: 'pool-token' },
  ]) {
    const pending = applyPoolItemsToPreset(preset, [item])
    assert.equal(pending.conflicts.length, 1)
    assert.ok(Object.hasOwn(pending.conflicts[0], 'currentValue'))
    assert.equal(pending.conflicts[0].currentPoolItemId, undefined)
    assert.deepEqual(pending.preset.tools, preset.tools)
    const confirmed = applyPoolItemsToPreset(preset, [item], true)
    assert.equal(confirmed.preset.tools.claude.poolItemIds[item.field],item.id)
  }
})

test('Antigravity pool fields preserve native empty string values without allowing blank credentials or Claude models', async () => {
  const { validToolPoolValue } = await import('./toolPoolUi.js')
  for (const field of ['model', 'modelProvider', 'agentMode']) {
    assert.equal(validToolPoolValue({ adapter: 'antigravity', field, value: '' }), true, field)
    const { preset } = applyPoolItemsToPreset({}, [{ id: `empty-${field}`, adapter: 'antigravity', field, value: '' }])
    assert.equal(preset.tools.antigravity.settings[field], '')
    assert.equal(preset.tools.antigravity.poolItemIds[field], `empty-${field}`)
  }
  for (const item of [
    { adapter: 'claude', field: 'model', value: '' },
    { adapter: 'codex', field: 'model', value: '' },
    { adapter: 'antigravity', field: 'GEMINI_API_KEY', value: '' },
    { adapter: 'antigravity', field: 'verbosity', value: '' },
    { adapter: 'antigravity', field: 'modelProvider', value: '   ' },
  ]) assert.equal(validToolPoolValue(item), false)
})

test('custom native keys preserve typed snapshots and exact refs while Git stays FieldIntent based', () => {
  const fields = [
    { adapter: 'git', key: 'core.autocrlf', type: 'boolean', enabled: true, custom: true },
    { adapter: 'codex', key: 'features.fast', type: 'boolean', enabled: true, custom: true },
    { adapter: 'claude', key: 'limits.tokens', type: 'number', enabled: true, custom: true },
  ]
  const items = fields.map((field, index) => ({ id: `custom-${index}`, adapter: field.adapter, field: field.key, value: index === 2 ? '120' : 'false' }))
  const result = applyPoolItemsToPreset({}, items, false, fields).preset
  assert.deepEqual(result.git['core.autocrlf'], { mode: 'set', poolItemId: 'custom-0' })
  assert.deepEqual(result.tools.codex.settings, { 'features.fast': false })
  assert.deepEqual(result.tools.codex.poolItemIds, { 'features.fast': 'custom-1' })
  assert.equal(result.tools.claude.settings['limits.tokens'], 120)
  const doc = normalizeEnvironmentDocument({ config: { settingFields: fields, resources: { settings: items }, presets: [{ ...result, id: 'custom' }] } })
  assert.deepEqual(doc.config.settingFields, fields)
  assert.equal(poolItemUsage(doc, 'custom-1').presets.length, 1)
})

test('custom sensitivity masks values and managed pool scope retains an all-fields escape hatch', async () => {
  const { poolDisplayValue } = await import('./toolPoolUi.js')
  const { filterPoolEntries } = await import('./projectEnvironmentUi.js')
  const fields = [{ adapter: 'git', key: 'http.extraHeader', type: 'string', custom: true, sensitive: true, enabled: false }]
  const item = { id: 'secret', adapter: 'git', field: 'http.extraHeader', value: 'synthetic-private' }
  assert.equal(poolDisplayValue(item, false, fields), '••••')
  const doc = { config: { settingFields: fields, resources: { settings: [item] } } }
  assert.equal(filterPoolEntries(doc, { scope: 'managed' }).length, 0)
  assert.equal(filterPoolEntries(doc, { scope: 'all' }).length, 1)
})
