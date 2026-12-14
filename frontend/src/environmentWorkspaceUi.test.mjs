import * as tokenEstimateUi from './tokenEstimateUi.js'
import * as settingFields from './settingFields.js'
import * as dialogFocus from './dialogFocus.js'
import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

test('repository apply UI requires explicit confirmation and blocks unsafe rows', async () => {
  const repository = await readFile(new URL('./components/environments/EnvironmentRepositoryManager.vue', import.meta.url), 'utf8')
  const diff = await readFile(new URL('./components/environments/EnvironmentDiffPanel.vue', import.meta.url), 'utf8')
  assert.match(repository, /:disabled="repositoryStatus\(repository\) === 'blocked'"/)
  assert.match(repository, /from 'lucide-vue-next'/)
  assert.match(diff, /plansHaveIssueCode/)
  assert.match(diff, /target\.configPath \|\| target\.ConfigPath/)
  assert.match(diff, /:disabled="!confirmed \|\| \(highRisk && !dangerousConfirmed\)/)
  assert.match(diff, /v-for="change in displayChanges\(plan\)"/)
	assert.match(diff, /planChangeCount\(\[plan\]\)/)
  assert.match(diff, /\.diff-panel\s*\{[^}]*display:\s*flex;[^}]*flex-direction:\s*column/)
  assert.match(diff, /\.diff-plans\s*\{[^}]*flex:\s*1;/)
  assert.match(diff, /from 'lucide-vue-next'/)
})

test('application preview uses a large independent overlay without shrinking the rule editor', async () => {
  const workspace = await readFile(new URL('./components/environments/EnvironmentWorkspace.vue', import.meta.url), 'utf8')
  const diff = await readFile(new URL('./components/environments/EnvironmentDiffPanel.vue', import.meta.url), 'utf8')
  assert.match(workspace, /<EnvironmentDiffPanel v-if="plans.length" modal/)
  assert.doesNotMatch(workspace, /rule-flow\.previewing/)
  assert.match(diff, /\.diff-modal-mask\s*\{[^}]*position:\s*fixed;[^}]*inset:\s*0/)
  assert.match(diff, /\.diff-modal\s*\{[^}]*width:\s*min\(1440px, 100%\)/)
})

test('top-level navigation stays ahead of page-specific summary content', async () => {
  const app = await readFile(new URL('./App.vue', import.meta.url), 'utf8')
  const header = app.match(/<header class="topbar">([\s\S]*?)<\/header>/)?.[1] || ''
  const brandIndex = header.indexOf('<div class="brand">')
  const tabsIndex = header.indexOf('<div class="tabs">')
  const summaryIndex = header.indexOf('class="summary"')

  assert.ok(brandIndex >= 0 && brandIndex < tabsIndex, 'navigation should follow the brand')
  assert.ok(tabsIndex < summaryIndex, 'page-specific summary must not move the navigation')
  assert.match(app, /\.tabs\s*\{[^}]*flex-shrink:\s*0/)
})

test('environment navigation groups MCP and ENV within the existing destinations', async () => {
  const workspace = await readFile(new URL('./components/environments/EnvironmentWorkspace.vue', import.meta.url), 'utf8')
  const viewBlock = workspace.match(/const views = \[([\s\S]*?)\n\]/)?.[1] || ''
  const viewIDs = [...viewBlock.matchAll(/id: '([^']+)'/g)].map((match) => match[1])
  assert.deepEqual(viewIDs, ['pool', 'presets', 'rules', 'targets'])
  assert.match(workspace, /EnvironmentResourcePoolManager/)
  const resources = await readFile(new URL('./components/environments/EnvironmentResourcePoolManager.vue', import.meta.url), 'utf8')
  assert.match(resources, /<EnvironmentMCPManager/)
  assert.match(workspace, /<EnvironmentToolApply/)
})

