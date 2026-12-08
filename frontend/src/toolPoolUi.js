import { effectiveSettingFields, settingFieldFor } from './settingFields.js'
import { isToolConnectionField, toolConnectionFieldNames } from './toolConnections.js'
const nativeFields = {
  claude: ['model', 'language', 'effortLevel', 'alwaysThinkingEnabled', 'env', 'permissions', 'hooks'],
  antigravity: ['model', 'modelProvider', 'agentMode', 'toolPermission', 'artifactReviewPolicy', 'enableTerminalSandbox', 'allowNonWorkspaceAccess', 'notifications', 'verbosity', 'permissions'],
}
const booleanFields = new Set(['alwaysThinkingEnabled', 'enableTerminalSandbox', 'allowNonWorkspaceAccess', 'notifications'])
const structuredFields = new Set(['env', 'permissions', 'hooks'])
export const poolAdapterOptions = ['git', 'codex', 'claude', 'antigravity']
export const poolAdapterNames = { git: 'Git', codex: 'Codex', claude: 'Claude Code', antigravity: 'Antigravity (agy)' }

export function toolPoolFieldNames(adapter, definitions) {
  if (definitions) return effectiveSettingFields(definitions).filter((field) => field.adapter === adapter && adapter !== 'git' && (field.custom || isToolConnectionField(adapter, field.key) || adapter !== 'codex')).map((field) => field.key)
  if (adapter === 'codex') return toolConnectionFieldNames(adapter)
  return nativeFields[adapter] ? [...nativeFields[adapter], ...toolConnectionFieldNames(adapter)] : []
}

export function isToolPoolField(adapter, field, definitions) {
  return toolPoolFieldNames(adapter, definitions).includes(field)
}

export function poolToolValue(field, value, definition) {
  if (definition?.custom) {
    if (definition.type === 'string') return String(value)
    const parsed = JSON.parse(value)
    if (definition.type === 'boolean' && typeof parsed !== 'boolean' || definition.type === 'number' && (typeof parsed !== 'number' || !Number.isFinite(parsed))) throw new Error(definition.type)
    return parsed
  }
  if (booleanFields.has(field)) {
    if (value !== 'true' && value !== 'false') throw new Error('boolean')
    return value === 'true'
  }
  if (structuredFields.has(field)) {
    const parsed = JSON.parse(value)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('object')
    return parsed
  }
  return String(value)
}

export function poolValueIsSensitive(item = {}, definitions) {
  return settingFieldFor(definitions, item.adapter, item.field)?.sensitive || isToolConnectionField(item.adapter, item.field) || structuredFields.has(item.field) || false
}

export function poolDisplayValue(item = {}, revealed = false, definitions) {
  return poolValueIsSensitive(item, definitions) && !revealed ? '••••' : String(item.value ?? '')
}

export function validToolPoolValue(item, definitions) {
  const definition = settingFieldFor(definitions, item.adapter, item.field)
  if (definition?.custom) { try { poolToolValue(item.field, item.value, definition); return true } catch { return false } }
  if (item.adapter === 'antigravity') {
    if (item.field === 'model') return typeof item.value === 'string' && !/[\u0000-\u001f\u007f-\u009f]/u.test(item.value)
    if (['modelProvider', 'agentMode'].includes(item.field) && item.value === '') return true
  }
  if (!String(item.value || '').trim()) return false
  try { poolToolValue(item.field, item.value); return true } catch { return false }
}
