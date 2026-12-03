import { EventsEmit } from './mockWailsRuntime.mjs'

const clone = (value) => JSON.parse(JSON.stringify(value))

const demoWorkspaces = ['/Users/demo/workspaces', '/Users/demo/sandboxes']

const projects = [
  {
    id: 'atlas-api',
    name: 'atlas-api',
    path: '/Users/demo/workspaces/atlas-api',
    detectedType: 'go',
    command: 'go',
    args: ['run', 'main.go'],
    cwd: '',
    env: {},
    commands: [
      { id: 'go', name: 'go', command: 'go', args: ['run', 'main.go'], cwd: '', env: {}, isDefault: true },
      { id: 'test', name: 'test', command: 'go', args: ['test', './...'], cwd: '', env: {}, isDefault: false },
    ],
  },
  {
    id: 'atlas-worker',
    name: 'atlas-worker',
    path: '/Users/demo/workspaces/atlas-worker',
    detectedType: 'go',
    command: 'go',
    args: ['run', './cmd/worker'],
    cwd: '',
    env: {},
    commands: [{ id: 'go', name: 'go', command: 'go', args: ['run', './cmd/worker'], cwd: '', env: {}, isDefault: true }],
  },
  {
    id: 'northwind-billing',
    name: 'northwind-billing',
    path: '/Users/demo/workspaces/northwind-billing',
    detectedType: 'go',
    command: 'go',
    args: ['run', './cmd/server'],
    cwd: '',
    env: {},
    commands: [{ id: 'go', name: 'go', command: 'go', args: ['run', './cmd/server'], cwd: '', env: {}, isDefault: true }],
  },
  {
    id: 'northwind-reports',
    name: 'northwind-reports',
    path: '/Users/demo/workspaces/northwind-reports',
    detectedType: 'go',
    command: 'go',
    args: ['test', './...'],
    cwd: '',
    env: {},
    commands: [{ id: 'go', name: 'go', command: 'go', args: ['test', './...'], cwd: '', env: {}, isDefault: true }],
  },
  {
    id: 'control-plane',
    name: 'control-plane',
    path: '/Users/demo/workspaces/control-plane',
    detectedType: 'go',
    command: 'go',
    args: ['run', '.'],
    cwd: '',
    env: {},
    commands: [{ id: 'go', name: 'go', command: 'go', args: ['run', '.'], cwd: '', env: {}, isDefault: true }],
  },
  {
    id: 'signal-relay',
    name: 'signal-relay',
    path: '/Users/demo/workspaces/signal-relay',
    detectedType: 'go',
    command: 'go',
    args: ['run', './cmd/app'],
    cwd: '',
    env: {},
    commands: [{ id: 'go', name: 'go', command: 'go', args: ['run', './cmd/app'], cwd: '', env: {}, isDefault: true }],
  },
  {
    id: 'rootyard-site',
    name: 'rootyard',
    path: '/Users/demo/workspaces/rootyard',
    detectedType: 'node',
    command: 'npm',
    args: ['run', 'docs:dev'],
    cwd: 'site',
    env: {},
    commands: [
      { id: 'docs', name: 'docs', command: 'npm', args: ['run', 'docs:dev'], cwd: 'site', env: {}, isDefault: true },
      { id: 'frontend', name: 'frontend', command: 'npm', args: ['run', 'build'], cwd: 'frontend', env: {}, isDefault: false },
    ],
  },
  {
    id: 'compose-stack',
    name: 'compose-stack',
    path: '/Users/demo/workspaces/compose-stack',
    detectedType: 'compose',
    command: 'docker',
    args: ['compose', 'up'],
    cwd: '',
    env: {},
    commands: [{ id: 'compose', name: 'compose', command: 'docker', args: ['compose', 'up'], cwd: '', env: {}, isDefault: true }],
  },
]

let groups = [
  {
    id: 'daily-stack',
    name: 'Daily Stack',
    items: [
      { projectId: 'atlas-api', commandId: 'go' },
      { projectId: 'atlas-worker', commandId: 'go' },
      { projectId: 'northwind-billing', commandId: 'go' },
      { projectId: 'control-plane', commandId: 'go' },
      { projectId: 'signal-relay', commandId: 'go' },
    ],
  },
  {
    id: 'team-manage',
    name: 'Docs And Tools',
    items: [{ projectId: 'rootyard-site', commandId: 'docs' }],
  },
]

const statuses = new Map()
const logs = new Map()
const branches = new Map(projects.map((project) => [project.path, project.id === 'rootyard-site' ? 'main' : 'master']))
const FILES = new Map([
  ['cmd/main.go', `package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	fmt.Println("atlas-api listening on http://localhost:8080")
	_ = http.ListenAndServe(":8080", nil)
}
`],
  ['README.md', `# Atlas API

Synthetic project used by the Rootyard site demo.

- API: http://localhost:8080
- Health: /health
`],
  ['go.mod', `module example.test/atlas-api

go 1.24
`],
  ['internal/router.go', `package internal

func Routes() []string {
	return []string{"/health", "/v1/projects"}
}
`],
])

const containers = [
  {
    id: 'ctr-api',
    name: 'compose-stack-api-1',
    image: 'ghcr.io/example/atlas-api:dev',
    state: 'running',
    status: 'Up 12 minutes',
    compose: 'compose-stack',
    service: 'api',
    ports: ['8080:8080'],
    composeWorkingDir: '/Users/demo/workspaces/compose-stack',
  },
  {
    id: 'ctr-postgres',
    name: 'compose-stack-postgres-1',
    image: 'postgres:16',
    state: 'running',
    status: 'Up 12 minutes',
    compose: 'compose-stack',
    service: 'postgres',
    ports: ['5432:5432'],
    composeWorkingDir: '/Users/demo/workspaces/compose-stack',
  },
  {
    id: 'ctr-redis',
    name: 'redis-cache',
    image: 'redis:7',
    state: 'exited',
    status: 'Exited (0) 4 minutes ago',
    compose: '',
    service: '',
    ports: [],
  },
]

function commandsFor(project) {
  return project.commands && project.commands.length ? project.commands : [{
    id: 'default',
    name: 'Default',
    command: project.command,
    args: project.args || [],
    cwd: project.cwd || '',
    env: project.env || {},
    isDefault: true,
  }]
}

function defaultCommand(project) {
  return commandsFor(project).find((command) => command.isDefault) || commandsFor(project)[0]
}

function runIdFor(projectId, commandId) {
  const project = projects.find((item) => item.id === projectId)
  const command = commandsFor(project).find((item) => item.id === commandId) || defaultCommand(project)
  return `${projectId}:${command?.id || 'default'}`
}

function commandLine(command) {
  return [command.command, ...(command.args || [])].filter(Boolean).join(' ')
}

function ensureRun(runId) {
  if (!statuses.has(runId)) statuses.set(runId, { State: 'stopped', PID: 0, ExitCode: 0 })
  if (!logs.has(runId)) logs.set(runId, [])
}

for (const project of projects) {
  for (const command of commandsFor(project)) ensureRun(`${project.id}:${command.id || 'default'}`)
}