test('repository scans stay read-only while pool import remains explicit', async () => {
  const workspace = await readFile(new URL('./components/environments/EnvironmentWorkspace.vue', import.meta.url), 'utf8')
  const repositoryScan = workspace.match(/async function startScan\([\s\S]*?\n\}/)?.[0] || ''
  const poolScan = workspace.match(/async function startPoolScan\([\s\S]*?\n\}/)?.[0] || ''

  assert.match(repositoryScan, /StartEnvironmentScan\(ruleIDs\)/)
  assert.doesNotMatch(repositoryScan, /StartEnvironmentPoolScan|CollectPool/)
  assert.match(poolScan, /StartEnvironmentPoolScan\(\{ roots, revision: document\.value\.revision, sources \}\)/)
  assert.match(workspace, /GetEnvironmentPoolScanRoots/)
  assert.match(workspace, /SaveEnvironmentPoolScanRoots/)
  assert.match(workspace, /DeleteEnvironmentPoolScanRoot/)
  assert.match(workspace, /:load-scan-roots="loadPoolScanRoots"/)
  assert.match(workspace, /:save-scan-roots="savePoolScanRoots"/)
  assert.match(workspace, /:delete-scan-root="deletePoolScanRoot"/)
  assert.match(workspace, /:pick-scan-root="pickPoolScanRoot"/)
})

test('preset editing uses pool references and apply forwards displayed plans unchanged', async () => {
  const presetManager = await readFile(new URL('./components/environments/EnvironmentPresetManager.vue', import.meta.url), 'utf8')
  const workspace = await readFile(new URL('./components/environments/EnvironmentWorkspace.vue', import.meta.url), 'utf8')
  const apply = workspace.match(/async function applyDisplayedPlans\([\s\S]*?\n\}/)?.[0] || ''

  assert.match(presetManager, /EnvironmentPresetFieldEditor/)
  assert.doesNotMatch(presetManager, /import (?:Codex)?EnvironmentFieldEditor/)
  assert.match(apply, /ApplyEnvironmentRulePlans\(\{ ruleId: previewRuleId.value, plans: displayedPlans \}\)/)
  assert.doesNotMatch(apply, /PlanEnvironmentRepositories/)
})

test('opening a rule from repository status returns to the directory rule editor', async () => {
  const { host, vue } = await mountResourceWorkspace()
  try {
    host.state.ruleView = 'tools'
    host.state.activeView = 'targets'
    host.state.openRule('directory-rule')
    await vue.nextTick()
    assert.equal(host.state.activeView, 'rules')
    assert.equal(host.state.ruleView, 'rules')
    assert.equal(host.state.initialRuleId, 'directory-rule')
  } finally { host.unmount() }
})

