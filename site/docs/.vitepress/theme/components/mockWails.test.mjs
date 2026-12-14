import assert from 'node:assert/strict'
import test from 'node:test'
import * as mock from './mockWailsApp.mjs'
import { EventsOn } from './mockWailsRuntime.mjs'

import {
  GetLogs,
  GetProjectBranch,
  GetStatus,
  GetStatuses,
  ListGroups,
  ListProjects,
  ProjectFileMeta,
  ReadProjectFileBytes,
  StartProjectCommand,
  StopProjectCommand,
} from './mockWailsApp.mjs'

test('mock Wails app exposes realistic project and group data', async () => {
  const projects = await ListProjects()
  const groups = await ListGroups()

  assert.ok(projects.length >= 6)
  assert.ok(groups.length >= 1)
  assert.ok(projects.some((project) => project.name === 'atlas-api'))
  assert.ok(projects.every((project) => project.id && project.path && Array.isArray(project.commands)))
})

test('mock Wails app updates command status and logs for the real app controls', async () => {
  const project = (await ListProjects()).find((item) => item.name === 'atlas-api')
  assert.ok(project)

  const commandId = project.commands[0].id
  const runId = `${project.id}:${commandId}`

  await StopProjectCommand(project.id, commandId)
  assert.equal((await GetStatus(runId)).State, 'stopped')

  await StartProjectCommand(project.id, commandId)
  assert.equal((await GetStatus(runId)).State, 'running')
  assert.match((await GetLogs(runId)).join('\n'), /go run main\.go/)
})

test('mock Wails app starts with visible running projects and seeded logs', async () => {
  assert.equal((await GetStatus('atlas-api:go')).State, 'running')
  assert.equal((await GetStatus('atlas-worker:go')).State, 'running')
  assert.match((await GetLogs('atlas-api:go')).join('\n'), /listening on http:\/\/localhost:8080/)
})

test('mock Wails app returns statuses in one RunID-keyed snapshot', async () => {
  const statuses = await GetStatuses(['atlas-api:go', 'missing:default'])
  assert.equal(statuses['atlas-api:go'].State, 'running')
  assert.equal(statuses['missing:default'].State, 'stopped')
})

test('mock Wails app returns branch names for project headers', async () => {
  assert.equal(await GetProjectBranch('/Users/demo/workspaces/atlas-api'), 'master')
})

test('mock file bridge returns editable bytes and metadata for selected files', async () => {
  const meta = await ProjectFileMeta('atlas-api', 'cmd/main.go')
  const file = await ReadProjectFileBytes('atlas-api', 'cmd/main.go', 2048)
  const text = new TextDecoder().decode(new Uint8Array(file.data))

  assert.equal(meta.isDir, false)
  assert.equal(meta.isBinary, false)
  assert.equal(meta.size, file.data.length)
  assert.match(text, /package main/)
  assert.match(text, /8080/)
})

test('container demo browses cloned files and preserves revision conflicts', async () => {
  const container = (await mock.ListContainers()).find((item) => item.state === 'running')
  const root = await mock.ListContainerFiles(container.id, '/')
  assert.ok(root.some((entry) => entry.path === '/app' && entry.isDir))
  root[0].name = 'changed'
  assert.notEqual((await mock.ListContainerFiles(container.id, '/'))[0].name, 'changed')
  const entries = await mock.ListContainerFiles(container.id, '/app')
  const config = entries.find((entry) => entry.name === 'config.json')
  const original = await mock.ReadContainerFile(container.id, config.path, 2048)
  assert.match(new TextDecoder().decode(Uint8Array.from(original.data)), /8080/)
  const bytes = Array.from(new TextEncoder().encode('{"port":8081}\n'))
  const saved = await mock.WriteContainerFile(container.id, config.path, bytes, original.version)
  assert.notEqual(saved.version, original.version)
  await assert.rejects(mock.WriteContainerFile(container.id, config.path, original.data, original.version), /stale_version: current=/)
  saved.data[0] = 0
  assert.deepEqual((await mock.ReadContainerFile(container.id, config.path, 2048)).data, bytes)
  await assert.rejects(mock.ReadContainerFile(container.id, config.path, 1), /file_too_large/)
  await assert.rejects(mock.ListContainerFiles(container.id, '/missing'), /not_found/)
  await assert.rejects(mock.ListContainerFiles(container.id, '/../app'), /invalid_container_path/)
  const other = (await mock.ListContainers()).find((item) => item.state === 'running' && item.id !== container.id)
  assert.equal((await mock.ReadContainerFile(other.id, config.path, 2048)).version, original.version)
})

test('container demo native transfers cancel without changing synthetic files', async () => {
  const container = (await mock.ListContainers()).find((item) => item.state === 'running')
  const before = await mock.ListContainerFiles(container.id, '/app')
  assert.deepEqual(await mock.UploadContainerFile(container.id, '/app'), { cancelled: true, path: '' })
  assert.deepEqual(await mock.DownloadContainerFile(container.id, '/app/config.json'), { cancelled: true, path: '' })
  assert.deepEqual(await mock.ListContainerFiles(container.id, '/app'), before)
})

test('container demo creates empty files and directories without overwriting existing paths', async () => {
  const id = 'ctr-api'
  await mock.MkdirContainer(id, '/app/mock-create')
  await mock.CreateContainerFile(id, '/app/mock-create/new.json')
  const empty = await mock.ReadContainerFile(id, '/app/mock-create/new.json', 1024)
  assert.deepEqual(empty.data, [])
  assert.equal(empty.size, 0)
  await assert.rejects(mock.CreateContainerFile(id, '/app/config.json'), /destination_exists/)
  await assert.rejects(mock.MkdirContainer(id, '/app/mock-create'), /destination_exists/)
  await assert.rejects(mock.CreateContainerFile(id, '/missing/file'), /not_found/)
  await assert.rejects(mock.MkdirContainer(id, '/app/config.json/child'), /not_a_directory/)
  await assert.rejects(mock.CreateContainerFile('ctr-postgres', '/app/mock-create/file'), /not_found/)
})

