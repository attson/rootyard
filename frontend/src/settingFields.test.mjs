import test from 'node:test'
import assert from 'node:assert/strict'
import { effectiveSettingFields, visibleSettingFields, isCustomSettingKeyValid } from './settingFields.js'

test('field defaults select Git identity and AI connections while preserving explicit choices', () => {
  const defaults = effectiveSettingFields()
  assert.deepEqual(defaults.filter(field => field.enabled).map(field => `${field.adapter}:${field.key}`).sort(), [
    'git:user.name', 'git:user.email',
    'codex:OPENAI_API_KEY', 'codex:OPENAI_BASE_URL', 'codex:auth.OPENAI_API_KEY', 'codex:config.base_url', 'codex:config.experimental_bearer_token',
    'claude:ANTHROPIC_API_KEY', 'claude:ANTHROPIC_AUTH_TOKEN', 'claude:ANTHROPIC_BASE_URL', 'claude:env.ANTHROPIC_API_KEY', 'claude:env.ANTHROPIC_AUTH_TOKEN', 'claude:env.ANTHROPIC_BASE_URL',
    'antigravity:GEMINI_API_KEY', 'antigravity:GOOGLE_GEMINI_BASE_URL', 'antigravity:env.GEMINI_API_KEY', 'antigravity:env.GOOGLE_GEMINI_BASE_URL',
  ].sort())
  assert.ok(defaults.some(field => field.adapter === 'codex' && field.key === 'model' && !field.enabled))
  const optedIn = defaults.map(field => field.adapter === 'codex' && field.key === 'model' ? { ...field, enabled: true } : field)
  assert.equal(visibleSettingFields(optedIn, 'codex').some(field => field.key === 'model'), true)
})

test('partial registry preserves saved selection and configured disabled rows', () => {
  const fields = [{ adapter: 'git', key: 'user.name', type: 'string', enabled: false, sensitive: false, custom: false }]
  assert.ok(effectiveSettingFields(fields).find(field => field.key === 'user.email').enabled)
  assert.equal(visibleSettingFields(fields, 'git').some(field => field.key === 'user.name'), false)
  assert.equal(visibleSettingFields(fields, 'git', { 'user.name': { mode: 'set' } }).some(field => field.key === 'user.name'), true)
})
test('native key rules reserve tool metadata and reject ambiguous aliases and object paths', () => {
  for (const key of ['connection.key', 'mcpServers.custom', 'model.child', '__proto__.value', 'features.constructor']) assert.equal(isCustomSettingKeyValid('codex', key), false, key)
  assert.equal(isCustomSettingKeyValid('codex', 'features.fast'), true)
  assert.equal(isCustomSettingKeyValid('codex', 'model_providers.custom'), true)
  assert.equal(isCustomSettingKeyValid('git', 'USER.Name'), false)
  assert.equal(isCustomSettingKeyValid('git', 'connection.foo'), true)
  assert.equal(isCustomSettingKeyValid('git', 'core.some_key'), false)
  assert.equal(isCustomSettingKeyValid('git', 'remote.123.url'), true)
  const fields = [{ adapter: 'git', key: 'remote.origin.url', custom: true }]
  assert.equal(isCustomSettingKeyValid('git', 'Remote.origin.URL', fields), false)
  assert.equal(isCustomSettingKeyValid('git', 'remote.Origin.url', fields), true)
})

test('inline Git custom fields allow literal empty strings and validate typed drafts before save', async () => {
  const { validateDefaultsDraft, validateRuleDraft } = await import('./projectEnvironmentUi.js')
  const fields = [{ adapter: 'git', key: 'core.custom', type: 'string', enabled: true, custom: true }, { adapter: 'git', key: 'core.limit', type: 'number', enabled: true, custom: true }]
  const draft = { name: 'Rule', path: '/synthetic', git: { 'core.custom': { mode: 'set', value: '' } } }
  assert.equal(validateDefaultsDraft(draft, fields).valid, true)
  assert.equal(validateRuleDraft(draft, fields).valid, true)
  draft.git['core.limit'] = { mode: 'set', value: 'invalid' }
  assert.equal(validateRuleDraft(draft, fields).valid, false)
})