function seedRun(runId, status, lines) {
  statuses.set(runId, status)
  logs.set(runId, [...lines])
}

seedRun('atlas-api:go', { State: 'running', PID: 4201, ExitCode: 0 }, [
  '[runner] atlas-api -> go run main.go',
  '[runner] cwd /Users/demo/workspaces/atlas-api',
  '[go] compiling ./cmd/server',
  '[api] atlas-api listening on http://localhost:8080',
  '[api] GET /health 200 1ms',
])
seedRun('atlas-worker:go', { State: 'running', PID: 4202, ExitCode: 0 }, [
  '[runner] atlas-worker -> go run ./cmd/worker',
  '[worker] queue connected: local-jobs',
  '[worker] processed job sync-catalog in 42ms',
])
seedRun('rootyard-site:docs', { State: 'running', PID: 4210, ExitCode: 0 }, [
  '[runner] rootyard -> npm run docs:dev',
  '[vitepress] dev server running at http://localhost:5174/rootyard/',
])
seedRun('northwind-reports:go', { State: 'exited', PID: 0, ExitCode: 0 }, [
  '[runner] northwind-reports -> go test ./...',
  'ok example.test/northwind-reports 0.318s',
])

function setRunStatus(runId, status) {
  statuses.set(runId, status)
  EventsEmit('status:' + runId, {
    state: status.State,
    pid: status.PID || 0,
    exitCode: status.ExitCode || 0,
  })
}

function appendLog(runId, text) {
  const next = [...(logs.get(runId) || []), text]
  logs.set(runId, next)
  EventsEmit('logs:batch', { lines: [{ id: runId, stream: 'stdout', text }] })
}

function idleUpdateState(extra = {}) {
  return {
    current: 'v0.5.13',
    latest: 'v0.5.13',
    available: false,
    notes: '',
    checking: false,
    downloading: false,
    downloadPct: 0,
    ready: false,
    error: '',
    assetUrl: 'https://github.com/example/rootyard/releases/tag/v0.5.13',
    assetSize: 0,
    canInstall: false,
    lastCheckAt: Date.now(),
    ...extra,
  }
}

export async function ListProjects() { return clone(projects) }
export async function ListGroups() { return clone(groups) }
export async function ListMissingProjectIDs() { return [] }
export async function GetWorkspaces() { return clone(demoWorkspaces) }
export async function SetWorkspaces() {}
let demoSettings = {
  shell: '', autoShell: '/bin/zsh', availableShells: ['/bin/zsh', '/bin/bash'],
  logFontFamily: 'monospace', logFontSize: 11, logLetterSpacing: 0,
}
export async function GetAppSettings() { return clone(demoSettings) }
export async function SaveAppSettings(settings) {
  demoSettings = { ...demoSettings, ...clone(settings) }
  return clone(demoSettings)
}

// Environment demo state is synthetic and stays in memory. No repositories are
// discovered, so preview, apply, and doctor have no native work to perform.
const demoEnvironment = {
  revision: 'demo-env-0',
  config: {
    version: 3,
    resources: {
      skills: [{ id: "skill_demo_review", name: "review", description: "Review changed code", contentHash: "a".repeat(64), artifact: "skills/skill_demo_review", files: ["SKILL.md"], createdAt: "2026-11-30T00:00:00Z" }],
      settings: [
        { id: 'pool-email', adapter: 'git', field: 'user.email', value: 'dev@acme.test', name: 'Acme work email', description: 'Shared by the Acme preset', createdAt: '2026-11-28T09:00:00Z', updatedAt: '2026-11-28T09:00:00Z' },
        { id: 'pool-name', adapter: 'git', field: 'user.name', value: 'Ada Lovelace', name: 'Developer identity', description: '', createdAt: '2026-11-28T09:00:00Z', updatedAt: '2026-11-28T09:00:00Z' },
        { id: 'pool-model', adapter: 'codex', field: 'model', value: 'gpt-6.1', name: 'Primary model', description: '', createdAt: '2026-11-28T09:00:00Z', updatedAt: '2026-11-28T09:00:00Z' },
      ],
      ignoredSettings: [
        { adapter: 'git', field: 'user.email', value: 'legacy@acme.test', ignoredAt: '2026-11-28T09:00:00Z' },
      ],
    },
    targets: [
      { id: 'target_user', kind: 'user', path: '/Users/demo/.agents/skills', presetId: '' },
      { id: 'target_system', kind: 'system', path: '/etc/codex/skills', presetId: '' },
    ],
    defaults: { presetId: 'preset-acme', git: {}, codex: {} },
    presets: [{
      id: 'preset-acme',
      name: 'Acme development',
      description: 'Shared Git identity and Codex model',
      skillIds: ['skill_demo_review'],
      git: {
        'user.email': { mode: 'set', poolItemId: 'pool-email' },
        'user.name': { mode: 'set', poolItemId: 'pool-name' },
      },
      codex: { model: { mode: 'set', poolItemId: 'pool-model' } },
    }],
    rules: [{
      id: 'rule-atlas',
      name: 'Atlas repositories',
      path: '/Users/demo/workspaces/atlas-api',
      recursive: true,
      autoDiscover: false,
      presetId: 'preset-acme',
      git: {},
      codex: {},
    }],
  },
}
let environmentRevision = 0
let environmentId = 0
const environmentScans = new Map()
const environmentResourceScans = new Set()
let environmentPoolScanRoots = []

function environmentPoolScanRootPath(value) {
  const path = String(value ?? '')
  return path.trim() ? path : ''
}

export async function GetEnvironmentPoolScanRoots() {
  const workspacePaths = new Set(demoWorkspaces)
  const records = []
  const seen = new Set()
  for (const root of [...environmentPoolScanRoots, ...demoWorkspaces.map((path) => ({ path, selected: true }))]) {
    const path = environmentPoolScanRootPath(root.path ?? root.Path)
    if (!path || seen.has(path)) continue
    seen.add(path)
    records.push({
      path,
      selected: Boolean(root.selected ?? root.Selected),
      workspace: workspacePaths.has(path),
      available: true,
    })
  }
  return clone(records)
}

export async function SaveEnvironmentPoolScanRoots(roots) {
  const next = []
  const seen = new Set()
  for (const root of roots || []) {
    const path = environmentPoolScanRootPath(root.path ?? root.Path)
    if (!path || seen.has(path)) continue
    seen.add(path)
    next.push({ path, selected: Boolean(root.selected ?? root.Selected) })
  }
  environmentPoolScanRoots = next
}

export async function DeleteEnvironmentPoolScanRoot(value) {
  const path = environmentPoolScanRootPath(value)
  if (!path) throw new Error('scan root path is required')
  if (demoWorkspaces.includes(path)) throw new Error('workspace scan root cannot be deleted')
  environmentPoolScanRoots = environmentPoolScanRoots.filter((root) => root.path !== path)
}

function editEnvironment(request, edit) {
  if (request.revision !== demoEnvironment.revision) throw new Error('environment_stale')
  const previousConfig = clone(demoEnvironment.config)
  const previousID = environmentId
  try {
    edit()
  } catch (error) {
    demoEnvironment.config = previousConfig
    environmentId = previousID
    throw error
  }
  demoEnvironment.revision = `demo-env-${++environmentRevision}`
  return clone(demoEnvironment)
}

