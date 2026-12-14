import test from 'node:test'
import * as resourceUi from './projectEnvironmentUi.js'
import assert from 'node:assert/strict'
import {
  environmentCodexKeys,
  normalizeEnvironmentDocument,
  repositoryStatus,
  environmentSummary,
  toggleRepositorySelection,
  selectableRepositoryIDs,
  fieldRows,
  editFieldMode,
  editFieldValue,
  presetUsage,
  validatePresetDraft,
  validateDefaultsDraft,
  validateRuleDraft,
  isEnvironmentStaleError,
  filterEnvironmentRepositories,
  selectAllRepositories,
  dedupedTargetCount,
  planChangeCount,
  summarizeApplyResults,
  stalePlanTargetIDs,
  sharedTargetConflict,
  codexFieldRows,
  codexModelSuggestions,
  dangerousCodexCombination,
  mergeCodexFields,
  adapterChangeCounts,
  plansHaveIssueCode,
  repositoryBlockers,
  poolIdentity,
  poolItemUsage,
  filterPoolEntries,
  poolSelectionConflicts,
  applyPoolItemsToPreset,
  poolItemsForField,
} from './projectEnvironmentUi.js'

test('rule inherited fields expand pool references and apply defaults, selected preset, then explicit overrides', () => {
  const document = normalizeEnvironmentDocument({ config: {
    resources: { settings: [
      { id: 'name', adapter: 'git', field: 'user.name', value: 'Company' },
      { id: 'model', adapter: 'codex', field: 'model', value: 'company-model' },
    ] },
    presets: [{ id: 'work', name: 'Work', git: { 'user.name': { mode: 'set', poolItemId: 'name' } }, codex: { model: { mode: 'set', poolItemId: 'model' } } }],
    defaults: { git: { 'user.email': { mode: 'set', value: 'default@example.com' } } },
  } })
  const draft = { presetId: 'work', git: { 'user.name': { mode: 'set', value: 'Override' } }, codex: {} }
  const inherited = resourceUi.ruleInheritedFields(document, draft, false)
  assert.equal(inherited.git['user.name'].intent.value, 'Company')
  assert.deepEqual(inherited.git['user.name'].source, { kind: 'preset', name: 'Work', id: 'work' })
  assert.equal(inherited.git['user.email'].intent.value, 'default@example.com')
  assert.equal(inherited.codex.model.intent.value, 'company-model')
  assert.deepEqual(draft.git, { 'user.name': { mode: 'set', value: 'Override' } }, 'displaying inherited values must never copy them into overrides')
  assert.deepEqual(resourceUi.ruleInheritedFields(document, { presetId: '' }, true), { git: {}, codex: {} })
  assert.equal(resourceUi.ruleInheritedFields(document, { presetId: '' }, false).git['user.name'], undefined)
})

test('normalizes one lifecycle contract for built-in and directory rule previews', () => {
  const scope = resourceUi.normalizeRuleScope({
    ID: 'company', Kind: 'directory', Name: 'Company', Targets: [{ ID: 'target-one', Kind: 'directory', Path: '/work/one', Available: true }],
    Capabilities: [
      { ResourceKind: 'settings', Inspect: true, Reclaim: true, Publish: true },
      { ResourceKind: 'skills', Inspect: true, Reclaim: true, Publish: true },
      { ResourceKind: 'mcp', Inspect: true, Reclaim: true, Publish: true },
    ],
  })
  assert.deepEqual(scope.capabilities.map((item) => item.resourceKind), ['settings', 'skills', 'mcp'])
  assert.equal(scope.targets[0].available, true)
  const plan = resourceUi.normalizeRuleOperationPreview({
    Operation: 'reclaim', Scope: scope, Executable: false, Fingerprint: 'preview',
    Targets: [{ TargetID: 'target-one', AuthorizationRequired: true, Resources: [
      { ResourceKind: 'settings', Supported: true, CurrentCount: 2, ChangeCount: 2, Items: [] },
      { ResourceKind: 'skills', Supported: true, CurrentCount: 1, ChangeCount: 1, Items: [], Blockers: [{ Code: 'blocked' }] },
      { ResourceKind: 'mcp', Supported: false, Reason: 'unsupported', Items: [] },
    ] }],
  })
  assert.equal(plan.executable, false)
  assert.deepEqual(resourceUi.ruleOperationPreviewSummary(plan), { targets: 1, resources: 2, changes: 3, blockers: 1, authorizationRequired: true })
})

test('header change counts remove applied scopes while retaining failed and stale scopes', () => {
  const plans = ['applied', 'failed', 'stale'].map((id) => ({ target: { id }, settingPlans: [{ changes: [{ operation: 'set' }, { operation: 'unchanged' }] }] }))
  assert.equal(resourceUi.environmentResourceSummary({}, plans).changes, 3)
  assert.equal(resourceUi.environmentResourceSummary({}, plans, [
    { targetId: 'applied', status: 'success' }, { targetId: 'failed', status: 'failed' }, { targetId: 'stale', status: 'stale' },
  ]).changes, 2)
})

test('rollback eligibility requires a successful archive or an uncompensated started publication', () => {
  const successful = { applyId: 'original', status: 'success', archive: 'archives/original' }
  assert.equal(resourceUi.canRollbackTarget(successful), true)
  assert.equal(resourceUi.canRollbackTarget({ ...successful, archive: '' }), false)
  assert.equal(resourceUi.canRollbackTarget({ ...successful, status: 'failed' }), false)
  const failed = { ...successful, status: 'failed', providerResults: [{ publicationStarted: true }] }
  assert.equal(resourceUi.canRollbackTarget(failed), true)
  assert.equal(resourceUi.canRollbackTarget({ ...failed, rolledBack: true }), false)
  assert.equal(resourceUi.canRollbackTarget({ ...failed, status: 'stale' }), false)
  assert.equal(resourceUi.canRollbackTarget({ ApplyID: 'upper', Status: 'failed', Archive: 'archive', ProviderResults: [{ PublicationStarted: true }] }), true)
  assert.equal(resourceUi.canRollbackTarget(failed, [{ rollbackOf: 'original', status: 'failed' }]), true)
  assert.equal(resourceUi.canRollbackTarget(failed, [{ RollbackOf: 'original', Status: 'rolled_back' }]), false)
})

