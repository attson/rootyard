import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as icons from 'lucide-vue-next'
import * as tokenEstimateUi from './tokenEstimateUi.js'
import * as settingFields from './settingFields.js'
import * as dialogFocus from './dialogFocus.js'
import * as projectEnvironmentUi from './projectEnvironmentUi.js'
import * as skillFileBrowser from './skillFileBrowser.js'
import * as skillDiscoveryPathsUi from './skillDiscoveryPathsUi.js'
import * as toolPoolUi from './toolPoolUi.js'
import * as toolPresetUi from './toolPresetUi.js'
import * as launchEnvPresets from './launchEnvPresets.js'
import en from './i18n/messages/en.js'
import zhCN from './i18n/messages/zh-CN.js'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'

const text = node => node.type === '#comment' ? '' : node.text + node.children.map(text).join('')
const flush = async () => { for (let n = 0; n < 12; n++) await vue.nextTick() }
const button = (host, label) => host.find(node => node.type === 'button' && (node.props['aria-label'] === label || text(node).trim() === label))
const click = async (host, label) => { const control = button(host, label); assert.ok(control, label); await control.props.onClick(); await flush() }
const targetOrder = host => {
  const table = host.find(node => node.props.class?.includes?.('target-table'))
  const all = node => [node, ...node.children.flatMap(all)]
  return all(table).filter(node => node.props['data-target-id']).map(node => node.props['data-target-id'])
}
function compile(name, cache = new Map()) {
  const url = new URL(`./components/${name}`, import.meta.url)
  if (cache.has(url.href)) return cache.get(url.href)
  const source = fs.readFileSync(url, 'utf8')
  const dependencies = { vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons, '../../tokenEstimateUi.js': tokenEstimateUi, '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../projectEnvironmentUi.js': projectEnvironmentUi, '../../skillFileBrowser.js': skillFileBrowser, '../../skillDiscoveryPathsUi.js': skillDiscoveryPathsUi, '../../toolPoolUi.js': toolPoolUi, '../../toolPresetUi.js': toolPresetUi, '../../launchEnvPresets.js': launchEnvPresets, '../../../wailsjs/go/main/App': {}, '../../../wailsjs/runtime/runtime': { BrowserOpenURL() {} } }
  for (const [, path] of source.matchAll(/import \w+ from '([^']+\.vue)'/g)) dependencies[path] = compile(new URL(path, url).pathname.split('/components/')[1], cache)
  const component = compileComponent(source, dependencies); cache.set(url.href, component); return component
}
const skill = (id, hash = `hash-${id}`) => ({ id, name: id, description: `${id} description`, contentHash: hash, files: ['SKILL.md'] })
const documentFor = (skills = [skill('one')], revision = 'r1') => projectEnvironmentUi.normalizeEnvironmentDocument({ revision, config: { resources: { skills }, targets: [{ id: 'one', kind: 'directory', name: 'One', path: '/one' }, { id: 'two', kind: 'directory', name: 'Two', path: '/two' }] } })
const skillEstimate = (item, count = 123) => ({ skillId: item.id, contentHash: item.contentHash, entryTokens: count, bodyTokens: 25, additionalTokens: 30, textFiles: 2, skippedFiles: 0, complete: true })
const targetResponse = (id = 'one', revision = 'r1', more = {}) => ({ revision, method: 'local-text-v1', skills: [], target: { targetId: id, managed: true, skillCount: 1, entryTokens: 12, bodyTokens: 25, additionalTokens: 30, configTokens: 10, clients: [{ tool: 'codex', configTokens: 10 }], warnings: [], complete: true, ...more } })
function mount(name, props, beforeMount) { const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } }); return { ...mountVueComponent(compile(`environments/${name}.vue`), { props, i18n, beforeMount }), i18n } }
function drawerProps(extra = {}) { return { readOnly: true, view: { target: { id: 'one', kind: 'directory', name: 'One', path: '/one' }, capabilities: { available: true } }, document: documentFor(), save: async () => {}, remove: async () => {}, rollback: async () => {}, ...extra } }
function poolProps(extra = {}) { return { saveItem: async () => {}, deleteItem: async () => {}, ignoreItem: async () => {}, restoreItem: async () => {}, replaceItem: async () => {}, savePreset: async () => {}, document: documentFor(), readSkillFile: async () => 'body', openSkillArtifact: async () => {}, loadScanRoots: async () => [], saveScanRoots: async () => {}, deleteScanRoot: async () => {}, pickScanRoot: async () => '', loadSkillDiscoveryPaths: async () => ({ builtInPaths: [], customPaths: [] }), saveSkillDiscoveryPaths: async () => {}, startScan: async () => {}, acceptCandidate: async () => {}, ...extra } }
function managerProps(extra = {}) {
  const document = extra.document || documentFor()
  return { document, directoryOnly: true, targets: document.config.targets.map(target => ({ target, capabilities: { available: true } })), pickDirectory: async () => '', addTarget: async () => {}, saveTarget: async () => {}, removeTarget: async () => {}, refreshTargets: async () => {}, loadHistory: async () => [], rollback: async () => {}, ...extra }
}