function saveEnvironmentItem(collection, request) {
  return editEnvironment(request, () => {
    const { revision, ...item } = clone(request)
    item.id ||= `demo-env-item-${++environmentId}`
    const index = collection.findIndex((value) => value.id === item.id)
    if (index < 0) collection.push(item)
    else collection[index] = { ...collection[index], ...item }
  })
}

function poolIdentity(item) {
  return `${item.adapter}\u0000${item.field}\u0000${item.value}`
}

function poolItemReferenced(id) {
  return demoEnvironment.config.presets.some((preset) => (
    [...Object.values(preset.git || {}), ...Object.values(preset.codex || {})]
      .some((intent) => intent?.poolItemId === id)
  ))
}

function removeIgnoredPoolIdentity(identity) {
  demoEnvironment.config.resources.ignoredSettings = demoEnvironment.config.resources.ignoredSettings.filter((item) => (
    poolIdentity(item) !== identity
  ))
}

function newPoolItem(draft) {
  return {
    id: draft.id || `demo-pool-${++environmentId}`,
    adapter: draft.adapter,
    field: draft.field,
    value: draft.value,
    name: draft.name || '',
    description: draft.description || '',
    createdAt: draft.createdAt || '2026-11-28T09:00:00Z',
    updatedAt: '2026-11-28T09:00:00Z',
  }
}

export async function GetEnvironmentDocument() { return clone(demoEnvironment) }
export async function GetEnvironmentState() { return { version: 2, ruleScans: [], repositories: [], applicationBatches: clone(environmentApplicationBatches), targetHistory: Object.fromEntries([...environmentTargetHistory].map(([id, history]) => [id, clone(history)])) } }
export async function SaveEnvironmentDefaults(request) {
  return editEnvironment(request, () => {
    const { revision, ...defaults } = clone(request)
    demoEnvironment.config.defaults = { ...demoEnvironment.config.defaults, ...defaults }
  })
}
export async function SaveEnvironmentPreset(request) { return saveEnvironmentItem(demoEnvironment.config.presets, request.id ? request : { skillIds: [], ...request }) }
export async function SaveEnvironmentRule(request) { return saveEnvironmentItem(demoEnvironment.config.rules, request) }
export async function SaveEnvironmentPoolItem(request) {
  return editEnvironment(request, () => {
    const { revision, ...draft } = clone(request)
    const duplicate = demoEnvironment.config.resources.settings.find((item) => (
      poolIdentity(item) === poolIdentity(draft) && item.id !== draft.id
    ))
    if (duplicate) throw new Error('duplicate_pool_item')
    const index = draft.id
      ? demoEnvironment.config.resources.settings.findIndex((item) => item.id === draft.id)
      : -1
    if (index >= 0) {
      const current = demoEnvironment.config.resources.settings[index]
      if (poolItemReferenced(current.id) && poolIdentity(current) !== poolIdentity(draft)) {
        throw new Error('pool_item_in_use')
      }
      if (poolIdentity(current) !== poolIdentity(draft)) removeIgnoredPoolIdentity(poolIdentity(draft))
      demoEnvironment.config.resources.settings[index] = newPoolItem({ ...current, ...draft, createdAt: current.createdAt })
      return
    }
    removeIgnoredPoolIdentity(poolIdentity(draft))
    demoEnvironment.config.resources.settings.push(newPoolItem(draft))
  })
}
export async function DeleteEnvironmentPoolItem(request) {
  return editEnvironment(request, () => {
    if (poolItemReferenced(request.id)) throw new Error('pool_item_in_use')
    demoEnvironment.config.resources.settings = demoEnvironment.config.resources.settings.filter((item) => item.id !== request.id)
  })
}
export async function IgnoreEnvironmentPoolItem(request) {
  return editEnvironment(request, () => {
    if (poolItemReferenced(request.id)) throw new Error('pool_item_in_use')
    const item = demoEnvironment.config.resources.settings.find((candidate) => candidate.id === request.id)
    if (!item) throw new Error('pool_item_not_found')
    demoEnvironment.config.resources.settings = demoEnvironment.config.resources.settings.filter((candidate) => candidate.id !== request.id)
    demoEnvironment.config.resources.ignoredSettings.push({
      adapter: item.adapter,
      field: item.field,
      value: item.value,
      ignoredAt: '2026-11-28T09:00:00Z',
    })
  })
}
export async function RestoreIgnoredEnvironmentPoolItem(request) {
  return editEnvironment(request, () => {
    const identity = poolIdentity(request)
    const ignored = demoEnvironment.config.resources.ignoredSettings.find((item) => poolIdentity(item) === identity)
    if (!ignored) throw new Error('ignored_pool_item_not_found')
    demoEnvironment.config.resources.ignoredSettings = demoEnvironment.config.resources.ignoredSettings.filter((item) => poolIdentity(item) !== identity)
    demoEnvironment.config.resources.settings.push(newPoolItem(ignored))
  })
}
export async function ReplaceEnvironmentPoolItem(request) {
  return editEnvironment(request, () => {
    const source = demoEnvironment.config.resources.settings.find((item) => item.id === request.id)
    if (!source) throw new Error('pool_item_not_found')
    const identity = poolIdentity(request)
    if (identity === poolIdentity(source)) throw new Error('duplicate_pool_item')
    let target = demoEnvironment.config.resources.settings.find((item) => poolIdentity(item) === identity)
    if (!target) {
      target = newPoolItem({ ...request, id: '' })
      removeIgnoredPoolIdentity(identity)
      demoEnvironment.config.resources.settings.push(target)
    }
    const selected = new Set(request.presetIds || [])
    for (const preset of demoEnvironment.config.presets) {
      if (!selected.has(preset.id)) continue
      for (const fields of [preset.git || {}, preset.codex || {}]) {
        for (const intent of Object.values(fields)) {
          if (intent?.poolItemId === source.id) intent.poolItemId = target.id
        }
      }
    }
    if (request.deleteSource) {
      if (poolItemReferenced(source.id)) throw new Error('pool_item_in_use')
      demoEnvironment.config.resources.settings = demoEnvironment.config.resources.settings.filter((item) => item.id !== source.id)
    }
  })
}
export async function CloneEnvironmentPreset(request) {
  return editEnvironment(request, () => {
    const preset = demoEnvironment.config.presets.find((item) => item.id === request.id)
    if (!preset) throw new Error('Preset not found')
    demoEnvironment.config.presets.push({ ...clone(preset), id: `demo-env-item-${++environmentId}`, name: request.name })
  })
}
export async function DeleteEnvironmentPreset(request) {
  return editEnvironment(request, () => {
    demoEnvironment.config.presets = demoEnvironment.config.presets.filter((item) => item.id !== request.id)
    for (const layer of [demoEnvironment.config.defaults, ...demoEnvironment.config.rules, ...demoEnvironment.config.targets]) {
      if (layer.presetId === request.id) layer.presetId = ''
    }
  })
}
export async function DeleteEnvironmentRule(request) {
  return editEnvironment(request, () => {
    demoEnvironment.config.rules = demoEnvironment.config.rules.filter((item) => item.id !== request.id)
  })
}
export async function PlanEnvironmentRepositories() { return [] }
export async function ApplyEnvironmentPlans() { return [] }
export async function DoctorEnvironments() { return [] }
export async function StartEnvironmentScan() {
  const scanId = `demo-env-scan-${++environmentId}`
  environmentScans.set(scanId, setTimeout(() => {
    environmentScans.delete(scanId)
    EventsEmit('projectenv:scan-complete', { scanId, result: { repositories: [], warnings: [], canceled: false } })
  }, 0))
  return scanId
}
export async function StartEnvironmentPoolScan(_roots, revision) {
  if (revision !== demoEnvironment.revision) throw new Error('environment_stale')
  const scanId = `demo-env-pool-scan-${++environmentId}`
  environmentScans.set(scanId, setTimeout(() => {
    environmentScans.delete(scanId)
    EventsEmit('projectenv:scan-complete', {
      scanId,
      result: {
        repositories: [],
        warnings: [],
        canceled: false,
        poolImport: {
          addedItemIds: [],
          existing: 0,
          ignored: 0,
          invalid: 0,
        },
      },
    })
  }, 0))
  return scanId
}
export function CancelEnvironmentScan(scanId) {
  if (!environmentScans.has(scanId)) return false
  clearTimeout(environmentScans.get(scanId))
  environmentScans.delete(scanId)
  if (environmentResourceScans.delete(scanId)) {
    EventsEmit('projectenv:scan-complete', { scanId, result: { imported: [], existing: [], candidates: [], warnings: [], canceled: true }, error: 'context canceled' })
  }
  return true
}

