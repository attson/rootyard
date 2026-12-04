import { settingFieldFor } from '../../../../../frontend/src/settingFields.js'

// Browser-only parity for the documented local-text-v1 heuristic. This module
// receives synthetic data/readers only and has no filesystem or network access.
export function estimateDemoText(text) {
  let units = 0
  for (const rune of text) {
    const point = rune.codePointAt(0)
    units += point < 128 ? 1 : /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]/u.test(rune) ? 6 : new TextEncoder().encode(rune).length * 2
  }
  return Math.ceil(units / 4)
}

function sortedJSON(value) {
  const canonical = (item) => Array.isArray(item) ? item.map(canonical) : item && typeof item === 'object' ? Object.fromEntries(Object.keys(item).sort().map(key => [key, canonical(item[key])])) : item
  return JSON.stringify(canonical(value)).replace(/[<>&\u2028\u2029]/g, char => `\\u${char.charCodeAt(0).toString(16).padStart(4, '0')}`)
}

function resolvedTool(cfg, adapter, config) {
  const settings = { ...config.settings }
  for (const [key, id] of Object.entries(config.poolItemIds || {})) {
    if (key.startsWith('connection.')) continue
    const item = cfg.resources.settings.find(item => item.id === id && item.field === key && item.adapter === adapter)
    if (!item) throw new Error('pool_reference_mismatch')
    const field = settingFieldFor(cfg.settingFields, adapter, key)
    settings[key] = field?.type === 'string' ? item.value : JSON.parse(item.value)
  }
  return { ...config, settings }
}

function safeSettings(cfg, adapter, settings) {
  return Object.fromEntries(Object.entries(settings || {}).filter(([key]) => key !== 'env' && !key.startsWith('env.') && key !== 'connection' && !key.startsWith('connection.') && !settingFieldFor(cfg.settingFields, adapter, key)?.sensitive))
}

function safeServer(server) {
  const result = { transport: server.transport }
  if (server.description) result.description = server.description
  if (server.transport === 'stdio') { result.command = server.command; if (server.args?.length) result.args = server.args }
  else {
    try { const url = new URL(server.url); url.username = ''; url.password = ''; url.search = ''; url.hash = ''; result.url = url.toString() } catch { result.url = '' }
  }
  return result
}

async function skillEstimate(skill, read, budget) {
  const result = { skillId: skill.id, name: skill.name, contentHash: skill.contentHash, entryTokens: estimateDemoText(`${skill.name}\n${skill.description || ''}`), bodyTokens: 0, additionalTokens: 0, textFiles: 0, skippedFiles: 0, complete: true }
  let bytes = 0
  for (const path of skill.files || []) {
    try {
      const text = await read(skill, path)
      const size = new TextEncoder().encode(text).length
      bytes += size; budget.bytes += size
      if (bytes > 32 * 1024 * 1024 || budget.bytes > 64 * 1024 * 1024) throw new Error('limit')
      if (/[\0-\x08\x0b\x0e-\x1f\ufffd]/.test(text)) { result.skippedFiles++; continue }
      result.textFiles++
      if (path === 'SKILL.md') result.bodyTokens = estimateDemoText(text.replace(/^---\r?\n[\s\S]*?\r?\n---(?:\r?\n|$)/, ''))
      else result.additionalTokens += estimateDemoText(text)
    } catch { result.complete = false; result.error = 'artifact_unavailable' }
  }
  return result
}