const observedSkill = (path = '/native/review') => ({ name: 'review', description: 'Observed native review', scope: 'user', path })
const inspectionFor = (id = 'one', skills = [observedSkill()]) => ({ targetId: id, settings: [{ target: { adapter: 'git', configPath: '/repo/.git/config' }, values: { 'user.name': [{ value: 'Person' }] } }], skills, issues: [] })
const availableResponse = (id = 'one', revision = 'r1', skills = [observedSkill()], more = {}) => ({ ...targetResponse(id, revision, { source: 'available', managed: false, ...more }), availableSkills: skills.map(item => ({ ...item, ...skillEstimate(skill(item.name)) })) })

test('repository rows replace capability and status columns with Skill count and Token breakdown', async () => {
  const oneSkills = [observedSkill('/one/a'), { ...observedSkill('/one/b'), name: 'build' }]
  const inspections = [inspectionFor('one', oneSkills), inspectionFor('two', [])]
  const requests = []
  const host = mount('EnvironmentTargetManager', managerProps({ inspections, estimateTokens: async request => {
    requests.push(request)
    const skills = request.targetId === 'one' ? oneSkills : []
    return availableResponse(request.targetId, 'r1', skills, request.targetId === 'one'
      ? { entryTokens: 5797, bodyTokens: 124153, additionalTokens: 1729581, configTokens: 0, complete: false }
      : { entryTokens: 0, bodyTokens: 0, additionalTokens: 0, configTokens: 0, skillCount: 0 })
  } }))
  try {
    await flush()
    assert.deepEqual(requests.map(request => request.targetId).sort(), ['one', 'two'])
    assert.ok(button(host, 'Sort by Skill count'))
    assert.ok(button(host, 'Sort by Token estimate'))
    assert.match(host.visibleText(), /Skill count/)
    assert.match(host.visibleText(), /≈ 5.8K/)
    const trigger = host.find(node => node.props.class === 'token-trigger')
    trigger.props.onFocus({ currentTarget: { getBoundingClientRect: () => ({ top: 200, right: 500, bottom: 224 }) } })
    await flush()
    assert.match(host.visibleText(), /Skill catalog entries.*≈ 5.8K.*SKILL\.md bodies.*≈ 124.2K.*Additional text files.*≈ 1.7M.*configuration.*≈ 0.*All-text scenario total.*≈ 1.9M/s)
    assert.equal(trigger.props['aria-label'].includes('≈ 5,797 tokens'), true)
    const tooltip = host.find(node => node.props.role === 'tooltip')
    assert.equal(tooltip.props.style.left, '240px')
    assert.equal(tooltip.props.style.top, '230px')
    assert.equal(trigger.props['aria-describedby'], 'repository-token-breakdown')
    assert.match(host.visibleText(), /Incomplete estimate/)
    trigger.props.onBlur()
    await flush()
    assert.equal(host.find(node => node.props.role === 'tooltip'), undefined)
    assert.doesNotMatch(host.visibleText(), /CapabilitiesStatus/)
  } finally { host.unmount() }
})