export async function PickDirectory() { return '/Users/demo/workspaces' }
export async function PickDirectoryFrom(defaultDir) { return defaultDir || '/Users/demo/workspaces' }

// 演示站没有真实文件系统,给所有目录返回同一份 scripts,让编辑对话框里的
// `npm run ` 补全能被看到。
const demoPackageScripts = [
  { name: 'build', script: 'vite build' },
  { name: 'dev', script: 'vite' },
  { name: 'docs:dev', script: 'vitepress dev docs' },
  { name: 'lint', script: 'eslint .' },
  { name: 'test', script: 'vitest run' },
]

export async function ListPackageScripts() { return clone(demoPackageScripts) }
export async function DockerAvailable() { return { available: true, version: 'Docker 28.0.0', reason: '' } }
export async function GetProjectBranch(path) { return branches.get(path) || 'main' }
// 演示站的分支切换只改内存里的 demo 状态,不碰任何仓库。
const demoBranches = { local: ['main', 'feature/editor'], remote: ['feature/docs'] }
let demoCurrent = 'main'
function demoBranchState() {
  return {
    repo: true,
    branch: demoCurrent,
    detached: false,
    dirty: false,
    head: 'a1b2c3d',
    local: [...demoBranches.local],
    remote: demoBranches.remote.filter((name) => !demoBranches.local.includes(name)),
  }
}
export async function ListProjectBranches() { return demoBranchState() }
export async function CheckoutProjectBranch(_projectId, name) {
  if (!demoBranches.local.includes(name)) demoBranches.local.push(name)
  demoCurrent = name
  return demoBranchState()
}
export async function CreateProjectBranch(_projectId, name) {
  if (!demoBranches.local.includes(name)) demoBranches.local.push(name)
  demoCurrent = name
  return demoBranchState()
}

export async function GetStatus(runId) {
  ensureRun(runId)
  return clone(statuses.get(runId))
}

export async function GetStatuses(runIds) {
  return Object.fromEntries((runIds || []).map((runId) => {
    ensureRun(runId)
    return [runId, clone(statuses.get(runId))]
  }))
}

export async function GetLogs(runId) {
  ensureRun(runId)
  return clone(logs.get(runId))
}

export async function SearchProjectFiles(_projectId, query, limit = 100) {
  const needle = String(query || '').trim().toLowerCase()
  if (!needle) return { matches: [], truncated: false }
  const paths = [
    'cmd/',
    'cmd/main.go',
    'README.md',
    'go.mod',
    'internal/',
    'internal/router.go',
  ]
  const matched = paths
    .filter((path) => path.toLowerCase().includes(needle) || path.split('/').filter(Boolean).pop()?.toLowerCase().includes(needle))
    .map((path) => ({
      path,
      name: path.split('/').filter(Boolean).pop() || path,
      isDir: path.endsWith('/'),
    }))
  return {
    matches: clone(matched.slice(0, limit)),
    truncated: matched.length > limit,
  }
}

export async function ClearLogs(runId) {
  logs.set(runId, [])
}

export async function StartProjectCommand(projectId, commandId) {
  const project = projects.find((item) => item.id === projectId)
  const command = commandsFor(project).find((item) => item.id === commandId) || defaultCommand(project)
  const runId = runIdFor(projectId, command?.id)
  setRunStatus(runId, { State: 'running', PID: 4200 + projects.findIndex((item) => item.id === projectId), ExitCode: 0 })
  appendLog(runId, `[runner] ${project.name} -> ${commandLine(command)}`)
  appendLog(runId, `[runner] cwd ${command.cwd || project.path}`)
}

export async function StopProjectCommand(projectId, commandId) {
  const runId = runIdFor(projectId, commandId)
  setRunStatus(runId, { State: 'stopped', PID: 0, ExitCode: 0 })
  appendLog(runId, '[runner] stopped')
}

export async function StartProject(projectId) {
  const project = projects.find((item) => item.id === projectId)
  return StartProjectCommand(projectId, defaultCommand(project).id)
}

export async function StopProject(projectId) {
  const project = projects.find((item) => item.id === projectId)
  return StopProjectCommand(projectId, defaultCommand(project).id)
}

export async function UpdateProjectCommands(projectId, name, commands) {
  const project = projects.find((item) => item.id === projectId)
  if (!project) return
  project.name = name || project.name
  project.commands = clone(commands || project.commands)
}

export async function UpdateProject(nextProject) {
  const index = projects.findIndex((item) => item.id === nextProject.id)
  if (index !== -1) projects[index] = clone(nextProject)
}

// 置顶序号语义对齐 store.SetProjectPinned:置顶取当前最大值+1(追加到末尾),
// 已置顶则不动;取消置顶归 0。
export async function SetProjectPinned(projectId, pinned) {
  const project = projects.find((item) => item.id === projectId)
  if (!project) return
  if (!pinned) {
    project.pinnedOrder = 0
    return
  }
  if (project.pinnedOrder > 0) return
  project.pinnedOrder = Math.max(0, ...projects.map((p) => p.pinnedOrder || 0)) + 1
}

// 对齐 store.ReorderPinned:按传入顺序重排为 1..N,不在列表里的项目不动。
export async function ReorderPinnedProjects(orderedIds) {
  const ids = Array.isArray(orderedIds) ? orderedIds : []
  ids.forEach((id, index) => {
    const project = projects.find((item) => item.id === id)
    if (project) project.pinnedOrder = index + 1
  })
}