async function mountResourceWorkspace(overrides = {}, { realResourcePool = false, children = {} } = {}) {
  const vue = await import('vue')
  const { createI18n, useI18n } = await import('vue-i18n')
  const icons = await import('lucide-vue-next')
  const ui = await import('./projectEnvironmentUi.js')
  const skillFileBrowser = await import('./skillFileBrowser.js')
  const toolPresetUi = await import('./toolPresetUi.js')
  const toolPoolUi = await import('./toolPoolUi.js')
  const skillDiscoveryPathsUi = await import('./skillDiscoveryPathsUi.js')
  const { compileComponent, mountVueComponent } = await import('./testUtils/vueComponentHarness.mjs')
  const en = (await import('./i18n/messages/en.js')).default
  const zhCN = (await import('./i18n/messages/zh-CN.js')).default
  const document = { revision: 'rev-1', config: { version: 3, resources: { skills: [] }, presets: [{ id: 'preset', name: 'Work', skillIds: ['existing-skill'] }] } }
  const events = new Map()
  const wails = {
    GetEnvironmentDocument: async () => document, GetEnvironmentState: async () => ({}), GetEnvironmentTargets: async () => [],
    GetEnvironmentRuleScopes: async () => [], GetEnvironmentGlobalRedistributionHistory: async () => [],
    PrepareEnvironmentGlobalRedistribution: async () => ({}), ApplyEnvironmentGlobalRedistribution: async () => ({}), RecoverEnvironmentGlobalRedistribution: async () => ({}),
    CancelEnvironmentScan: () => true,
    GetEnvironmentPoolScanRoots: async () => [{ path: '/retry-root', available: true, selected: true }],
    SaveEnvironmentPoolScanRoots: async () => {},
    GetEnvironmentPoolScanSources: async () => [],
    SaveEnvironmentPoolScanSources: async () => {},
    GetEnvironmentSkillDiscoveryPaths: async () => ({ revision: 'rev-1', builtInPaths: ['.agents/skills', '.claude/skills'], customPaths: [] }),
    ...overrides,
  }
  if (!overrides.SaveEnvironmentSkillDiscoveryPaths) wails.SaveEnvironmentSkillDiscoveryPaths = async () => wails.GetEnvironmentDocument()
  const child = vue.defineComponent({ props: ['document'], setup: (props) => () => vue.h('div', {}, props.document?.config.resources.skills.map((skill) => skill.name).join(',')) })
  const deps = { vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons,
    '../../../wailsjs/go/main/App': wails, '../../../wailsjs/runtime/runtime': { EventsOn: (key, fn) => events.set(key, fn), EventsOff: (key) => events.delete(key) },
    '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../tokenEstimateUi.js': tokenEstimateUi, '../../projectEnvironmentUi.js': ui, '../ui/AppIcon.vue': child }
  for (const name of ['EnvironmentOverview', 'EnvironmentPoolManager', 'EnvironmentResourcePoolManager', 'EnvironmentPresetManager', 'EnvironmentRuleManager', 'EnvironmentTargetManager', 'EnvironmentDiffPanel', 'EnvironmentToolApply', 'EnvironmentGlobalRedistribution']) deps[`./${name}.vue`] = child
  Object.assign(deps, children)
  if (realResourcePool) {
    const cache = new Map()
    async function compileActual(url) {
      if (cache.has(url.href)) return cache.get(url.href)
      const source = await readFile(url, 'utf8')
      const dependencies = { vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons, '../../settingFields.js': settingFields, '../../dialogFocus.js': dialogFocus, '../../tokenEstimateUi.js': tokenEstimateUi, '../../projectEnvironmentUi.js': ui, '../../skillFileBrowser.js': skillFileBrowser, '../../skillDiscoveryPathsUi.js': skillDiscoveryPathsUi, '../../toolPresetUi.js': toolPresetUi, '../../toolPoolUi.js': toolPoolUi, '../../../wailsjs/go/main/App': wails, '../../../wailsjs/runtime/runtime': { BrowserOpenURL() {} } }
      for (const [, dependency] of source.matchAll(/import \w+ from '([^']+\.vue)'/g)) dependencies[dependency] = await compileActual(new URL(dependency, url))
      const component = compileComponent(source, dependencies)
      cache.set(url.href, component)
      return component
    }
    deps['./EnvironmentResourcePoolManager.vue'] = await compileActual(new URL('./components/environments/EnvironmentResourcePoolManager.vue', import.meta.url))
  }
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentWorkspace.vue', import.meta.url), 'utf8'), deps)
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(component, { props: {}, i18n })
  await new Promise((resolve) => setImmediate(resolve))
  await vue.nextTick(); await vue.nextTick()
  return { host, events, document, vue, i18n }
}

