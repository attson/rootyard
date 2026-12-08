import assert from 'node:assert/strict'
import test from 'node:test'
import { toolConnectionEnvironment, mergeToolConnectionEnvironment, redactToolContent, validateToolConnection } from './toolConnections.js'
import { toolDraft, toolConfigurationFromDraft } from './toolPresetUi.js'

test('connection credentials round-trip independently and export each client’s documented launch variables', () => {
  const configuration = { settings: { permissions: { allow: ['Read'] }, OPENAI_API_KEY: 'private-key', OPENAI_BASE_URL: 'https://api.example.test/v1' }, mcpServerIds: ['one'] }
  const draft = toolDraft(configuration, null, undefined, 'codex')
  draft.connection.apiKey = 'edited-key'
  assert.equal(configuration.settings.OPENAI_API_KEY, 'private-key')
  assert.deepEqual(toolConfigurationFromDraft(draft), { ...configuration, settings: { ...configuration.settings, OPENAI_API_KEY: 'edited-key' } })
  assert.deepEqual(toolConnectionEnvironment('codex', { apiKey: configuration.settings.OPENAI_API_KEY, baseUrl: configuration.settings.OPENAI_BASE_URL }), { OPENAI_API_KEY: 'private-key', OPENAI_BASE_URL: 'https://api.example.test/v1' })
  assert.deepEqual(toolConnectionEnvironment('claude', { token: 'private-token', baseUrl: 'http://localhost:9000' }), { ANTHROPIC_AUTH_TOKEN: 'private-token', ANTHROPIC_BASE_URL: 'http://localhost:9000' })
  assert.deepEqual(toolConnectionEnvironment('antigravity', { apiKey: configuration.settings.OPENAI_API_KEY, baseUrl: configuration.settings.OPENAI_BASE_URL }, { modelProvider: 'gemini' }), { GEMINI_API_KEY: 'private-key', GOOGLE_GEMINI_BASE_URL: 'https://api.example.test/v1' })
  assert.throws(() => toolConnectionEnvironment('antigravity', { token: 'oauth-token' }), /unsupportedToken/)
})

test('Antigravity API key export requires the current Gemini provider', () => {
  for (const settings of [undefined, {}, { modelProvider: '' }, { modelProvider: 'other' }]) {
    assert.throws(() => toolConnectionEnvironment('antigravity', { apiKey: 'synthetic-key' }, settings), /geminiProvider/)
  }
  assert.deepEqual(toolConnectionEnvironment('antigravity', { baseUrl: 'https://example.test' }), { GOOGLE_GEMINI_BASE_URL: 'https://example.test' })
})

test('native JSON previews hide custom headers, environment values and URL userinfo without changing the source', () => {
  const secret = 'synthetic-review-secret'
  const original = JSON.stringify({ model: 'sample-model', headers: { Cookie: `session=${secret}`, 'X-Custom-Auth': secret }, env: { CUSTOM_SESSION: secret }, apiKeys: [secret], url: `https://user:${secret}@example.test/mcp?userToken=${secret}` })
  const redacted = redactToolContent(original)
  assert.ok(!redacted.includes(secret))
  assert.ok(redacted.includes('sample-model'))
  assert.ok(original.includes(secret))
})

test('TOML and malformed native content stay hidden until explicit reveal, including multiline and inline secrets', () => {
  const secret = 'synthetic-review-secret'
  for (const content of [`bearer_token = """\n${secret}\n"""`, `http_headers = { Authorization = "Bearer ${secret}" }`, `{ "env": { "SESSION": "${secret}"`]) {
    const redacted = redactToolContent(content, '•••• Use Show credentials to inspect this file.')
    assert.equal(redacted, '•••• Use Show credentials to inspect this file.')
    assert.ok(!redacted.includes(secret))
  }
  assert.equal(redactToolContent(''), '')
})

test('invalid or ambiguous credentials cannot be saved or exported', () => {
  for (const connection of [{ apiKey: 'key', token: 'token' }, { token: 'bad\nheader' }, { baseUrl: 'file:///tmp/local' }, { baseUrl: 'https://user:secret@example.test' }]) {
    assert.throws(() => validateToolConnection(connection), /connection/)
  }
})

test('using a connection snapshot removes the same client’s old auth mode and retains unrelated environment', () => {
  const before = { APP_ENV: 'test', ANTHROPIC_API_KEY: 'old', ANTHROPIC_BASE_URL: 'https://old.test', OPENAI_API_KEY: 'codex' }
  const next = mergeToolConnectionEnvironment(before, { ANTHROPIC_AUTH_TOKEN: 'new' })
  assert.deepEqual(next, { APP_ENV: 'test', OPENAI_API_KEY: 'codex', ANTHROPIC_AUTH_TOKEN: 'new' })
  assert.equal(before.ANTHROPIC_API_KEY, 'old')
})

test('native previews hide credentials in JSON, TOML and credential-bearing URLs', () => {
  for (const content of ['{"env":{"ANTHROPIC_API_KEY":"private-key"},"model":"sonnet"}', 'experimental_bearer_token = "private-key"\nmodel = "gpt-6"', '{"url":"http://localhost/mcp?userToken=private-key"}']) {
    const redacted = redactToolContent(content)
    assert.ok(!redacted.includes('private-key'))
    assert.ok(redacted.includes('••••'))
  }
})

test('native previews respect registered sensitive paths and structured defaults', () => {
  const raw = JSON.stringify({ custom: { note: 'synthetic-private-note', public: 'visible' }, hooks: { Stop: ['private-hook'] }, permissions: { allow: ['private-rule'] } })
  const displayed = redactToolContent(raw, 'hidden', ['custom.note'])
  for (const secret of ['synthetic-private-note', 'private-hook', 'private-rule']) assert.ok(!displayed.includes(secret))
  assert.ok(displayed.includes('visible'))
  assert.ok(raw.includes('synthetic-private-note'))
})