export async function AddProject(dir) {
  const name = String(dir || '').split('/').filter(Boolean).pop() || 'new-project'
  projects.push({
    id: name.toLowerCase().replace(/[^a-z0-9]+/g, '-'),
    name,
    path: dir,
    detectedType: 'node',
    command: 'npm',
    args: ['run', 'dev'],
    cwd: '',
    env: {},
    commands: [{ id: 'dev', name: 'dev', command: 'npm', args: ['run', 'dev'], cwd: '', env: {}, isDefault: true }],
  })
}

export async function RemoveProject(projectId) {
  const index = projects.findIndex((item) => item.id === projectId)
  if (index !== -1) projects.splice(index, 1)
}

export async function ResetProjects() {}

export async function SaveGroup(group) {
  const next = { ...clone(group), id: group.id || `group-${Date.now()}` }
  const index = groups.findIndex((item) => item.id === next.id)
  if (index === -1) groups.push(next)
  else groups[index] = next
}

export async function RemoveGroup(groupId) {
  groups = groups.filter((item) => item.id !== groupId)
}

export async function StartGroup(groupId) {
  const group = groups.find((item) => item.id === groupId)
  for (const item of group?.items || []) await StartProjectCommand(item.projectId, item.commandId)
}

export async function StopGroup(groupId) {
  const group = groups.find((item) => item.id === groupId)
  for (const item of group?.items || []) await StopProjectCommand(item.projectId, item.commandId)
}

export async function ScanWorkspaces() {
  return clone(projects.slice(0, 5))
}

export async function AddScanned(items) {
  for (const item of items || []) {
    if (!projects.some((project) => project.id === item.id)) projects.push(clone(item))
  }
}

export async function ListContainers() { return clone(containers) }

// The public demo uses isolated in-memory files; native pickers cancel in the browser.
const containerFiles = new Map()
function containerTree(id) {
  const container = containers.find((item) => item.id === id)
  if (!container) throw new Error('container_not_found')
  if (container.state !== 'running') throw new Error('container_not_running')
  if (!containerFiles.has(id)) {
    containerFiles.set(id, new Map([
      ['/', { isDir: true }],
      ['/app', { isDir: true }],
      ['/app/config.json', { data: Array.from(new TextEncoder().encode('{\n  "port": 8080,\n  "logLevel": "info"\n}\n')), mode: 420 }],
      ['/app/README.md', { data: Array.from(new TextEncoder().encode('# Demo service\n\nSynthetic container files for the Rootyard demo.\n')), mode: 420 }],
      ['/app/config', { isDir: true }],
      ['/app/config/service.json', { data: Array.from(new TextEncoder().encode('{\n  "name": "demo-api",\n  "healthPath": "/health"\n}\n')), mode: 420 }],
      ['/app/config-link.json', { isSymlink: true }],
      ['/app/service.sock', { isSpecial: true }],
    ]))
  }
  return containerFiles.get(id)
}
function containerPath(path) {
  if (typeof path !== 'string' || !path.startsWith('/') || path.includes('\0') || path.split('/').includes('..')) throw new Error('invalid_container_path')
  return '/' + path.split('/').filter((part) => part && part !== '.').join('/')
}
function containerEntry(id, path) {
  const entry = containerTree(id).get(containerPath(path))
  if (!entry) throw new Error('file_not_found')
  return entry
}
async function containerSnapshot(entry) {
  const data = entry.data.slice()
  const digest = await globalThis.crypto.subtle.digest('SHA-256', Uint8Array.from(data))
  const version = Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, '0')).join('')
  return { data, version, size: data.length, modTime: entry.modTime || 1796256000000, isBinary: data.includes(0), mode: entry.mode }
}
export async function ListContainerFiles(id, path) {
  const directory = containerPath(path)
  if (!containerEntry(id, directory).isDir) throw new Error('not_a_directory')
  const prefix = directory === '/' ? '/' : `${directory}/`
  return Array.from(containerTree(id), ([entryPath, entry]) => ({
    name: entryPath.slice(prefix.length), path: entryPath, isDir: !!entry.isDir,
    isSymlink: !!entry.isSymlink, isSpecial: !!entry.isSpecial, size: entry.data?.length || 0, modTime: entry.modTime || 1796256000000,
  })).filter((entry) => entry.path.startsWith(prefix) && entry.name && !entry.name.includes('/'))
    .sort((left, right) => Number(right.isDir) - Number(left.isDir) || left.name.localeCompare(right.name))
}
export async function ReadContainerFile(id, path, maxBytes) {
  const entry = containerEntry(id, path)
  if (entry.isDir || entry.isSymlink || entry.isSpecial) throw new Error('not_a_regular_file')
  if (entry.data.length > Math.min(maxBytes > 0 ? maxBytes : 2 * 1024 * 1024, 2 * 1024 * 1024)) throw new Error('file_too_large')
  return containerSnapshot(entry)
}
export async function WriteContainerFile(id, path, data, expectedVersion) {
  const current = await ReadContainerFile(id, path, 2 * 1024 * 1024)
  if (current.version !== expectedVersion) throw new Error(`stale_version: current=${current.version}`)
  if (data.length > 2 * 1024 * 1024) throw new Error('file_too_large')
  const entry = containerEntry(id, path)
  entry.data = Array.from(data)
  entry.modTime = Date.now()
  return containerSnapshot(entry)
}
function containerParent(path) { return path.slice(0, path.lastIndexOf('/')) || '/' }
function containerDestination(id, path) {
  const directory = containerEntry(id, containerParent(path))
  if (!directory.isDir || directory.isSymlink) throw new Error('not_a_directory')
}
function createContainerPath(id, path, entry) {
  const clean = containerPath(path)
  const tree = containerTree(id)
  if (tree.has(clean)) throw new Error('destination_exists')
  containerDestination(id, clean)
  tree.set(clean, entry)
}
export async function CreateContainerFile(id, path) {
  createContainerPath(id, path, { data: [], mode: 420, modTime: Date.now() })
}
export async function MkdirContainer(id, path) {
  createContainerPath(id, path, { isDir: true, modTime: Date.now() })
}
function mutateContainerPath(id, from, to, action, recursive = false) {
  const source = containerPath(from)
  if (source === '/') throw new Error('container root cannot be changed')
  let destination = action === 'remove' ? '' : containerPath(to)
  if (destination === '/') throw new Error('container root cannot be changed')
  const tree = containerTree(id)
  const entry = containerEntry(id, source)
  if (entry.isSymlink || entry.isSpecial) throw new Error('unsupported_type')
  const descendants = Array.from(tree).filter(([path]) => path === source || path.startsWith(`${source}/`))
  if (action === 'remove') {
    if (entry.isDir && descendants.length > 1 && !recursive) throw new Error('directory_not_empty')
  } else {
    containerDestination(id, destination)
    if (entry.isDir && (destination.startsWith(`${source}/`) || (destination === source && action === 'rename'))) throw new Error('copy_into_self')
    if (action === 'rename' && tree.has(destination)) throw new Error('destination_exists')
    const parent = containerParent(destination)
    const name = destination.slice(destination.lastIndexOf('/') + 1)
    const dot = entry.isDir ? -1 : name.lastIndexOf('.')
    const stem = dot > 0 ? name.slice(0, dot) : name
    const extension = dot > 0 ? name.slice(dot) : ''
    let attempt = 0
    while (tree.has(destination)) {
      if (++attempt > 10000) throw new Error('destination_limit')
      destination = `${parent === '/' ? '' : parent}/${stem} copy${attempt > 1 ? ` ${attempt}` : ''}${extension}`
    }
  }
  if (descendants.some(([, child]) => child.isSpecial)) throw new Error('unsupported_type')
  if (action !== 'remove') {
    for (const [path, child] of descendants) tree.set(destination + path.slice(source.length), clone(child))
  }
  if (action !== 'copy') {
    for (const [path] of descendants) tree.delete(path)
  }
  return destination
}
export async function RenameContainerPath(id, from, to) { mutateContainerPath(id, from, to, 'rename') }
export async function RemoveContainerPath(id, path, recursive) { mutateContainerPath(id, path, '', 'remove', recursive) }
export async function CopyContainerPath(id, from, to) { return mutateContainerPath(id, from, to, 'copy') }
export async function MoveContainerPath(id, from, to) { return mutateContainerPath(id, from, to, 'move') }

