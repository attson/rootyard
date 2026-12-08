import { settingFieldFor } from './settingFields.js'
import { envMapToText } from './envVars.js'
import { canonicalConnectionField, connectionFieldRole, toolConnectionFromSettings, validateToolConnection } from './toolConnections.js'
import { poolToolValue } from './toolPoolUi.js'
export { canonicalConnectionField, commonToolSettings, connectionFieldRole, isToolConnectionField, toolConnectionEnvironment, toolConnectionRoles, mergeToolConnectionEnvironment, redactToolContent } from './toolConnections.js'
export { envMapToText as toolEnvironmentText } from './envVars.js'

export const environmentTools = ['codex', 'claude', 'antigravity']
export const toolNames = { codex: 'Codex', claude: 'Claude Code', antigravity: 'Antigravity (agy)' }

export function mcpPresetReferences(document, serverID) {
  return (document.config?.presets || []).filter((preset) =>
    Object.values(preset.tools || {}).some((configuration) => configuration.mcpServerIds?.includes(serverID)))
}

function mapFromLines(text, environment = false) {
  const result = {}
  for (const line of String(text || '').split(/\r?\n/)) {
    if (!line.trim()) continue
    const index = line.indexOf('=')
    const key = line.slice(0, index).trim()
    if (index < 1 || !key || /[\0\r\n]/.test(line) || (environment && !/^[A-Za-z_][A-Za-z0-9_]*$/.test(key)) || Object.hasOwn(result, key)) throw new Error('map')
    Object.defineProperty(result, key, { value: line.slice(index + 1), enumerable: true, configurable: true, writable: true })
  }
  return result
}

export function mcpDraft(server = {}) {
  return {
    id: server.id || '', name: server.name || '', description: server.description || '',
    transport: server.transport || 'stdio', command: server.command || '',
    argsText: JSON.stringify(server.args || [], null, 2), envText: envMapToText(server.env),
    url: server.url || '', headersText: envMapToText(server.headers),
  }
}

export function mcpServerFromDraft(draft) {
  const name = String(draft.name || '').trim()
  if (!name || /[\0\r\n]/.test(name)) throw new Error('name')
  const server = { id: draft.id || '', name, description: draft.description || '', transport: draft.transport, command: '', args: [], env: {}, url: '', headers: {} }
  if (draft.transport === 'stdio') {
    server.command = String(draft.command || '').trim()
    if (!server.command || /[\0\r\n]/.test(server.command)) throw new Error('command')
    try { server.args = JSON.parse(draft.argsText || '[]') } catch { throw new Error('arguments') }
    if (!Array.isArray(server.args) || server.args.some((arg) => typeof arg !== 'string' || arg.includes('\0'))) throw new Error('arguments')
    server.env = mapFromLines(draft.envText, true)
  } else if (draft.transport === 'http') {
    let url
    try { url = new URL(draft.url) } catch { throw new Error('url') }
    if (!['http:', 'https:'].includes(url.protocol)) throw new Error('url')
    server.url = String(draft.url).trim()
    server.headers = mapFromLines(draft.headersText)
  } else throw new Error('transport')
  return server
}

export function toolDraft(configuration = {}, poolItems = null, definitions, adapter) {
	const settings = JSON.parse(JSON.stringify(configuration.settings || {}))
	const extracted = toolConnectionFromSettings(adapter, settings)
	const connection = { ...extracted.connection }
	const connectionFieldNames = { ...extracted.fields }
	for (const field of Object.keys(settings)) if (connectionFieldRole(adapter, field)) delete settings[field]
  const poolItemIds = { ...(configuration.poolItemIds || {}) }
  const missingPoolItemIDs = []
  const referenceValues = {}
  if (poolItems) for (const [field, id] of Object.entries(poolItemIds)) {
    const item = poolItems.find((item) => item.id === id && item.field === field)
    if (!item) { missingPoolItemIDs.push(id); continue }
    const value = poolToolValue(field, item.value, settingFieldFor(definitions, adapter || item.adapter, field))
		const role = connectionFieldRole(adapter, field)
		if (role) { connection[role] = value; connectionFieldNames[role] = field }
		else settings[field] = value
    referenceValues[field] = JSON.stringify(value)
  }
	return { adapter, settingsText: JSON.stringify(settings, null, 2), mcpServerIds: [...(configuration.mcpServerIds || [])], connection, connectionFieldNames,
    poolItemIds, poolReferencesManaged: configuration.poolItemIds != null, missingPoolItemIDs, referenceValues,
  }
}

export function toolConfigurationFromDraft(draft) {
  let settings
  try { settings = JSON.parse(draft.settingsText || '{}') } catch { throw new Error('settings') }
  if (!settings || typeof settings !== 'object' || Array.isArray(settings)) throw new Error('settings')
  if ((draft.missingPoolItemIDs || []).some((id) => Object.values(draft.poolItemIds || {}).includes(id))) throw new Error('poolReference')
  const connection = validateToolConnection(draft.connection)
	for (const [role, value] of Object.entries(connection)) {
		const field = draft.connectionFieldNames?.[role] || canonicalConnectionField(draft.adapter, role)
		if (!field) throw new Error('connection')
		settings[field] = value
	}
	return { settings, mcpServerIds: [...new Set(draft.mcpServerIds || [])], ...(draft.poolReferencesManaged || Object.keys(draft.poolItemIds || {}).length ? { poolItemIds: { ...draft.poolItemIds } } : {}) }
}

export { visibleSettingFields, settingFieldFor } from './settingFields.js'

function decimalIdentity(text) {
  const [, sign, integer, fraction = '', exponent = '0'] = text.match(/^(-?)(\d+)(?:\.(\d+))?(?:[eE]([+-]?\d+))?$/)
  const digits = (integer + fraction).replace(/^0+/, '')
  if (!digits) return '0'
  const coefficient = digits.replace(/0+$/, '')
  return `${sign}${coefficient}e${BigInt(exponent) - BigInt(fraction.length) + BigInt(digits.length - coefficient.length)}`
}

export function parseTypedSettingValue(field, text) {
  if (field.type === 'string') return text
  const value = JSON.parse(text)
  if (field.type === 'number' && typeof value !== 'number') throw new Error('number')
  // JSON has already been validated. Consume quoted strings whole so digits in
  // keys, escaped strings and string values never participate in number checks.
  const tokens = String(text).match(/"(?:\\.|[^"\\])*"|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?/g) || []
  for (const token of tokens) {
    if (token.startsWith('"')) continue
    const number = Number(token)
    if (!Number.isFinite(number) || Number.isInteger(number) && !Number.isSafeInteger(number) || decimalIdentity(token) !== decimalIdentity(JSON.stringify(number))) throw new Error('number')
  }
  if (field.type === 'boolean' && typeof value !== 'boolean') throw new Error('boolean')
  return value
}