function poolFixture() {
  return normalizeEnvironmentDocument({ config: {
    version: 2,
    pool: {
      items: [
        { id: 'pool', adapter: 'git', field: 'user.email', value: 'dev@example.com', name: 'Company' },
        { id: 'unused', adapter: 'git', field: 'user.name', value: 'Ada' },
        { id: 'model', adapter: 'codex', field: 'model', value: 'gpt-6' },
      ],
      ignored: [{ adapter: 'git', field: 'user.email', value: 'old@example.com', ignoredAt: '2026-11-28T09:00:00Z' }],
    },
    defaults: { presetId: '' },
    presets: [
      { id: 'preset', name: 'Company', git: { 'user.email': { mode: 'set', poolItemId: 'pool' } }, codex: {} },
      { id: 'codex', name: 'Codex', git: {}, codex: { model: { mode: 'set', poolItemId: 'model' } } },
    ],
    rules: [
      { id: 'uses', name: 'Uses', path: '/work/uses', presetId: 'preset', git: {}, codex: {} },
      { id: 'overrides', name: 'Overrides', path: '/work/overrides', presetId: 'preset', git: { 'user.email': { mode: 'clear' } }, codex: {} },
    ],
  }, revision: 'rev-1' })
}

test('normalizes v2 pool items and preset references from Go casing', () => {
  const document = normalizeEnvironmentDocument({ Config: { Version: 2, Pool: {
    Items: [{ ID: 'pool', Adapter: 'git', Field: 'user.email', Value: 'dev@example.com', Source: { Kind: 'native', ID: 'source-one', Label: 'Git config' }, CreatedAt: '2026-11-28T09:00:00Z' }],
    Ignored: [{ Adapter: 'git', Field: 'user.email', Value: 'old@example.com', Source: { Kind: 'process-env', ID: 'source-env', Label: 'Current process ENV' }, IgnoredAt: '2026-11-28T09:00:00Z' }],
  }, Presets: [{ ID: 'preset', Name: 'Company', Git: { 'user.email': { Mode: 'set', PoolItemID: 'pool' } } }], Rules: [] } })
  assert.equal(document.config.version, 3)
  assert.equal(document.config.pool.items[0].id, 'pool')
  assert.equal(document.config.pool.ignored[0].ignoredAt, '2026-11-28T09:00:00Z')
  assert.deepEqual(document.config.pool.items[0].source, { kind: 'native', id: 'source-one', label: 'Git config' })
  assert.deepEqual(document.config.pool.ignored[0].source, { kind: 'process-env', id: 'source-env', label: 'Current process ENV' })
  assert.equal(document.config.presets[0].git['user.email'].poolItemId, 'pool')
  assert.equal(poolIdentity(document.config.pool.items[0]), 'git\u0000user.email\u0000dev@example.com')
  assert.equal(poolIdentity({ id: 'legacy', adapter: 'git', field: 'user.email', value: 'dev@example.com' }), 'git\u0000user.email\u0000dev@example.com')
})

test('derives pool usage and excludes same-field inline overrides', () => {
  const usage = poolItemUsage(poolFixture(), 'pool')
  assert.deepEqual(usage.presets, [{ id: 'preset', name: 'Company' }])
  assert.deepEqual(usage.rules, [{ id: 'uses', name: 'Uses', path: '/work/uses' }])
  assert.equal(usage.defaults, false)
  assert.equal(usage.total, 2)
})

test('filters active and ignored pool entries by search adapter field and usage', () => {
  const document = poolFixture()
  assert.deepEqual(filterPoolEntries(document, { status: 'active', search: 'company' }).map((entry) => entry.id), ['pool'])
  assert.deepEqual(filterPoolEntries(document, { status: 'ignored', search: 'old@example' }).map((entry) => entry.value), ['old@example.com'])
  assert.deepEqual(filterPoolEntries(document, { adapter: 'git', field: 'user.email', usage: 'used' }).map((entry) => entry.id), ['pool'])
  assert.deepEqual(filterPoolEntries(document, { status: 'active', usage: 'unused' }).map((entry) => entry.id), ['unused'])
})

test('detects duplicate adapter-field selections and applies preset replacements only after confirmation', () => {
  const items = [
    { id: 'email-new', adapter: 'git', field: 'user.email', value: 'new@example.com' },
    { id: 'email-other', adapter: 'git', field: 'user.email', value: 'other@example.com' },
    { id: 'name', adapter: 'git', field: 'user.name', value: 'Ada' },
  ]
  assert.deepEqual(poolSelectionConflicts(items), [{ adapter: 'git', field: 'user.email', itemIds: ['email-new', 'email-other'] }])

  const preset = { id: 'preset', name: 'Company', git: { 'user.email': { mode: 'set', poolItemId: 'email-old' } }, codex: {} }
  const pending = applyPoolItemsToPreset(preset, [items[0], items[2]])
  assert.deepEqual(pending.conflicts, [{ adapter: 'git', field: 'user.email', currentPoolItemId: 'email-old', nextPoolItemId: 'email-new' }])
  assert.equal(pending.preset.git['user.email'].poolItemId, 'email-old')
  assert.deepEqual(pending.preset.git['user.name'], { mode: 'set', poolItemId: 'name' })

  const confirmed = applyPoolItemsToPreset(preset, [items[0], items[2]], true)
  assert.deepEqual(confirmed.conflicts, pending.conflicts)
  assert.equal(confirmed.preset.git['user.email'].poolItemId, 'email-new')
  assert.equal(preset.git['user.email'].poolItemId, 'email-old')
})

test('returns only active pool items matching an exact adapter and field', () => {
  assert.deepEqual(poolItemsForField(poolFixture(), 'git', 'user.email').map((item) => item.id), ['pool'])
  assert.deepEqual(poolItemsForField(poolFixture(), 'codex', 'model').map((item) => item.id), ['model'])
})