const containerSearchSkipDirs = new Set(['.git', 'node_modules', 'vendor', 'dist', 'build', 'target', '.next', '.nuxt', '.vite', '.scannerwork', '.review-tmp', '.review-reports'])
export async function SearchContainerFiles(id, root, query, limit) {
  const directory = containerPath(root)
  const tree = containerTree(id)
  const needle = String(query ?? '').trim().toLowerCase()
  if (needle.includes('\0') || new TextEncoder().encode(needle).length > 512) throw new Error('invalid_container_search')
  const result = { matches: [], truncated: false }
  if (!needle) return result
  if (!containerEntry(id, directory).isDir) throw new Error('not_a_directory')
  const maxMatches = limit > 0 ? Math.min(limit, 500) : 100
  const prefix = directory === '/' ? '/' : `${directory}/`
  let visited = 0
  let bytes = 0
  function walk(path, depth) {
    const children = Array.from(tree).filter(([child]) => child !== path && containerParent(child) === path)
      .sort(([left], [right]) => left.localeCompare(right))
    for (const [child, entry] of children) {
      bytes += new TextEncoder().encode(child).length + 16
      if (++visited > 2000 || bytes > 8 * 1024 * 1024) { result.truncated = true; return }
      const name = child.slice(child.lastIndexOf('/') + 1)
      if (child.slice(prefix.length).toLowerCase().includes(needle)) {
        if (result.matches.length >= maxMatches) result.truncated = true
        else result.matches.push({ name, path: child, isDir: !!entry.isDir, isSymlink: !!entry.isSymlink, isSpecial: !!entry.isSpecial })
      }
      if (entry.isDir && !entry.isSymlink && !containerSearchSkipDirs.has(name) && !['/proc', '/sys', '/dev'].includes(child)) {
        if (depth >= 32) result.truncated = true
        else walk(child, depth + 1)
      }
      if (visited > 2000 || bytes > 8 * 1024 * 1024) return
    }
  }
  walk(directory, 0)
  return result
}
export async function UploadContainerFile() { return { cancelled: true, path: '' } }
export async function DownloadContainerFile() { return { cancelled: true, path: '' } }

export async function StartContainer(id) {
  const item = containers.find((container) => container.id === id)
  if (item) item.state = 'running'
  EventsEmit('docker:state', clone(containers))
}
export async function StopContainer(id) {
  const item = containers.find((container) => container.id === id)
  if (item) item.state = 'exited'
  EventsEmit('docker:state', clone(containers))
}
export async function RestartContainer(id) {
  await StopContainer(id)
  await StartContainer(id)
}
export async function RemoveContainer(id) {
  const index = containers.findIndex((container) => container.id === id)
  if (index !== -1) containers.splice(index, 1)
  EventsEmit('docker:state', clone(containers))
}

export async function ListComposeServices() {
  return [
    { name: 'api', state: 'running', image: 'ghcr.io/example/atlas-api:dev', ports: ['8080:8080'] },
    { name: 'postgres', state: 'running', image: 'postgres:16', ports: ['5432:5432'] },
    { name: 'redis', state: 'exited', image: 'redis:7', ports: ['6379:6379'] },
  ]
}
export async function ComposeUp() {}
export async function ComposeStop() {}
export async function ComposeRestart() {}
export async function ComposeDown() {}
export async function FollowComposeLogs(projectId, service = '') {
  appendLog(service ? `compose:${projectId}:${service}` : `compose:${projectId}`, `[compose] following ${service || 'all services'}`)
}
export async function StopFollowComposeLogs() {}
export async function FollowContainerLogs(id) {
  appendLog(`container:${id}`, `[docker] following logs for ${id}`)
}
export async function StopFollowContainerLogs() {}

export async function UpdateGetState() { return idleUpdateState() }
export async function UpdateCheck() {
  const state = idleUpdateState()
  EventsEmit('update:state', state)
  return state
}
export async function UpdateStartDownload() { return idleUpdateState({ downloading: true, downloadPct: 35 }) }
export async function UpdateCancel() { return idleUpdateState() }
export async function UpdateInstall() { return idleUpdateState() }

export async function ListProjectDir(projectId, relPath = '') {
  if (relPath) {
    return [
      { name: 'main.go', isDir: false, size: 1240 },
      { name: 'README.md', isDir: false, size: 860 },
    ]
  }
  return [
    { name: 'cmd', isDir: true, size: 0 },
    { name: 'internal', isDir: true, size: 0 },
    { name: 'go.mod', isDir: false, size: 245 },
    { name: 'README.md', isDir: false, size: 860 },
  ]
}

function fileContent(path) {
  return FILES.get(path) || `# ${path || 'project'}

Synthetic file content for the Rootyard site demo.
`
}

export async function ReadProjectFile(projectId, path) {
  const content = fileContent(path || projectId)
  return { content, size: new TextEncoder().encode(content).length, truncated: false, binary: false }
}
export async function WriteProjectFile() {}
export async function ReadProjectFileBytes(projectId, path) {
  return { data: Array.from(new TextEncoder().encode(fileContent(path || projectId))), modTime: Date.now(), isBinary: false }
}
export async function WriteProjectFileBytes() { return Date.now() }
export async function ProjectAssetURL() { return '' }
export async function OpenProjectPath() {}
export async function ProjectFileMeta(projectId, path) {
  return { size: new TextEncoder().encode(fileContent(path || projectId)).length, modTime: Date.now(), isDir: false, isBinary: false }
}
export async function CreateProjectFile() {}
export async function MkdirProject() {}
export async function RenameProject() {}
export async function RemoveProjectPath() {}
export async function TrashProjectPath() {}
// 演示站不真的动磁盘:拷贝/移动直接回显目标路径(后端返回的是实际写入路径)。
export async function CopyProjectPath(_srcProjectId, _srcRel, _dstProjectId, dstRel) { return dstRel }
export async function MoveProjectPath(_srcProjectId, _srcRel, _dstProjectId, dstRel) { return dstRel }
export async function RevealProjectPath() {}
export async function ProjectAbsPath(projectId, relPath) { return '/Users/demo/workspaces/' + projectId + (relPath ? '/' + relPath : '') }
export async function WatchProjectDir() { return Date.now() }
export async function UnwatchProjectDir() {}
export async function UpdateProjectCommand() {}