test('repository metric sorting waits for a three-concurrent Token queue and keeps unavailable values last', async () => {
  const counts = { a: 2, b: 5, c: 3, d: 1, e: 4 }
  const tokens = { a: 50, c: 40, d: 20, e: 30 }
  const document = documentFor([], 'r1')
  document.config.targets = Object.keys(counts).map(id => ({ id, kind: 'directory', name: id.toUpperCase(), path: `/${id}` }))
  const skillsByID = Object.fromEntries(Object.entries(counts).map(([id, count]) => [id, Array.from({ length: count }, (_, index) => ({ ...observedSkill(`/${id}/${index}`), name: `${id}-${index}` }))]))
  const inspections = Object.keys(counts).map(id => inspectionFor(id, skillsByID[id]))
  const pending = [], active = { count: 0, max: 0 }
  const host = mount('EnvironmentTargetManager', managerProps({ document, inspections, estimateTokens: request => new Promise((resolve, reject) => {
    active.count++; active.max = Math.max(active.max, active.count)
    pending.push({ request, resolve: value => { active.count--; resolve(value) }, reject: cause => { active.count--; reject(cause) } })
  }) }))
  const finish = async (id, failed = false) => {
    const item = pending.find(entry => entry.request.targetId === id)
    assert.ok(item, `${id} was queued`)
    if (failed) item.reject(new Error('token_estimate_unavailable'))
    else item.resolve(availableResponse(id, 'r1', skillsByID[id], { entryTokens: tokens[id], bodyTokens: 0, additionalTokens: id === 'd' ? 1000 : 0, configTokens: 0, skillCount: counts[id] }))
    await flush()
  }
  try {
    await flush()
    assert.equal(pending.length, 3)
    assert.equal(active.max, 3)
    await click(host, 'Sort by Skill count')
    assert.deepEqual(targetOrder(host), ['b', 'e', 'c', 'a', 'd'])
    await click(host, 'Directory tree')
    assert.deepEqual(targetOrder(host), ['b', 'e', 'c', 'a', 'd'])
    await click(host, 'List view')
    await click(host, 'Sort by Skill count')
    assert.deepEqual(targetOrder(host), ['d', 'a', 'c', 'e', 'b'])
    await click(host, 'Sort by Token estimate')
    assert.deepEqual(targetOrder(host), ['d', 'a', 'c', 'e', 'b'], 'rows stay stable while Token sorting is prepared')
    assert.equal(button(host, 'Sort by Token estimate').parent.props['aria-busy'], 'true')
    await finish('a'); await finish('b', true); await finish('c')
    assert.equal(pending.length, 5)
    assert.equal(active.max, 3)
    assert.deepEqual(targetOrder(host), ['d', 'a', 'c', 'e', 'b'])
    await finish('d'); await finish('e')
    assert.deepEqual(targetOrder(host), ['a', 'c', 'e', 'd', 'b'])
    assert.equal(button(host, 'Sort by Token estimate').parent.props['aria-sort'], 'descending')
    assert.equal(button(host, 'Sort by Token estimate').parent.props['aria-busy'], undefined)
    await click(host, 'Sort by Token estimate')
    assert.deepEqual(targetOrder(host), ['d', 'e', 'c', 'a', 'b'])
  } finally { host.unmount() }
})

test('repository Token estimates start only when observed rows enter the scroll viewport', async () => {
  const inspections = [inspectionFor('one'), inspectionFor('two')]
  const requests = [], observers = []
  const previousObserver = globalThis.IntersectionObserver
  class FakeIntersectionObserver {
    constructor(callback, options) { this.callback = callback; this.options = options; this.elements = new Set(); this.disconnected = false; observers.push(this) }
    observe(element) { this.elements.add(element) }
    unobserve(element) { this.elements.delete(element) }
    disconnect() { this.disconnected = true; this.elements.clear() }
  }
  const host = mount('EnvironmentTargetManager', managerProps({ inspections, estimateTokens: request => new Promise(resolve => requests.push({ request, resolve })) }), () => { globalThis.IntersectionObserver = FakeIntersectionObserver })
  try {
    await flush()
    assert.equal(observers.length, 1)
    assert.equal(requests.length, 0)
    const one = host.find(node => node.props['data-target-id'] === 'one')
    observers[0].callback([{ target: one, isIntersecting: true }]); await flush()
    assert.deepEqual(requests.map(item => item.request.targetId), ['one'])
    host.unmount()
    assert.equal(observers[0].disconnected, true)
    requests[0].resolve(availableResponse('one')); await flush()
    assert.equal(requests.length, 1)
  } finally {
    if (!observers[0]?.disconnected) host.unmount()
    if (previousObserver === undefined) delete globalThis.IntersectionObserver
    else globalThis.IntersectionObserver = previousObserver
  }
})