test('container demo renames entire directories and refuses destination replacement', async () => {
  const id = 'ctr-api'
  await mock.MkdirContainer(id, '/app/mock-rename')
  await mock.CreateContainerFile(id, '/app/mock-rename/file.txt')
  await mock.RenameContainerPath(id, '/app/mock-rename', '/app/mock-renamed')
  assert.deepEqual((await mock.ListContainerFiles(id, '/app/mock-renamed')).map((entry) => entry.path), ['/app/mock-renamed/file.txt'])
  await assert.rejects(mock.ListContainerFiles(id, '/app/mock-rename'), /not_found/)
  await assert.rejects(mock.RenameContainerPath(id, '/app/mock-renamed/file.txt', '/app/config.json'), /destination_exists/)
  assert.deepEqual((await mock.ReadContainerFile(id, '/app/mock-renamed/file.txt', 1024)).data, [])
})

test('container demo removes nonempty directories only when recursive is requested', async () => {
  const id = 'ctr-api'
  await mock.MkdirContainer(id, '/app/mock-remove')
  await mock.CreateContainerFile(id, '/app/mock-remove/file.txt')
  await assert.rejects(mock.RemoveContainerPath(id, '/app/mock-remove', false), /directory_not_empty/)
  await mock.RemoveContainerPath(id, '/app/mock-remove/file.txt', false)
  await mock.RemoveContainerPath(id, '/app/mock-remove', false)
  await mock.MkdirContainer(id, '/app/mock-remove-recursive')
  await mock.CreateContainerFile(id, '/app/mock-remove-recursive/file.txt')
  await mock.RemoveContainerPath(id, '/app/mock-remove-recursive', true)
  await assert.rejects(mock.ReadContainerFile(id, '/app/mock-remove-recursive/file.txt', 1024), /not_found/)
  await assert.rejects(mock.RemoveContainerPath(id, '/', true), /root/)
})

test('container demo copies bytes independently and uses extension-aware collision names', async () => {
  const id = 'ctr-api'
  const source = await mock.ReadContainerFile(id, '/app/config.json', 2048)
  assert.equal(await mock.CopyContainerPath(id, '/app/config.json', '/app/config.json'), '/app/config copy.json')
  assert.equal(await mock.CopyContainerPath(id, '/app/config.json', '/app/config.json'), '/app/config copy 2.json')
  const copied = await mock.ReadContainerFile(id, '/app/config copy.json', 2048)
  assert.equal(copied.version, source.version)
  assert.deepEqual(copied.data, source.data)
  await mock.WriteContainerFile(id, '/app/config copy.json', [65], copied.version)
  assert.deepEqual((await mock.ReadContainerFile(id, '/app/config.json', 2048)).data, source.data)
  await assert.rejects(mock.ReadContainerFile('ctr-postgres', '/app/config copy.json', 2048), /not_found/)
})

test('container demo copies nested directories and moves with actual collision-safe destinations', async () => {
  const id = 'ctr-api'
  await mock.MkdirContainer(id, '/app/mock-tree')
  await mock.MkdirContainer(id, '/app/mock-tree/nested')
  await mock.CreateContainerFile(id, '/app/mock-tree/nested/.env')
  assert.equal(await mock.CopyContainerPath(id, '/app/mock-tree', '/app/mock-tree'), '/app/mock-tree copy')
  assert.deepEqual((await mock.ReadContainerFile(id, '/app/mock-tree copy/nested/.env', 1024)).data, [])
  assert.equal(await mock.MoveContainerPath(id, '/app/mock-tree', '/app/mock-tree copy'), '/app/mock-tree copy copy')
  assert.deepEqual((await mock.ListContainerFiles(id, '/app/mock-tree copy copy/nested')).map((entry) => entry.name), ['.env'])
  await assert.rejects(mock.ListContainerFiles(id, '/app/mock-tree'), /not_found/)
  assert.equal(await mock.CopyContainerPath(id, '/app/mock-tree copy/nested/.env', '/app/mock-tree copy/nested/.env'), '/app/mock-tree copy/nested/.env copy')
})

test('container demo search matches literal relative paths, prunes generated directories and clones matches', async () => {
  const id = 'ctr-api'
  await mock.MkdirContainer(id, '/app/mock-search')
  await mock.MkdirContainer(id, '/app/mock-search/Settings')
  await mock.CreateContainerFile(id, '/app/mock-search/Settings/Service[1].JSON')
  await mock.MkdirContainer(id, '/app/mock-search/node_modules')
  await mock.CreateContainerFile(id, '/app/mock-search/node_modules/Service[1].JSON')
  const result = await mock.SearchContainerFiles(id, '/app/mock-search', 'settings/service[1].json', 10)
  assert.deepEqual(result, { matches: [{ name: 'Service[1].JSON', path: '/app/mock-search/Settings/Service[1].JSON', isDir: false, isSymlink: false, isSpecial: false }], truncated: false })
  result.matches[0].name = 'mutated'
  assert.equal((await mock.SearchContainerFiles(id, '/app/mock-search', 'SERVICE[1]', 10)).matches[0].name, 'Service[1].JSON')
  assert.deepEqual(await mock.SearchContainerFiles(id, '/app/mock-search', '.*', 10), { matches: [], truncated: false })
  assert.deepEqual(await mock.SearchContainerFiles(id, '/app/mock-search', ' ', 10), { matches: [], truncated: false })
  await mock.CreateContainerFile(id, '/app/mock-search/Settings/Service[2].JSON')
  const limited = await mock.SearchContainerFiles(id, '/app/mock-search', 'Service', 1)
  assert.equal(limited.matches.length, 1)
  assert.equal(limited.truncated, true)
  await assert.rejects(mock.SearchContainerFiles(id, '/app/mock-search', '\0', 10), /invalid.*search/)
})

