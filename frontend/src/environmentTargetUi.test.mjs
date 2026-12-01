import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as icons from 'lucide-vue-next'
import * as ui from './projectEnvironmentUi.js'
import * as skillFileBrowser from './skillFileBrowser.js'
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
  const deps = { vue: { ...vue, Transition: { inheritAttrs: false, setup: (_, { slots }) => () => slots.default?.() } }, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons, '../../projectEnvironmentUi.js': ui, '../../skillFileBrowser.js': skillFileBrowser, '../../../wailsjs/runtime/runtime': { BrowserOpenURL() {} }, ...external }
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
const document = { revision: 'rev-1', config: { presets: [{ id: 'work', name: 'Work', git: { 'user.name': { mode: 'clear' } }, codex: {}, skillIds: ['review'] }], resources: { skills: [{ id: 'review', name: 'Review', contentHash: 'abc123456789012345', files: ['SKILL.md'] }] }, rules: [{ id: 'deep', name: 'Deep rule', path: '/z' }] } }
const targetPlan = () => ({ id: 'plan-exact', revision: 'rev-1', fingerprint: 'opaque-fingerprint', target: { id: 'notes', kind: 'directory', path: '/notes' }, settingPlans: [{ adapter: 'codex', target: { id: 'codex', configPath: '/notes/.codex/config.toml' }, changes: [{ key: 'model', current: [], desired: { value: 'gpt-6' }, operation: 'set', source: { kind: 'preset', name: 'Work' } }], blockers: [], warnings: [] }], skills: { nativePath: '/notes/.agents/skills', desiredIds: ['review'], changes: [{ name: 'Review', path: '/notes/.agents/skills/Review', resourceId: 'review', linkTarget: '/artifacts/abc', operation: 'add_link' }, { name: 'Build', path: '/notes/.agents/skills/Build', resourceId: 'build', operation: 'replace_link' }, { name: 'Old', path: '/notes/.agents/skills/Old', operation: 'archive_entry' }], blockers: [], warnings: [] }, blockers: [], warnings: [], authorizationRequired: false })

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
    await click(host, 'Application Scopes')
    await click(host, 'Open User global')
    assert.match(host.visibleText(), /Primary effective location/)
    assert.match(host.visibleText(), /\/user\/skills/)
    assert.match(host.visibleText(), /Discovery source/)
    assert.match(host.visibleText(), /\/codex\/skills/)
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
    host.state.plans = [targetPlan()]; await flush()
    assert.equal(summaries.at(-1)?.changes, 4)
    assert.equal(summaries.at(-1)?.phase, 'ready')
  } finally { host.unmount() }
})

async function workspace(overrides = {}) {
  const calls = { adds: [], updates: [], deletes: [], plans: [], applies: [], history: [], rollbacks: [] }
  let current = structuredClone(document)
  const wails = {
    GetEnvironmentDocument: async () => current, GetEnvironmentState: async () => ({}), GetEnvironmentTargets: async () => structuredClone(targets),
    PickEnvironmentTargetDirectory: async () => '/new/ordinary-folder',
    AddEnvironmentTarget: async (request) => { calls.adds.push(request); return current = { ...current, revision: 'rev-2' } },
    UpdateEnvironmentTarget: async (request) => { calls.updates.push(request); return current = { ...current, revision: 'rev-3' } },
    DeleteEnvironmentTarget: async (request) => { calls.deletes.push(request); return current },
    PlanEnvironmentTargets: async (request) => { calls.plans.push(request); return [targetPlan()] },
    ApplyEnvironmentTargetPlans: async (plans) => { calls.applies.push(plans); return [{ targetId: 'notes', applyId: 'apply-1', status: 'stale', issues: [] }] },
    GetEnvironmentTargetHistory: async (request) => { calls.history.push(request); return [{ targetId: request.targetId, applyId: 'apply-old', status: 'success', createdAt: '2026-11-30', archive: '/archive/old', issues: [] }] },
    RollbackEnvironmentTarget: async (request) => { calls.rollbacks.push(request); return { targetId: request.targetId, applyId: 'rollback', status: 'rolled_back', rollbackOf: request.applyId, issues: [] } },
    ...overrides,
  }
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(compile('environments/EnvironmentWorkspace.vue', { '../../../wailsjs/go/main/App': wails, '../../../wailsjs/runtime/runtime': { EventsOn() {}, EventsOff() {} } }), { props: {}, i18n })
  await flush(); return { host, calls, i18n }
}