test('repository Token cache invalidates only the repository whose observed Skills changed', async () => {
  const skillsByID = { one: [observedSkill('/one/review')], two: [observedSkill('/two/review')] }
  const requests = []
  const host = mount('EnvironmentTargetManager', managerProps({
    inspections: [inspectionFor('one', skillsByID.one), inspectionFor('two', skillsByID.two)],
    estimateTokens: async request => {
      requests.push(request)
      return availableResponse(request.targetId, 'r1', skillsByID[request.targetId])
    },
  }))
  try {
    await flush()
    assert.deepEqual(requests.map(item => item.targetId).sort(), ['one', 'two'])
    await click(host, 'Directory tree'); await click(host, 'List view')
    assert.equal(requests.length, 2)
    skillsByID.one = [{ ...skillsByID.one[0], description: 'Changed observation' }]
    host.props.inspections = [inspectionFor('one', skillsByID.one), inspectionFor('two', skillsByID.two)]
    await flush()
    assert.deepEqual(requests.map(item => item.targetId), ['one', 'two', 'one'])
  } finally { host.unmount() }
})

test('pending Token sorting follows the latest filtered repository set without applying an older subset', async () => {
  const inspections = [inspectionFor('one'), inspectionFor('two')]
  const pending = [], previousObserver = globalThis.IntersectionObserver
  class FakeIntersectionObserver { constructor() {} observe() {} unobserve() {} disconnect() {} }
  const host = mount('EnvironmentTargetManager', managerProps({ inspections, estimateTokens: request => new Promise(resolve => pending.push({ request, resolve })) }), () => { globalThis.IntersectionObserver = FakeIntersectionObserver })
  try {
    await flush()
    const search = host.find(node => node.type === 'input' && node.props['aria-label'] === 'Search directories')
    search.props['onUpdate:modelValue']('One'); await flush()
    await click(host, 'Sort by Token estimate')
    assert.deepEqual(pending.map(item => item.request.targetId), ['one'])
    search.props['onUpdate:modelValue'](''); await flush()
    assert.deepEqual(pending.map(item => item.request.targetId), ['one', 'two'])
    pending[0].resolve(availableResponse('one', 'r1', undefined, { entryTokens: 10, bodyTokens: 0, additionalTokens: 0, configTokens: 0 })); await flush()
    assert.equal(button(host, 'Sort by Token estimate').parent.props['aria-busy'], 'true')
    assert.deepEqual(targetOrder(host), ['one', 'two'])
    pending[1].resolve(availableResponse('two', 'r1', undefined, { entryTokens: 20, bodyTokens: 0, additionalTokens: 0, configTokens: 0 })); await flush()
    assert.equal(button(host, 'Sort by Token estimate').parent.props['aria-busy'], undefined)
    assert.deepEqual(targetOrder(host), ['two', 'one'])
  } finally {
    host.unmount()
    if (previousObserver === undefined) delete globalThis.IntersectionObserver
    else globalThis.IntersectionObserver = previousObserver
  }
})

test('repository Skills loads actual unbound native estimates lazily without a Token tab', async () => {
  const requests = []
  const host = mount('EnvironmentTargetDrawer', drawerProps({ inspection: inspectionFor(), estimateTokens: async request => { requests.push(request); return availableResponse() } }))
  try {
    await flush(); assert.deepEqual(requests, [])
    assert.ok(!button(host, 'Token estimate'))
    await click(host, 'Application history'); assert.deepEqual(requests, [])
    let focused = ''
    host.find(node => node.props.role === 'dialog').querySelector = selector => ({ focus() { focused = selector } })
    host.find(node => node.props.class === 'drawer-tabs app-tabs').props.onKeydown({ key: 'ArrowRight', preventDefault() {} }); await flush()
    assert.equal(focused, '[data-detail-tab="configuration"]')
    await click(host, 'Skills')
    assert.deepEqual(requests, [{ targetId: 'one', revision: 'r1', scope: 'available' }])
    assert.match(host.visibleText(), /≈ 67/)
    assert.match(host.visibleText(), /≈ 123/)
    assert.doesNotMatch(host.visibleText(), /No context total is measured|Applied native configuration may differ/)
    assert.ok(host.find(node => node.props.title?.includes('native Skill sources')))
    await click(host, 'Git'); await click(host, 'Skills'); assert.equal(requests.length, 1)
  } finally { host.unmount() }
})

