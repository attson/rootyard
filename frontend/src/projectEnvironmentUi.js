import { settingFieldFor } from './settingFields.js'
import { isToolPoolField, poolToolValue, validToolPoolValue } from './toolPoolUi.js'
import { connectionFieldRole } from './toolConnections.js'
export { activateDialogFocus } from './dialogFocus.js'
export const environmentGitKeys = [
  'user.name',
  'user.email',
  'user.signingKey',
  'commit.gpgSign',
  'tag.gpgSign',
  'gpg.format',
]

export const environmentCodexKeys = [
  'model',
  'model_reasoning_effort',
  'sandbox_mode',
  'approval_policy',
  'web_search',
]

const poolColumnKeys = ['configuration', 'value', 'presets', 'directories']
const poolColumnMinimumPixels = [100, 140, 72, 80]
const poolColumnStorageKey = 'environmentPool.columnWidths'
const defaultPoolColumnWidths = {
  configuration: 180,
  value: 360,
  presets: 205,
  directories: 255,
}

export function normalizePoolColumnWidths(widths) {
  if (!widths || poolColumnKeys.some((key) => !Number.isFinite(widths[key]) || widths[key] <= 0)) {
    return { ...defaultPoolColumnWidths }
  }

  const total = poolColumnKeys.reduce((sum, key) => sum + widths[key], 0)
  if (!Number.isFinite(total) || total <= 0) return { ...defaultPoolColumnWidths }

  let allocated = 0
  const normalized = {}
  poolColumnKeys.forEach((key, index) => {
    const value = index === poolColumnKeys.length - 1
      ? 1000 - allocated
      : Math.round(widths[key] / total * 1000)
    normalized[key] = value
    allocated += value
  })
  if (poolColumnKeys.some((key) => normalized[key] <= 0)) return { ...defaultPoolColumnWidths }
  return normalized
}

export function resizePoolColumns(widths, separatorIndex, deltaPixels, containerWidth) {
  const normalized = normalizePoolColumnWidths(widths)
  if (!Number.isInteger(separatorIndex) || separatorIndex < 0 || separatorIndex >= poolColumnKeys.length - 1) return normalized
  if (!Number.isFinite(deltaPixels) || !Number.isFinite(containerWidth) || containerWidth <= 0) return normalized

  const leftKey = poolColumnKeys[separatorIndex]
  const rightKey = poolColumnKeys[separatorIndex + 1]
  const pairTotal = normalized[leftKey] + normalized[rightKey]
  const leftMinimum = Math.ceil(poolColumnMinimumPixels[separatorIndex] / containerWidth * 1000)
  const rightMinimum = Math.ceil(poolColumnMinimumPixels[separatorIndex + 1] / containerWidth * 1000)
  const minimumLeft = Math.min(leftMinimum, Math.max(1, pairTotal - rightMinimum))
  const maximumLeft = Math.max(minimumLeft, pairTotal - Math.min(rightMinimum, pairTotal - 1))
  const requestedLeft = normalized[leftKey] + Math.round(deltaPixels / containerWidth * 1000)
  const nextLeft = Math.min(maximumLeft, Math.max(minimumLeft, requestedLeft))

  return {
    ...normalized,
    [leftKey]: nextLeft,
    [rightKey]: pairTotal - nextLeft,
  }
}

export function readPoolColumnWidths(storage) {
  try {
    const saved = storage?.getItem?.(poolColumnStorageKey)
    return saved ? normalizePoolColumnWidths(JSON.parse(saved)) : normalizePoolColumnWidths(null)
  } catch {
    return normalizePoolColumnWidths(null)
  }
}

export function writePoolColumnWidths(storage, widths) {
  const normalized = normalizePoolColumnWidths(widths)
  try {
    storage?.setItem?.(poolColumnStorageKey, JSON.stringify(normalized))
  } catch {
    // Browser storage can be unavailable in restricted desktop contexts.
  }
  return normalized
}

export function resolveBrowserStorage(browser = globalThis) {
  try {
    return browser?.localStorage || null
  } catch {
    return null
  }
}

const codexFieldMetadata = {
  model: { labelKey: 'environments.fields.model.label', descriptionKey: 'environments.fields.model.description', control: 'input', suggestions: [] },
  model_reasoning_effort: {
    labelKey: 'environments.fields.reasoning.label',
    descriptionKey: 'environments.fields.reasoning.description',
    control: 'input',
    suggestions: ['low', 'medium', 'high', 'xhigh'],
  },
  sandbox_mode: {
    labelKey: 'environments.fields.sandbox.label',
    descriptionKey: 'environments.fields.sandbox.description',
    control: 'select',
    options: [
      { value: 'read-only', labelKey: 'environments.fields.sandbox.options.readOnly' },
      { value: 'workspace-write', labelKey: 'environments.fields.sandbox.options.workspaceWrite' },
      { value: 'danger-full-access', labelKey: 'environments.fields.sandbox.options.dangerFullAccess' },
    ],
  },
  approval_policy: {
    labelKey: 'environments.fields.approval.label',
    descriptionKey: 'environments.fields.approval.description',
    control: 'select',
    options: [
      { value: 'untrusted', labelKey: 'environments.fields.approval.options.untrusted' },
      { value: 'on-failure', labelKey: 'environments.fields.approval.options.onFailure' },
      { value: 'on-request', labelKey: 'environments.fields.approval.options.onRequest' },
      { value: 'granular', labelKey: 'environments.fields.approval.options.granular' },
      { value: 'never', labelKey: 'environments.fields.approval.options.never' },
    ],
  },
  web_search: {
    labelKey: 'environments.fields.webSearch.label',
    descriptionKey: 'environments.fields.webSearch.description',
    control: 'select',
    options: [
      { value: 'disabled', labelKey: 'environments.fields.webSearch.options.disabled' },
      { value: 'cached', labelKey: 'environments.fields.webSearch.options.cached' },
      { value: 'indexed', labelKey: 'environments.fields.webSearch.options.indexed' },
      { value: 'live', labelKey: 'environments.fields.webSearch.options.live' },
    ],
  },
}

const valueFor = (value, lower, upper, fallback) => value?.[lower] ?? value?.[upper] ?? fallback

function normalizeIntent(intent) {
  return {
    mode: valueFor(intent, 'mode', 'Mode', 'inherit') || 'inherit',
    value: valueFor(intent, 'value', 'Value', '') || '',
    poolItemId: valueFor(intent, 'poolItemId', 'PoolItemID', '') || '',
  }
}

function normalizeFields(fields) {
  const result = {}
  for (const [key, intent] of Object.entries(fields || {})) result[key] = normalizeIntent(intent)
  return result
}

function normalizePreset(preset) {
  return {
    id: valueFor(preset, 'id', 'ID', ''),
    name: valueFor(preset, 'name', 'Name', ''),
    description: valueFor(preset, 'description', 'Description', ''),
    skillIds: [...(valueFor(preset, 'skillIds', 'SkillIDs', []) || [])],
    git: normalizeFields(valueFor(preset, 'git', 'Git', {})),
    codex: normalizeFields(valueFor(preset, 'codex', 'Codex', {})),
    tools: JSON.parse(JSON.stringify(valueFor(preset, 'tools', 'Tools', {}) || {})),
    launchEnv: valueFor(preset, 'launchEnv', 'LaunchEnv', null) == null ? null : { ...valueFor(preset, 'launchEnv', 'LaunchEnv', {}) },
  }
}

function normalizeRule(rule) {
  return {
    id: valueFor(rule, 'id', 'ID', ''),
    name: valueFor(rule, 'name', 'Name', ''),
    path: valueFor(rule, 'path', 'Path', ''),
    recursive: Boolean(valueFor(rule, 'recursive', 'Recursive', false)),
    autoDiscover: Boolean(valueFor(rule, 'autoDiscover', 'AutoDiscover', false)),
    presetId: valueFor(rule, 'presetId', 'PresetID', ''),
    git: normalizeFields(valueFor(rule, 'git', 'Git', {})),
    codex: normalizeFields(valueFor(rule, 'codex', 'Codex', {})),
    tools: JSON.parse(JSON.stringify(valueFor(rule, 'tools', 'Tools', {}) || {})),
  }
}

