import test from 'node:test'
import assert from 'node:assert/strict'
import { ruleTargetViews, ruleApplicationHistory, repositoryTargetStatus } from './projectEnvironmentUi.js'

test('native rule observations keep local precedence, system fallback and unavailable reads separate from rule intents', async () => {
  const { nativeRuleFieldObservations } = await import('./projectEnvironmentUi.js')
  const own = { settings: [{ target: { adapter: 'git', configPath: '/user/gitconfig' }, values: { 'user.name': [{ value: 'Local', origin: '/user/gitconfig' }] } }], issues: [] }
  const system = { Settings: [{ Target: { Adapter: 'git', ConfigPath: '/system/gitconfig' }, Values: { 'user.name': [{ Value: 'System', Origin: '/system/gitconfig' }], 'user.email': [{ Value: 'team@example.com', Origin: '/system/gitconfig' }] } }], Issues: [] }
  const before = structuredClone([own, system])
  const fields = nativeRuleFieldObservations(own, system)
  assert.deepEqual(fields.git['user.name'], { status: 'set', value: 'Local', origin: '/user/gitconfig', scope: 'local' })
  assert.deepEqual(fields.git['user.email'], { status: 'set', value: 'team@example.com', origin: '/system/gitconfig', scope: 'system' })
  assert.equal(fields.git['user.signingKey'].status, 'unset')
  assert.equal(fields.codex.model.status, 'unknown')
  assert.equal(nativeRuleFieldObservations(own, null).git['user.email'].status, 'unknown')
  assert.equal(nativeRuleFieldObservations(own, { ...system, Issues: [{ Blocking: true }] }).git['user.email'].status, 'unknown')
  assert.equal(nativeRuleFieldObservations(system).git['user.email'].scope, 'local')
  assert.deepEqual([own, system], before)
})

test('rule destinations respect directory boundaries, recursion and protected global entries', () => {
  const document = { config: { rules: [{ id: 'r', path: '/work/app/', recursive: true }] } }
  const targets = ['/work/app', '/work/app/sub', '/work/apple', '/elsewhere'].map((path, i) => ({ target: { id: String(i), kind: 'directory', path } }))
  targets.push({ target: { id: 'target_user', kind: 'user', path: '/home/skills' } })
  assert.deepEqual(ruleTargetViews(document, targets, 'r').map((row) => row.target.id), ['0', '1'])
  document.config.rules[0].recursive = false
  assert.deepEqual(ruleTargetViews(document, targets, 'r').map((row) => row.target.id), ['0'])
  assert.deepEqual(ruleTargetViews(document, targets, 'target_user').map((row) => row.target.id), ['target_user'])
  assert.deepEqual(ruleTargetViews(document, targets, 'missing'), [])
})

test('batch history retains provenance, recovers interrupted result links and includes confirmed rollbacks', () => {
  const result = { applyId: 'apply', planId: 'plan', targetId: 'target', status: 'success' }
  const rollback = { applyId: 'rollback', rollbackOf: 'apply', targetId: 'target', status: 'rolled_back' }
  const state = { applicationBatches: [{ id: 'batch', source: { kind: 'rule', id: 'rule', name: 'Original name' }, createdAt: '2026-12-02', targets: [{ targetId: 'target', path: '/original/path', presetName: 'Original preset', planId: 'plan', applyId: '' }] }], targetHistory: { target: [result, rollback] } }
  const batch = ruleApplicationHistory(state, 'rule')[0]
  assert.equal(batch.source.name, 'Original name')
  assert.equal(batch.targets[0].path, '/original/path')
  assert.equal(batch.targets[0].presetName, 'Original preset')
  assert.deepEqual(batch.targets[0].history, [result, rollback])
  assert.deepEqual(ruleApplicationHistory(state, 'other'), [])
})

test('Go-cased history shows rejected attempts even when no native transaction history was written', () => {
  const state = { ApplicationBatches: [{ ID: 'batch', Source: { Kind: 'target', ID: 'target_system' }, CreatedAt: '2026-12-02', Targets: [{ TargetID: 'target_system', Path: '/system', Result: { Status: 'blocked', Issues: [{ Code: 'authorization_denied' }] } }] }] }
  const batch = ruleApplicationHistory(state, 'target_system')[0]
  assert.equal(batch.source.id, 'target_system')
  assert.equal(batch.targets[0].status, 'blocked')
  assert.equal(batch.targets[0].history[0].Issues[0].Code, 'authorization_denied')
})

test('repository status reflects native inspection and ignores rules and previous apply success', () => {
  const view = { target: { id: 'r', kind: 'directory', path: '/repo' }, capabilities: { available: true }, effectivePresetId: 'preset' }
  assert.equal(repositoryTargetStatus(view, null), 'uninspected')
  const inspection = { targetId: 'r', issues: [] }
  assert.equal(repositoryTargetStatus(view, inspection), 'ready')
  view.effectivePresetId = 'changed-but-unapplied'
  assert.equal(repositoryTargetStatus(view, inspection), 'ready')
  inspection.issues.push({ blocking: true })
  assert.equal(repositoryTargetStatus(view, inspection), 'invalid')
  assert.equal(repositoryTargetStatus(view, { Issues: [{ Blocking: true }] }), 'invalid')
  view.capabilities.available = false
  assert.equal(repositoryTargetStatus(view, inspection), 'unavailable')
})

test('native rules do not inherit directory defaults and empty legacy defaults stay out of the rule list', async () => {
 const {ruleInheritedFields,ruleNavigationEntries}=await import('./projectEnvironmentUi.js')
 const document={config:{defaults:{git:{'user.name':{mode:'set',value:'Directory only'}}},presets:[],rules:[]}}
 assert.deepEqual(ruleInheritedFields(document,{id:'target_user'}).git,{})
 assert.deepEqual(ruleInheritedFields(document,{id:'target_system'}).git,{})
 assert.equal(ruleInheritedFields(document,{id:'directory'}).git['user.name'].intent.value,'Directory only')
 assert.deepEqual(ruleNavigationEntries({config:{rules:[]}}).map(row=>row.id),['target_user','target_system'])
 assert.ok(ruleNavigationEntries(document).some(row=>row.id==='defaults'))
})