test('native estimate refresh rejects changed observations and stale pending responses', async () => {
  const pending = []
  const host = mount('EnvironmentTargetDrawer', drawerProps({ inspection: inspectionFor(), estimateTokens: request => new Promise(resolve => pending.push({ request, resolve })) }))
  try {
    await click(host, 'Skills'); assert.doesNotMatch(host.visibleText(), /≈ 0/)
    host.props.inspecting = true; await flush()
    pending[0].resolve(availableResponse('one','r1',undefined,{entryTokens:999})); await flush()
    assert.doesNotMatch(host.visibleText(), /999/)
    const changed = [{ ...observedSkill(), description: 'Changed native description' }]
    host.props.inspection = inspectionFor('one', changed); host.props.inspecting = false; await flush()
    pending[1].resolve(availableResponse()); await flush()
    assert.ok(button(host, 'Retry')); assert.doesNotMatch(host.visibleText(), /≈ 67/)
    await click(host, 'Retry'); pending[2].resolve(availableResponse('one','r1',changed)); await flush(); assert.match(host.visibleText(), /≈ 67/)
    host.props.document = documentFor([], 'r2'); await flush(); assert.doesNotMatch(host.visibleText(), /≈ 67/)
    pending[3].resolve(availableResponse('one','r2',changed,{entryTokens:2})); await flush(); assert.match(host.visibleText(), /≈ 57/)
    host.props.view = { target: { id:'two',kind:'directory',path:'/two' },capabilities:{available:true} }; host.props.inspection = inspectionFor('two'); await flush()
    await click(host, 'Skills'); assert.equal(pending.at(-1).request.targetId, 'two')
  } finally { host.unmount() }
})

test('wrong revision is retryable and complete native zero remains measured', async () => {
  let retry = false
  const host = mount('EnvironmentTargetDrawer', drawerProps({ inspection:inspectionFor('one',[]), estimateTokens:async()=>retry ? availableResponse('one','r1',[],{entryTokens:0,bodyTokens:0,additionalTokens:0,skillCount:0}) : availableResponse('one','old',[]) }))
  try {
    await click(host,'Skills'); assert.ok(button(host,'Retry')); assert.doesNotMatch(host.visibleText(), /≈ 0/)
    retry = true; await click(host,'Retry'); assert.match(host.visibleText(), /≈ 0/); assert.doesNotMatch(host.visibleText(), /No context total/)
  } finally { host.unmount() }
})

test('shared breakdown marks partial totals and shows optional files and client inventory limits', async () => {
  const host = mount('EnvironmentTokenEstimate', { target: true, estimate: { ...targetResponse().target, method: 'local-text-v1', complete: false, warnings: ['missing_artifact'] } })
  try {
    assert.match(host.visibleText(), /Incomplete estimate/); assert.match(host.visibleText(), /partial/)
    assert.match(host.visibleText(), /Additional text files \(optional\)/)
    assert.match(host.visibleText(), /clients need not run together/)
    assert.match(host.visibleText(), /missing_artifact/); assert.ok(button(host, 'Retry'))
    host.i18n.global.locale.value = 'zh-CN'; await flush(); assert.match(host.visibleText(), /估算不完整/)
  } finally { host.unmount() }
})

test('Skills table requests only IDs with revision and displays estimates in package members and standalone rows', async () => {
  const requests = [], doc = documentFor([skill('one'), skill('two')])
  doc.config.resources.skillPackages = [{ id: 'package', name: 'Package', source: 'synthetic', members: [{ name: 'one', skillId: 'one' }] }]
  const host = mount('EnvironmentResourcePoolManager', poolProps({ document: doc, estimateTokens: async request => { requests.push(request); return { revision: request.revision, method: 'local-text-v1', skills: doc.config.resources.skills.map((item, n) => skillEstimate(item, 123 + n)) } } }))
  try {
    await flush(); assert.deepEqual(requests, [])
    await click(host, 'Skills'); assert.deepEqual(requests, [{ revision: 'r1', skillIds: ['one', 'two'] }])
    assert.match(host.visibleText(), /Entry tokens \(est.\)/); assert.match(host.visibleText(), /≈ 123/); assert.match(host.visibleText(), /≈ 124/)
    await click(host, 'one'); assert.ok(host.find(node => node.props.class === 'skill-heading')); assert.match(host.visibleText(), /Body/)
    host.i18n.global.locale.value = 'zh-CN'; await flush(); assert.match(host.visibleText(), /入口 Token（估算）/)
  } finally { host.unmount() }
})