test('normalization preserves unconfigured and explicit empty ENV snapshots and copies variables', () => {
  const variables = { APP_ENV: 'test' }
  const got = normalizeEnvironmentDocument({ config: { presets: [
    { id: 'unconfigured' }, { id: 'empty', launchEnv: {} }, { id: 'configured', launchEnv: variables },
  ] } })
  assert.equal(got.config.presets[0].launchEnv, null)
  assert.deepEqual(got.config.presets[1].launchEnv, {})
  variables.APP_ENV = 'changed'
  assert.deepEqual(got.config.presets[2].launchEnv, { APP_ENV: 'test' })
})

test('normalizes Go-shaped and missing environment document values', () => {
  const got = normalizeEnvironmentDocument({
    Config: { Version: 1, Defaults: null, Presets: null, Rules: [{ ID: 'rule' }] },
    Revision: 'rev',
  })
  assert.equal(got.revision, 'rev')
  assert.deepEqual(got.config.defaults, { presetId: '', git: {}, codex: {}, tools: {} })
  assert.deepEqual(got.config.presets, [])
  assert.equal(got.config.rules[0].id, 'rule')
})

test('normalizes user Skill sources while legacy targets inherit', () => {
  const got = normalizeEnvironmentDocument({ Config: { Targets: [
    { ID: 'legacy-user', Kind: 'user' },
    { ID: 'custom-user', Kind: 'user', SkillSource: { Mode: 'custom', ResourceIDs: ['review', 'build'] } },
    { ID: 'unmanaged-user', Kind: 'user', SkillSource: { Mode: 'unmanaged' } },
  ] } })
  assert.deepEqual(got.config.targets.map((target) => target.skillSource), [
    { mode: 'inherit', resourceIds: [] },
    { mode: 'custom', resourceIds: ['review', 'build'] },
    { mode: 'unmanaged', resourceIds: [] },
  ])
})

test('normalizes Codex fields independently from Git', () => {
  const document = normalizeEnvironmentDocument({ Config: { Version: 1, Presets: [{
    ID: 'p', Name: 'Company',
    Git: { 'user.name': { Mode: 'set', Value: 'Ada' } },
    Codex: { model: { Mode: 'set', Value: 'custom-model' } },
  }] } })
  assert.equal(document.config.presets[0].git['user.name'].value, 'Ada')
  assert.equal(document.config.presets[0].codex.model.value, 'custom-model')
  assert.deepEqual(environmentCodexKeys, [
    'model', 'model_reasoning_effort', 'sandbox_mode', 'approval_policy', 'web_search',
  ])
})

test('Codex field rows retain free-form reasoning and expose fixed enums', () => {
  const rows = codexFieldRows({ model_reasoning_effort: { mode: 'set', value: 'ultra' } })
  assert.equal(rows.find((row) => row.key === 'model_reasoning_effort').intent.value, 'ultra')
  assert.deepEqual(rows.find((row) => row.key === 'sandbox_mode').options.map((option) => option.value), [
    'read-only', 'workspace-write', 'danger-full-access',
  ])
  assert.deepEqual(rows.find((row) => row.key === 'approval_policy').options.map((option) => option.value), [
    'untrusted', 'on-failure', 'on-request', 'granular', 'never',
  ])
})

test('Codex metadata exposes stable presentation keys while preserving native values and suggestions', () => {
  const rows = codexFieldRows({})
  assert.deepEqual(rows.find((row) => row.key === 'sandbox_mode').options, [
    { value: 'read-only', labelKey: 'environments.fields.sandbox.options.readOnly' },
    { value: 'workspace-write', labelKey: 'environments.fields.sandbox.options.workspaceWrite' },
    { value: 'danger-full-access', labelKey: 'environments.fields.sandbox.options.dangerFullAccess' },
  ])
  assert.equal(rows.find((row) => row.key === 'model').labelKey, 'environments.fields.model.label')
  assert.deepEqual(rows.map((row) => row.descriptionKey), [
    'environments.fields.model.description', 'environments.fields.reasoning.description',
    'environments.fields.sandbox.description', 'environments.fields.approval.description',
    'environments.fields.webSearch.description',
  ])
  for (const row of rows) {
    assert.equal(Object.hasOwn(row, 'label'), false)
    assert.equal(Object.hasOwn(row, 'description'), false)
    for (const option of row.options) {
      assert.equal(Object.hasOwn(option, 'label'), false)
      assert.ok(option.labelKey.startsWith('environments.fields.'))
      assert.deepEqual(editFieldValue({}, row.key, option.value), { [row.key]: { mode: 'set', value: option.value } })
    }
  }
  assert.deepEqual(rows.find((row) => row.key === 'model_reasoning_effort').suggestions, ['low', 'medium', 'high', 'xhigh'])
  assert.deepEqual(rows.find((row) => row.key === 'web_search').options.map((option) => option.value), ['disabled', 'cached', 'indexed', 'live'])
})

test('recent Codex model suggestions are deduplicated from managed documents and plans', () => {
  const document = normalizeEnvironmentDocument({ config: {
    version: 1,
    defaults: { codex: { model: { mode: 'set', value: 'default-model' } } },
    presets: [{ id: 'p', name: 'One', codex: { model: { mode: 'set', value: 'custom-model' } } }],
    rules: [{ id: 'r', name: 'Rule', codex: { model: { mode: 'set', value: 'custom-model' } } }],
  } })
  const plans = [{
    adapter: 'codex',
    desired: { model: { mode: 'set', value: 'planned-model' } },
    snapshot: { values: { model: [{ value: 'inspected-model' }, { value: 'custom-model' }] } },
  }]
  assert.deepEqual(codexModelSuggestions(document, plans), [
    'default-model', 'custom-model', 'planned-model', 'inspected-model',
  ])
})

test('Codex model suggestions dereference preset pool items while retaining concrete layers', () => {
  const document = poolFixture()
  document.config.defaults.codex.model = { mode: 'set', value: 'default-model' }
  document.config.rules.push({
    id: 'codex-rule', name: 'Codex Rule', path: '/work/codex', presetId: '', git: {},
    codex: { model: { mode: 'set', value: 'rule-model' } },
  })
  assert.deepEqual(codexModelSuggestions(document), ['default-model', 'gpt-6', 'rule-model'])
})