test('preset MCP empty state opens the MCP segment in the resource pool', async () => {
  const vue = await import('vue')
  const preset = vue.defineComponent({
    emits: ['manage-mcp'],
    setup: (_props, { emit }) => () => vue.h('button', { 'aria-label': 'Manage MCP resources', onClick: () => emit('manage-mcp') }, 'Manage MCP resources'),
  })
  const pool = vue.defineComponent({
    props: ['initialKind'],
    setup: (props) => () => vue.h('div', { 'aria-label': `resource-pool-${props.initialKind}` }),
  })
  const { host } = await mountResourceWorkspace({}, { children: {
    './EnvironmentPresetManager.vue': preset,
    './EnvironmentResourcePoolManager.vue': pool,
  } })
  try {
    host.state.activeView = 'presets'
    await vue.nextTick()
    const action = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Manage MCP resources')
    assert.ok(action)
    action.props.onClick()
    await vue.nextTick()
    assert.equal(host.state.activeView, 'pool')
    assert.ok(host.find((element) => element.props['aria-label'] === 'resource-pool-mcpServer'))

    host.state.activeView = 'presets'
    await vue.nextTick()
    const resourcePool = host.find((element) => element.type === 'button' && element.props['aria-label'] === 'Resource Pool')
    resourcePool.props.onClick()
    await vue.nextTick()
    assert.ok(host.find((element) => element.props['aria-label'] === 'resource-pool-setting'))
  } finally { host.unmount() }
})

// Production breaks: Skills have no independent protocol, completion state or revision-safe registration.
test('workspace skill scans publish pending candidates and accept authoritative registration without applying', async () => {
  const requests = [], poolScans = [], applies = [], accepts = []
  let revision = 'rev-1'
  const { host, events, vue } = await mountResourceWorkspace({
    StartEnvironmentResourceScan: async (request) => { requests.push(request); return 'skills-scan' },
    StartEnvironmentPoolScan: async (...args) => { poolScans.push(args); return 'settings-scan' },
    GetEnvironmentDocument: async () => ({ revision, config: { resources: { skills: [] } } }),
    AcceptEnvironmentTargetCandidate: async (request) => { accepts.push(request); return { revision: 'registered', config: {
      resources: { skills: [{ id: 'new-skill', name: 'Registered Review', files: ['SKILL.md'] }] },
      targets: [{ id: 'new-target', kind: 'directory', path: '/new' }],
    } } },
    ApplyEnvironmentPlans: async (...args) => { applies.push(args) },
  })
  try {
    assert.equal(typeof host.state.startResourceScan, 'function')
    host.state.activeView = 'pool'
    const scope = { includeUser: true, includeSystem: false, targetIds: ['known'], roots: ['/one-time'], maxDepth: 4 }
    await host.state.startResourceScan(scope)
    assert.deepEqual(requests, [{ ...scope, revision: 'rev-1' }])
    assert.deepEqual(poolScans, [])
    assert.equal(host.state.scanKind, 'resources')
    revision = 'rev-after-import'
    await events.get('projectenv:scan-complete')({ scanId: 'different', result: { candidates: [] } })
    assert.equal(host.state.scanID, 'skills-scan')
    const result = { candidates: [{ id: 'candidate', path: '/new', skills: [] }], imported: [] }
    await events.get('projectenv:scan-complete')({ scanId: 'skills-scan', result })
    assert.equal(host.state.document.revision, 'rev-after-import')
    assert.deepEqual(host.state.resourceScanResult, result)
    await host.state.acceptCandidate({ candidateId: 'candidate', skillPaths: ['/new/review'] })
    assert.deepEqual(accepts, [{ revision: 'rev-after-import', candidateId: 'candidate', skillPaths: ['/new/review'] }])
    await vue.nextTick()
    assert.equal(host.state.document.revision, 'registered')
    assert.equal(host.state.document.config.targets[0].path, '/new')
    assert.match(host.visibleText(), /Registered Review/)
    assert.deepEqual(applies, [])
    await host.state.startPoolScan({ roots: ['/settings'], sources: ['process-env'] })
    assert.deepEqual(poolScans, [[{ roots: ['/settings'], revision: 'registered', sources: ['process-env'] }]])
    assert.equal(requests.length, 1)
  } finally { host.unmount() }
})