test('Skills ignore pending old revisions and hash mismatches remain unavailable until retry', async () => {
  const pending = []
  const host = mount('EnvironmentResourcePoolManager', poolProps({ estimateTokens: request => new Promise(resolve => pending.push({ request, resolve })) }))
  try {
    await click(host, 'Skills'); assert.doesNotMatch(host.visibleText(), /≈ 0/)
    host.props.document = documentFor([skill('one', 'new-hash')], 'r2'); await flush()
    pending[0].resolve({ revision: 'r1', method: 'local-text-v1', skills: [skillEstimate(skill('one'), 999)] }); await flush(); assert.doesNotMatch(host.visibleText(), /999/)
    pending[1].resolve({ revision: 'r2', method: 'local-text-v1', skills: [skillEstimate(skill('one'), 999)] }); await flush()
    assert.match(host.visibleText(), /Unavailable/); assert.doesNotMatch(host.visibleText(), /999/)
    await click(host, 'Retry estimates'); pending[2].resolve({ revision: 'r2', method: 'local-text-v1', skills: [skillEstimate(skill('one', 'new-hash'))] }); await flush()
    assert.match(host.visibleText(), /≈ 123/)
  } finally { host.unmount() }
})

test('repository rows expose only Details and preserve configuration/history navigation', async () => {
  const requests = [], doc = documentFor()
  const host = mount('EnvironmentTargetManager', { document: doc, directoryOnly: true, targets: doc.config.targets.map(target => ({ target, capabilities: { available: true } })), estimateTokens: async request => { requests.push(request); return availableResponse(request.targetId) }, pickDirectory: async () => '', addTarget: async () => {}, saveTarget: async () => {}, removeTarget: async () => {}, refreshTargets: async () => {}, loadHistory: async () => [], rollback: async () => {} })
  try {
    assert.ok(!button(host, 'Estimate tokens for Two'))
    await click(host, 'View details for Two'); assert.deepEqual(requests, [])
    assert.equal(button(host, 'Current configuration').props['aria-selected'], true)
    await click(host, 'Application history'); assert.equal(button(host, 'Application history').props['aria-selected'], true)
  } finally { host.unmount() }
})

test('Skill batches stop queueing work after leaving the Skills view and ignore an unmounted response', async () => {
  const doc = documentFor(Array.from({ length: 257 }, (_, n) => skill(`s${n}`)))
  const pending = []
  const host = mount('EnvironmentResourcePoolManager', poolProps({ document: doc, estimateTokens: request => new Promise(resolve => pending.push({ request, resolve })) }))
  await click(host, 'Skills')
  assert.equal(pending[0].request.skillIds.length, 256)
  await click(host, 'Settings')
  pending[0].resolve({ revision: 'r1', method: 'local-text-v1', skills: doc.config.resources.skills.slice(0,256).map(item => skillEstimate(item)) }); await flush()
  assert.equal(pending.length, 1)
  await click(host, 'Skills')
  pending[1].resolve({ revision: 'r1', method: 'local-text-v1', skills: doc.config.resources.skills.slice(0,256).map(item => skillEstimate(item)) }); await flush()
  assert.equal(pending[2].request.skillIds.length, 1)
  host.unmount()
  pending[2].resolve({ revision: 'r1', method: 'local-text-v1', skills: [skillEstimate(doc.config.resources.skills[256])] }); await flush()
})

test('known backend estimate diagnostics reuse localized statuses while unknown diagnostics stay visible', async () => {
  const host = mount('EnvironmentTokenEstimate', { target: true, estimate: { ...targetResponse().target, method: 'local-text-v1', complete: false, warnings: ['One or more Skill artifacts could not be fully estimated.', 'synthetic unknown diagnostic'] } })
  try {
    host.i18n.global.locale.value = 'zh-CN'; await flush()
    assert.match(host.visibleText(), /估算不完整/)
    assert.doesNotMatch(host.visibleText(), /One or more Skill artifacts/)
    assert.match(host.visibleText(), /synthetic unknown diagnostic/)
    host.props.estimate = { ...targetResponse().target, method: 'local-text-v1', managed: false, warnings: ['This scope has no managed AI context.'] }; await flush()
    assert.match(host.visibleText(), /未测算上下文合计/)
    assert.doesNotMatch(host.visibleText(), /This scope has no managed AI context/)
    host.props.target = false
    host.props.estimate = { ...skillEstimate(skill('one')), method: 'local-text-v1', complete: false, error: 'Skill artifact unavailable, changed, or exceeds the estimate limit.' }; await flush()
    assert.match(host.visibleText(), /估算不完整/)
    assert.doesNotMatch(host.visibleText(), /Skill artifact unavailable/)
    host.props.estimate = { ...host.props.estimate, error: 'synthetic read failure' }; await flush()
    assert.match(host.visibleText(), /synthetic read failure/)
  } finally { host.unmount() }
})