// Production break: repository-only navigation prevents registering non-Git folders and omits built-ins/capabilities.
test('targets view replaces repositories navigation and orders built-ins before ordinary and Git directories', async () => {
  const { host } = await workspace()
  try {
    const nav = host.find((e) => e.type === 'aside' && e.props['aria-label'] === 'Environment views')
    assert.deepEqual(nav.children.filter((e) => e.type === 'button').map((e) => e.props['aria-label']), ['Overview', 'Resource Pool', 'Presets', 'Directory Rules', 'Application Scopes'])
    await click(host, 'Application Scopes')
    const table = host.find((e) => e.props.role === 'table')
    assert.deepEqual(table.children.filter((e) => e.props['data-target-id']).map((e) => e.props['data-target-id']), ['user', 'system', 'gone', 'notes', 'z'])
    const notes = host.find((e) => e.props['data-target-id'] === 'notes')
    assert.match(text(notes), /Codex/); assert.match(text(notes), /Skills/); assert.doesNotMatch(text(notes), /Git/)
    assert.match(text(host.find((e) => e.props['data-target-id'] === 'z')), /Git/)
    await click(host, 'Open User global')
    assert.equal(input(host, 'Scope name').props.disabled, true)
    assert.equal(button(host, 'Remove application scope'), undefined)
  } finally { host.unmount() }
})

// Production break: picker selection registers immediately or binding updates leak rule fallback / built-in names.
test('folder pick does not persist before confirmation and binding saves use current revision without applying', async () => {
  const { host, calls } = await workspace()
  try {
    await click(host, 'Application Scopes'); await click(host, 'Add application scope')
    assert.match(host.visibleText(), /\/new\/ordinary-folder/); assert.deepEqual(calls.adds, [])
    await click(host, 'Cancel'); assert.deepEqual(calls.adds, [])
    await click(host, 'Add application scope'); input(host, 'Scope name').props['onUpdate:modelValue']('Ordinary'); await flush()
    await click(host, 'Confirm')
    assert.deepEqual(calls.adds, [{ revision: 'rev-1', path: '/new/ordinary-folder', name: 'Ordinary' }])
    await click(host, 'Open Notes')
    const drawer = host.find((e) => e.props.role === 'dialog' && e.props['aria-label'] === 'Application scope details')
    assert.match(text(drawer), /Manual binding/); assert.doesNotMatch(text(drawer), /Deep rule/)
    input(host, 'Preset binding').props['onUpdate:modelValue'](''); await flush(); await click(host, 'Save')
    assert.deepEqual(calls.updates, [{ revision: 'rev-2', id: 'notes', name: 'Notes', presetId: '' }]); assert.deepEqual(calls.applies, [])
    await click(host, 'Close application scope'); await click(host, 'Open Zeta')
    assert.match(host.visibleText(), /Deep rule/); assert.match(host.visibleText(), /\/z/)
    assert.match(host.visibleText(), /Review/); assert.ok(host.find((e) => e.props.title === 'abc123456789012345'))
    await click(host, 'Close application scope'); await click(host, 'Open System global'); await click(host, 'Save')
    assert.deepEqual(calls.updates.at(-1), { revision: 'rev-3', id: 'system', presetId: '' })
  } finally { host.unmount() }
})

