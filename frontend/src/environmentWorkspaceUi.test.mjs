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

test('repository preview stacks its panels on narrow desktop layouts', async () => {
  const workspace = await readFile(new URL('./components/environments/EnvironmentWorkspace.vue', import.meta.url), 'utf8')
  const diff = await readFile(new URL('./components/environments/EnvironmentDiffPanel.vue', import.meta.url), 'utf8')
  assert.match(workspace, /@media \(max-width: 1100px\)[\s\S]*\.repository-flow\.previewing\s*\{[^}]*grid-template-columns:\s*minmax\(0, 1fr\)/)
  assert.match(diff, /@media \(max-width: 1100px\)[\s\S]*\.diff-panel\s*\{[^}]*border-left:\s*0/)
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

test('environment navigation exposes exactly five stable views in order', async () => {
  const workspace = await readFile(new URL('./components/environments/EnvironmentWorkspace.vue', import.meta.url), 'utf8')
  const viewBlock = workspace.match(/const views = \[([\s\S]*?)\n\]/)?.[1] || ''
  const viewIDs = [...viewBlock.matchAll(/id: '([^']+)'/g)].map((match) => match[1])
  assert.deepEqual(viewIDs, ['overview', 'pool', 'presets', 'rules', 'repositories'])
  assert.match(workspace, /EnvironmentPoolManager/)
})

test('repository scans stay read-only while pool import remains explicit', async () => {
  const workspace = await readFile(new URL('./components/environments/EnvironmentWorkspace.vue', import.meta.url), 'utf8')
  const repositoryScan = workspace.match(/async function startScan\([\s\S]*?\n\}/)?.[0] || ''
  const poolScan = workspace.match(/async function startPoolScan\([\s\S]*?\n\}/)?.[0] || ''

  assert.match(repositoryScan, /StartEnvironmentScan\(ruleIDs\)/)
  assert.doesNotMatch(repositoryScan, /StartEnvironmentPoolScan|CollectPool/)
  assert.match(poolScan, /StartEnvironmentPoolScan\(ruleIDs, document\.value\.revision\)/)
})

test('preset editing uses pool references and apply forwards displayed plans unchanged', async () => {
  const presetManager = await readFile(new URL('./components/environments/EnvironmentPresetManager.vue', import.meta.url), 'utf8')
  const workspace = await readFile(new URL('./components/environments/EnvironmentWorkspace.vue', import.meta.url), 'utf8')
  const apply = workspace.match(/async function applyDisplayedPlans\([\s\S]*?\n\}/)?.[0] || ''

  assert.match(presetManager, /EnvironmentPresetFieldEditor/)
  assert.doesNotMatch(presetManager, /import (?:Codex)?EnvironmentFieldEditor/)
  assert.match(apply, /ApplyEnvironmentPlans\(displayedPlans\)/)
  assert.doesNotMatch(apply, /PlanEnvironmentRepositories/)
})