test('Skill header shows compact counts while Files and Details preserve file selection', async () => {
  const reads = []
  const item = { ...skill('review'), description: 'Long description '.repeat(80), files: ['SKILL.md','references/check.md'] }
  const host = mount('EnvironmentSkillDrawer', { skill: item, tokenState: { estimate: { ...skillEstimate(item,145), bodyTokens:4663, additionalTokens:26484, method:'local-text-v1' } }, usage:{presets:[{id:'work',name:'Work'}],targets:[]}, readSkillFile: async request => { reads.push(request); return '# Selected body' }, openSkillArtifact:async()=>{} })
  try {
    await flush()
    assert.equal(button(host, 'Files').props['aria-selected'], true)
    assert.ok(!button(host, 'Token estimate'), 'Skill drawer should have no Token tab')
    assert.ok(host.find(node => node.props.class === 'skill-heading'))
    assert.equal(host.find(node => node.props.id === 'skill-review-details').style.display, 'none')
    assert.notEqual(host.find(node => node.props.id === 'skill-review-files').style.display, 'none')
    await click(host, 'View source')
    assert.match(host.visibleText(), /≈ 31.3K/)
    const total = host.find(node => node.type === 'dd' && text(node) === '≈ 31.3K')
    assert.equal(total.props['aria-label'], '≈ 31,292 tokens')
    await click(host, 'Details')
    assert.match(host.visibleText(), /Long description|Content hash|Work/)
    await click(host, 'Files')
    assert.equal(host.state.viewMode, 'source')
    assert.equal(host.state.selectedPath, 'SKILL.md')
    assert.equal(reads.length, 1)
    let focused = ''
    host.find(node => node.props.role === 'dialog').querySelector = selector => ({ focus() { focused = selector } })
    host.find(node => node.props.role === 'tablist').props.onKeydown({ key: 'End', preventDefault() {} }); await flush()
    assert.equal(button(host, 'Details').props['aria-selected'], true)
    assert.equal(focused, '[data-skill-tab="details"]')
    await click(host, 'Details')
    host.props.skill = { ...item, id:'other' }; await flush()
    assert.equal(button(host, 'Files').props['aria-selected'], true)
    assert.equal(reads.length, 2)
  } finally { host.unmount() }
})


test('Skill list and repository client rows abbreviate millions while tooltips retain full estimates', async () => {
  const doc = documentFor()
  const host = mount('EnvironmentResourcePoolManager', poolProps({ document:doc, estimateTokens:async()=>({revision:'r1',method:'local-text-v1',skills:[skillEstimate(doc.config.resources.skills[0],1200000)]}) }))
  try {
    await click(host, 'Skills')
    assert.match(host.visibleText(), /≈ 1.2M/)
    assert.ok(host.find(node => node.props.title?.startsWith('≈ 1,200,000 tokens')))
  } finally { host.unmount() }
  const target = mount('EnvironmentTokenEstimate', { target:true, estimate:{...targetResponse().target,configTokens:1200000,clients:[{tool:'claude',configTokens:1200000}],method:'local-text-v1'} })
  try {
    assert.ok(target.find(node=>node.type==='dd'&&text(node)==='≈ 1.2M'&&node.props.title==='≈ 1,200,000 tokens'))
  } finally { target.unmount() }
})


test('compact token header keeps loading, incomplete, failure and retry states without explanatory paragraphs', async () => {
  const host = mount('EnvironmentTokenEstimate', { compact:true, loading:true })
  try {
    assert.match(host.visibleText(), /…/)
    assert.doesNotMatch(host.visibleText(), /≈ 0|per-request usage/)
    host.props.loading = false; host.props.estimate = { ...skillEstimate(skill('one'),145), bodyTokens:4663,additionalTokens:26484,complete:false,method:'local-text-v1' }; await flush()
    assert.match(host.visibleText(), /≈ 31.3K/)
    assert.ok(host.find(node=>node.props.title?.includes('Incomplete estimate')))
    assert.ok(button(host, 'Retry'))
    assert.doesNotMatch(host.visibleText(), /Entries, bodies|Local text heuristic|Text files counted/)
    host.props.estimate = null; host.props.error = new Error('token_estimate_stale'); await flush()
    assert.match(host.visibleText(), /Unavailable/)
    assert.ok(button(host, 'Retry'))
    host.i18n.global.locale.value='zh-CN';await flush()
    assert.match(host.visibleText(), /不可用/)
  } finally { host.unmount() }
})