test('Codex validation accepts free-form text and rejects invalid fixed enum values', () => {
  assert.equal(validateRuleDraft({
    name: 'Company', path: '/work/company',
    codex: { model_reasoning_effort: { mode: 'set', value: 'ultra' } },
  }).valid, true)
  const result = validateRuleDraft({
    name: 'Work', path: '/work',
    codex: { sandbox_mode: { mode: 'set', value: 'unrestricted' } },
  })
  assert.equal(result.valid, false)
  assert.equal(result.errors.sandbox_mode, 'Select a supported value')
})

test('dangerous Codex combination requires the effective sandbox and approval pair', () => {
  assert.equal(dangerousCodexCombination({
    sandbox_mode: { mode: 'set', value: 'danger-full-access' },
    approval_policy: { mode: 'set', value: 'never' },
  }), true)
  assert.equal(dangerousCodexCombination({
    sandbox_mode: { mode: 'set', value: 'danger-full-access' },
    approval_policy: { mode: 'inherit' },
  }), false)
  assert.equal(dangerousCodexCombination({
    sandbox_mode: { intent: { mode: 'set', value: 'workspace-write' } },
    approval_policy: { intent: { mode: 'set', value: 'never' } },
  }), false)
})

test('user target MCP sources preserve explicit modes and missing legacy clients', () => {
  const normalized = normalizeEnvironmentDocument({ config: { targets: [{
    ID: 'target_user', Kind: 'user', Path: '/user/skills',
    MCPSources: {
      codex: { Mode: 'custom', ResourceIDs: ['mcp_two', 'mcp_one'] },
      claude: { Mode: 'inherit', ResourceIDs: [] },
      antigravity: { Mode: 'unmanaged', ResourceIDs: [] },
    },
  }] } })
  assert.deepEqual(normalized.config.targets[0].mcpSources, {
    codex: { mode: 'custom', resourceIds: ['mcp_two', 'mcp_one'] },
    claude: { mode: 'inherit', resourceIds: [] },
    antigravity: { mode: 'unmanaged', resourceIds: [] },
  })
  const legacy = normalizeEnvironmentDocument({ config: { targets: [{ id: 'target_user', kind: 'user', path: '/user/skills' }] } })
  assert.deepEqual(legacy.config.targets[0].mcpSources, {})
})

test('Codex field layers preserve inherit and replace with set or clear', () => {
  const preset = {
    sandbox_mode: { mode: 'set', value: 'danger-full-access' },
    approval_policy: { mode: 'set', value: 'on-request' },
  }
  const effective = mergeCodexFields(preset, {
    sandbox_mode: { mode: 'inherit' },
    approval_policy: { mode: 'set', value: 'never' },
  })
  assert.equal(dangerousCodexCombination(effective), true)
  assert.deepEqual(mergeCodexFields(effective, {
    sandbox_mode: { mode: 'clear' },
  }).sandbox_mode, { mode: 'clear', value: '', poolItemId: '' })
})

test('derives repository status with blockers taking precedence', () => {
  assert.equal(repositoryStatus({ status: 'consistent' }), 'consistent')
  assert.equal(repositoryStatus({ lastApplyResult: 'failed' }), 'failed')
  assert.equal(repositoryStatus({ status: 'pending', blockers: [{ code: 'missing_key' }] }), 'blocked')
  assert.equal(repositoryStatus({}), 'pending')
})

test('version 2 repository status and blockers aggregate adapter states', () => {
  const repository = {
    status: 'consistent',
    adapters: {
      git: { status: 'consistent', blockers: [] },
      codex: { status: 'drifted', blockers: [{ code: 'invalid_codex_config' }] },
    },
  }
  assert.equal(repositoryStatus(repository), 'blocked')
  assert.deepEqual(repositoryBlockers(repository), [{ code: 'invalid_codex_config' }])
  assert.equal(repositoryStatus({ adapters: { git: { status: 'failed', blockers: [{ code: 'apply_failed' }] }, codex: { status: 'blocked' } } }), 'failed')
})

test('unknown repository statuses keep existing safety, filtering and selection semantics', () => {
  const repositories = [
    { id: 'legacy', status: 'future-status' },
    { TargetID: 'adapter', Adapters: { codex: { Status: 'future-status' } } },
  ]
  for (const repository of repositories) assert.equal(repositoryStatus(repository), 'pending')
  assert.deepEqual(filterEnvironmentRepositories(repositories, { status: 'pending' }), repositories)
  assert.deepEqual(filterEnvironmentRepositories(repositories, { status: 'consistent' }), [])
  assert.deepEqual([...selectAllRepositories(repositories)], ['legacy', 'adapter'])
  assert.deepEqual([...toggleRepositorySelection(new Set(), 'legacy', repositories)], ['legacy'])
  assert.equal(repositoryStatus({ adapters: { git: { status: 'failed' }, codex: { status: 'future-status' } } }), 'failed')
  assert.equal(repositoryStatus({ adapters: { git: { status: 'future-status', blockers: [{ code: 'native-blocker' }] } } }), 'blocked')
})

test('summarizes rules repositories pending changes and blockers', () => {
  const document = normalizeEnvironmentDocument({ config: { version: 1, rules: [{ id: 'one' }, { id: 'two' }] } })
  const state = {
    repositories: [
      { id: 'a', status: 'pending' },
      { id: 'b', status: 'blocked', blockers: [{ code: 'x' }, { code: 'y' }] },
      { id: 'c', status: 'consistent' },
    ],
  }
  assert.deepEqual(environmentSummary(document, state, [{ changes: [{ operation: 'set' }, { operation: 'unchanged' }] }]), {
    rules: 2,
    repositories: 3,
    pending: 1,
    changes: 1,
    blockers: 2,
  })
})

test('blocked repositories cannot be selected', () => {
  const repos = [{ id: 'ok', status: 'pending' }, { id: 'bad', status: 'blocked' }]
  assert.deepEqual(toggleRepositorySelection(new Set(), 'bad', repos), new Set())
  assert.deepEqual([...toggleRepositorySelection(new Set(), 'ok', repos)], ['ok'])
})