function normalizePoolItem(item) {
  return {
    id: valueFor(item, 'id', 'ID', ''),
    adapter: valueFor(item, 'adapter', 'Adapter', ''),
    field: valueFor(item, 'field', 'Field', ''),
    value: valueFor(item, 'value', 'Value', ''),
    name: valueFor(item, 'name', 'Name', ''),
    description: valueFor(item, 'description', 'Description', ''),
    source: normalizeResourceSource(item),
    createdAt: valueFor(item, 'createdAt', 'CreatedAt', ''),
    updatedAt: valueFor(item, 'updatedAt', 'UpdatedAt', ''),
  }
}

function normalizeIgnoredPoolItem(item) {
  return {
    adapter: valueFor(item, 'adapter', 'Adapter', ''),
    field: valueFor(item, 'field', 'Field', ''),
    value: valueFor(item, 'value', 'Value', ''),
    source: normalizeResourceSource(item),
    ignoredAt: valueFor(item, 'ignoredAt', 'IgnoredAt', ''),
  }
}

function normalizeResourceSource(item) {
  const source = valueFor(item, 'source', 'Source', null)
  if (!source) return undefined
  const normalized = {
    kind: valueFor(source, 'kind', 'Kind', ''),
    id: valueFor(source, 'id', 'ID', ''),
    label: valueFor(source, 'label', 'Label', ''),
  }
  return normalized.kind || normalized.id || normalized.label ? normalized : undefined
}

function normalizeSkill(skill) {
  return {
    id: valueFor(skill, 'id', 'ID', ''),
    name: valueFor(skill, 'name', 'Name', ''),
    description: valueFor(skill, 'description', 'Description', ''),
    contentHash: valueFor(skill, 'contentHash', 'ContentHash', ''),
    artifact: valueFor(skill, 'artifact', 'Artifact', ''),
    files: [...(valueFor(skill, 'files', 'Files', []) || [])],
    createdAt: valueFor(skill, 'createdAt', 'CreatedAt', ''),
  }
}

function normalizeSkillPackage(skillPackage) {
  return {
    id: valueFor(skillPackage, 'id', 'ID', ''),
    name: valueFor(skillPackage, 'name', 'Name', ''),
    source: valueFor(skillPackage, 'source', 'Source', ''),
    version: valueFor(skillPackage, 'version', 'Version', ''),
    members: (valueFor(skillPackage, 'members', 'Members', []) || []).map((member) => ({
      name: valueFor(member, 'name', 'Name', ''),
      skillId: valueFor(member, 'skillId', 'SkillID', ''),
    })),
  }
}

export function normalizeResourceSelection(selection) {
  const mode = valueFor(selection, 'mode', 'Mode', 'inherit') || 'inherit'
  return {
    mode,
    resourceIds: mode === 'custom' ? [...(valueFor(selection, 'resourceIds', 'ResourceIDs', []) || [])] : [],
  }
}

export function normalizeMCPSources(sources) {
  const normalized = {}
  for (const tool of ['codex', 'claude', 'antigravity']) {
    const selection = valueFor(sources, tool, tool, null)
    if (selection != null) normalized[tool] = normalizeResourceSelection(selection)
  }
  return normalized
}

function normalizeTarget(target) {
  const kind = valueFor(target, 'kind', 'Kind', '')
  return {
    id: valueFor(target, 'id', 'ID', ''),
    kind,
    path: valueFor(target, 'path', 'Path', ''),
    name: valueFor(target, 'name', 'Name', ''),
    presetId: valueFor(target, 'presetId', 'PresetID', ''),
    git: normalizeFields(valueFor(target, 'git', 'Git', {})),
    codex: normalizeFields(valueFor(target, 'codex', 'Codex', {})),
    tools: JSON.parse(JSON.stringify(valueFor(target, 'tools', 'Tools', {}) || {})),
    ...(kind === 'user' ? {
      skillSource: normalizeResourceSelection(valueFor(target, 'skillSource', 'SkillSource', null)),
      mcpSources: normalizeMCPSources(valueFor(target, 'mcpSources', 'MCPSources', null)),
    } : {}),
    createdAt: valueFor(target, 'createdAt', 'CreatedAt', ''),
  }
}

export function normalizeEnvironmentDocument(document = {}) {
  const config = valueFor(document, 'config', 'Config', {}) || {}
  const defaults = valueFor(config, 'defaults', 'Defaults', {}) || {}
  const pool = valueFor(config, 'pool', 'Pool', {}) || {}
  const resources = valueFor(config, 'resources', 'Resources', null)
  const settings = (resources
    ? valueFor(resources, 'settings', 'Settings', []) || []
    : valueFor(pool, 'items', 'Items', []) || []).map(normalizePoolItem)
  const ignoredSettings = (resources
    ? valueFor(resources, 'ignoredSettings', 'IgnoredSettings', []) || []
    : valueFor(pool, 'ignored', 'Ignored', []) || []).map(normalizeIgnoredPoolItem)
  return {
    revision: valueFor(document, 'revision', 'Revision', ''),
    config: {
      version: 3,
      skillDiscoveryPaths: JSON.parse(JSON.stringify(valueFor(config, 'skillDiscoveryPaths', 'SkillDiscoveryPaths', []) || [])),
      ...(valueFor(config, 'settingFields', 'SettingFields', null) != null ? { settingFields: JSON.parse(JSON.stringify(valueFor(config, 'settingFields', 'SettingFields', []))) } : {}),
      resources: {
        settings,
        ignoredSettings,
        skills: (valueFor(resources, 'skills', 'Skills', []) || []).map(normalizeSkill),
        skillPackages: (valueFor(resources, 'skillPackages', 'SkillPackages', []) || []).map(normalizeSkillPackage),
        mcpServers: JSON.parse(JSON.stringify(valueFor(resources, 'mcpServers', 'MCPServers', []) || [])),
      },
      launchEnvPresets: JSON.parse(JSON.stringify(valueFor(config, 'launchEnvPresets', 'LaunchEnvPresets', []) || [])),
      pool: { items: settings, ignored: ignoredSettings },
      targets: (valueFor(config, 'targets', 'Targets', []) || []).map(normalizeTarget),
      defaults: {
        presetId: valueFor(defaults, 'presetId', 'PresetID', ''),
        git: normalizeFields(valueFor(defaults, 'git', 'Git', {})),
        codex: normalizeFields(valueFor(defaults, 'codex', 'Codex', {})),
        tools: JSON.parse(JSON.stringify(valueFor(defaults, 'tools', 'Tools', {}) || {})),
      },
      presets: (valueFor(config, 'presets', 'Presets', []) || []).map(normalizePreset),
      rules: (valueFor(config, 'rules', 'Rules', []) || []).map(normalizeRule),
    },
  }
}

export function filterResources(document, { kind = 'setting', search = '' } = {}) {
  const { resources } = normalizeEnvironmentDocument(document).config
  const entries = kind === 'skill' ? resources.skills : resources.settings
  const query = search.trim().toLowerCase()
  return entries.filter((item) => !query || [item.name, item.description, item.contentHash, item.field, item.value]
    .some((value) => String(value || '').toLowerCase().includes(query)))
}

export function groupSkillVersions(skills = []) {
  const groups = new Map()
  for (const skill of skills) {
    if (!groups.has(skill.name)) groups.set(skill.name, [])
    groups.get(skill.name).push(skill)
  }
  return [...groups].sort(([a], [b]) => a.localeCompare(b)).map(([name, versions]) => ({
    name, versions: versions.sort((a, b) => a.contentHash.localeCompare(b.contentHash) || a.id.localeCompare(b.id)),
  }))
}

export function skillPackageDisplayName(skillPackage = {}, translate = (key) => key) {
  return skillPackage.source === 'codex:system'
    ? translate('environments.resources.codexBuiltInSkills')
    : skillPackage.name || ''
}