test('container demo mutation APIs reject traversal, root changes and directory self-descendants', async () => {
  const id = 'ctr-api'
  for (const path of ['app/file', '/app/../file', '/app/\0file']) {
    await assert.rejects(mock.CreateContainerFile(id, path), /invalid_container_path/)
    await assert.rejects(mock.MkdirContainer(id, path), /invalid_container_path/)
    await assert.rejects(mock.RemoveContainerPath(id, path, true), /invalid_container_path/)
    await assert.rejects(mock.SearchContainerFiles(id, path, 'file', 10), /invalid_container_path/)
    for (const operation of [mock.RenameContainerPath, mock.CopyContainerPath, mock.MoveContainerPath]) {
      await assert.rejects(operation(id, path, '/app/valid'), /invalid_container_path/)
      await assert.rejects(operation(id, '/app/config.json', path), /invalid_container_path/)
    }
  }
  for (const operation of [mock.RenameContainerPath, mock.CopyContainerPath, mock.MoveContainerPath]) {
    await assert.rejects(operation(id, '/', '/app/root'), /root/)
    await assert.rejects(operation(id, '/app', '/app/child'), /copy_into_self/)
  }
  await assert.rejects(mock.CreateContainerFile('ctr-redis', '/app/new'), /container_not_running/)
})

test('container demo lists unsupported files but never reads or mutates them', async () => {
  const id = 'ctr-api'
  const entries = await mock.ListContainerFiles(id, '/app')
  assert.equal(entries.find((entry) => entry.path === '/app/config-link.json')?.isSymlink, true)
  assert.equal(entries.find((entry) => entry.path === '/app/service.sock')?.isSpecial, true)
  for (const path of ['/app/config-link.json', '/app/service.sock']) {
    await assert.rejects(mock.ReadContainerFile(id, path, 1024), /not_a_regular_file/)
    await assert.rejects(mock.RemoveContainerPath(id, path, true), /unsupported_type/)
    for (const operation of [mock.RenameContainerPath, mock.CopyContainerPath, mock.MoveContainerPath]) {
      await assert.rejects(operation(id, path, '/app/unsupported-copy'), /unsupported_type/)
    }
  }
})

test('mock environment reads and edits remain cloned in-memory documents', async () => {
  let document = await mock.GetEnvironmentDocument()
  assert.equal(document.config.version, 3)
  assert.ok(document.config.resources.settings.length >= 3)
  assert.ok(document.config.resources.ignoredSettings.length >= 1)
  const initialPresetCount = document.config.presets.length
  const initialRuleCount = document.config.rules.length
  document.config.presets.push({ id: 'not-saved' })
  assert.equal((await mock.GetEnvironmentDocument()).config.presets.length, initialPresetCount)
  document = await mock.SaveEnvironmentPreset({
    revision: document.revision, name: 'Demo preset', description: '', git: {}, codex: {},
  })
  const preset = document.config.presets.find((item) => item.name === 'Demo preset')
  assert.equal(preset.name, 'Demo preset')
  document = await mock.CloneEnvironmentPreset({ revision: document.revision, id: preset.id, name: 'Demo copy' })
  assert.ok(document.config.presets.some((item) => item.name === 'Demo copy'))
  document = await mock.SaveEnvironmentDefaults({ revision: document.revision, presetId: preset.id, git: {}, codex: {} })
  assert.equal(document.config.defaults.presetId, preset.id)
  document = await mock.SaveEnvironmentRule({
    revision: document.revision, name: 'Demo rule', path: '/Users/demo/workspaces',
    recursive: true, autoDiscover: false, presetId: preset.id, git: {}, codex: {},
  })
  const rule = document.config.rules.find((item) => item.path === '/Users/demo/workspaces')
  assert.equal(rule.path, '/Users/demo/workspaces')
  await assert.rejects(mock.SaveEnvironmentDefaults({ revision: 'outdated', git: {}, codex: {} }), /environment_stale/)
  document = await mock.DeleteEnvironmentRule({ revision: document.revision, id: rule.id })
  assert.equal(document.config.rules.length, initialRuleCount)
  document = await mock.DeleteEnvironmentPreset({ revision: document.revision, id: preset.id })
  assert.equal(document.config.presets.length, initialPresetCount + 1)
  assert.deepEqual(await mock.PlanEnvironmentRepositories({ repositoryPaths: [], ruleIds: [], session: {} }), [])
  assert.deepEqual(await mock.ApplyEnvironmentPlans([]), [])
  assert.deepEqual(await mock.DoctorEnvironments({ repositoryPaths: [], ruleIds: [], session: {} }), [])
  const state = await mock.GetEnvironmentState()
  assert.deepEqual(state.repositories, [])
  state.repositories.push({ id: 'not-saved' })
  assert.deepEqual((await mock.GetEnvironmentState()).repositories, [])
})