test('selectable IDs include each canonical target once', () => {
  const repos = [
    { id: 'alias-a', targetId: 'shared', status: 'pending' },
    { id: 'alias-b', targetId: 'shared', status: 'pending' },
    { id: 'blocked', targetId: 'other', status: 'blocked' },
  ]
  assert.deepEqual(selectableRepositoryIDs(repos), ['shared'])
})

test('field rows always expose the six managed Git fields', () => {
  const rows = fieldRows({ 'user.name': { mode: 'set', value: 'Ada' } })
  assert.deepEqual(rows.map((row) => row.key), [
    'user.name', 'user.email', 'user.signingKey',
    'commit.gpgSign', 'tag.gpgSign', 'gpg.format',
  ])
  assert.deepEqual(rows[0].intent, { mode: 'set', value: 'Ada', poolItemId: '' })
  assert.deepEqual(rows[1].intent, { mode: 'inherit', value: '', poolItemId: '' })
})

test('field mode and value edits are immutable and clear stale values', () => {
  const original = { 'user.name': { mode: 'set', value: 'Ada' } }
  const cleared = editFieldMode(original, 'user.name', 'clear')
  assert.deepEqual(cleared['user.name'], { mode: 'clear' })
  assert.deepEqual(original['user.name'], { mode: 'set', value: 'Ada' })
  assert.deepEqual(editFieldMode(original, 'user.name', 'inherit')['user.name'], { mode: 'inherit' })
  assert.deepEqual(editFieldValue(cleared, 'user.name', 'Grace')['user.name'], { mode: 'set', value: 'Grace' })
})

test('preset usage includes defaults rules and repository source IDs', () => {
  const document = normalizeEnvironmentDocument({ config: {
    version: 1,
    defaults: { presetId: 'company' },
    rules: [{ id: 'work', presetId: 'company' }, { id: 'other', presetId: 'personal' }],
  } })
  const state = { repositories: [
    { id: 'one', winningSourceIds: ['company'] },
    { id: 'two', WinningSourceIDs: ['personal'] },
  ] }
  assert.deepEqual(presetUsage(document, state, 'company'), {
    defaults: true,
    rules: ['work'],
    repositories: ['one'],
    total: 3,
  })
})

test('draft validation requires names paths and set values', () => {
  assert.equal(validatePresetDraft({ name: '', git: {} }).valid, false)
  assert.equal(validatePresetDraft({ name: 'Company', git: { 'user.email': { mode: 'set', poolItemId: '' } } }).valid, false)
  assert.deepEqual(validatePresetDraft({ name: 'Company', git: { 'user.email': { mode: 'set', poolItemId: 'pool' } } }), { valid: true, errors: {} })
  assert.equal(validateRuleDraft({ name: 'Work', path: '', git: {} }).valid, false)
  assert.equal(validateRuleDraft({ name: 'Work', path: '/work', git: {} }).valid, true)
})

test('preset draft validation requires pool references for set intents', () => {
  assert.equal(validatePresetDraft({
    name: 'Company', git: { 'user.email': { mode: 'set', value: 'dev@example.com' } },
  }).valid, false)
  assert.deepEqual(validatePresetDraft({
    name: 'Company', git: { 'user.email': { mode: 'set', poolItemId: 'pool' } },
  }), { valid: true, errors: {} })
})

test('global defaults validation keeps concrete set values', () => {
  assert.deepEqual(validateDefaultsDraft({
    git: { 'user.email': { mode: 'set', value: 'dev@example.com' } },
    codex: { sandbox_mode: { mode: 'set', value: 'workspace-write' } },
  }), { valid: true, errors: {} })
  assert.equal(validateDefaultsDraft({ git: { 'user.email': { mode: 'set', value: '' } } }).valid, false)
})

test('stale revision mapping accepts structured and Wails string errors', () => {
  assert.equal(isEnvironmentStaleError({ code: 'environment_stale' }), true)
	assert.equal(isEnvironmentStaleError({ Code: 'environment_stale' }), true)
  assert.equal(isEnvironmentStaleError(new Error('environment_stale: reload and retry')), true)
  assert.equal(isEnvironmentStaleError(new Error('permission denied')), false)
})

test('repository filters combine status rule and path search', () => {
  const repositories = [
    { id: 'one', status: 'pending', aliases: [{ path: '/work/api', ruleIds: ['work'] }] },
    { id: 'two', status: 'consistent', aliases: [{ path: '/personal/site', ruleIds: ['personal'] }] },
    { id: 'three', status: 'blocked', aliases: [{ path: '/work/web', ruleIds: ['work'] }] },
  ]
  assert.deepEqual(filterEnvironmentRepositories(repositories, { status: 'pending', ruleId: 'work', search: 'api' }).map((item) => item.id), ['one'])
})

test('select all excludes blocked rows and deduplicates targets', () => {
  const repositories = [
    { id: 'a', targetId: 'shared', status: 'pending' },
    { id: 'b', targetId: 'shared', status: 'consistent' },
    { id: 'c', targetId: 'blocked', status: 'blocked' },
  ]
  assert.deepEqual([...selectAllRepositories(repositories)], ['shared'])
  assert.equal(dedupedTargetCount(repositories), 2)
})

test('plan change counts exclude unchanged and unmanaged operations', () => {
  const plans = [{ changes: [
    { operation: 'set' }, { operation: 'replace' }, { operation: 'unchanged' }, { operation: 'unmanaged' },
  ] }]
  assert.equal(planChangeCount(plans), 2)
})

test('adapter change counts and dangerous plans use structured plan fields', () => {
  const plans = [
    { adapter: 'git', changes: [{ operation: 'set' }] },
    { adapter: 'codex', changes: [{ operation: 'replace' }, { operation: 'unchanged' }], warnings: [{ code: 'dangerous_codex_permissions' }] },
  ]
  assert.deepEqual(adapterChangeCounts(plans), { git: 1, codex: 1 })
  assert.equal(plansHaveIssueCode(plans, 'dangerous_codex_permissions'), true)
  assert.equal(plansHaveIssueCode(plans, 'danger-full-access'), false)
})