// Production break: rebuilding plans before apply loses fingerprints and absent confirmation permits native writes.
test('apply sends displayed plan object identity and payload unchanged after confirmation; stale retains preview', async () => {
  const exact = [targetPlan()], snapshot = structuredClone(exact)
  const { host, calls } = await workspace({ PlanEnvironmentTargets: async (request) => { calls.plans.push(request); return exact } })
  try {
    await click(host, 'Application Scopes'); await click(host, 'Preview changes for Notes')
    assert.deepEqual(calls.plans, [{ targetIds: ['notes'] }])
    assert.match(host.visibleText(), /Settings/); assert.match(host.visibleText(), /Skills/)
    for (const operation of ['Add link', 'Replace link', 'Archive entry']) assert.match(host.visibleText(), new RegExp(operation))
    assert.equal(button(host, 'Apply changes').props.disabled, true); assert.deepEqual(calls.applies, [])
    const review = input(host, 'I reviewed these exact native environment changes'); review.props['onUpdate:modelValue'](true); await flush()
    await click(host, 'Apply changes')
    assert.equal(calls.applies[0], exact); assert.equal(calls.applies[0][0], exact[0]); assert.deepEqual(exact, snapshot)
    assert.equal(calls.plans.length, 1); assert.match(host.visibleText(), /Stale/); assert.match(host.visibleText(), /Review/)
    assert.equal(button(host, 'Apply changes').props.disabled, true)
    await click(host, 'Re-preview stale application scopes'); assert.equal(calls.plans.length, 2)
    assert.equal(button(host, 'Apply changes').props.disabled, true)
  } finally { host.unmount() }
})

// Production break: blocked/unavailable targets can apply, or system authorization is suppressed/bypassed.
test('blocked and unavailable targets cannot apply and system authorization remains a visible backend issue', async () => {
  const plan = targetPlan(); plan.target = { id: 'system', kind: 'system', path: '/system/skills' }; plan.authorizationRequired = true
  const { host, calls } = await workspace({ PlanEnvironmentTargets: async () => [plan], ApplyEnvironmentTargetPlans: async (plans) => { calls.applies.push(plans); return [{ targetId: 'system', status: 'blocked', issues: [{ code: 'authorization_required', message: 'System authorization required', blocking: true }] }] } })
  try {
    await click(host, 'Application Scopes')
    assert.equal(button(host, 'Preview changes for Gone').props.disabled, true)
    await click(host, 'Preview changes for System global'); assert.match(host.visibleText(), /System authorization required/)
    input(host, 'I reviewed these exact native environment changes').props['onUpdate:modelValue'](true); await flush(); await click(host, 'Apply changes')
    assert.equal(calls.applies.length, 1); assert.match(host.visibleText(), /authorization_required/)
    await click(host, 'Close preview')
    plan.blockers = [{ code: 'target_unavailable', message: 'Missing target', blocking: true }]
    await click(host, 'Preview changes for System global'); input(host, 'I reviewed these exact native environment changes').props['onUpdate:modelValue'](true); await flush()
    assert.equal(button(host, 'Apply changes').props.disabled, true)
  } finally { host.unmount() }
})

// Production break: history rollback executes on row click without a fresh explicit confirmation.
test('history rollback and target removal require explicit confirmation and history shows rollback result', async () => {
  const { host, calls } = await workspace()
  try {
    await click(host, 'Application Scopes'); await click(host, 'View history for Notes')
    assert.deepEqual(calls.history, [{ targetId: 'notes' }]); assert.match(host.visibleText(), /apply-old/)
    await click(host, 'Rollback apply-old'); assert.deepEqual(calls.rollbacks, [])
    await click(host, 'Cancel'); assert.deepEqual(calls.rollbacks, [])
    await click(host, 'Rollback apply-old'); await click(host, 'Confirm rollback')
    assert.deepEqual(calls.rollbacks, [{ targetId: 'notes', applyId: 'apply-old' }]); assert.match(host.visibleText(), /Rolled back/)
    assert.match(text(host.find((e) => e.props['data-target-id'] === 'notes')), /Rolled back/)
    await click(host, 'Remove application scope'); assert.deepEqual(calls.deletes, [])
    await click(host, 'Confirm removal'); assert.deepEqual(calls.deletes, [{ revision: 'rev-1', id: 'notes' }])
  } finally { host.unmount() }
})

// Production break: source fallback text or translated actions freeze when locale changes while a drawer is open.
test('target controls and raw source identity react to locale without changing the binding draft', async () => {
  const { host, calls, i18n } = await workspace()
  try {
    await click(host, 'Application Scopes'); await click(host, 'Open Zeta')
    input(host, 'Preset binding').props['onUpdate:modelValue']('work'); await flush()
    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.ok(input(host, '预设绑定')); assert.match(host.visibleText(), /Deep rule/); assert.match(host.visibleText(), /目录规则/)
    await click(host, '保存'); assert.equal(calls.updates[0].presetId, 'work')
  } finally { host.unmount() }
})