export async function estimateDemoTokens(document, request = {}, read) {
  if (request.scope) throw new Error('invalid_estimate_scope')
  if (request.revision && request.revision !== document.revision) throw new Error('environment_stale')
  const cfg = document.config
  const result = { revision: document.revision, method: 'local-text-v1', skills: [] }
  const ids = new Set(request.skillIds || (!request.targetId ? cfg.resources.skills.map(skill => skill.id) : []))
  let target, preset, tools = {}, codex = {}
  if (request.targetId) {
    target = cfg.targets.find(target => target.id === request.targetId)
    if (!target) throw new Error('target_not_found')
    const matching = (cfg.rules || []).filter(rule => rule.path === target.path || rule.recursive && target.path.startsWith(`${rule.path}/`)).sort((a, b) => a.path.length - b.path.length || a.path.localeCompare(b.path))
    const presetId = target.presetId || (target.kind === 'directory' ? matching.filter(rule => rule.presetId).at(-1)?.presetId : '') || ''
    preset = cfg.presets.find(preset => preset.id === presetId)
    if (presetId && !preset) throw new Error('preset_not_found')
    const apply = layer => {
      const selected = cfg.presets.find(preset => preset.id === layer.presetId)
      tools = { ...tools, ...selected?.tools, ...layer.tools }
      for (const source of [selected?.codex, layer.codex]) for (const [key, intent] of Object.entries(source || {})) if (intent.mode !== 'inherit') codex[key] = intent
    }
    if (target.presetId) apply(target.kind === 'directory' ? { ...target, codex: {} } : target)
    else if (target.kind === 'directory') { apply(cfg.defaults || {}); matching.forEach(apply); tools = { ...tools, ...target.tools } }
    else apply(target)
    for (const id of preset?.skillIds || []) ids.add(id)
    result.target = { targetId: target.id, presetId, managed: Boolean(presetId || Object.keys(tools).length || Object.keys(codex).length), skillCount: new Set(preset?.skillIds || []).size, entryTokens: 0, bodyTokens: 0, additionalTokens: 0, configTokens: 0, complete: true, clients: [], warnings: [] }
  }
  if (ids.size > 256) throw new Error('estimate_limit')
  const budget = { bytes: 0 }
  for (const id of ids) {
    const skill = cfg.resources.skills.find(skill => skill.id === id)
    if (!skill) throw new Error('resource_not_found')
    result.skills.push(await skillEstimate(skill, read, budget))
  }
  if (target) {
    const selected = new Set(preset?.skillIds || [])
    for (const skill of result.skills.filter(skill => selected.has(skill.skillId))) {
      for (const key of ['entryTokens', 'bodyTokens', 'additionalTokens']) result.target[key] += skill[key]
      result.target.complete &&= skill.complete
    }
    for (const adapter of ['codex', 'claude', 'antigravity']) {
      const config = tools[adapter] ? resolvedTool(cfg, adapter, tools[adapter]) : { settings: {}, mcpServerIds: [] }
      const settings = {}
      if (adapter === 'codex') for (const [key, intent] of Object.entries(codex)) {
        if (intent.mode !== 'set') continue
        const item = intent.poolItemId ? cfg.resources.settings.find(item => item.id === intent.poolItemId && item.adapter === adapter && item.field === key) : null
        if (intent.poolItemId && !item) throw new Error('pool_reference_mismatch')
        if (!settingFieldFor(cfg.settingFields, adapter, key)?.sensitive) settings[key] = item ? item.value : intent.value
      }
      Object.assign(settings, safeSettings(cfg, adapter, config.settings))
      const servers = Object.fromEntries([...new Set(config.mcpServerIds || [])].map(id => { const server = cfg.resources.mcpServers.find(server => server.id === id); if (!server) throw new Error('resource_not_found'); return [server.name, safeServer(server)] }))
      if (!tools[adapter] && !Object.keys(settings).length) continue
      const content = { ...(Object.keys(settings).length ? { settings } : {}), ...(Object.keys(servers).length ? { mcpServers: servers } : {}) }
      const tokens = Object.keys(content).length ? estimateDemoText(sortedJSON(content)) : 0
      result.target.clients.push({ tool: adapter, configTokens: tokens })
      result.target.configTokens += tokens
    }
  }
  return result
}

export async function estimateDemoAvailableTokens(document, request, inspection, read, inventory = () => ['SKILL.md']) {
  if (request.scope !== 'available' || request.skillIds?.length) throw new Error('invalid_estimate_scope')
  if (request.revision && request.revision !== document.revision) throw new Error('environment_stale')
  if (!document.config.targets.some(target => target.id === request.targetId) || inspection?.targetId !== request.targetId) throw new Error('target_not_found')
  const observed = [...new Map((inspection.skills || []).map(skill => [skill.path, skill])).values()]
  if (observed.length > 256) throw new Error('estimate_limit')
  const target = { targetId: request.targetId, source: 'available', managed: false, presetId: '', skillCount: observed.length, entryTokens: 0, bodyTokens: 0, additionalTokens: 0, configTokens: 0, complete: true, clients: [], warnings: [] }
  const result = { revision: document.revision, method: 'local-text-v1', skills: [], availableSkills: [], target }
  const budget = { bytes: 0 }
  for (const observedSkill of observed) {
    const estimate = await skillEstimate({ ...observedSkill, id: '', contentHash: '', files: inventory(observedSkill) }, read, budget)
    result.availableSkills.push({ ...estimate, path: observedSkill.path, scope: observedSkill.scope, description: observedSkill.description || '' })
    for (const key of ['entryTokens', 'bodyTokens', 'additionalTokens']) target[key] += estimate[key]
    target.complete &&= estimate.complete
  }
  for (const snapshot of inspection.settings || []) {
    if (snapshot.target?.adapter !== 'codex') continue
    const values = Object.fromEntries(Object.entries(snapshot.values || {}).filter(([, entries]) => entries?.length).map(([key, entries]) => [key, entries.at(-1).value]))
    const settings = Object.fromEntries(Object.entries(safeSettings(document.config, 'codex', values)).filter(([key]) => settingFieldFor(document.config.settingFields, 'codex', key)))
    if (snapshot.blockers?.length || snapshot.warnings?.length || snapshot.issues?.length) {
      target.complete = false; target.warnings.push('Native Codex settings could not be fully estimated.'); continue
    }
    const configTokens = Object.keys(settings).length ? estimateDemoText(sortedJSON({ settings })) : 0
    target.configTokens += configTokens
    target.clients.push({ tool: 'codex', configTokens })
  }
  if (inspection.issues?.length) target.complete = false
  if (!target.complete) target.warnings.push('One or more native sources are unavailable, unsafe, changed, or exceed the estimate limit.')
  return result
}