test('apply result summary and stale targets preserve target identity', () => {
  const results = [
    { target: { id: 'a' }, status: 'success' },
    { target: { id: 'b' }, status: 'stale' },
    { target: { id: 'c' }, status: 'failed' },
  ]
  assert.deepEqual(summarizeApplyResults(results), { success: 1, unchanged: 0, stale: 1, blocked: 0, failed: 1, total: 3 })
  assert.deepEqual(stalePlanTargetIDs(results), ['b'])
})

test('shared target conflict returns all aliases for display', () => {
  const plan = {
    aliases: [{ path: '/work/main' }, { path: '/work/linked' }],
    blockers: [{ code: 'shared_target_conflict', detail: '/git/common' }],
  }
  assert.deepEqual(sharedTargetConflict(plan), {
    target: '/git/common',
    paths: ['/work/main', '/work/linked'],
  })
})


// Production breaks: v3 resource/target data and SkillIDs are currently discarded.
test('normalizes v3 resources and targets', () => {
  const got = normalizeEnvironmentDocument({ Revision: 'v3', Config: { Version: 3,
    Resources: { Settings: [{ ID: 'setting', Adapter: 'git', Field: 'user.name', Value: 'Ada' }],
      IgnoredSettings: [{ Adapter: 'git', Field: 'user.email', Value: 'old' }],
      Skills: [{ ID: 'skill', Name: 'Review', Description: 'Review code', ContentHash: 'abcdef', Artifact: 'skills/abcdef', Files: ['SKILL.md'], CreatedAt: 'today' }],
      SkillPackages: [{ ID: 'package', Name: 'Lark CLI', Source: 'cli:lark-cli', Version: '1.0.100', Members: [{ Name: 'Review', SkillID: 'skill' }, { Name: 'Missing' }] }] },
    Presets: [{ ID: 'p', Name: 'Work', SkillIDs: ['skill'] }],
    Targets: [{ ID: 't', Kind: 'directory', Path: '/work', Name: 'Work', PresetID: 'p', CreatedAt: 'today' }],
  } })
  assert.equal(got.config.version, 3)
  assert.equal(got.config.resources.settings[0].id, 'setting')
  assert.equal(got.config.resources.ignoredSettings[0].value, 'old')
  assert.deepEqual(got.config.resources.skills, [{ id: 'skill', name: 'Review', description: 'Review code', contentHash: 'abcdef', artifact: 'skills/abcdef', files: ['SKILL.md'], createdAt: 'today' }])
  assert.deepEqual(got.config.resources.skillPackages, [{ id: 'package', name: 'Lark CLI', source: 'cli:lark-cli', version: '1.0.100', members: [{ name: 'Review', skillId: 'skill' }, { name: 'Missing', skillId: '' }] }])
  assert.deepEqual(got.config.presets[0].skillIds, ['skill'])
  assert.deepEqual(got.config.targets, [{ id: 't', kind: 'directory', path: '/work', name: 'Work', presetId: 'p', git: {}, codex: {}, tools: {}, createdAt: 'today' }])
  assert.strictEqual(got.config.pool.items, got.config.resources.settings)
  assert.strictEqual(got.config.pool.ignored, got.config.resources.ignoredSettings)
  assert.equal(normalizeEnvironmentDocument({ config: { version: 2, pool: { items: [{ id: 'old' }] } } }).config.resources.settings[0].id, 'old')
  const authoritative = normalizeEnvironmentDocument({ config: { resources: { settings: [] }, pool: { items: [{ id: 'stale' }] } } })
  assert.deepEqual(authoritative.config.pool.items, [])
  assert.deepEqual(authoritative.config.resources.skillPackages, [])
})

// Production breaks: no kind filtering, exact effective target usage, or version grouping exists.
const skillFixture = () => ({ config: { version: 3,
  resources: { settings: [{ id: 'email', name: 'Company', value: 'dev@example.com' }], skills: [
    { id: 's2', name: 'Review', contentHash: 'bbbb', description: 'Check code' },
    { id: 's1', name: 'Review', contentHash: 'aaaa' },
    { id: 's3', name: 'Build', contentHash: 'cccc' },
  ] },
  defaults: { presetId: 'p' },
  presets: [{ id: 'p', name: 'Review preset', skillIds: ['s1', 's1'] }, { id: 'other', skillIds: ['s2'] }],
  rules: [
    { id: 'base', path: '/work', recursive: true, presetId: 'p' },
    { id: 'deep', path: '/work/deep', recursive: true, presetId: 'other' },
    { id: 'empty', path: '/work/deep/empty', recursive: true },
  ],
  targets: [
    { id: 'manual', kind: 'directory', path: '/work/deep/manual', presetId: 'p' },
    { id: 'inherited', kind: 'directory', path: '/work/repo' },
    { id: 'deep', kind: 'directory', path: '/work/deep/empty/repo' },
    { id: 'unbound-user', kind: 'user', path: '/work/user' },
    { id: 'bound-system', kind: 'system', path: '/etc', presetId: 'p' },
    { id: 'prefix', kind: 'directory', path: '/working/repo' },
    { id: 'manual', kind: 'directory', path: '/work/deep/manual', presetId: 'p' },
  ],
} })

test('filters resources by kind and search', () => {
  assert.deepEqual(resourceUi.filterResources(skillFixture(), { kind: 'skill', search: 'check CODE' }).map((s) => s.id), ['s2'])
  assert.deepEqual(resourceUi.filterResources(skillFixture(), { kind: 'setting', search: 'company' }).map((s) => s.id), ['email'])
  assert.equal(resourceUi.filterResources(skillFixture(), { kind: 'skill', search: 'missing' }).length, 0)
})