// Production break: one Resource Pool scan must not launch both writers against the same document revision.
test('unified resource scan runs settings before Skills with the refreshed revision', async () => {
  const poolScans = [], resourceScans = []
  let revision = 'rev-1'
  const { host, events } = await mountResourceWorkspace({
    StartEnvironmentPoolScan: async (...args) => { poolScans.push(args); return 'settings-scan' },
    StartEnvironmentResourceScan: async (request) => { resourceScans.push(request); return 'skills-scan' },
    GetEnvironmentDocument: async () => ({ revision, config: { resources: { skills: [] } } }),
  })
  const scope = { includeUser: true, includeSystem: false, targetIds: ['known'], roots: ['/workspace'], maxDepth: 4 }
  try {
    await host.state.startUnifiedResourceScan(scope)
    assert.deepEqual(host.state.scanPhases, { setting: 'running', skill: 'pending' })
    assert.deepEqual(poolScans, [[{ roots: ['/workspace'], revision: 'rev-1', sources: [] }]])
    assert.deepEqual(resourceScans, [])
    revision = 'rev-2'
    const poolImport = { addedItemIds: ['pool-new'], existing: 2 }
    await events.get('projectenv:scan-complete')({ scanId: 'settings-scan', result: { poolImport } })
    assert.deepEqual(host.state.scanPhases, { setting: 'complete', skill: 'running' })
    assert.deepEqual(resourceScans, [{ ...scope, revision: 'rev-2' }])
    assert.equal(host.state.scanID, 'skills-scan')
    const skillResult = { imported: [{ id: 'skill-new' }], candidates: [] }
    await events.get('projectenv:scan-complete')({ scanId: 'skills-scan', result: skillResult })
    assert.deepEqual(host.state.scanPhases, { setting: 'complete', skill: 'complete' })
    assert.deepEqual(host.state.settingsScanResult, { poolImport })
    assert.deepEqual(host.state.poolScanSummary, poolImport)
    assert.deepEqual(host.state.resourceScanResult, skillResult)
    assert.equal(host.state.unifiedResourceScan, null)
  } finally { host.unmount() }
})

test('skill discovery path save updates the document before a unified resource scan', async () => {
  const saves = [], poolScans = []
  const { host } = await mountResourceWorkspace({
    SaveEnvironmentSkillDiscoveryPaths: async (request) => {
      saves.push(request)
      return { revision: 'rev-2', config: { skillDiscoveryPaths: request.paths, resources: { skills: [] } } }
    },
    StartEnvironmentPoolScan: async (...args) => { poolScans.push(args); return 'settings-scan' },
  })
  try {
    await host.state.saveSkillDiscoveryPaths(['tools/agent-skills'])
    assert.deepEqual(saves, [{ revision: 'rev-1', paths: ['tools/agent-skills'] }])
    assert.equal(host.state.document.revision, 'rev-2')
    assert.deepEqual(host.state.document.config.skillDiscoveryPaths, ['tools/agent-skills'])

    await host.state.startUnifiedResourceScan({ roots: ['/workspace'], targetIds: [], maxDepth: 3 })
    assert.deepEqual(poolScans, [[{ roots: ['/workspace'], revision: 'rev-2', sources: [] }]])
  } finally { host.unmount() }
})

// Production break: a Settings scan failure must not suppress discoverable Skills from the same user action.
test('unified resource scan continues Skills and retains a separate settings error', async () => {
  const resourceScans = []
  let revision = 'rev-1'
  const { host, events } = await mountResourceWorkspace({
    StartEnvironmentPoolScan: async () => 'settings-scan',
    StartEnvironmentResourceScan: async (request) => { resourceScans.push(request); return 'skills-scan' },
    GetEnvironmentDocument: async () => ({ revision, config: { resources: { skills: [] } } }),
  })
  try {
    await host.state.startUnifiedResourceScan({ includeUser: true, roots: ['/workspace'], targetIds: [], maxDepth: 3 })
    revision = 'rev-2'
    await events.get('projectenv:scan-complete')({ scanId: 'settings-scan', error: 'settings unavailable' })
    assert.equal(host.state.settingsScanError, 'settings unavailable')
    assert.equal(host.state.skillScanError, '')
    assert.equal(resourceScans[0].revision, 'rev-2')
    const skillResult = { imported: [{ id: 'skill-new' }], candidates: [] }
    await events.get('projectenv:scan-complete')({ scanId: 'skills-scan', result: skillResult })
    assert.deepEqual(host.state.resourceScanResult, skillResult)
    assert.equal(host.state.settingsScanError, 'settings unavailable')
    assert.equal(host.state.unifiedResourceScan, null)
  } finally { host.unmount() }
})