export function skillPackageGroups(document, search = '', translate = (key) => key) {
  const { skills, skillPackages } = normalizeEnvironmentDocument(document).config.resources
  const query = String(search || '').trim().toLowerCase()
  const byID = new Map(skills.map((skill) => [skill.id, skill]))
  const groupedIDs = new Set(skillPackages.flatMap((skillPackage) => skillPackage.members.map((member) => member.skillId).filter(Boolean)))
  const matches = (values) => !query || values.some((value) => String(value || '').toLowerCase().includes(query))

  const packages = skillPackages.map((skillPackage) => {
    const members = skillPackage.members.map((member) => {
      const skill = member.skillId ? byID.get(member.skillId) || null : null
      return { ...member, installed: Boolean(skill), skill }
    })
    return {
      ...skillPackage,
      displayName: skillPackageDisplayName(skillPackage, translate),
      members,
      installedCount: members.filter((member) => member.installed).length,
      expectedCount: members.length,
    }
  }).filter((skillPackage) => matches([
    skillPackage.name,
    skillPackage.displayName,
    skillPackage.source,
    skillPackage.version,
    ...skillPackage.members.flatMap((member) => [member.name, member.skill?.description, member.skill?.contentHash]),
  ])).sort((left, right) => left.name.localeCompare(right.name) || left.source.localeCompare(right.source) || left.id.localeCompare(right.id))

  const ungrouped = skills.filter((skill) => !groupedIDs.has(skill.id) && matches([
    skill.name,
    skill.description,
    skill.contentHash,
  ])).sort((left, right) => left.name.localeCompare(right.name) || left.id.localeCompare(right.id))

  return { packages, ungrouped }
}

export function skillPackageSelectionState(skillIds = [], skillPackage = {}) {
  const installedIDs = (skillPackage.members || []).map((member) => member.skillId).filter(Boolean)
  if (installedIDs.length === 0) return 'unchecked'
  const selected = new Set(skillIds || [])
  const selectedCount = installedIDs.filter((id) => selected.has(id)).length
  if (selectedCount === 0) return 'unchecked'
  return selectedCount === installedIDs.length ? 'checked' : 'partial'
}

export function skillPackageSelection(skillIds = [], skillPackage = {}, checked, skills = []) {
  let next = [...(skillIds || [])]
  const installedIDs = (skillPackage.members || []).map((member) => member.skillId).filter(Boolean)
  if (!checked) {
    const removed = new Set(installedIDs)
    return [...new Set(next.filter((id) => !removed.has(id)))].sort()
  }
  for (const id of installedIDs) {
    next = skills.length > 0 ? selectSkillVersion(next, id, skills) : [...next, id]
  }
  return [...new Set(next)].sort()
}

export function skillPackageForSkill(document, skillID) {
  const { skillPackages } = normalizeEnvironmentDocument(document).config.resources
  return skillPackages.find((skillPackage) => skillPackage.members.some((member) => member.skillId === skillID)) || null
}

export function selectSkillVersion(skillIds = [], selectedId, skills = []) {
  const selected = skills.find((skill) => skill.id === selectedId)
  if (!selected) return [...skillIds].sort()
  const sameNameIDs = new Set(skills.filter((skill) => skill.name === selected.name).map((skill) => skill.id))
  return [...skillIds.filter((id) => !sameNameIDs.has(id)), selectedId].sort()
}

export function presetResourceCounts(preset = {}) {
  return {
    settings: [preset.git, preset.codex].flatMap((fields) => Object.values(fields || {}))
      .filter((intent) => intent?.mode === 'set' || intent?.mode === 'clear').length +
      Object.values(preset.tools || {}).reduce((count, tool) => count + new Set([
        ...Object.keys(tool.settings || {}),
        ...Object.keys(tool.poolItemIds || {}),
      ]).size, 0),
    skills: (preset.skillIds || []).length,
  }
}

export function skillResourceUsage(document, skillID) {
  const { resources, presets, targets, rules } = normalizeEnvironmentDocument(document).config
  if (!resources.skills.some((skill) => skill.id === skillID)) return { presets: [], targets: [] }
  const selected = presets.filter((preset) => preset.skillIds.includes(skillID))
  const presetIDs = new Set(selected.map((preset) => preset.id))
  const seen = new Set()
  const effectiveTargets = targets.filter((target) => {
    if (seen.has(target.id)) return false
    seen.add(target.id)
    let presetID = target.presetId
    if (!presetID && target.kind === 'directory') {
      const clean = (path) => path.replace(/\\/g, '/').replace(/\/$/, '')
      const path = clean(target.path)
      const matching = rules.filter((rule) => {
        const root = clean(rule.path)
        return path === root || (rule.recursive && path.startsWith(root + '/'))
      }).sort((a, b) => clean(a.path).length - clean(b.path).length || clean(a.path).localeCompare(clean(b.path)))
      for (const rule of matching) if (rule.presetId) presetID = rule.presetId
    }
    return presetIDs.has(presetID)
  })
  return { presets: selected, targets: effectiveTargets }
}

export function poolIdentity(item = {}) {
  return [
    valueFor(item, 'adapter', 'Adapter', ''),
    valueFor(item, 'field', 'Field', ''),
    valueFor(item, 'value', 'Value', ''),
  ].join('\u0000')
}

function poolLayerDoesNotOverride(layer, item, definitions) {
  if (isToolPoolField(item.adapter, item.field, definitions)) return layer?.tools?.[item.adapter] == null
  const fields = item.adapter === 'codex' ? layer?.codex : layer?.git
  const intent = fields?.[item.field]
  return !intent || normalizeIntent(intent).mode === 'inherit'
}

export function poolItemUsage(document, poolItemID) {
  const normalized = normalizeEnvironmentDocument(document)
  const item = normalized.config.pool.items.find((candidate) => candidate.id === poolItemID)
  if (!item) return { presets: [], defaults: false, rules: [], total: 0 }

  const definitions = normalized.config.settingFields
  const exactReference = (owner) => isToolPoolField(item.adapter, item.field, definitions)
    ? owner?.tools?.[item.adapter]?.poolItemIds?.[item.field] === poolItemID
    : owner?.[item.adapter]?.[item.field]?.poolItemId === poolItemID
  const presets = normalized.config.presets
    .filter((preset) => {
      if (isToolPoolField(item.adapter, item.field, definitions)) return exactReference(preset)
      const fields = item.adapter === 'codex' ? preset.codex : preset.git
      return fields?.[item.field]?.poolItemId === poolItemID
    })
    .map((preset) => ({ id: preset.id, name: preset.name }))
  const presetIDs = new Set(presets.map((preset) => preset.id))
  const defaults = exactReference(normalized.config.defaults) || (presetIDs.has(normalized.config.defaults.presetId) &&
    poolLayerDoesNotOverride(normalized.config.defaults, item, definitions))
  const rules = normalized.config.rules
    .filter((rule) => exactReference(rule) || (presetIDs.has(rule.presetId) && poolLayerDoesNotOverride(rule, item, definitions)))
    .map((rule) => ({ id: rule.id, name: rule.name, path: rule.path }))
  const targets = normalized.config.targets.filter((target) => exactReference(target) ||
    (presetIDs.has(target.presetId) && poolLayerDoesNotOverride(target, item, definitions)))
    .map((target) => ({ id: target.id, kind: target.kind, name: target.name, path: target.path }))
  const directReferences = [normalized.config.defaults, ...normalized.config.rules, ...normalized.config.targets].filter(exactReference).length
  return {
    presets, defaults, rules, targets, directReferences,
    total: presets.length + Number(defaults) + rules.length + targets.length,
  }
}