test('mock configuration pool supports revisioned CRUD and reference replacement', async () => {
  let document = await mock.GetEnvironmentDocument()
  const preset = document.config.presets.find((item) => item.id === 'preset-acme')
  assert.equal(preset.git['user.email'].poolItemId, 'pool-email')

  document = await mock.SaveEnvironmentPoolItem({
    revision: document.revision,
    adapter: 'git',
    field: 'user.signingKey',
    value: 'DEMO-SIGNING-KEY',
    name: 'Demo signing key',
    description: '',
  })
  const created = document.config.resources.settings.find((item) => item.value === 'DEMO-SIGNING-KEY')
  assert.ok(created?.id)

  document = await mock.IgnoreEnvironmentPoolItem({ revision: document.revision, id: created.id })
  assert.equal(document.config.resources.settings.some((item) => item.id === created.id), false)
  assert.ok(document.config.resources.ignoredSettings.some((item) => item.value === 'DEMO-SIGNING-KEY'))

  document = await mock.RestoreIgnoredEnvironmentPoolItem({
    revision: document.revision,
    adapter: 'git',
    field: 'user.signingKey',
    value: 'DEMO-SIGNING-KEY',
  })
  assert.ok(document.config.resources.settings.some((item) => item.value === 'DEMO-SIGNING-KEY'))

  document = await mock.ReplaceEnvironmentPoolItem({
    revision: document.revision,
    id: 'pool-email',
    adapter: 'git',
    field: 'user.email',
    value: 'engineering@acme.test',
    name: 'Engineering email',
    description: '',
    presetIds: ['preset-acme'],
    deleteSource: false,
  })
  const replacement = document.config.resources.settings.find((item) => item.value === 'engineering@acme.test')
  assert.notEqual(replacement.id, 'pool-email')
  assert.equal(document.config.presets.find((item) => item.id === 'preset-acme').git['user.email'].poolItemId, replacement.id)
  assert.ok(document.config.resources.settings.some((item) => item.id === 'pool-email'))

  const beforeFailedReplacement = structuredClone(document)
  await assert.rejects(mock.ReplaceEnvironmentPoolItem({
    revision: document.revision,
    id: 'pool-name',
    adapter: 'git',
    field: 'user.name',
    value: 'Grace Hopper',
    name: 'Alternate identity',
    description: '',
    presetIds: [],
    deleteSource: true,
  }), /pool_item_in_use/)
  assert.deepEqual(await mock.GetEnvironmentDocument(), beforeFailedReplacement)
})

test('mock pool save reactivates an ignored identity without leaving overlap', async () => {
  let document = await mock.GetEnvironmentDocument()
  document = await mock.SaveEnvironmentPoolItem({
    revision: document.revision,
    adapter: 'git',
    field: 'user.signingKey',
    value: 'REACTIVATE-SIGNING-KEY',
    name: '',
    description: '',
  })
  const created = document.config.resources.settings.find((item) => item.value === 'REACTIVATE-SIGNING-KEY')
  document = await mock.IgnoreEnvironmentPoolItem({ revision: document.revision, id: created.id })

  document = await mock.SaveEnvironmentPoolItem({
    revision: document.revision,
    adapter: 'git',
    field: 'user.signingKey',
    value: 'REACTIVATE-SIGNING-KEY',
    name: 'Reactivated key',
    description: '',
  })

  assert.equal(document.config.resources.settings.filter((item) => item.value === 'REACTIVATE-SIGNING-KEY').length, 1)
  assert.equal(document.config.resources.ignoredSettings.some((item) => item.value === 'REACTIVATE-SIGNING-KEY'), false)
})

test('mock pool replacement reactivates an ignored target identity', async () => {
  let document = await mock.GetEnvironmentDocument()
  document = await mock.SaveEnvironmentPoolItem({
    revision: document.revision,
    adapter: 'git',
    field: 'user.signingKey',
    value: 'REPLACEMENT-TARGET-KEY',
    name: '',
    description: '',
  })
  const target = document.config.resources.settings.find((item) => item.value === 'REPLACEMENT-TARGET-KEY')
  document = await mock.IgnoreEnvironmentPoolItem({ revision: document.revision, id: target.id })
  document = await mock.SaveEnvironmentPoolItem({
    revision: document.revision,
    adapter: 'git',
    field: 'user.signingKey',
    value: 'REPLACEMENT-SOURCE-KEY',
    name: '',
    description: '',
  })
  const source = document.config.resources.settings.find((item) => item.value === 'REPLACEMENT-SOURCE-KEY')

  document = await mock.ReplaceEnvironmentPoolItem({
    revision: document.revision,
    id: source.id,
    adapter: 'git',
    field: 'user.signingKey',
    value: 'REPLACEMENT-TARGET-KEY',
    name: 'Replacement target',
    description: '',
    presetIds: [],
    deleteSource: false,
  })

  assert.equal(document.config.resources.settings.filter((item) => item.value === 'REPLACEMENT-TARGET-KEY').length, 1)
  assert.equal(document.config.resources.ignoredSettings.some((item) => item.value === 'REPLACEMENT-TARGET-KEY'), false)
})

test('mock pool replacement rejects the source identity', async () => {
  let document = await mock.GetEnvironmentDocument()
  document = await mock.SaveEnvironmentPoolItem({
    revision: document.revision,
    adapter: 'git',
    field: 'user.signingKey',
    value: 'SAME-IDENTITY-KEY',
    name: '',
    description: '',
  })
  const source = document.config.resources.settings.find((item) => item.value === 'SAME-IDENTITY-KEY')
  const before = structuredClone(document)

  await assert.rejects(mock.ReplaceEnvironmentPoolItem({
    revision: document.revision,
    id: source.id,
    adapter: source.adapter,
    field: source.field,
    value: source.value,
    name: source.name,
    description: source.description,
    presetIds: [],
    deleteSource: false,
  }), /duplicate_pool_item/)
  assert.deepEqual(await mock.GetEnvironmentDocument(), before)
})

