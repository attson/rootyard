import assert from 'node:assert/strict'
import test from 'node:test'
import { mcpDraft, mcpServerFromDraft, mcpPresetReferences, toolDraft, toolConfigurationFromDraft, parseTypedSettingValue } from './toolPresetUi.js'
import { normalizeEnvironmentDocument } from './projectEnvironmentUi.js'

test('typed number and JSON drafts reject decimal rounding and underflow before saving', () => {
  for (const text of ['1e-400', '-1e-400', '0.100000000000000005', '1.234567890123456789']) {
    assert.throws(() => parseTypedSettingValue({ type: 'number' }, text), /number/)
    assert.throws(() => parseTypedSettingValue({ type: 'json' }, `{"threshold":[${text}]}`), /number/)
  }
  for (const text of ['0.1', '1.25e-7', '120.00', '-0', '5e-324']) {
    assert.equal(parseTypedSettingValue({ type: 'number' }, text), JSON.parse(text))
  }
  assert.deepEqual(parseTypedSettingValue({ type: 'json' }, '{"1e-400":"1e-400", "escaped":"\\\"1e-400", "value":0.1}'), { '1e-400': '1e-400', escaped: '"1e-400', value: 0.1 })
})

test('MCP table counts a preset once when several clients reference the same resource', () => {
  const preset = { id: 'work', name: 'Work', tools: { codex: { mcpServerIds: ['context'] }, claude: { mcpServerIds: ['context'] } } }
  const document = { config: { presets: [preset, { id: 'other', tools: { claude: { mcpServerIds: ['other'] } } }] } }
  assert.deepEqual(mcpPresetReferences(document, 'context'), [preset])
  assert.deepEqual(mcpPresetReferences(document, 'missing'), [])
  assert.deepEqual(mcpPresetReferences({}, 'context'), [])
})

test('MCP arguments preserve spaces inside an argument and env supports empty/equals values', () => {
  const draft = { ...mcpDraft(), name: 'local', command: 'node', argsText: '["path with spaces/server.js", "--port", "3100"]', envText: 'TOKEN=a=b\nEMPTY=', transport: 'stdio' }
  assert.deepEqual(mcpServerFromDraft(draft), {
    id: '', name: 'local', description: '', transport: 'stdio', command: 'node',
    args: ['path with spaces/server.js', '--port', '3100'], env: { TOKEN: 'a=b', EMPTY: '' }, url: '', headers: {},
  })
})

test('editing imported MCP metadata round-trips empty and newline arguments without changing execution', () => {
  const server = { id: 'one', name: 'one', transport: 'stdio', command: 'node', args: ['--token', '', 'line1\nline2', ' spaced '], env: {}, url: '', headers: {}, description: 'before' }
  const draft = mcpDraft(server)
  draft.description = 'after'
  assert.deepEqual(mcpServerFromDraft(draft), { ...server, description: 'after' })
  for (const argsText of ['[1]', '{}', '"word"', 'broken']) assert.throws(() => mcpServerFromDraft({ ...draft, argsText }), /arguments/)
})

test('HTTP resources exclude stale command arguments and require http URLs', () => {
  const draft = { ...mcpDraft(), name: 'remote', transport: 'http', url: 'https://example.test/mcp', command: 'old', argsText: 'old', headersText: 'Authorization=Bearer test' }
  const server = mcpServerFromDraft(draft)
  assert.equal(server.command, '')
  assert.deepEqual(server.args, [])
  assert.deepEqual(server.headers, { Authorization: 'Bearer test' })
  assert.throws(() => mcpServerFromDraft({ ...draft, url: 'file:///tmp/mcp' }), /url/)
})

test('MCP drafts reject malformed input instead of silently dropping env lines', () => {
  const draft = { ...mcpDraft(), name: 'local', command: 'node' }
  assert.throws(() => mcpServerFromDraft({ ...draft, envText: 'TOKEN' }), /map/)
  assert.throws(() => mcpServerFromDraft({ ...draft, envText: 'BAD-NAME=x' }), /map/)
  assert.throws(() => mcpServerFromDraft({ ...draft, envText: 'TOKEN=first\nTOKEN=second' }), /map/)
})

test('tool preset selections and nested settings are snapshots and reject non-object settings', () => {
  const configuration = { settings: { env: { ENDPOINT: 'one' } }, mcpServerIds: ['mcp_one'] }
  const draft = toolDraft(configuration)
  draft.mcpServerIds.push('mcp_two')
  assert.deepEqual(configuration.mcpServerIds, ['mcp_one'])
  assert.deepEqual(toolConfigurationFromDraft(draft), { settings: { env: { ENDPOINT: 'one' } }, mcpServerIds: ['mcp_one', 'mcp_two'] })
  for (const settingsText of ['null', '[]', '"hello"', '{']) {
    assert.throws(() => toolConfigurationFromDraft({ ...draft, settingsText }), /settings/)
  }
})

test('document normalization preserves new resources and preset tool data without aliasing', () => {
  const raw = { revision: 'r1', config: { resources: { mcpServers: [{ id: 'mcp_one', name: 'one', transport: 'stdio', command: 'node', args: ['server.js'] }] }, launchEnvPresets: [{ id: 'env_one', name: 'Dev', env: { PORT: '3000' } }], presets: [{ id: 'preset_one', name: 'Dev', tools: { claude: { settings: { model: 'sonnet' }, mcpServerIds: ['mcp_one'] } } }] } }
  const normalized = normalizeEnvironmentDocument(raw)
  assert.equal(normalized.config.resources.mcpServers[0].command, 'node')
  assert.equal(normalized.config.launchEnvPresets[0].env.PORT, '3000')
  assert.equal(normalized.config.presets[0].tools.claude.settings.model, 'sonnet')
  normalized.config.presets[0].tools.claude.mcpServerIds.push('other')
  assert.deepEqual(raw.config.presets[0].tools.claude.mcpServerIds, ['mcp_one'])
})

test('tool drafts resolve exact pool references and keep reference metadata independent', () => {
  const configuration = { settings: { model: 'old', alwaysThinkingEnabled: true }, mcpServerIds: ['mcp'], poolItemIds: { model: 'model', alwaysThinkingEnabled: 'thinking', ANTHROPIC_AUTH_TOKEN: 'auth' } }
  const pool = [{ id: 'model', adapter: 'claude', field: 'model', value: 'pool-model' }, { id: 'thinking', adapter: 'claude', field: 'alwaysThinkingEnabled', value: 'false' }, { id: 'auth', adapter: 'claude', field: 'ANTHROPIC_AUTH_TOKEN', value: 'synthetic-token' }]
  const draft = toolDraft(configuration, pool, undefined, 'claude')
  assert.deepEqual(JSON.parse(draft.settingsText), { model: 'pool-model', alwaysThinkingEnabled: false })
  assert.equal(draft.connection.token, 'synthetic-token')
  assert.deepEqual(toolConfigurationFromDraft(draft).poolItemIds, configuration.poolItemIds)
  delete draft.poolItemIds.model
  assert.equal(configuration.poolItemIds.model, 'model')
  assert.throws(() => toolConfigurationFromDraft(toolDraft(configuration, [])), /poolReference/)
})