export function filterPoolEntries(document, filters = {}) {
  const normalized = normalizeEnvironmentDocument(document)
  const entries = [
    ...normalized.config.pool.items.map((item) => ({ ...item, status: 'active', identity: poolIdentity(item) })),
    ...normalized.config.pool.ignored.map((item) => ({ ...item, status: 'ignored', identity: poolIdentity(item) })),
  ]
  const search = String(filters.search || '').trim().toLowerCase()
  return entries.filter((entry) => {
    if (filters.scope === 'managed' && !settingFieldFor(normalized.config.settingFields, entry.adapter, entry.field)?.enabled) return false
    if (filters.status && filters.status !== 'all' && entry.status !== filters.status) return false
    if (filters.adapter && filters.adapter !== 'all' && entry.adapter !== filters.adapter) return false
    if (filters.field && filters.field !== 'all' && entry.field !== filters.field) return false
    const usage = entry.status === 'active' ? poolItemUsage(normalized, entry.id) : { total: 0 }
    if (filters.usage === 'used' && usage.total === 0) return false
    if (filters.usage === 'unused' && usage.total > 0) return false
    if (search) {
		const haystack = [entry.id, entry.name, entry.description, entry.source?.label, entry.adapter, entry.field, entry.value]
        .filter(Boolean).join(' ').toLowerCase()
      if (!haystack.includes(search)) return false
    }
    return true
  })
}

export function poolSelectionConflicts(items = []) {
  const groups = new Map()
  for (const item of items) {
    const field = valueFor(item, 'field', 'Field', '')
		const role = connectionFieldRole(valueFor(item, 'adapter', 'Adapter', ''), field)
		const groupField = ['apiKey', 'token'].includes(role) ? 'connection.auth' : role ? `connection.${role}` : field
    const key = `${valueFor(item, 'adapter', 'Adapter', '')}\u0000${groupField}`
    const group = groups.get(key) || []
    group.push(item)
    groups.set(key, group)
  }
  const conflicts = []
  for (const group of groups.values()) {
    if (group.length < 2) continue
    conflicts.push({
      adapter: valueFor(group[0], 'adapter', 'Adapter', ''),
      field: valueFor(group[0], 'field', 'Field', ''),
      itemIds: group.map((item) => valueFor(item, 'id', 'ID', '')),
    })
  }
  return conflicts
}

export function applyPoolItemsToPreset(preset = {}, items = [], confirmReplacements = false, definitions) {
  const next = {
    ...preset,
    git: { ...(preset.git || {}) },
    codex: { ...(preset.codex || {}) },
    ...(preset.tools ? { tools: JSON.parse(JSON.stringify(preset.tools)) } : {}),
  }
  const selectionConflicts = poolSelectionConflicts(items)
  const blockedIDs = new Set(selectionConflicts.flatMap((conflict) => conflict.itemIds))
  const conflicts = [...selectionConflicts]
  for (const item of items) {
    const adapter = valueFor(item, 'adapter', 'Adapter', '')
    const field = valueFor(item, 'field', 'Field', '')
    const id = valueFor(item, 'id', 'ID', '')
    if (!id || blockedIDs.has(id)) continue
    if (isToolPoolField(adapter, field, definitions)) {
      next.tools ||= {}
      const tool = next.tools[adapter] ||= { settings: {}, mcpServerIds: [] }
		const role = connectionFieldRole(adapter, field)
		const conflictingRoles = ['apiKey', 'token'].includes(role) ? new Set(['apiKey', 'token']) : new Set([role].filter(Boolean))
		const referencedFields = Object.keys(tool.poolItemIds || {}).filter((key) => role ? conflictingRoles.has(connectionFieldRole(adapter, key)) : key === field)
		const currentField = referencedFields[0] || field
		const currentID = tool.poolItemIds?.[currentField]
      const value = poolToolValue(field, valueFor(item, 'value', 'Value', ''), settingFieldFor(definitions, adapter, field))
		const manualFields = Object.keys(tool.settings || {}).filter((key) => role ? conflictingRoles.has(connectionFieldRole(adapter, key)) : key === field)
		const manualKey = manualFields[0] || field
		const replacesManual = !currentID && Object.hasOwn(tool.settings || {}, manualKey) &&
			tool.settings[manualKey] !== '' && (manualKey !== field || JSON.stringify(tool.settings[manualKey]) !== JSON.stringify(value))
      if (currentID && currentID !== id) {
        conflicts.push({ adapter, field, currentPoolItemId: currentID, nextPoolItemId: id })
        if (!confirmReplacements) continue
      } else if (replacesManual) {
			conflicts.push({ adapter, field, currentValue: tool.settings[manualKey], nextPoolItemId: id })
        if (!confirmReplacements) continue
      }
		if (role) {
			for (const key of Object.keys(tool.settings || {})) if (conflictingRoles.has(connectionFieldRole(adapter, key))) delete tool.settings[key]
			for (const key of Object.keys(tool.poolItemIds || {})) if (conflictingRoles.has(connectionFieldRole(adapter, key))) delete tool.poolItemIds[key]
		}
		tool.settings = { ...tool.settings, [field]: value }
      tool.poolItemIds = { ...tool.poolItemIds, [field]: id }
      continue
    }
    const fields = adapter === 'codex' ? next.codex : next.git
    const current = normalizeIntent(fields[field])
    if (current.mode === 'set' && current.poolItemId && current.poolItemId !== id) {
      conflicts.push({ adapter, field, currentPoolItemId: current.poolItemId, nextPoolItemId: id })
      if (!confirmReplacements) continue
    }
    fields[field] = { mode: 'set', poolItemId: id }
  }
  return { preset: next, conflicts }
}

export function poolItemsForField(document, adapter, field) {
  return normalizeEnvironmentDocument(document).config.pool.items
    .filter((item) => item.adapter === adapter && item.field === field)
}

export function repositoryStatus(repository = {}) {
  const adapters = valueFor(repository, 'adapters', 'Adapters', null)
  if (adapters && Object.keys(adapters).length) {
    const statuses = Object.values(adapters).flatMap((adapter) => [
      valueFor(adapter, 'status', 'Status', 'pending'),
      ...((valueFor(adapter, 'blockers', 'Blockers', []) || []).length ? ['blocked'] : []),
    ])
    const severity = ['failed', 'blocked', 'drifted', 'pending', 'consistent']
    return severity.find((status) => statuses.includes(status)) || 'pending'
  }
  if (repositoryBlockers(repository).length) return 'blocked'
  const status = valueFor(repository, 'status', 'Status', '')
  if (['pending', 'consistent', 'drifted', 'blocked', 'failed'].includes(status)) return status
  const apply = valueFor(repository, 'lastApplyResult', 'LastApplyResult', '')
  if (apply === 'failed') return 'failed'
  if (apply === 'blocked' || apply === 'stale') return 'blocked'
  if (apply === 'success' || apply === 'unchanged') return 'consistent'
  return 'pending'
}

export function repositoryBlockers(repository = {}) {
  const adapters = valueFor(repository, 'adapters', 'Adapters', null)
  if (adapters && Object.keys(adapters).length) {
    return Object.values(adapters).flatMap((adapter) => valueFor(adapter, 'blockers', 'Blockers', []) || [])
  }
  return valueFor(repository, 'blockers', 'Blockers', []) || []
}

export function environmentSummary(document, state = {}, plans = []) {
  const normalized = normalizeEnvironmentDocument(document)
  const repositories = valueFor(state, 'repositories', 'Repositories', []) || []
  return {
    rules: normalized.config.rules.length,
    repositories: repositories.length,
    pending: repositories.filter((repository) => repositoryStatus(repository) === 'pending').length,
    changes: (plans || []).flatMap((plan) => valueFor(plan, 'changes', 'Changes', []) || [])
      .filter((change) => !['unchanged', 'unmanaged'].includes(valueFor(change, 'operation', 'Operation', ''))).length,
    blockers: repositories.reduce((total, repository) => total + repositoryBlockers(repository).length, 0),
  }
}

export function environmentResourceSummary(document, plans = [], results = []) {
  const { config } = normalizeEnvironmentDocument(document)
  const applied = new Set(results.filter((result) => ['success', 'unchanged'].includes(valueFor(result, 'status', 'Status', '')))
    .map((result) => valueFor(result, 'targetId', 'TargetID', '')).filter(Boolean))
  return {
    settings: config.pool.items.length,
    skills: config.resources.skills.length,
    presets: config.presets.length,
    targets: config.targets.length,
    changes: planChangeCount(plans.filter((plan) => !applied.has(valueFor(valueFor(plan, 'target', 'Target', {}), 'id', 'ID', '')))),
  }
}

function repositoryID(repository) {
  return valueFor(repository, 'targetId', 'TargetID', '') || valueFor(repository, 'id', 'ID', '')
}