test('counts skill preset and effective target relationships', () => {
  const usage = resourceUi.skillResourceUsage(skillFixture(), 's1')
  assert.deepEqual(usage.presets.map((p) => p.id), ['p'])
  assert.deepEqual(usage.targets.map((t) => t.id), ['manual', 'inherited', 'bound-system'])
  assert.deepEqual(resourceUi.skillResourceUsage(skillFixture(), 's2').targets.map((t) => t.id), ['deep'])
  assert.deepEqual(resourceUi.skillResourceUsage(skillFixture(), 'missing'), { presets: [], targets: [] })
})

test('groups same-name skill versions', () => {
  const groups = resourceUi.groupSkillVersions(skillFixture().config.resources.skills)
  assert.deepEqual(groups.map((g) => [g.name, g.versions.map((s) => s.id)]), [['Build', ['s3']], ['Review', ['s1', 's2']]])
})

const skillPackageFixture = () => ({ config: { version: 3, resources: {
  skills: [
    { id: 'review-old', name: 'Review', description: 'Earlier review', contentHash: 'aaaa' },
    { id: 'review-current', name: 'Review', description: 'Checks pull requests', contentHash: 'bbbb' },
    { id: 'lark-task', name: 'lark-task', description: 'Manage tasks', contentHash: 'cccc' },
    { id: 'build', name: 'Build', description: 'Build projects', contentHash: 'dddd' },
  ],
  skillPackages: [{
    id: 'lark', name: 'Lark CLI', source: 'cli:lark-cli', version: '1.0.100',
    members: [
      { name: 'Review', skillId: 'review-current' },
      { name: 'lark-task', skillId: 'lark-task' },
      { name: 'lark-missing', skillId: '' },
    ],
  }],
} } })

// Production break: package metadata can be normalized while installed and
// missing members fail to resolve into a usable Resource Pool grouping.
test('groups installed missing and ungrouped Skills by package', () => {
  assert.equal(typeof resourceUi.skillPackageGroups, 'function')
  const grouped = resourceUi.skillPackageGroups(skillPackageFixture())
  assert.equal(grouped.packages.length, 1)
  assert.equal(grouped.packages[0].installedCount, 2)
  assert.equal(grouped.packages[0].expectedCount, 3)
  assert.deepEqual(grouped.packages[0].members.map((member) => [member.name, member.installed, member.skill?.id || '']), [
    ['Review', true, 'review-current'],
    ['lark-task', true, 'lark-task'],
    ['lark-missing', false, ''],
  ])
  assert.deepEqual(grouped.ungrouped.map((skill) => skill.id), ['build', 'review-old'])
  assert.deepEqual(resourceUi.skillPackageGroups(skillPackageFixture(), 'pull requests').packages.map((pkg) => pkg.id), ['lark'])
  assert.deepEqual(resourceUi.skillPackageGroups(skillPackageFixture(), 'cli:lark').packages.map((pkg) => pkg.id), ['lark'])
  assert.deepEqual(resourceUi.skillPackageGroups(skillPackageFixture(), 'build').ungrouped.map((skill) => skill.id), ['build'])
  assert.equal(resourceUi.skillPackageGroups(skillPackageFixture(), 'not-found').packages.length, 0)
})

// Production break: package selection can mutate the draft, keep an older
// same-name version, remove unrelated IDs, or report the wrong tri-state.
test('selects exact installed package members with deterministic tri-state', () => {
  const normalized = normalizeEnvironmentDocument(skillPackageFixture())
  const skills = normalized.config.resources.skills
  const pkg = normalized.config.resources.skillPackages[0]
  const selected = Object.freeze(['review-old', 'unrelated'])

  assert.equal(resourceUi.skillPackageSelectionState([], pkg), 'unchecked')
  assert.equal(resourceUi.skillPackageSelectionState(['review-current'], pkg), 'partial')
  assert.equal(resourceUi.skillPackageSelectionState(['review-current', 'lark-task'], pkg), 'checked')
  assert.equal(resourceUi.skillPackageSelectionState(['unrelated'], { ...pkg, members: [{ name: 'missing', skillId: '' }] }), 'unchecked')

  assert.deepEqual(resourceUi.skillPackageSelection(selected, pkg, true, skills), ['lark-task', 'review-current', 'unrelated'])
  assert.deepEqual(selected, ['review-old', 'unrelated'])
  assert.deepEqual(resourceUi.skillPackageSelection(['review-current', 'lark-task', 'unrelated'], pkg, false, skills), ['unrelated'])
})

test('looks up a Skill package by exact current member ID', () => {
  assert.equal(resourceUi.skillPackageForSkill(skillPackageFixture(), 'review-current')?.id, 'lark')
  assert.equal(resourceUi.skillPackageForSkill(skillPackageFixture(), 'review-old'), null)
  assert.equal(resourceUi.skillPackageForSkill(skillPackageFixture(), 'missing'), null)
})

test('presents the Codex built-in package by source identity', () => {
  const translate = (key) => key === 'environments.resources.codexBuiltInSkills' ? 'Codex Built-in Skills' : key
  assert.equal(resourceUi.skillPackageDisplayName({ name: 'Codex System Skills', source: 'codex:system' }, translate), 'Codex Built-in Skills')
  assert.equal(resourceUi.skillPackageDisplayName({ name: 'Lark CLI', source: 'cli:lark-cli' }, translate), 'Lark CLI')
})

// Production break: replacing a version can drop unrelated or unresolved exact IDs, or mutate the draft.
test('selecting a skill version replaces only same-name versions immutably', () => {
  const skills = skillFixture().config.resources.skills
  const selected = Object.freeze(['s1', 's3', 'missing'])
  assert.equal(typeof resourceUi.selectSkillVersion, 'function')
  assert.deepEqual(resourceUi.selectSkillVersion(selected, 's2', skills), ['missing', 's2', 's3'])
  assert.deepEqual(selected, ['s1', 's3', 'missing'])
  assert.deepEqual(resourceUi.selectSkillVersion(['s1', 's2'], 's2', skills), ['s2'])
  assert.deepEqual(resourceUi.selectSkillVersion(selected, 'unknown', skills), ['missing', 's1', 's3'])
})