// Production break: failed rollback compensation can hide its restored status and diagnostic details in history.
test('history preserves failed rollback details and reports native compensation', async () => {
  const { host } = await workspace({ RollbackEnvironmentTarget: async () => ({ targetId: 'notes', applyId: 'failed-rollback', status: 'failed', rolledBack: true, rollbackOf: 'apply-old', issues: [{ code: 'apply_failed', message: 'Native write failed', detail: 'Native write failed: permission denied' }] }) })
  try {
    await click(host, 'Application Scopes'); await click(host, 'View history for Notes'); await click(host, 'Rollback apply-old'); await click(host, 'Confirm rollback')
    const history = host.find((e) => e.type === 'section' && e.props['aria-label'] === 'History')
    assert.match(text(history), /Failed/); assert.match(text(history), /Environment transaction failed/); assert.match(text(history), /Native write failed: permission denied/); assert.match(text(history), /Rolled back/)
  } finally { host.unmount() }
})

// Production break: a failed re-preview clears the current diff/results or replaces the whole workspace with an error.
test('failed stale re-preview retains exact plans, results and usable localized controls', async () => {
  let attempts = 0
  const { host, i18n } = await workspace({ PlanEnvironmentTargets: async () => { if (++attempts > 1) throw { code: 'environment_stale' }; return [targetPlan()] } })
  try {
    await click(host, 'Application Scopes'); await click(host, 'Preview changes for Notes')
    input(host, 'I reviewed these exact native environment changes').props['onUpdate:modelValue'](true); await flush(); await click(host, 'Apply changes')
    const displayed = host.state.plans
    await click(host, 'Re-preview stale application scopes')
    assert.equal(host.state.plans, displayed); assert.match(host.visibleText(), /Configuration changed/)
    assert.match(host.visibleText(), /Archive entry/); assert.match(host.visibleText(), /Stale/)
    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.match(host.visibleText(), /配置已更改/); assert.ok(button(host, '重新预览已过期的生效范围'))
    assert.equal(button(host, '应用更改').props.disabled, true)
  } finally { host.unmount() }
})