const environmentTargetHistory = new Map()
const environmentApplicationBatches = []
const environmentTargetPlans = new Map()
const environmentCandidates = new Map()
const demoSkillMarkdown = '---\nname: review\ndescription: Review changed code\n---\nReview the changes.\n'

function environmentSkill(id) {
  const skill = demoEnvironment.config.resources.skills.find((item) => item.id === id)
  if (!skill) throw new Error('skill_not_found')
  return skill
}
export async function ReadEnvironmentSkillFile(request) {
  const skill = environmentSkill(request.skillId)
  if (!skill.files.includes(request.path)) throw new Error('invalid_skill')
  return demoSkillMarkdown
}
export async function OpenEnvironmentSkillArtifact(request) { environmentSkill(request.skillId) }
export async function PickEnvironmentTargetDirectory() { return '/Users/demo/selected-target' }
function targetView(target) {
  let presetId = target.presetId || ''
  let effectiveSource = presetId ? { kind: 'target', id: target.id } : { kind: '' }
  if (!presetId && target.kind === 'directory') {
    const rules = demoEnvironment.config.rules.filter((rule) => rule.path === target.path || (rule.recursive && target.path.startsWith(`${rule.path}/`)))
      .sort((left, right) => left.path.length - right.path.length || left.path.localeCompare(right.path))
    for (const rule of rules) {
      if (!rule.presetId) continue
      presetId = rule.presetId
      effectiveSource = { kind: 'rule', id: rule.id, name: rule.name || '' }
    }
  }
  return { target, capabilities: { git: target.kind !== 'directory', codex: target.kind !== 'directory', skills: true, available: true }, effectivePresetId: presetId, effectiveSource }
}
export async function GetEnvironmentTargets() { return clone(demoEnvironment.config.targets.map(targetView)) }
export async function AddEnvironmentTarget(request) {
  return editEnvironment(request, () => {
    if (!request.path?.startsWith('/')) throw new Error('target_unavailable')
    if (demoEnvironment.config.targets.some((target) => target.path === request.path)) throw new Error('duplicate_target')
    demoEnvironment.config.targets.push({ id: `target_demo_${++environmentId}`, kind: 'directory', path: request.path, name: request.name || '', presetId: '', createdAt: '2026-11-30T00:00:00Z' })
  })
}
export async function UpdateEnvironmentTarget(request) {
  return editEnvironment(request, () => {
    const target = demoEnvironment.config.targets.find((item) => item.id === request.id)
    if (!target) throw new Error('target_not_found')
    if (request.name !== undefined && target.kind !== 'directory') throw new Error('invalid_environment')
    if (request.name !== undefined) target.name = request.name
    if (request.presetId !== undefined) target.presetId = request.presetId
    if (request.git !== undefined) target.git = clone(request.git)
    if (request.codex !== undefined) target.codex = clone(request.codex)
  })
}
export async function DeleteEnvironmentTarget(request) {
  return editEnvironment(request, () => {
    const target = demoEnvironment.config.targets.find((item) => item.id === request.id)
    if (!target) throw new Error('target_not_found')
    if (target.kind !== 'directory') throw new Error('invalid_environment')
    demoEnvironment.config.targets = demoEnvironment.config.targets.filter((item) => item.id !== request.id)
  })
}
export async function StartEnvironmentResourceScan(request) {
  if (request.revision !== demoEnvironment.revision) throw new Error('environment_stale')
  const scanId = `demo-resource-scan-${++environmentId}`
  environmentResourceScans.add(scanId)
  environmentScans.set(scanId, setTimeout(() => {
    EventsEmit('projectenv:scan-progress', { scanId, progress: { repositories: 0 } })
    if (!environmentScans.has(scanId)) return
    environmentScans.delete(scanId)
    environmentResourceScans.delete(scanId)
    const candidates = [...new Set(request.roots || [])].filter((path) => !demoEnvironment.config.targets.some((target) => target.path === path)).map((path) => ({ id: `candidate_demo_${++environmentId}`, path, capabilities: { git: false, codex: false, skills: true, available: true }, skills: [{ path: `${path}/.agents/skills/review`, name: 'review', description: 'Review changed code', contentHash: 'a'.repeat(64), files: ['SKILL.md'] }] }))
    for (const candidate of candidates) environmentCandidates.set(candidate.id, clone(candidate))
    EventsEmit('projectenv:scan-complete', { scanId, result: { imported: [], existing: [], candidates, warnings: [], canceled: false } })
  }, 0))
  return scanId
}
export async function AcceptEnvironmentTargetCandidate(request) {
  const candidate = environmentCandidates.get(request.candidateId)
  if (!candidate || (request.skillPaths || []).some((path) => !candidate.skills.some((skill) => skill.path === path))) throw new Error('invalid_target_candidate')
  const document = await AddEnvironmentTarget({ revision: request.revision, path: candidate.path, name: request.name })
  environmentCandidates.delete(request.candidateId)
  return document
}
function nativeTargetSettingPlans(target, preset) {
  if (target.kind === 'directory') return []
  const paths = target.kind === 'user' ? { git: '/Users/demo/.gitconfig', codex: '/Users/demo/.codex/config.toml' } : { git: '/etc/gitconfig', codex: '/etc/codex/config.toml' }
  return ['git', 'codex'].map((adapter) => {
    const desired = {}
    for (const fields of [preset?.[adapter], target[adapter]]) {
      for (const [key, raw] of Object.entries(fields || {})) {
        if (raw.mode === 'inherit') continue
        const item = demoEnvironment.config.resources.settings.find((item) => item.id === raw.poolItemId)
        desired[key] = raw.poolItemId && item ? { mode: raw.mode, value: item.value } : clone(raw)
      }
    }
    const native = { adapter, id: `native:${target.kind}:${adapter}`, configPath: paths[adapter], worktreePath: paths[adapter].slice(0, paths[adapter].lastIndexOf('/')) }
    return { adapter, target: native, snapshot: { target: native, values: {}, exists: false }, desired, changes: Object.entries(desired).map(([key, intent]) => ({ key, desired: intent, current: [], operation: intent.mode === 'clear' ? 'unchanged' : 'set', source: { kind: 'target', id: target.id } })), blockers: [], warnings: [] }
  }).filter((plan) => Object.keys(plan.desired).length)
}
export async function PlanEnvironmentTargets(request) {
  const ids = request.targetIds?.length ? [...new Set(request.targetIds)] : demoEnvironment.config.targets.map((target) => target.id)
  return clone(ids.map((id) => {
    const target = demoEnvironment.config.targets.find((item) => item.id === id)
    if (!target) throw new Error('target_not_found')
    const effectivePresetId = targetView(target).effectivePresetId
    const preset = demoEnvironment.config.presets.find((item) => item.id === effectivePresetId)
    const desiredIds = [...(preset?.skillIds || [])]
    const nativePath = target.kind === 'directory' ? `${target.path}/.agents/skills` : target.path
    const changes = desiredIds.map((resourceId) => {
      const skill = environmentSkill(resourceId)
      return { name: skill.name, path: `${nativePath}/${skill.name}`, resourceId, linkTarget: `/Users/demo/.config/rootyard/environment-resources/${skill.artifact}`, operation: 'add_link' }
    }).sort((left, right) => left.name.localeCompare(right.name))
    const plan = { id: `plan_demo_${++environmentId}`, revision: demoEnvironment.revision, fingerprint: `demo-${environmentId}`, target, effectivePresetId, settingPlans: nativeTargetSettingPlans(target, preset), observedSettingFingerprints: {}, skills: { nativePath, fingerprint: `demo-skills-${environmentId}`, desiredIds, changes, warnings: [], blockers: [] }, warnings: [], blockers: [], authorizationRequired: target.kind === 'system' }
    environmentTargetPlans.set(plan.id, clone(plan))
    return plan
  }))
}
export async function InspectEnvironmentTargets(request) {
  const ids = request.targetIds?.length ? request.targetIds : demoEnvironment.config.targets.filter((target) => target.kind === 'directory').map((target) => target.id)
  return clone(ids.map((id) => {
    const target = demoEnvironment.config.targets.find((item) => item.id === id)
    if (!target) throw new Error('target_not_found')
    return { targetId: id, settings: [], skills: [], skillPackages: [], issues: [] }
  }))
}
function demoTargetResult(targetId, planId, status, extra = {}) {
  const result = { applyId: `apply_demo_${++environmentId}`, targetId, status, providerResults: [], issues: [], rolledBack: false, createdAt: '2026-11-30T00:00:00Z', planId, rollbackOf: '', archive: '', ...extra }
  const history = environmentTargetHistory.get(targetId) || []
  history.push(result)
  environmentTargetHistory.set(targetId, history)
  return clone(result)
}
function canonicalPlanContent(value) {
  if (Array.isArray(value)) return value.map(canonicalPlanContent)
  if (value && typeof value === 'object') {
    return Object.fromEntries(Object.keys(value).sort().map((key) => [key, canonicalPlanContent(value[key])]))
  }
  return value
}
function samePlanContent(left, right) {
  return JSON.stringify(canonicalPlanContent(left)) === JSON.stringify(canonicalPlanContent(right))
}
function rejectedTargetPlan(plan, detail) {
  return { applyId: '', targetId: plan?.target?.id || '', status: 'blocked', providerResults: [], issues: [{ code: 'invalid_environment', message: 'Target plan does not match the issued preview', detail, blocking: true }], rolledBack: false, createdAt: '', planId: plan?.id || '', rollbackOf: '', archive: '' }
}
export async function ApplyEnvironmentTargetPlans(plans) {
  return plans.map((plan) => {
    const issued = environmentTargetPlans.get(plan?.id)
    if (!issued) return rejectedTargetPlan(plan, 'Unknown plan ID')
    if (plan.fingerprint !== issued.fingerprint) return rejectedTargetPlan(plan, 'Changed fingerprint')
    if (!samePlanContent(plan.target, issued.target)) return rejectedTargetPlan(plan, 'Changed target')
    if (!samePlanContent(plan, issued)) return rejectedTargetPlan(plan, 'Changed plan content')
    return demoTargetResult(issued.target.id, issued.id, issued.revision !== demoEnvironment.revision ? 'stale' : issued.authorizationRequired ? 'blocked' : 'unchanged')
  })
}
export async function GetEnvironmentTargetHistory(request) { return clone(environmentTargetHistory.get(request.targetId) || []) }
function ruleApplicationSource(id) {
  const builtin = demoEnvironment.config.targets.find((target) => target.id === id && target.kind !== 'directory')
  if (builtin) return { kind: 'target', id }
  if (id === 'defaults') return { kind: 'default', id }
  const rule = demoEnvironment.config.rules.find((item) => item.id === id)
  if (!rule) throw new Error('rule_not_found')
  return { kind: 'rule', id, name: rule.name }
}
function ruleApplicationTargets(id) {
  const source = ruleApplicationSource(id)
  const rule = demoEnvironment.config.rules.find((item) => item.id === id)
  return demoEnvironment.config.targets.filter((target) => {
    if (source.kind === 'target') return target.id === id
    if (target.kind !== 'directory') return false
    if (source.kind === 'default') return true
    const root = rule.path.replace(/\/+$/, '')
    return target.path === root || (rule.recursive && target.path.startsWith(`${root}/`))
  })
}
export async function PlanEnvironmentRule(request) {
  let allowed = ruleApplicationTargets(request.ruleId).map((target) => target.id)
  const rule = demoEnvironment.config.rules.find((rule) => rule.id === request.ruleId)
  if (!allowed.length && rule) {
    await AddEnvironmentTarget({ revision: demoEnvironment.revision, path: rule.path })
    allowed = ruleApplicationTargets(request.ruleId).map((target) => target.id)
  }
  const ids = request.targetIds != null ? [...new Set(request.targetIds)] : allowed
  if (ids.some((id) => !allowed.includes(id))) throw new Error('target_not_found')
  return ids.length ? PlanEnvironmentTargets({ targetIds: ids }) : []
}
export async function ApplyEnvironmentRulePlans(request) {
  const source = ruleApplicationSource(request.ruleId)
  const allowed = ruleApplicationTargets(request.ruleId)
  const seen = new Set()
  for (const plan of request.plans) {
    if (!allowed.some((target) => target.id === plan.target.id) || seen.has(plan.target.id)) throw new Error('invalid_environment')
    seen.add(plan.target.id)
  }
  if (!request.plans.length) return []
  const batch = { id: `batch_demo_${++environmentId}`, createdAt: new Date().toISOString(), source, targets: request.plans.map((plan) => {
    const target = allowed.find((target) => target.id === plan.target.id)
    const presetId = targetView(target).effectivePresetId
    return { targetId: target.id, path: target.path, planId: plan.id, presetId, presetName: demoEnvironment.config.presets.find((preset) => preset.id === presetId)?.name || '', applyId: '' }
  }) }
  environmentApplicationBatches.push(batch)
  const results = await ApplyEnvironmentTargetPlans(request.plans)
  batch.targets.forEach((target, index) => { target.applyId = results[index].applyId; target.result = clone(results[index]) })
  return results
}
export async function RollbackEnvironmentTarget(request) {
  const previous = (environmentTargetHistory.get(request.targetId) || []).find((item) => item.applyId === request.applyId)
  return demoTargetResult(request.targetId, '', previous ? 'rolled_back' : 'blocked', { rolledBack: Boolean(previous), rollbackOf: request.applyId })
}