// Production break: row counts can count inherited fields or omit Codex/clear intents and unresolved Skills.
test('preset resource counts report managed settings and exact skill selections', () => {
  assert.equal(typeof resourceUi.presetResourceCounts, 'function')
  assert.deepEqual(resourceUi.presetResourceCounts({ git: {
    'user.name': { mode: 'set', poolItemId: 'name' },
    'user.email': { mode: 'inherit' }, 'tag.gpgSign': { mode: 'clear' },
  }, codex: { model: { mode: 'set', poolItemId: 'model' } }, skillIds: ['s1', 'missing'] }), { settings: 3, skills: 2 })
  assert.deepEqual(resourceUi.presetResourceCounts({}), { settings: 0, skills: 0 })
})

// Production break: a missing selected resource can be saved without a diagnostic validation error.
test('preset validation blocks missing skill IDs while allowing an explicit empty selection', () => {
  const draft = { name: 'Work', skillIds: ['missing'], git: {}, codex: {} }
  assert.equal(validatePresetDraft(draft, skillFixture().config.resources.skills).valid, false)
  assert.deepEqual(validatePresetDraft({ ...draft, skillIds: [] }, []).valid, true)
})

// Production break: target views lose case-normalized capability/source metadata or use rule fallback for built-ins/manual bindings.
test('target normalization preserves capabilities and stable binding source without deriving rule fallback', () => {
  assert.equal(typeof resourceUi.normalizeTargetView, 'function')
  const manual = resourceUi.normalizeTargetView({ Target: { ID: 'notes', Kind: 'directory', Path: '/notes', PresetID: 'work' }, Capabilities: { Git: false, Codex: true, Skills: true, Available: true }, EffectivePresetID: 'work', EffectiveSource: { Kind: 'target', ID: 'notes' } })
  assert.deepEqual(manual.capabilities, { git: false, codex: true, skills: true, available: true })
  assert.deepEqual(manual.effectiveSource, { kind: 'target', id: 'notes', name: '' })
  const system = resourceUi.normalizeTargetView({ target: { id: 'system', kind: 'system' }, effectivePresetId: 'rule-work', effectiveSource: { kind: 'rule', id: 'rule' } })
  assert.deepEqual(system.effectiveSource, { kind: '', id: '', name: '' }); assert.equal(system.effectivePresetId, '')
  assert.deepEqual(resourceUi.normalizeTargetView({ target: { id: 'dir', kind: 'directory' }, effectivePresetId: 'work', effectiveSource: { kind: 'rule', id: 'deep', name: 'Raw rule' } }).effectiveSource, { kind: 'rule', id: 'deep', name: 'Raw rule' })
})

// Production break: only adapter settings count, nested blockers are ignored, or stale results become consistent.
test('target summaries include Settings and Skills and enforce worst blocker/result semantics', () => {
  assert.equal(typeof resourceUi.targetPlanSummary, 'function')
  const plan = { settingPlans: [{ changes: [{ operation: 'set' }, { operation: 'unchanged' }], blockers: [] }], skills: { changes: [{ operation: 'add_link' }, { operation: 'archive_entry' }, { operation: 'unchanged' }], blockers: [] }, blockers: [], authorizationRequired: true }
  assert.deepEqual(resourceUi.targetPlanSummary(plan), { settings: 1, skills: 2, total: 3, blockers: [], authorizationRequired: true })
  assert.equal(resourceUi.canApplyTarget(plan), true)
  assert.equal(resourceUi.canApplyTarget(null), false)
  const target = { target: { id: 'dir', kind: 'directory' }, capabilities: { available: true } }
  assert.equal(resourceUi.targetStatus(target, plan), 'drifted')
  assert.equal(resourceUi.targetStatus(target, plan, { status: 'stale' }), 'stale')
  assert.equal(resourceUi.targetStatus(target, plan, { status: 'failed' }), 'failed')
  assert.equal(resourceUi.targetStatus({ ...target, capabilities: { available: false } }, plan), 'blocked')
  plan.skills.blockers.push({ code: 'broken_link', message: 'Blocked' })
  assert.equal(resourceUi.canApplyTarget(plan), false); assert.equal(resourceUi.targetStatus(target, plan), 'blocked')
  assert.equal(resourceUi.targetStatus(target, plan, { status: 'failed' }), 'failed')
})

// Production break: a repeated apply result duplicates history or a rollback result destroys prior records.
test('target history merges apply identity and deterministically orders records without mutation', () => {
  assert.equal(typeof resourceUi.mergeTargetHistory, 'function')
  const before = [{ applyId: 'a', status: 'success', createdAt: '2026-11-29' }]
  assert.deepEqual(resourceUi.mergeTargetHistory(before, { applyId: 'b', status: 'rolled_back', rollbackOf: 'a', createdAt: '2026-11-30' }).map((r) => r.applyId), ['b', 'a'])
  assert.deepEqual(resourceUi.mergeTargetHistory(before, { applyId: 'a', status: 'failed', createdAt: '2026-11-29' }), [{ applyId: 'a', status: 'failed', createdAt: '2026-11-29' }])
  assert.equal(before[0].status, 'success')
})

// Production break: overview totals ignore target envelopes and count only old repository adapter plans.
test('workspace plan change count includes target Settings and Skills while preserving adapter plans', () => {
  assert.equal(planChangeCount([{ settingPlans: [{ changes: [{ operation: 'clear' }, { operation: 'unchanged' }] }], skills: { changes: [{ operation: 'add_link' }, { operation: 'replace_link' }, { operation: 'archive_entry' }] } }]), 4)
})

// Break: model suggestions ignore Codex settings inside displayed TargetPlans.
test('Codex model suggestions traverse target setting plans and deduplicate values', () => {
  const plans = [{ settingPlans: [{ adapter: 'codex', desired: { model: { mode: 'set', value: 'target-model' } }, snapshot: { values: { model: [{ value: 'native-model' }] } } }, { adapter: 'git', desired: { model: { mode: 'set', value: 'not-codex' } } }] }, { SettingPlans: [{ Adapter: 'codex', Desired: { model: { Mode: 'set', Value: 'target-model' } } }] }]
  assert.deepEqual(codexModelSuggestions({}, plans), ['target-model', 'native-model'])
})