// Production break: Settings saves currently drop existing v3 Skill selections.
test('workspace preset saves preserve skill selections in settings mutations', async () => {
  const requests = []
  const { host } = await mountResourceWorkspace({ SaveEnvironmentPreset: async (request) => {
    requests.push(request)
    return { revision: 'saved', config: { presets: [request] } }
  } })
  try {
    await host.state.savePreset({ id: 'preset', name: 'Work', git: {}, codex: {} })
    assert.deepEqual(requests[0].skillIds, ['existing-skill'])
    assert.deepEqual(host.state.document.config.presets[0].skillIds, ['existing-skill'])
  } finally { host.unmount() }
})


// Production break: scan-completion stale copy is frozen in the language active when the event arrived.
test('resource scan stale completion follows a later locale change', async () => {
  const { host, events, vue, i18n } = await mountResourceWorkspace({ StartEnvironmentResourceScan: async () => 'scan' }, { realResourcePool: true })
  try {
    host.state.activeView = 'pool'
    await host.state.startResourceScan({ roots: [] })
    await events.get('projectenv:scan-complete')({ scanId: 'scan', error: 'environment_stale' })
    await vue.nextTick()
    assert.match(host.visibleText(), /Configuration changed/)
    i18n.global.locale.value = 'zh-CN'
    await vue.nextTick()
    assert.match(host.visibleText(), /配置已更改/)
  } finally { host.unmount() }
})

// Production break: structured Go stale errors skip the document refresh used by candidate registration.
test('candidate registration refreshes authoritative revision after a structured stale error', async () => {
  let revision = 'before'
  const { host } = await mountResourceWorkspace({
    GetEnvironmentDocument: async () => ({ revision, config: {} }),
    AcceptEnvironmentTargetCandidate: async () => { revision = 'reloaded'; throw { Code: 'environment_stale' } },
  })
  try {
    host.state.resourceScanResult = { candidates: [{ id: 'candidate' }] }
    await assert.rejects(host.state.acceptCandidate({ candidateId: 'candidate', skillPaths: [] }), (cause) => cause.Code === 'environment_stale')
    assert.equal(host.state.document.revision, 'reloaded')
  } finally { host.unmount() }
})


// Production break: scan completion writes the blocking workspace error and unmounts every workflow.
for (const protocol of ['resources', 'pool']) {
  test(`${protocol} stale completion keeps the real Resource Pool usable through navigation and rescan`, async () => {
    const calls = []
    let revision = 'initial'
    const { host, events, vue, i18n } = await mountResourceWorkspace({
      GetEnvironmentDocument: async () => ({ revision, config: {} }),
      StartEnvironmentResourceScan: async (request) => { calls.push(request); return `scan-${calls.length}` },
      StartEnvironmentPoolScan: async (request) => { calls.push(request); return `scan-${calls.length}` },
    }, { realResourcePool: true })
    const flush = async () => { for (let i = 0; i < 12; i++) await vue.nextTick() }
    const navigate = async (label) => { host.find((e) => e.type === 'button' && e.props['aria-label'] === label).props.onClick(); await flush() }
    try {
      await navigate('Resource Pool')
      if (protocol === 'resources') {
        await navigate('Skills')
        await host.state.startResourceScan({ includeUser: true, roots: [], targetIds: [], maxDepth: 3 })
      } else await host.state.startPoolScan({ roots: ['/retry-root'], sources: [] })
      revision = 'refreshed'
      await events.get('projectenv:scan-complete')({ scanId: 'scan-1', error: 'environment_stale' })
      await flush()
      assert.ok(host.find((e) => e.props.class === 'resource-pool'), 'Resource Pool must remain mounted after a stale completion')
      assert.match(host.visibleText(), /Configuration changed/)
      assert.equal(host.state.document.revision, 'refreshed')
      i18n.global.locale.value = 'zh-CN'; await flush()
      assert.match(host.visibleText(), /配置已更改/)
      await navigate('预设')
      assert.equal(host.find((e) => e.props.class === 'resource-pool'), undefined)
      assert.doesNotMatch(host.visibleText(), /配置已更改/)
      await navigate('资源池')
      if (protocol === 'resources') await navigate('技能')
      const scanButton = host.find((e) => e.type === 'button' && e.props['aria-label'] === '扫描资源')
      assert.ok(scanButton, 'scan control remains available after returning')
      assert.equal(scanButton.props.disabled, false)
      scanButton.props.onClick(); await flush()
      const start = host.find((e) => e.type === 'button' && e.props['aria-label'] === '开始扫描')
      assert.ok(start)
      assert.equal(start.props.disabled, false)
      start.props.onClick(); await flush()
      assert.equal(calls.length, 2)
      assert.equal(calls[1].revision, 'refreshed')
      assert.doesNotMatch(host.visibleText(), /配置已更改/)
    } finally { host.unmount() }
  })
}