// Production break: a failed list refresh after a successful mutation leaves registration/rollback pending and invites a duplicate write.
test('authoritative registration and rollback results survive a following list refresh failure', async () => {
  let reads = 0
  const { host, calls } = await workspace({ GetEnvironmentTargets: async () => { if (++reads > 1) throw 'Target refresh failed'; return structuredClone(targets) } })
  try {
    await click(host, 'Application Scopes'); await click(host, 'Add application scope'); await click(host, 'Confirm')
    assert.equal(calls.adds.length, 1); assert.equal(host.state.document.revision, 'rev-2')
    assert.equal(Boolean(host.find((e) => e.props.role === 'dialog' && e.props['aria-label'] === 'Add application scope')), false)
    assert.match(host.visibleText(), /Target refresh failed/)
    await click(host, 'View history for Notes'); await click(host, 'Rollback apply-old'); await click(host, 'Confirm rollback')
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
    await click(host, 'Application Scopes'); await click(host, 'Add application scope')
    input(host, 'Scope name').props['onUpdate:modelValue']('Ordinary'); await flush(); await click(host, 'Confirm')
    assert.match(host.visibleText(), /Configuration changed/); assert.match(host.visibleText(), /\/new\/ordinary-folder/)
    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.match(host.visibleText(), /配置已更改/); assert.equal(input(host, '范围名称').props.value, 'Ordinary')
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
    GetEnvironmentTargets: async () => ++reads === 2 ? oldRead : structuredClone(currentViews),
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
    await click(host, 'Application Scopes'); await click(host, 'Refresh scope status'); assert.equal(reads, 2)
    await click(host, 'Open Notes')
    input(host, 'Preset binding').props['onUpdate:modelValue'](''); await flush(); await click(host, 'Save')
    assert.equal(reads, 3); assert.equal(host.state.document.revision, 'rev-unbound')
    assert.match(text(host.find((e) => e.props['data-target-id'] === 'notes')), /Unbound/)
    resolveOldRead(oldViews); await flush()
    const row = text(host.find((e) => e.props['data-target-id'] === 'notes'))
    assert.match(row, /Unbound/); assert.doesNotMatch(row, /Manual binding/)
    await click(host, 'Close application scope'); await click(host, 'Open Notes')
    input(host, 'Scope name').props['onUpdate:modelValue']('Renamed'); await flush(); await click(host, 'Save')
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
    await click(host, 'Application Scopes'); await click(host, 'Preview changes for Notes')
    input(host, 'I reviewed these exact native environment changes').props['onUpdate:modelValue'](true); await flush()
    assert.equal(button(host, 'Apply changes').props.disabled, false)
    currentViews.find((view) => view.target.id === 'z').capabilities.available = false
    await click(host, 'Refresh scope status')
    assert.match(text(host.find((e) => e.props['data-target-id'] === 'z')), /Blocked/)
    assert.equal(button(host, 'Apply changes').props.disabled, true)
    assert.ok(input(host, 'I reviewed these exact native environment changes'))
    assert.equal(host.state.plans, exact); assert.deepEqual(exact, snapshot)
    await host.state.applyDisplayedPlans(exact); await flush()
    assert.equal(calls.applies.length, 0)
    currentViews.find((view) => view.target.id === 'z').capabilities.available = true
    await click(host, 'Refresh scope status')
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
    GetEnvironmentTargets: async () => ++reads === 2 ? oldRead : structuredClone(reads > 2 ? nextViews : targets),
    UpdateEnvironmentTarget: (request) => { requests.push(request); return mutation },
  })
  try {
    await click(host, 'Application Scopes'); await click(host, 'Refresh scope status'); await click(host, 'Open Notes')
    input(host, 'Preset binding').props['onUpdate:modelValue'](''); await flush(); await click(host, 'Save')
    assert.equal(requests.length, 1); assert.equal(reads, 2)
    resolveOldRead(staleViews); await flush()
    assert.match(text(host.find((e) => e.props['data-target-id'] === 'notes')), /^Notes\/notes/)
    resolveMutation(saved); await flush()
    assert.equal(reads, 3); assert.equal(host.state.document.revision, 'rev-unbound')
    assert.match(text(host.find((e) => e.props['data-target-id'] === 'notes')), /Unbound/)
  } finally { resolveOldRead(staleViews); resolveMutation(saved); await flush(); host.unmount() }
})

// Break: a drawer already open when apply completes keeps its stale history.
test('open target drawer merges a newly completed apply into visible history', async () => {
  const result = { targetId: 'notes', applyId: 'apply-new', status: 'success', createdAt: '2026-12-01', archive: 'archives/new', issues: [] }
  const { host } = await workspace({ ApplyEnvironmentTargetPlans: async () => [result] })
  try {
    await click(host, 'Application Scopes'); await click(host, 'Open Notes'); await click(host, 'Preview changes for Notes')
    input(host, 'I reviewed these exact native environment changes').props['onUpdate:modelValue'](true); await flush()
    await click(host, 'Apply changes')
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
    await click(host, 'Application Scopes'); await click(host, 'View history for Notes')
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
    await click(host, 'Application Scopes'); await click(host, 'Add application scope'); await click(host, 'Cancel')
    i18n.global.locale.value = 'zh-CN'; await flush()
    await click(host, '添加生效范围'); await click(host, '取消')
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
    await click(host, 'Application Scopes'); await click(host, 'View history for Notes')
    assert.match(host.visibleText(), /Environment transaction failed\. Review the diagnostic details\./)
    assert.ok(host.visibleText().includes(detail)); assert.ok(host.visibleText().includes(nativeMessage))
    i18n.global.locale.value = 'zh-CN'; await flush()
    assert.match(host.visibleText(), /环境事务失败。请查看诊断详情。/)
    assert.doesNotMatch(host.visibleText(), /Environment transaction failed|Untranslated known application issue/)
    assert.ok(host.visibleText().includes(detail)); assert.ok(host.visibleText().includes(nativeMessage))
    assert.equal(host.find((e) => e.type === 'raw'), undefined)
  } finally { host.unmount() }
})