export function toggleRepositorySelection(selection, id, repositories) {
  const next = new Set(selection || [])
  const repository = (repositories || []).find((item) => repositoryID(item) === id || valueFor(item, 'id', 'ID', '') === id)
  if (!repository || repositoryStatus(repository) === 'blocked') return next
  const canonicalID = repositoryID(repository)
  if (next.has(canonicalID)) next.delete(canonicalID)
  else next.add(canonicalID)
  return next
}

export function selectableRepositoryIDs(repositories) {
  const ids = []
  const seen = new Set()
  for (const repository of repositories || []) {
    if (repositoryStatus(repository) === 'blocked') continue
    const id = repositoryID(repository)
    if (!id || seen.has(id)) continue
    seen.add(id)
    ids.push(id)
  }
  return ids
}

export function fieldRows(fields = {}) {
  return environmentGitKeys.map((key) => ({
    key,
    intent: normalizeIntent(fields[key]),
  }))
}

export function codexFieldRows(fields = {}) {
  return environmentCodexKeys.map((key) => ({
    key,
    ...codexFieldMetadata[key],
    options: codexFieldMetadata[key].options || [],
    suggestions: codexFieldMetadata[key].suggestions || [],
    intent: normalizeIntent(fields[key]),
  }))
}

function addCodexModelSuggestion(suggestions, seen, intent) {
  const normalized = normalizeIntent(intent)
  const value = normalized.mode === 'set' ? normalized.value.trim() : ''
  if (!value || seen.has(value)) return
  seen.add(value)
  suggestions.push(value)
}

export function codexModelSuggestions(document, plans = []) {
  const normalized = normalizeEnvironmentDocument(document)
  const suggestions = []
  const seen = new Set()
  const poolItems = new Map(normalized.config.pool.items.map((item) => [item.id, item]))
  addCodexModelSuggestion(suggestions, seen, normalized.config.defaults.codex.model)
  for (const preset of normalized.config.presets) {
    const intent = normalizeIntent(preset.codex.model)
    const item = poolItems.get(intent.poolItemId)
    addCodexModelSuggestion(suggestions, seen, item ? { mode: 'set', value: item.value } : intent)
  }
  for (const rule of normalized.config.rules) addCodexModelSuggestion(suggestions, seen, rule.codex.model)
  for (const plan of (plans || []).flatMap((plan) => valueFor(plan, 'settingPlans', 'SettingPlans', null) || [plan])) {
    const adapter = valueFor(plan, 'adapter', 'Adapter', '')
    if (adapter && adapter !== 'codex') continue
    const desired = valueFor(plan, 'desired', 'Desired', {}) || {}
    addCodexModelSuggestion(suggestions, seen, desired.model)
    const snapshot = valueFor(plan, 'snapshot', 'Snapshot', {}) || {}
    const values = valueFor(snapshot, 'values', 'Values', {}) || {}
    for (const origin of values.model || []) {
      addCodexModelSuggestion(suggestions, seen, { mode: 'set', value: valueFor(origin, 'value', 'Value', '') })
    }
  }
  return suggestions
}

function effectiveIntent(field) {
  return valueFor(field, 'intent', 'Intent', field) || {}
}

export function dangerousCodexCombination(fields = {}) {
  const sandbox = normalizeIntent(effectiveIntent(fields.sandbox_mode))
  const approval = normalizeIntent(effectiveIntent(fields.approval_policy))
  return sandbox.mode === 'set' && sandbox.value === 'danger-full-access' &&
    approval.mode === 'set' && approval.value === 'never'
}

export function mergeCodexFields(...layers) {
  const result = {}
  for (const layer of layers) {
    for (const key of environmentCodexKeys) {
      if (!layer?.[key]) continue
      const intent = normalizeIntent(layer[key])
      if (intent.mode === 'inherit') continue
      result[key] = intent
    }
  }
  return result
}

// Preview the layers inherited by a Defaults/Directory Rule draft without materializing overrides.
export function ruleInheritedFields(document, draft = {}, isDefaults = false) {
  const { config } = normalizeEnvironmentDocument(document)
  const result = { git: {}, codex: {} }
  const items = new Map(config.pool.items.map((item) => [item.id, item]))
  const add = (fields, source, preset = false) => {
    for (const adapter of ['git', 'codex']) {
      for (const [key, raw] of Object.entries(fields?.[adapter] || {})) {
        let intent = normalizeIntent(raw)
        if (intent.mode === 'inherit') continue
        if (preset && intent.mode === 'set' && intent.poolItemId) {
          const item = items.get(intent.poolItemId)
          if (!item || item.adapter !== adapter || item.field !== key) continue
          intent = { mode: 'set', value: item.value }
        }
        result[adapter][key] = { intent, source }
      }
    }
  }
  const addPreset = (id) => {
    const preset = config.presets.find((item) => item.id === id)
    if (preset) add(preset, { kind: 'preset', id: preset.id, name: preset.name }, true)
  }
  if (!isDefaults && !['target_user', 'target_system'].includes(draft.id)) {
    addPreset(config.defaults.presetId)
    add(config.defaults, { kind: 'defaults', id: 'defaults' })
  }
  addPreset(draft.presetId)
  return result
}

export function editFieldMode(fields = {}, key, mode) {
  const next = { ...fields }
  next[key] = mode === 'set'
    ? { mode: 'set', value: fields[key]?.value || '' }
    : { mode }
  return next
}

export function editFieldValue(fields = {}, key, value) {
  return { ...fields, [key]: { mode: 'set', value } }
}

export function presetUsage(document, state = {}, presetID) {
  const normalized = normalizeEnvironmentDocument(document)
  const rules = normalized.config.rules.filter((rule) => rule.presetId === presetID).map((rule) => rule.id)
  const repositories = (valueFor(state, 'repositories', 'Repositories', []) || [])
    .filter((repository) => (valueFor(repository, 'winningSourceIds', 'WinningSourceIDs', []) || []).includes(presetID))
    .map((repository) => valueFor(repository, 'id', 'ID', ''))
    .filter(Boolean)
  const defaults = normalized.config.defaults.presetId === presetID
  return { defaults, rules, repositories, total: Number(defaults) + rules.length + repositories.length }
}

function validateFields(fields, errors, definitions, adapter) {
  for (const [key, intent] of Object.entries(fields || {})) {
    if (intent?.mode !== 'set') continue
    if (settingFieldFor(definitions, adapter, key)?.custom) {
      if (!validToolPoolValue({ adapter, field: key, value: intent.value }, definitions)) errors[key] = 'A valid typed value is required'
    } else if (!String(intent.value || '').trim()) errors[key] = 'A value is required'
  }
}

function validateCodexFields(fields, errors) {
  validateFields(fields, errors)
  for (const [key, intent] of Object.entries(fields || {})) {
    if (intent?.mode !== 'set') continue
    const options = codexFieldMetadata[key]?.options
    if (options && !options.some((option) => option.value === intent.value)) {
      errors[key] = 'Select a supported value'
    }
  }
}

function validatePresetFields(fields, errors) {
  for (const [key, intent] of Object.entries(fields || {})) {
    if (intent?.mode !== 'set') continue
    if (!String(intent.poolItemId || '').trim() || String(intent.value || '').trim()) {
      errors[key] = 'A pool item is required'
    }
  }
}

export function validatePresetDraft(draft = {}, skills) {
  const errors = {}
  if (!String(draft.name || '').trim()) errors.name = 'Name is required'
  validatePresetFields(draft.git, errors)
  validatePresetFields(draft.codex, errors)
  if (skills && (draft.skillIds || []).some((id) => !skills.some((skill) => skill.id === id))) {
    errors.skillIds = 'A selected Skill is unavailable'
  }
  return { valid: Object.keys(errors).length === 0, errors }
}

export function validateDefaultsDraft(draft = {}, definitions) {
  const errors = {}
  validateFields(draft.git, errors, definitions, 'git')
  validateCodexFields(draft.codex, errors)
  return { valid: Object.keys(errors).length === 0, errors }
}