test('reveal belongs to selected provider header and resets on provider and inspection changes', async () => {
  const fields = [...settingFields.effectiveSettingFields(), {adapter:'codex',key:'custom.private',type:'string',sensitive:true,enabled:true,custom:true}]
  const inspection = inspectionFor()
  inspection.settings.push({target:{adapter:'codex',configPath:'/repo/.codex/config.toml'},values:{'custom.private':[{value:'private-observed'}]}})
  const host = mount('EnvironmentCurrentConfiguration', { inspection,settingFields:fields })
  try {
    assert.ok(!button(host,'Show value'))
    await click(host,'Codex')
    const reveal = button(host,'Show value'); assert.ok(reveal)
    assert.ok(reveal.parent.props.class === 'provider-heading')
    await click(host,'Show value'); assert.match(host.visibleText(), /private-observed/)
    await click(host,'Skills'); assert.ok(!button(host,'Hide value')); assert.ok(!button(host,'Show value'))
    await click(host,'Codex'); assert.ok(button(host,'Show value')); assert.doesNotMatch(host.visibleText(), /private-observed/)
    await click(host,'Show value'); host.props.inspection = structuredClone(inspection); await flush(); assert.ok(button(host,'Show value')); assert.doesNotMatch(host.visibleText(), /private-observed/)
  } finally {host.unmount()}
})

test('native estimates retain distinct paths, partial state, and separate Codex configuration counts', async () => {
  const skills = [observedSkill('/user/review'),{...observedSkill('/system/review'),scope:'system'}]
  const inspection = inspectionFor('one',skills)
  inspection.settings.push({target:{adapter:'codex',configPath:'/repo/.codex/config.toml'},values:{model:[{value:'gpt-6'}]}})
  const response = availableResponse('one','r1',skills,{complete:false,configTokens:1200000,clients:[{tool:'codex',configTokens:1200000}]})
  response.availableSkills[1] = {...response.availableSkills[1],entryTokens:456,complete:false,skippedFiles:3}
  const host = mount('EnvironmentTargetDrawer', drawerProps({inspection,estimateTokens:async()=>response}))
  try {
    await click(host,'Skills')
    assert.match(host.visibleText(),/≈ 123/);assert.match(host.visibleText(),/≈ 456 \*/)
    assert.match(host.visibleText(),/≈ 67 \*/)
    assert.ok(button(host,'Retry'))
    assert.ok(host.find(node=>node.props.class==='skill-token-count'&&node.props.title?.includes('Files skipped: 3')))
    const config = host.find(node=>node.props.class==='native-config-tokens');assert.ok(config);assert.equal(text(config),'Tokens ≈ 1.2M')
    assert.ok(host.find(node=>node.props.class==='current-provider'&&node.style.display==='none'))
    await click(host,'Codex');assert.equal(host.find(node=>node.props.class==='available-skills').style.display,'none')
    host.i18n.global.locale.value='zh-CN';await flush();assert.ok(host.find(node=>node.props.title?.includes('独立于技能计数')))
  } finally {host.unmount()}
})

test('unrelated native Skills views display no token state without an attached request callback', async () => {
  const host = mount('EnvironmentCurrentConfiguration',{inspection:inspectionFor(),skillsOnly:true,nativeScope:true})
  try {await flush();assert.doesNotMatch(host.visibleText(),/Tokens|Unavailable|≈/);assert.ok(!host.find(node=>node.props.class==='skill-token-count'))} finally {host.unmount()}
})

for (const destination of ['Git', 'Application history']) {
  test(`pending native estimates are discarded after leaving Skills for ${destination}`, async () => {
    const pending = []
    const host = mount('EnvironmentTargetDrawer', drawerProps({ inspection:inspectionFor(),estimateTokens:request=>new Promise(resolve=>pending.push({request,resolve})) }))
    const returnToSkills = async () => { await click(host,destination === 'Git' ? 'Skills' : 'Current configuration') }
    try {
      await click(host,'Skills'); assert.equal(pending.length,1)
      await click(host,destination)
      await returnToSkills(); assert.equal(pending.length,2)
      pending[0].resolve(availableResponse('one','r1',undefined,{entryTokens:999})); await flush()
      assert.doesNotMatch(host.visibleText(),/999/)
      pending[1].resolve(availableResponse()); await flush(); assert.match(host.visibleText(),/≈ 67/)
      await click(host,destination); await returnToSkills(); assert.equal(pending.length,2)
      assert.match(host.visibleText(),/≈ 67/)
    } finally {host.unmount()}
  })
}