test('mock pool scan roots persist selections and protect workspace records', async () => {
  const initial = await mock.GetEnvironmentPoolScanRoots()
  const restore = structuredClone(initial)
  try {
    assert.ok(initial.some((root) => root.path === '/Users/demo/workspaces' && root.workspace))
    initial[0].selected = !initial[0].selected
    assert.notDeepEqual(await mock.GetEnvironmentPoolScanRoots(), initial)

    await mock.SaveEnvironmentPoolScanRoots([
      { path: '/Users/demo/workspaces', selected: false },
      { path: '/Users/demo/custom-scan-root', selected: true },
    ])
    const saved = await mock.GetEnvironmentPoolScanRoots()
    assert.deepEqual(saved.find((root) => root.path === '/Users/demo/workspaces'), {
      path: '/Users/demo/workspaces',
      selected: false,
      workspace: true,
      available: true,
    })
    assert.deepEqual(saved.find((root) => root.path === '/Users/demo/custom-scan-root'), {
      path: '/Users/demo/custom-scan-root',
      selected: true,
      workspace: false,
      available: true,
    })
    assert.ok(saved.some((root) => root.path === '/Users/demo/sandboxes' && root.workspace))

    await assert.rejects(
      mock.DeleteEnvironmentPoolScanRoot('/Users/demo/workspaces'),
      /workspace scan root cannot be deleted/,
    )
    await mock.DeleteEnvironmentPoolScanRoot('/Users/demo/custom-scan-root')
    assert.equal(
      (await mock.GetEnvironmentPoolScanRoots()).some((root) => root.path === '/Users/demo/custom-scan-root'),
      false,
    )
  } finally {
    await mock.SaveEnvironmentPoolScanRoots(restore)
  }
})

test('mock pool scan sources default off and persist normalized selections', async () => {
  const initial = await mock.GetEnvironmentPoolScanSources()
  assert.deepEqual(initial, [])
  try {
    initial.push('process-env')
    assert.deepEqual(await mock.GetEnvironmentPoolScanSources(), [])

    await mock.SaveEnvironmentPoolScanSources(['process-env', 'cc-switch', 'process-env', ''])
    assert.deepEqual(await mock.GetEnvironmentPoolScanSources(), ['cc-switch', 'process-env'])
  } finally {
    await mock.SaveEnvironmentPoolScanSources([])
  }
})

test('mock factory reset completes and post-reset quit reloads the browser demo', async () => {
  await mock.FactoryReset()
  const previousWindow = globalThis.window
  let reloads = 0
  globalThis.window = { location: { reload: () => { reloads += 1 } } }
  try {
    mock.QuitAfterFactoryReset()
    assert.equal(reloads, 1)
  } finally {
    if (previousWindow === undefined) delete globalThis.window
    else globalThis.window = previousWindow
  }
})

test('mock Skill discovery paths expose built-ins and persist custom paths by revision', async () => {
  const initial = await mock.GetEnvironmentSkillDiscoveryPaths()
  const originalPaths = structuredClone(initial.customPaths)
  assert.deepEqual(initial.builtInPaths, ['.agents/skills', '.claude/skills'])

  try {
    const saved = await mock.SaveEnvironmentSkillDiscoveryPaths({
      revision: initial.revision,
      paths: ['tools/agent-skills'],
    })
    assert.deepEqual(await mock.GetEnvironmentSkillDiscoveryPaths(), {
      revision: saved.revision,
      builtInPaths: ['.agents/skills', '.claude/skills'],
      customPaths: ['tools/agent-skills'],
    })
    await assert.rejects(
      mock.SaveEnvironmentSkillDiscoveryPaths({ revision: initial.revision, paths: [] }),
      /environment_stale/,
    )
  } finally {
    const current = await mock.GetEnvironmentDocument()
    await mock.SaveEnvironmentSkillDiscoveryPaths({ revision: current.revision, paths: originalPaths })
  }
})

test('mock environment scans complete asynchronously and support cancellation', async () => {
  let finish
  const completion = new Promise((resolve) => { finish = resolve })
  const stop = EventsOn('projectenv:scan-complete', finish)
  try {
    const scanId = await mock.StartEnvironmentScan([])
    const payload = await completion
    assert.equal(payload.scanId, scanId)
    assert.equal(payload.result.canceled, false)
    assert.equal(mock.CancelEnvironmentScan(scanId), false)
    const pending = await mock.StartEnvironmentScan([])
    assert.equal(mock.CancelEnvironmentScan(pending), true)
    assert.equal(mock.CancelEnvironmentScan(pending), false)

    const poolCompletion = new Promise((resolve) => {
      const unsubscribe = EventsOn('projectenv:scan-complete', (payload) => {
        unsubscribe()
        resolve(payload)
      })
    })
    const document = await mock.GetEnvironmentDocument()
    const poolScanId = await mock.StartEnvironmentPoolScan(['/Users/demo/workspaces'], document.revision)
    const poolPayload = await poolCompletion
    assert.equal(poolPayload.scanId, poolScanId)
    assert.ok(poolPayload.result.poolImport.addedItemIds.length + poolPayload.result.poolImport.existing > 0)
    const imported = (await mock.GetEnvironmentDocument()).config.resources.settings
    assert.ok(poolPayload.result.poolImport.addedItemIds.every((id) => imported.some((item) => item.id === id)))
    assert.equal(poolPayload.result.poolImport.invalid, 0)
  } finally {
    stop()
  }
})