export function validateRuleDraft(draft = {}, definitions) {
  const errors = {}
  if (!String(draft.name || '').trim()) errors.name = 'Name is required'
  if (!String(draft.path || '').trim()) errors.path = 'Directory is required'
  validateFields(draft.git, errors, definitions, 'git')
  validateCodexFields(draft.codex, errors)
  return { valid: Object.keys(errors).length === 0, errors }
}

export function isEnvironmentStaleError(error) {
  const code = error?.code ?? error?.Code ?? error?.error?.code ?? error?.error?.Code
  return code === 'environment_stale' || String(error?.message || error || '').includes('environment_stale') || String(error?.message || error || '').includes('configuration changed')
}

export function filterEnvironmentRepositories(repositories, filters = {}) {
  const search = String(filters.search || '').toLowerCase()
  return (repositories || []).filter((repository) => {
    if (filters.status && filters.status !== 'all' && repositoryStatus(repository) !== filters.status) return false
    const aliases = valueFor(repository, 'aliases', 'Aliases', []) || []
    if (filters.ruleId && !aliases.some((alias) => (valueFor(alias, 'ruleIds', 'RuleIDs', []) || []).includes(filters.ruleId))) return false
    if (search) {
      const haystack = [valueFor(repository, 'id', 'ID', ''), valueFor(repository, 'targetId', 'TargetID', ''), ...aliases.map((alias) => valueFor(alias, 'path', 'Path', ''))].join(' ').toLowerCase()
      if (!haystack.includes(search)) return false
    }
    return true
  })
}

export function selectAllRepositories(repositories) {
  return new Set(selectableRepositoryIDs(repositories))
}

export function dedupedTargetCount(repositories) {
  return new Set((repositories || []).map(repositoryID).filter(Boolean)).size
}

export function planChangeCount(plans) {
  return (plans || []).reduce((count, plan) => {
    if (Object.hasOwn(plan, 'settingPlans') || Object.hasOwn(plan, 'SettingPlans')) return count + targetPlanSummary(plan).total
    return count + (valueFor(plan, 'changes', 'Changes', []) || [])
      .filter((change) => !['unchanged', 'unmanaged'].includes(valueFor(change, 'operation', 'Operation', ''))).length
  }, 0)
}

export function adapterChangeCounts(plans) {
  const counts = {}
  for (const plan of (plans || []).flatMap((plan) => valueFor(plan, 'settingPlans', 'SettingPlans', null) || [plan])) {
    const adapter = valueFor(plan, 'adapter', 'Adapter', 'unknown')
    counts[adapter] = (counts[adapter] || 0) + planChangeCount([plan])
  }
  return counts
}

export function plansHaveIssueCode(plans, code) {
  return (plans || []).some((plan) => [
    ...(valueFor(plan, 'warnings', 'Warnings', []) || []),
    ...(valueFor(plan, 'blockers', 'Blockers', []) || []),
  ].some((issue) => valueFor(issue, 'code', 'Code', '') === code))
}

export function summarizeApplyResults(results) {
  const summary = { success: 0, unchanged: 0, stale: 0, blocked: 0, failed: 0, total: (results || []).length }
  for (const result of results || []) {
    const status = valueFor(result, 'status', 'Status', '')
    if (Object.hasOwn(summary, status)) summary[status] += 1
  }
  return summary
}

export function stalePlanTargetIDs(results) {
  return (results || [])
    .filter((result) => valueFor(result, 'status', 'Status', '') === 'stale')
    .map((result) => valueFor(valueFor(result, 'target', 'Target', {}), 'id', 'ID', ''))
    .filter(Boolean)
}

export function sharedTargetConflict(plan) {
  const blocker = (valueFor(plan, 'blockers', 'Blockers', []) || []).find((issue) => valueFor(issue, 'code', 'Code', '') === 'shared_target_conflict')
  if (!blocker) return null
  return {
    target: valueFor(blocker, 'detail', 'Detail', ''),
    paths: (valueFor(plan, 'aliases', 'Aliases', []) || []).map((alias) => valueFor(alias, 'path', 'Path', '')).filter(Boolean),
  }
}

export function normalizeTargetView(value = {}) {
  const target = normalizeTarget(valueFor(value, 'target', 'Target', value))
  const capabilities = valueFor(value, 'capabilities', 'Capabilities', {}) || {}
  const source = valueFor(value, 'effectiveSource', 'EffectiveSource', {}) || {}
  const rawLocations = valueFor(value, 'locations', 'Locations', []) || []
  const locations = rawLocations.map((location) => ({
    path: valueFor(location, 'path', 'Path', ''),
    role: valueFor(location, 'role', 'Role', ''),
    ...(valueFor(location, 'provider', 'Provider', '') ? { provider: valueFor(location, 'provider', 'Provider', '') } : {}),
  })).filter((location) => location.path)
  if (!locations.length && target.path) locations.push({ path: target.path, role: 'primary' })
  let effectivePresetId = valueFor(value, 'effectivePresetId', 'EffectivePresetID', '')
  let effectiveSource = {
    kind: valueFor(source, 'kind', 'Kind', ''),
    id: valueFor(source, 'id', 'ID', ''),
    name: valueFor(source, 'name', 'Name', ''),
  }
  if (target.presetId) {
    effectivePresetId = target.presetId
    effectiveSource = { kind: 'target', id: target.id, name: '' }
  } else if (target.kind !== 'directory' || !effectivePresetId) {
    effectivePresetId = ''
    effectiveSource = { kind: '', id: '', name: '' }
  }
  return {
    target,
    capabilities: {
      git: Boolean(valueFor(capabilities, 'git', 'Git', false)),
      codex: Boolean(valueFor(capabilities, 'codex', 'Codex', false)),
      skills: Boolean(valueFor(capabilities, 'skills', 'Skills', false)),
      available: Boolean(valueFor(capabilities, 'available', 'Available', false)),
    },
    locations, effectivePresetId, effectiveSource,
  }
}

export function normalizeRuleScope(value = {}) {
  const capabilities = (valueFor(value, 'capabilities', 'Capabilities', []) || []).map((capability) => ({
    resourceKind: valueFor(capability, 'resourceKind', 'ResourceKind', ''),
    inspect: Boolean(valueFor(capability, 'inspect', 'Inspect', false)),
    reclaim: Boolean(valueFor(capability, 'reclaim', 'Reclaim', false)),
    publish: Boolean(valueFor(capability, 'publish', 'Publish', false)),
    reason: valueFor(capability, 'reason', 'Reason', ''),
  }))
  return {
    id: valueFor(value, 'id', 'ID', ''),
    kind: valueFor(value, 'kind', 'Kind', ''),
    name: valueFor(value, 'name', 'Name', ''),
    path: valueFor(value, 'path', 'Path', ''),
    recursive: Boolean(valueFor(value, 'recursive', 'Recursive', false)),
    protected: Boolean(valueFor(value, 'protected', 'Protected', false)),
    authorizationRequired: Boolean(valueFor(value, 'authorizationRequired', 'AuthorizationRequired', false)),
    locations: (valueFor(value, 'locations', 'Locations', []) || []).map((location) => ({
      path: valueFor(location, 'path', 'Path', ''),
      provider: valueFor(location, 'provider', 'Provider', ''),
      role: valueFor(location, 'role', 'Role', ''),
    })),
    targets: (valueFor(value, 'targets', 'Targets', []) || []).map((target) => ({
      id: valueFor(target, 'id', 'ID', ''),
      kind: valueFor(target, 'kind', 'Kind', ''),
      path: valueFor(target, 'path', 'Path', ''),
      name: valueFor(target, 'name', 'Name', ''),
      available: Boolean(valueFor(target, 'available', 'Available', false)),
    })),
    capabilities,
  }
}