// Production break: consuming a candidate only changes manager-local state, so remount restores it.
for (const action of ['Import selected Skills', 'Ignore']) {
  test(`${action} consumes a candidate across Resource Pool navigation`, async () => {
    const accepts = []
    const { host, events, vue } = await mountResourceWorkspace({
      StartEnvironmentResourceScan: async () => 'candidate-scan',
      AcceptEnvironmentTargetCandidate: async (request) => {
        accepts.push(request)
        return { revision: 'accepted', config: {} }
      },
    }, { realResourcePool: true })
    const flush = async () => { for (let i = 0; i < 12; i++) await vue.nextTick() }
    const elementText = (element) => element.type === '#comment' ? '' : element.text + element.children.map(elementText).join('')
    const click = async (label) => {
      const button = host.find((e) => e.type === 'button' && (e.props['aria-label'] === label || elementText(e).trim() === label))
      assert.ok(button, `button ${label} exists`)
      button.props.onClick(); await flush()
    }
    try {
      await click('Resource Pool'); await click('Skills')
      await host.state.startResourceScan({ roots: [] })
      await events.get('projectenv:scan-complete')({ scanId: 'candidate-scan', result: { candidates: [
        { id: 'candidate', path: '/pending-target', skills: [{ path: '/pending-target/review', name: 'Review', contentHash: 'hash', files: ['SKILL.md'] }] },
        { id: 'remaining', path: '/remaining-target', skills: [{ path: '/remaining-target/other', name: 'Other', contentHash: 'other-hash', files: ['SKILL.md'] }] },
      ] } })
      await flush()
      const remainingSelection = host.find((e) => e.type === 'input' && e.props['aria-label'] === 'Import Other')
      assert.ok(remainingSelection)
      remainingSelection.props.onChange(); await flush()
      await click(action)
      assert.ok(!host.find((e) => e.type === 'code' && e.props.title === '/pending-target'))
      assert.equal(host.find((e) => e.type === 'input' && e.props['aria-label'] === 'Import Other').props.checked, false, 'consuming another candidate preserves checkbox choices')
      await click('Presets'); await click('Resource Pool'); await click('Skills')
      assert.ok(!host.find((e) => e.type === 'code' && e.props.title === '/pending-target'), 'consumed candidate must not reappear after remount')
      assert.ok(host.find((e) => e.type === 'code' && e.props.title === '/remaining-target'), 'other candidates remain available')
      await host.state.acceptCandidate({ candidateId: 'candidate', skillPaths: ['/pending-target/review'] })
      assert.equal(accepts.length, action === 'Import selected Skills' ? 1 : 0, 'consumed candidate cannot be submitted again')
    } finally { host.unmount() }
  })
}