// Break: missing managed bindings or a v2 pool fixture breaks the shared demo.
test('mock managed targets use schema v3 with revisioned CRUD and Skill authority', async () => {
  let document = await mock.GetEnvironmentDocument()
  assert.equal(document.config.version, 3)
  assert.equal('pool' in document.config, false)
  const skill = document.config.resources.skills[0]
  assert.ok(skill.id && skill.files.includes('SKILL.md'))
  assert.match(await mock.ReadEnvironmentSkillFile({ skillId: skill.id, path: 'SKILL.md' }), /name: review/)
  await assert.rejects(mock.ReadEnvironmentSkillFile({ skillId: skill.id, path: '../secret' }))
  await assert.rejects(mock.OpenEnvironmentSkillArtifact({ skillId: '/Users/demo/secret' }))
  await mock.OpenEnvironmentSkillArtifact({ skillId: skill.id })
  const before = document.revision
  const path = await mock.PickEnvironmentTargetDirectory()
  assert.equal((await mock.GetEnvironmentDocument()).revision, before)
  document = await mock.AddEnvironmentTarget({ revision: before, path, name: 'Tools' })
  const target = document.config.targets.at(-1)
  assert.equal(target.kind, 'directory')
  const views = await mock.GetEnvironmentTargets()
  assert.equal(views.at(-1).target.id, target.id)
  document = await mock.UpdateEnvironmentTarget({ revision: document.revision, id: target.id, name: 'Renamed' })
  assert.equal(document.config.targets.at(-1).name, 'Renamed')
  await assert.rejects(mock.DeleteEnvironmentTarget({ revision: before, id: target.id }), /environment_stale/)
  const plans = await mock.PlanEnvironmentTargets({ targetIds: [target.id] })
  const results = await mock.ApplyEnvironmentTargetPlans(plans)
  assert.equal(results[0].targetId, target.id)
  assert.deepEqual(await mock.GetEnvironmentTargetHistory({ targetId: target.id }), results)
  assert.equal((await mock.RollbackEnvironmentTarget({ targetId: target.id, applyId: results[0].applyId })).status, 'rolled_back')
  document = await mock.DeleteEnvironmentTarget({ revision: document.revision, id: target.id })
  assert.equal(document.config.targets.some((item) => item.id === target.id), false)
})

test('mock resource scans emit shared envelopes, cancel, and accept authoritative candidates', async () => {
  const document = await mock.GetEnvironmentDocument()
  const events = []
  const stopProgress = EventsOn('projectenv:scan-progress', (payload) => events.push(payload))
  let finish
  const completion = new Promise((resolve) => { finish = resolve })
  const stop = EventsOn('projectenv:scan-complete', (payload) => { if (!payload.result.canceled) finish(payload) })
  try {
    const canceled = await mock.StartEnvironmentResourceScan({ revision: document.revision, roots: ['/Users/demo/canceled'] })
    assert.equal(await mock.CancelEnvironmentScan(canceled), true)
    const scanId = await mock.StartEnvironmentResourceScan({ revision: document.revision, roots: ['/Users/demo/candidate'] })
    const payload = await completion
    assert.equal(payload.scanId, scanId)
    assert.ok(events.some((event) => event.scanId === scanId))
    assert.deepEqual(payload.result.imported, [])
    assert.equal(payload.result.candidates.length, 1)
    await assert.rejects(mock.AcceptEnvironmentTargetCandidate({ revision: document.revision, candidateId: 'forged', skillPaths: [] }))
    const candidate = payload.result.candidates[0]
    const accepted = await mock.AcceptEnvironmentTargetCandidate({ revision: (await mock.GetEnvironmentDocument()).revision, candidateId: candidate.id, skillPaths: candidate.skills.map((item) => item.path) })
    assert.ok(accepted.config.targets.some((item) => item.path === candidate.path))
  } finally { stop(); stopProgress() }
})

test('mock preset metadata edits preserve exact selected Skill versions', async () => {
  let document = await mock.GetEnvironmentDocument()
  const skillId = document.config.resources.skills[0].id
  document = await mock.SaveEnvironmentPreset({ revision: document.revision, name: 'Skill selection', skillIds: [skillId] })
  const presetId = document.config.presets.at(-1).id
  document = await mock.SaveEnvironmentPreset({ revision: document.revision, id: presetId, name: 'Renamed selection' })
  assert.deepEqual(document.config.presets.find((preset) => preset.id === presetId).skillIds, [skillId])
  const plans = await mock.PlanEnvironmentTargets({ targetIds: [document.config.targets[0].id] })
  assert.ok(Array.isArray(plans[0].skills.changes))
  assert.ok(Array.isArray(plans[0].skills.desiredIds))
  assert.equal(plans[0].skills.nativePath, '/Users/demo/.agents/skills')
})

test('mock resource cancellation emits a terminal ResourceScanResult', async () => {
  const document = await mock.GetEnvironmentDocument()
  let finish
  const complete = new Promise((resolve) => { finish = resolve })
  const stop = EventsOn('projectenv:scan-complete', finish)
  try {
    const scanId = await mock.StartEnvironmentResourceScan({ revision: document.revision, roots: [] })
    assert.equal(mock.CancelEnvironmentScan(scanId), true)
    const payload = await Promise.race([complete, new Promise((resolve) => setTimeout(() => resolve(null), 100))])
    assert.ok(payload, 'canceled resource scan must emit completion')
    assert.equal(payload.scanId, scanId)
    assert.deepEqual(payload.result, { imported: [], existing: [], candidates: [], warnings: [], mcpImported: [], mcpExisting: [], mcpWarnings: [], canceled: true })
    assert.equal(mock.CancelEnvironmentScan(scanId), false)
  } finally { stop() }
})

