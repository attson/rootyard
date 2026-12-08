import { connectionFieldRole, isToolConnectionField, toolConnectionFieldNames } from './toolConnections.js'

const catalog = {
  git: ['user.name', 'user.email', 'user.signingKey', 'commit.gpgSign', 'tag.gpgSign', 'gpg.format'],
  codex: ['model', 'model_reasoning_effort', 'sandbox_mode', 'approval_policy', 'web_search'],
  claude: ['model', 'language', 'effortLevel', 'alwaysThinkingEnabled', 'env', 'permissions', 'hooks'],
  antigravity: ['model', 'modelProvider', 'agentMode', 'toolPermission', 'artifactReviewPolicy', 'enableTerminalSandbox', 'allowNonWorkspaceAccess', 'notifications', 'verbosity', 'permissions'],
}
const booleans = new Set(['commit.gpgSign', 'tag.gpgSign', 'alwaysThinkingEnabled', 'enableTerminalSandbox', 'allowNonWorkspaceAccess', 'notifications'])
const structured = new Set(['env', 'permissions', 'hooks'])
export const settingFieldTypes = ['string', 'boolean', 'number', 'json']
export const builtinSettingFields = Object.entries(catalog).flatMap(([adapter, keys]) => [...keys, ...toolConnectionFieldNames(adapter)].map((key) => ({ adapter, key, type: booleans.has(key) ? 'boolean' : structured.has(key) ? 'json' : 'string', enabled: adapter === 'git' ? ['user.name', 'user.email'].includes(key) : isToolConnectionField(adapter, key), sensitive: isToolConnectionField(adapter, key) || structured.has(key), custom: false })))
export function effectiveSettingFields(fields) { return [...builtinSettingFields.map((field) => ({ ...field, ...(fields || []).find((entry) => entry.adapter === field.adapter && entry.key === field.key) })), ...(fields || []).filter((field) => field.custom)] }
export function settingFieldFor(fields, adapter, key) { return effectiveSettingFields(fields).find((field) => field.adapter === adapter && field.key === key) || (connectionFieldRole(adapter, key) ? { adapter, key, type: 'string', enabled: true, sensitive: true, custom: false } : undefined) }
export function visibleSettingFields(fields, adapter, configured = {}) {
  return effectiveSettingFields(fields).filter((field) => field.adapter === adapter && (field.enabled || Object.hasOwn(configured, field.key)))
}
export function isCustomSettingKeyValid(adapter, key, fields = []) {
  if (!Object.hasOwn(catalog, adapter)) return false
  const git = adapter === 'git'
  if (git ? !/^[A-Za-z][A-Za-z0-9-]*(\.[A-Za-z0-9_-]+)*\.[A-Za-z][A-Za-z0-9-]*$/.test(key) : !/^[A-Za-z_][A-Za-z0-9_-]*(\.[A-Za-z_][A-Za-z0-9_-]*)*$/.test(key)) return false
  if (!git && key.split('.').some((segment) => ['__proto__', 'prototype', 'constructor'].includes(segment))) return false
  const reserved = git ? [] : ['connection', 'mcpServers', 'mcp_servers']
  const identity = (path) => { if (!git) return path; const parts = path.split('.'); parts[0] = parts[0].toLowerCase(); parts[parts.length - 1] = parts.at(-1).toLowerCase(); return parts.join('.') }
  const overlaps = (a, b) => a === b || a.startsWith(`${b}.`) || b.startsWith(`${a}.`)
  return !reserved.some((prefix) => overlaps(prefix, key)) && ![...builtinSettingFields, ...fields].some((field) => field.adapter === adapter && !isToolConnectionField(adapter, field.key) && overlaps(identity(field.key), identity(key)))
}