// Production break: remounted Register treats an in-flight duplicate as success and loses a later rejection.
for (const outcome of ['rejection', 'success']) {
  test(`duplicate Register after navigation shares delayed ${outcome} and consumes only authoritative success`, async () => {
    const accepts = []
    let resolveAcceptance, rejectAcceptance
    const pendingAcceptance = new Promise((resolve, reject) => { resolveAcceptance = resolve; rejectAcceptance = reject })
    const acceptedDocument = { revision: 'accepted-after-delay', config: { targets: [{ id: 'accepted-target', path: '/delayed-target', kind: 'directory' }] } }
    const { host, events, vue } = await mountResourceWorkspace({
      StartEnvironmentResourceScan: async () => 'delayed-scan',
      AcceptEnvironmentTargetCandidate: (request) => {
        accepts.push(request)
        return accepts.length === 1 ? pendingAcceptance : Promise.resolve(acceptedDocument)
      },
    }, { realResourcePool: true })
    const flush = async () => { for (let i = 0; i < 12; i++) await vue.nextTick() }
    const elementText = (element) => element.type === '#comment' ? '' : element.text + element.children.map(elementText).join('')
    const button = (label) => host.find((e) => e.type === 'button' && (e.props['aria-label'] === label || elementText(e).trim() === label))
    const click = async (label) => { assert.ok(button(label), `button ${label} exists`); button(label).props.onClick(); await flush() }
    const candidateVisible = () => Boolean(host.find((e) => e.type === 'code' && e.props.title === '/delayed-target'))
    let consumptions = 0
    const stop = vue.watch(() => host.state.resourceScanResult, (result) => {
      if (result && !result.candidates.some((candidate) => candidate.id === 'delayed')) consumptions++
    }, { flush: 'sync' })
    try {
      await click('Resource Pool'); await click('Skills')
      await host.state.startResourceScan({ roots: [] })
      await events.get('projectenv:scan-complete')({ scanId: 'delayed-scan', result: { candidates: [
        { id: 'delayed', path: '/delayed-target', skills: [{ path: '/delayed-target/review', name: 'Delayed Review', contentHash: 'hash', files: ['SKILL.md'] }] },
      ] } })
      await flush()
      await click('Import selected Skills')
      await click('Presets'); await click('Resource Pool'); await click('Skills')
      await click('Import selected Skills')
      const remainedPending = candidateVisible()
      const disabledWhilePending = button('Import selected Skills')?.props.disabled
      const prematureConsumptions = consumptions
      if (outcome === 'rejection') rejectAcceptance(new Error('Registration failed; retry available'))
      else resolveAcceptance(acceptedDocument)
      await flush()
      assert.equal(accepts.length, 1, 'duplicates must share one backend acceptance')
      assert.equal(remainedPending, true, 'duplicate registration must not dismiss an unresolved candidate')
      assert.equal(disabledWhilePending, true, 'remounted Register must await the shared outcome')
      assert.equal(prematureConsumptions, 0)
      if (outcome === 'rejection') {
        assert.equal(candidateVisible(), true, 'rejection keeps the candidate actionable')
        const alert = host.find((e) => e.props.role === 'alert' && elementText(e).includes('Registration failed; retry available'))
        assert.ok(alert, 'the remounted caller must display the shared rejection')
        assert.equal(button('Import selected Skills').props.disabled, false)
        assert.equal(consumptions, 0)
        await click('Import selected Skills')
        assert.equal(accepts.length, 2, 'rejected acceptance can be retried')
        assert.doesNotMatch(host.visibleText(), /Registration failed; retry available/)
      }
      assert.equal(candidateVisible(), false)
      assert.equal(consumptions, 1, 'consume the workspace candidate once after authoritative success')
      assert.equal(host.state.document.revision, 'accepted-after-delay')
      assert.equal(host.state.document.config.targets[0].id, 'accepted-target')
      await click('Presets'); await click('Resource Pool'); await click('Skills')
      assert.equal(candidateVisible(), false, 'successful consumption survives another remount')
    } finally {
      resolveAcceptance(acceptedDocument)
      await flush()
      stop(); host.unmount()
    }
  })
}