export function normalizeRuleOperationPreview(value = {}) {
  const scope = normalizeRuleScope(valueFor(value, 'scope', 'Scope', {}))
  const targets = (valueFor(value, 'targets', 'Targets', []) || []).map((target) => ({
    targetId: valueFor(target, 'targetId', 'TargetID', ''),
    path: valueFor(target, 'path', 'Path', ''),
    authorizationRequired: Boolean(valueFor(target, 'authorizationRequired', 'AuthorizationRequired', false)),
    resources: (valueFor(target, 'resources', 'Resources', []) || []).map((resource) => ({
      resourceKind: valueFor(resource, 'resourceKind', 'ResourceKind', ''),
      supported: Boolean(valueFor(resource, 'supported', 'Supported', false)),
      reason: valueFor(resource, 'reason', 'Reason', ''),
      currentCount: Number(valueFor(resource, 'currentCount', 'CurrentCount', 0)) || 0,
      changeCount: Number(valueFor(resource, 'changeCount', 'ChangeCount', 0)) || 0,
      items: [...(valueFor(resource, 'items', 'Items', []) || [])],
      warnings: [...(valueFor(resource, 'warnings', 'Warnings', []) || [])],
      blockers: [...(valueFor(resource, 'blockers', 'Blockers', []) || [])],
    })),
    warnings: [...(valueFor(target, 'warnings', 'Warnings', []) || [])],
    blockers: [...(valueFor(target, 'blockers', 'Blockers', []) || [])],
  }))
  return {
    revision: valueFor(value, 'revision', 'Revision', ''),
    operation: valueFor(value, 'operation', 'Operation', ''),
    scope,
    targets,
    warnings: [...(valueFor(value, 'warnings', 'Warnings', []) || [])],
    blockers: [...(valueFor(value, 'blockers', 'Blockers', []) || [])],
    fingerprint: valueFor(value, 'fingerprint', 'Fingerprint', ''),
    executable: Boolean(valueFor(value, 'executable', 'Executable', false)),
  }
}

export function ruleOperationPreviewSummary(value = {}) {
  const plan = normalizeRuleOperationPreview(value)
  const resources = plan.targets.flatMap((target) => target.resources)
  return {
    targets: plan.targets.length,
    resources: resources.filter((resource) => resource.supported && (resource.currentCount > 0 || resource.changeCount > 0)).length,
    changes: resources.reduce((sum, resource) => sum + resource.changeCount, 0),
    blockers: plan.blockers.length + plan.targets.reduce((sum, target) => sum + target.blockers.length + target.resources.reduce((inner, resource) => inner + resource.blockers.length, 0), 0),
    authorizationRequired: plan.targets.some((target) => target.authorizationRequired),
  }
}

export function targetPlanSummary(plan) {
  const settings = valueFor(plan, 'settingPlans', 'SettingPlans', []) || []
  const skills = valueFor(plan, 'skills', 'Skills', {}) || {}
  const settingCount = planChangeCount(settings)
  const skillCount = (valueFor(skills, 'changes', 'Changes', []) || [])
    .filter((change) => !['unchanged', 'unmanaged'].includes(valueFor(change, 'operation', 'Operation', ''))).length
  const issues = [
    ...(valueFor(plan, 'blockers', 'Blockers', []) || []),
    ...settings.flatMap((setting) => valueFor(setting, 'blockers', 'Blockers', []) || []),
    ...(valueFor(skills, 'blockers', 'Blockers', []) || []),
  ]
  const seen = new Set()
  const blockers = issues.filter((issue) => {
    const key = JSON.stringify(issue)
    if (seen.has(key)) return false
    seen.add(key); return true
  })
  return { settings: settingCount, skills: skillCount, total: settingCount + skillCount, blockers,
    authorizationRequired: Boolean(valueFor(plan, 'authorizationRequired', 'AuthorizationRequired', false)) }
}

export function canApplyTarget(plan) {
  return Boolean(plan) && targetPlanSummary(plan).blockers.length === 0
}

export function targetStatus(target, plan, result) {
  const status = valueFor(result, 'status', 'Status', '')
  if (status === 'failed') return 'failed'
  if (!normalizeTargetView(target).capabilities.available || (plan && !canApplyTarget(plan))) return 'blocked'
  if (['blocked', 'stale', 'rolled_back'].includes(status)) return status
  if (['success', 'unchanged'].includes(status)) return 'consistent'
  if (!plan) return 'pending'
  return targetPlanSummary(plan).total > 0 ? 'drifted' : 'consistent'
}

export function repositoryTargetStatus(view, inspection) {
  const row = normalizeTargetView(view)
  if (!row.capabilities.available) return 'unavailable'
  if (!inspection) return 'uninspected'
  if ((valueFor(inspection, 'issues', 'Issues', []) || []).some((issue) => valueFor(issue, 'blocking', 'Blocking', false))) return 'invalid'
  return 'ready'
}

export function ruleNavigationEntries(document, targets = []) {
  const config = normalizeEnvironmentDocument(document).config
  const builtin = (kind) => ({ id: `target_${kind}`, kind, protected: true, labelKey: `environments.rules.${kind}Native`, path: '' })
  const defaults = config.defaults
  const hasLegacyDefaults = defaults.presetId || ['git', 'codex'].some((adapter) => Object.values(defaults[adapter]).some((intent) => intent.mode !== 'inherit'))
  return [builtin('user'), builtin('system'), ...(hasLegacyDefaults ? [{ id: 'defaults', kind: 'defaults', protected: true, labelKey: 'environments.rules.legacyDefaults', path: '' }] : []), ...config.rules.map((rule) => ({ ...rule, kind: 'directory', protected: false }))]
}

export function currentTargetSkillGroups(inspection = {}) {
  const groups = new Map()
  for (const item of valueFor(inspection, 'skills', 'Skills', []) || []) {
    const rawScope = valueFor(item, 'scope', 'Scope', '')
    const scope = ['project', 'user', 'system', 'builtin'].includes(rawScope) ? rawScope : 'unknown'
    const skill = { name: valueFor(item, 'name', 'Name', ''), description: valueFor(item, 'description', 'Description', ''), path: valueFor(item, 'path', 'Path', '') }
    const packageId = valueFor(item, 'packageId', 'PackageID', '')
    if (packageId) skill.packageId = packageId
    if (!groups.has(scope)) groups.set(scope, [])
    groups.get(scope).push(skill)
  }
  const packageMetadata = (valueFor(inspection, 'skillPackages', 'SkillPackages', []) || []).map(normalizeSkillPackage)
  return ['project', 'user', 'system', 'builtin', 'unknown'].filter((scope) => groups.has(scope)).map((scope) => {
    const skills = groups.get(scope).sort((a, b) => a.name.localeCompare(b.name) || a.path.localeCompare(b.path))
    const packages = packageMetadata.map((pkg) => ({ ...pkg, skills: skills.filter((skill) => skill.packageId === pkg.id) })).filter((pkg) => pkg.skills.length)
    const packaged = new Set(packages.flatMap((pkg) => pkg.skills.map((skill) => skill.path)))
    return { scope, skills, packages, ungrouped: skills.filter((skill) => !packaged.has(skill.path)) }
  })
}

export function currentTargetConfiguration(inspection = {}, definitions) {
  return (valueFor(inspection, 'settings', 'Settings', []) || []).map((snapshot) => {
    const target = valueFor(snapshot, 'target', 'Target', {})
    return {
      adapter: valueFor(target, 'adapter', 'Adapter', ''), path: valueFor(target, 'configPath', 'ConfigPath', ''),
      fields: Object.entries(valueFor(snapshot, 'values', 'Values', {}) || {}).filter(([key, values]) => values?.length && settingFieldFor(definitions, valueFor(target, 'adapter', 'Adapter', ''), key)).map(([key, values]) => {
        const current = values.at(-1)
        return { key, value: valueFor(current, 'value', 'Value', ''), origin: valueFor(current, 'origin', 'Origin', '') }
      }),
    }
  })
}