// Break: planning dropped the effective Preset's exact Skill resource IDs.
test('mock target Skill plans retain exact selections and add-link operations', async () => {
  let document = await mock.GetEnvironmentDocument()
  document = await mock.SaveEnvironmentPreset({ revision: document.revision, name: 'Selected Skills', skillIds: ['skill_demo_review'] })
  const presetId = document.config.presets.at(-1).id
  document = await mock.AddEnvironmentTarget({ revision: document.revision, path: '/Users/demo/skill-plan-target', name: 'Skill plan' })
  const targetId = document.config.targets.at(-1).id
  document = await mock.UpdateEnvironmentTarget({ revision: document.revision, id: targetId, presetId })
  const [plan] = await mock.PlanEnvironmentTargets({ targetIds: [targetId] })
  assert.equal(plan.effectivePresetId, presetId)
  assert.deepEqual(plan.skills.desiredIds, ['skill_demo_review'])
  assert.deepEqual(plan.skills.changes, [{
    name: 'review', path: '/Users/demo/skill-plan-target/.agents/skills/review',
    resourceId: 'skill_demo_review',
    linkTarget: '/Users/demo/.config/rootyard/environment-resources/skills/skill_demo_review',
    operation: 'add_link',
  }])
  plan.skills.desiredIds.push('client-only')
  assert.deepEqual((await mock.GetEnvironmentDocument()).config.presets.find((item) => item.id === presetId).skillIds, ['skill_demo_review'])
})

test('mock Skill planning follows target and directory-rule selections without inheriting setting defaults', async () => {
  let document = await mock.GetEnvironmentDocument()
  document = await mock.SaveEnvironmentDefaults({ revision: document.revision, presetId: 'preset-acme' })
  document = await mock.AddEnvironmentTarget({ revision: document.revision, path: '/Users/demo/rule-skill-target/child' })
  const targetId = document.config.targets.at(-1).id
  let [plan] = await mock.PlanEnvironmentTargets({ targetIds: [targetId] })
  assert.deepEqual(plan.skills.desiredIds, [])
  assert.deepEqual(plan.skills.changes, [])
  document = await mock.SaveEnvironmentRule({ revision: document.revision, path: '/Users/demo/rule-skill-target', recursive: true, presetId: 'preset-acme', git: {}, codex: {} })
  ;[plan] = await mock.PlanEnvironmentTargets({ targetIds: [targetId] })
  assert.deepEqual(plan.skills.desiredIds, ['skill_demo_review'])
  assert.equal(plan.skills.changes[0].operation, 'add_link')
  document = await mock.UpdateEnvironmentTarget({ revision: document.revision, id: 'target_user', presetId: 'preset-acme' })
  ;[plan] = await mock.PlanEnvironmentTargets({ targetIds: ['target_user'] })
  assert.deepEqual(plan.skills.desiredIds, ['skill_demo_review'])
  assert.equal(plan.skills.changes[0].path, '/Users/demo/.agents/skills/review')
  document = await mock.UpdateEnvironmentTarget({ revision: document.revision, id: 'target_user', presetId: '' })
  ;[plan] = await mock.PlanEnvironmentTargets({ targetIds: ['target_user'] })
  assert.deepEqual(plan.skills.desiredIds, [])
  assert.deepEqual(plan.skills.changes, [])
})

// Break: accepting client-modified plans bypasses the displayed authoritative preview.
test('mock apply rejects altered fingerprints, plan IDs, targets, and content without history', async (t) => {
  let document = await mock.GetEnvironmentDocument()
  document = await mock.AddEnvironmentTarget({ revision: document.revision, path: '/Users/demo/plan-authority-a' })
  const firstId = document.config.targets.at(-1).id
  document = await mock.AddEnvironmentTarget({ revision: document.revision, path: '/Users/demo/plan-authority-b' })
  const secondId = document.config.targets.at(-1).id
  const mutations = [
    ['fingerprint', (plan) => { plan.fingerprint = 'client-fingerprint' }],
    ['fabricated plan ID', (plan) => { plan.id = 'plan_client_only' }],
    ['another issued plan ID', (plan, other) => { plan.id = other.id }],
    ['target ID', (plan) => { plan.target.id = secondId }],
    ['target path', (plan) => { plan.target.path = '/Users/demo/changed-target' }],
    ['Skill content', (plan) => { plan.skills.desiredIds = ['skill_demo_review'] }],
  ]
  for (const [name, mutate] of mutations) {
    await t.test(name, async () => {
      const [plan, other] = await mock.PlanEnvironmentTargets({ targetIds: [firstId, secondId] })
      const beforeFirst = await mock.GetEnvironmentTargetHistory({ targetId: firstId })
      const beforeSecond = await mock.GetEnvironmentTargetHistory({ targetId: secondId })
      mutate(plan, other)
      const [result] = await mock.ApplyEnvironmentTargetPlans([plan])
      assert.equal(result.status, 'blocked')
      assert.equal(result.applyId, '')
      assert.equal(result.issues[0].blocking, true)
      assert.deepEqual(await mock.GetEnvironmentTargetHistory({ targetId: firstId }), beforeFirst)
      assert.deepEqual(await mock.GetEnvironmentTargetHistory({ targetId: secondId }), beforeSecond)
    })
  }
})

test('mock apply keeps valid displayed plans independent of invalid batch entries', async () => {
  let document = await mock.GetEnvironmentDocument()
  document = await mock.AddEnvironmentTarget({ revision: document.revision, path: '/Users/demo/independent-plan-a' })
  const firstId = document.config.targets.at(-1).id
  document = await mock.AddEnvironmentTarget({ revision: document.revision, path: '/Users/demo/independent-plan-b' })
  const secondId = document.config.targets.at(-1).id
  const [first, second] = await mock.PlanEnvironmentTargets({ targetIds: [firstId, secondId] })
  const invalidFirst = structuredClone(first)
  invalidFirst.id = 'fabricated-first'
  const invalidSecond = structuredClone(second)
  invalidSecond.fingerprint = 'changed-second'
  const results = await mock.ApplyEnvironmentTargetPlans([invalidFirst, first, invalidSecond, second])
  assert.deepEqual(results.map((result) => result.status), ['blocked', 'unchanged', 'blocked', 'unchanged'])
  assert.deepEqual(await mock.GetEnvironmentTargetHistory({ targetId: firstId }), [results[1]])
  assert.deepEqual(await mock.GetEnvironmentTargetHistory({ targetId: secondId }), [results[3]])
})

test('mock rule flow discovers a destination, restricts selection and retains immutable application provenance', async () => {
  let document = await mock.GetEnvironmentDocument()
  const preset = document.config.presets[0]
  document = await mock.SaveEnvironmentRule({ revision: document.revision, name: 'Rule flow', path: '/Users/demo/rule-flow', recursive: true, presetId: preset.id, git: {}, codex: {} })
  const ruleId = document.config.rules.at(-1).id
  const plans = await mock.PlanEnvironmentRule({ ruleId })
  assert.equal(plans.length, 1)
  assert.equal(plans[0].target.path, '/Users/demo/rule-flow')
  assert.deepEqual(await mock.PlanEnvironmentRule({ ruleId, targetIds: [] }), [])
  await assert.rejects(mock.PlanEnvironmentRule({ ruleId, targetIds: ['target_user'] }))
  await assert.rejects(mock.ApplyEnvironmentRulePlans({ ruleId, plans: [plans[0], plans[0]] }))
  const forged = structuredClone(plans[0]); forged.fingerprint = 'tampered'
  const [rejected] = await mock.ApplyEnvironmentRulePlans({ ruleId, plans: [forged] })
  assert.equal(rejected.status, 'blocked')
  assert.deepEqual(await mock.GetEnvironmentTargetHistory({ targetId: plans[0].target.id }), [])
  const results = await mock.ApplyEnvironmentRulePlans({ ruleId, plans })
  const batch = (await mock.GetEnvironmentState()).applicationBatches.at(-1)
  assert.equal(batch.source.name, 'Rule flow')
  assert.equal(batch.targets[0].applyId, results[0].applyId)
  assert.equal(batch.targets[0].presetName, preset.name)
  document = await mock.GetEnvironmentDocument()
  await mock.SaveEnvironmentRule({ ...document.config.rules.find((rule) => rule.id === ruleId), revision: document.revision, name: 'Renamed flow' })
  assert.deepEqual((await mock.GetEnvironmentState()).applicationBatches.at(-1), batch)
})

test('mock native rules preview Git and Codex overrides through the same rule workflow', async () => {
 let document=await mock.GetEnvironmentDocument()
 for(const id of ['target_user','target_system']){
  document=await mock.UpdateEnvironmentTarget({revision:document.revision,id,git:{'user.name':{mode:'set',value:'Native demo'}},codex:{model:{mode:'set',value:'demo-model'}}})
  const plans=await mock.PlanEnvironmentRule({ruleId:id})
  assert.deepEqual(plans[0].settingPlans.map(plan=>plan.adapter),['git','codex'])
  assert.equal(plans[0].settingPlans[0].desired['user.name'].value,'Native demo')
  assert.equal(plans[0].settingPlans[1].desired.model.value,'demo-model')
 }
})

test('mock rule lifecycle exposes shared capabilities and consumes exact authorizations once', async () => {
  const document = await mock.GetEnvironmentDocument()
  const scopes = await mock.GetEnvironmentRuleScopes()
  const user = scopes.find((scope) => scope.id === 'target_user')
  const system = scopes.find((scope) => scope.id === 'target_system')
  assert.ok(user?.capabilities.every((capability) => capability.inspect && capability.reclaim && capability.publish))
  assert.deepEqual(system.capabilities.find((capability) => capability.resourceKind === 'mcp'), {
    resourceKind: 'mcp', inspect: false, reclaim: false, publish: false,
    reason: 'System MCP locations are not supported',
  })

  const plan = await mock.PrepareEnvironmentRuleReclaim({
    ruleId: user.id, operation: 'reclaim', targetIds: ['target_user'], revision: document.revision,
  })
  assert.equal(plan.preview.executable, true)
  assert.ok(plan.authorizationId)
  const result = await mock.ApplyEnvironmentRuleReclaim({ authorizationId: plan.authorizationId, fingerprint: plan.fingerprint })
  assert.equal(result.status, 'success')
  assert.equal(result.imported.settingIds.length, 2)
  await assert.rejects(mock.ApplyEnvironmentRuleReclaim({ authorizationId: plan.authorizationId, fingerprint: plan.fingerprint }), /stale_plan/)

  const history = await mock.GetEnvironmentRuleOperationHistory(user.id)
  assert.equal(history[0].id, result.id)
  history[0].status = 'changed'
  assert.equal((await mock.GetEnvironmentRuleOperationHistory(user.id))[0].status, 'success')
})

test('mock global redistribution retains history and supports explicit recovery', async () => {
  const document = await mock.GetEnvironmentDocument()
  const plan = await mock.PrepareEnvironmentGlobalRedistribution({ revision: document.revision })
  assert.ok(plan.ruleCount >= 3)
  assert.ok(plan.authorizationId)
  const result = await mock.ApplyEnvironmentGlobalRedistribution({ authorizationId: plan.authorizationId, fingerprint: plan.fingerprint })
  assert.equal(result.status, 'success')
  assert.equal(result.phase, 'verified')
  await assert.rejects(mock.ApplyEnvironmentGlobalRedistribution({ authorizationId: plan.authorizationId, fingerprint: plan.fingerprint }), /stale_plan/)
  const recovered = await mock.RecoverEnvironmentGlobalRedistribution(result.id)
  assert.equal(recovered.phase, 'recovered')
  assert.equal((await mock.GetEnvironmentGlobalRedistributionHistory())[0].id, recovered.id)
})