export function nativeRuleFieldObservations(inspection, systemInspection, definitions) {
  const local = currentTargetConfiguration(inspection || {}, definitions)
  const system = currentTargetConfiguration(systemInspection || {}, definitions)
  const readable = (source, setting) => setting && !(valueFor(source || {}, 'issues', 'Issues', []) || []).some(issue => valueFor(issue, 'blocking', 'Blocking', false))
  return Object.fromEntries([['git', environmentGitKeys], ['codex', environmentCodexKeys]].map(([adapter, keys]) => {
    const own = local.find(setting => setting.adapter === adapter)
    const fallback = system.find(setting => setting.adapter === adapter)
    return [adapter, Object.fromEntries([...new Set([...keys, ...(own?.fields || []).map(field => field.key), ...(fallback?.fields || []).map(field => field.key)])].map(key => {
      const current = own?.fields.find(field => field.key === key)
      const inherited = readable(inspection, own) && readable(systemInspection, fallback) && fallback.fields.find(field => field.key === key)
      if (current || inherited) {
        const field = current || inherited
        return [key, { status: 'set', value: field.value, origin: field.origin, scope: current ? 'local' : 'system' }]
      }
      const complete = readable(inspection, own) && (systemInspection === undefined || readable(systemInspection, fallback))
      return [key, { status: complete ? 'unset' : 'unknown' }]
    }))]
  }))
}

export function ruleTargetViews(document, targets = [], ruleId) {
  const config = normalizeEnvironmentDocument(document).config
  const rule = config.rules.find((item) => item.id === ruleId)
  const clean = (path) => String(path || '').replaceAll('\\', '/').replace(/\/$/, '')
  return targets.map(normalizeTargetView).filter((view) => {
    if (ruleId === 'target_user') return view.target.kind === 'user'
    if (ruleId === 'target_system') return view.target.kind === 'system'
    if (view.target.id === ruleId && view.target.kind !== 'directory') return true
    if (view.target.kind !== 'directory') return false
    if (ruleId === 'defaults') return true
    return rule && (clean(view.target.path) === clean(rule.path) || rule.recursive && clean(view.target.path).startsWith(`${clean(rule.path)}/`))
  })
}

export function ruleApplicationHistory(state = {}, ruleId) {
  const history = valueFor(state, 'targetHistory', 'TargetHistory', {}) || {}
  return (valueFor(state, 'applicationBatches', 'ApplicationBatches', []) || [])
    .filter((batch) => valueFor(valueFor(batch, 'source', 'Source', {}), 'id', 'ID', '') === ruleId)
    .map((batch) => ({
      id: valueFor(batch, 'id', 'ID', ''), createdAt: valueFor(batch, 'createdAt', 'CreatedAt', ''),
      source: { kind: valueFor(valueFor(batch, 'source', 'Source', {}), 'kind', 'Kind', ''), id: valueFor(valueFor(batch, 'source', 'Source', {}), 'id', 'ID', ''), name: valueFor(valueFor(batch, 'source', 'Source', {}), 'name', 'Name', '') },
      targets: (valueFor(batch, 'targets', 'Targets', []) || []).map((target) => {
        const targetId = valueFor(target, 'targetId', 'TargetID', '')
        const applyId = valueFor(target, 'applyId', 'ApplyID', '')
        const planId = valueFor(target, 'planId', 'PlanID', '')
        const records = history[targetId] || []
        const result = records.find((item) => applyId ? valueFor(item, 'applyId', 'ApplyID', '') === applyId : planId && valueFor(item, 'planId', 'PlanID', '') === planId) || valueFor(target, 'result', 'Result', null)
        const resultId = result && valueFor(result, 'applyId', 'ApplyID', '')
        return { targetId, path: valueFor(target, 'path', 'Path', ''), presetName: valueFor(target, 'presetName', 'PresetName', ''),
          status: valueFor(result, 'status', 'Status', 'pending'),
          history: result ? [result, ...records.filter((item) => resultId && valueFor(item, 'rollbackOf', 'RollbackOf', '') === resultId)] : [] }
      }),
    })).sort((a, b) => b.createdAt.localeCompare(a.createdAt))
}

export function mergeTargetHistory(history = [], result) {
  const records = new Map()
  for (const record of [...(history || []), ...(Array.isArray(result) ? result : result ? [result] : [])]) {
    const id = valueFor(record, 'applyId', 'ApplyID', '')
    if (id) records.set(id, record)
  }
  return [...records.values()].sort((a, b) => {
    const date = String(valueFor(b, 'createdAt', 'CreatedAt', '')).localeCompare(String(valueFor(a, 'createdAt', 'CreatedAt', '')))
    return date || String(valueFor(a, 'applyId', 'ApplyID', '')).localeCompare(String(valueFor(b, 'applyId', 'ApplyID', '')))
  })
}

export function canRollbackTarget(record, history = []) {
  const id = valueFor(record, 'applyId', 'ApplyID', '')
  if (!id || !valueFor(record, 'archive', 'Archive', '')) return false
  const status = valueFor(record, 'status', 'Status', '')
  const recoverable = status === 'failed' && !valueFor(record, 'rolledBack', 'RolledBack', false)
    && (valueFor(record, 'providerResults', 'ProviderResults', []) || []).some((provider) => valueFor(provider, 'publicationStarted', 'PublicationStarted', false) === true)
  return (status === 'success' || recoverable) && !history.some((item) => valueFor(item, 'rollbackOf', 'RollbackOf', '') === id && valueFor(item, 'status', 'Status', '') === 'rolled_back')
}

const environmentIssueKeys = Object.freeze({
  resource_not_found: 'environments.issues.resource_not_found',
  skill_not_found: 'environments.issues.skill_not_found',
  skill_in_use: 'environments.issues.skill_in_use',
  duplicate_skill: 'environments.issues.duplicate_skill',
  skill_name_conflict: 'environments.issues.skill_name_conflict',
  invalid_skill: 'environments.issues.invalid_skill',
  skill_link_unsafe: 'environments.issues.skill_link_unsafe',
  skill_artifact_unavailable: 'environments.issues.skill_artifact_unavailable',
  skill_archive_failed: 'environments.issues.skill_archive_failed',
  invalid_environment: 'environments.issues.invalid_environment',
  target_not_found: 'environments.issues.target_not_found',
  duplicate_target: 'environments.issues.duplicate_target',
  target_unavailable: 'environments.issues.target_unavailable',
  unsupported_environment_version: 'environments.issues.unsupported_environment_version',
  duplicate_rule_path: 'environments.issues.duplicate_rule_path',
  preset_not_found: 'environments.issues.preset_not_found',
  environment_stale: 'environments.issues.environment_stale',
  lock_timeout: 'environments.issues.lock_timeout',
  external_local_origin: 'environments.issues.external_local_origin',
  shared_target_conflict: 'environments.issues.shared_target_conflict',
  scan_warning: 'environments.issues.scan_warning',
  git_unavailable: 'environments.issues.git_unavailable',
  invalid_repository: 'environments.issues.invalid_repository',
  invalid_git_config: 'environments.issues.invalid_git_config',
  invalid_codex_config: 'environments.issues.invalid_codex_config',
  unsafe_codex_config_path: 'environments.issues.unsafe_codex_config_path',
  dangerous_codex_permissions: 'environments.issues.dangerous_codex_permissions',
  codex_unavailable: 'environments.issues.codex_unavailable',
  stale_plan: 'environments.issues.stale_plan',
  apply_failed: 'environments.issues.apply_failed',
  signing_key_unavailable: 'environments.issues.signing_key_unavailable',
  signing_program_unavailable: 'environments.issues.signing_program_unavailable',
  preset_in_use: 'environments.issues.preset_in_use',
  rule_not_found: 'environments.issues.rule_not_found',
  pool_item_not_found: 'environments.issues.pool_item_not_found',
  pool_item_in_use: 'environments.issues.pool_item_in_use',
  duplicate_pool_item: 'environments.issues.duplicate_pool_item',
  pool_reference_mismatch: 'environments.issues.pool_reference_mismatch',
  ignored_pool_item_not_found: 'environments.issues.ignored_pool_item_not_found',
  authorization_required: 'environments.issues.authorization_required',
  authorization_denied: 'environments.issues.authorization_denied',
})

export function environmentIssueMessage(issue, t) {
  const code = valueFor(issue, 'code', 'Code', '')
  return Object.hasOwn(environmentIssueKeys, code) ? t(environmentIssueKeys[code]) : valueFor(issue, 'message', 'Message', '')
}
export { buildRepositoryTree, flattenRepositoryTree, readRepositoryView, writeRepositoryView } from './repositoryTree.js'
