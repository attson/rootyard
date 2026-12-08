import { toolMessages } from './toolMessages.js'

export const commonToolSettings = {
  claude: [
    { key: 'model' }, { key: 'language' },
    { key: 'effortLevel', options: ['low', 'medium', 'high', 'max'] },
    { key: 'alwaysThinkingEnabled', boolean: true },
  ],
  antigravity: [
    { key: 'model' }, { key: 'modelProvider', options: ['gemini'] },
    { key: 'agentMode', options: ['accept-edits', 'auto', 'plan'] },
    { key: 'toolPermission', options: ['request-review', 'proceed-in-sandbox', 'always-proceed', 'strict'] },
    { key: 'artifactReviewPolicy', options: ['asks-for-review', 'agent-decides', 'always-proceed'] },
    { key: 'enableTerminalSandbox', boolean: true }, { key: 'allowNonWorkspaceAccess', boolean: true },
    { key: 'notifications', boolean: true }, { key: 'verbosity', options: ['high', 'medium', 'low'] },
  ],
}

const connectionFields = {
  codex: {
    apiKey: ['OPENAI_API_KEY', 'auth.OPENAI_API_KEY'],
    token: ['config.experimental_bearer_token'],
    baseUrl: ['OPENAI_BASE_URL', 'config.base_url'],
  },
  claude: {
    apiKey: ['ANTHROPIC_API_KEY', 'env.ANTHROPIC_API_KEY'],
    token: ['ANTHROPIC_AUTH_TOKEN', 'env.ANTHROPIC_AUTH_TOKEN'],
    baseUrl: ['ANTHROPIC_BASE_URL', 'env.ANTHROPIC_BASE_URL'],
  },
  antigravity: {
    apiKey: ['GEMINI_API_KEY', 'env.GEMINI_API_KEY'],
    baseUrl: ['GOOGLE_GEMINI_BASE_URL', 'env.GOOGLE_GEMINI_BASE_URL'],
  },
}

export function connectionFieldRole(tool, field) {
  for (const [role, fields] of Object.entries(connectionFields[tool] || {})) if (fields.includes(field)) return role
  if (tool === 'codex' && /^config\.model_providers\.[^.]+\.(base_url|experimental_bearer_token)$/.test(field)) return field.endsWith('.base_url') ? 'baseUrl' : 'token'
  return ''
}

export function isToolConnectionField(tool, field) { return Boolean(connectionFieldRole(tool, field)) }
export function canonicalConnectionField(tool, role) { return connectionFields[tool]?.[role]?.[0] || '' }
export function toolConnectionFieldNames(tool) { return Object.values(connectionFields[tool] || {}).flat() }
export function toolConnectionRoles(tool) { return Object.keys(connectionFields[tool] || {}) }

export function toolConnectionFromSettings(tool, settings = {}) {
  const connection = {}
  const fields = {}
  for (const [field, value] of Object.entries(settings || {})) {
    const role = connectionFieldRole(tool, field)
    if (!role) continue
    if (fields[role] && fields[role] !== field) throw new Error('connection')
    connection[role] = value
    fields[role] = field
  }
  return { connection: validateToolConnection(connection), fields }
}

export function validateToolConnection(connection = {}) {
  for (const name of ['apiKey', 'token', 'baseUrl']) {
    if (connection[name] != null && (typeof connection[name] !== 'string' || /[\x00-\x1f\x7f]/.test(connection[name]))) throw new Error('connection')
  }
  if (connection.apiKey && connection.token) throw new Error('connection')
  if (connection.baseUrl) {
    let url
    try { url = new URL(connection.baseUrl) } catch { throw new Error('connection') }
    if (!['http:', 'https:'].includes(url.protocol) || !url.host || url.username || url.password) throw new Error('connection')
  }
  return Object.fromEntries(['apiKey', 'token', 'baseUrl'].filter((key) => connection[key]).map((key) => [key, connection[key]]))
}

export function toolConnectionEnvironment(tool, connection = {}, settings = {}) {
  const value = validateToolConnection(connection)
  if (tool === 'antigravity' && value.token) throw new Error('unsupportedToken')
  if (tool === 'antigravity' && value.apiKey && settings?.modelProvider !== 'gemini') throw new Error('geminiProvider')
  const names = {
    codex: { apiKey: 'OPENAI_API_KEY', token: 'OPENAI_API_KEY', baseUrl: 'OPENAI_BASE_URL' },
    claude: { apiKey: 'ANTHROPIC_API_KEY', token: 'ANTHROPIC_AUTH_TOKEN', baseUrl: 'ANTHROPIC_BASE_URL' },
    antigravity: { apiKey: 'GEMINI_API_KEY', baseUrl: 'GOOGLE_GEMINI_BASE_URL' },
  }[tool]
  if (!names) throw new Error('connection')
  return Object.fromEntries(Object.entries(value).map(([key, text]) => [names[key], text]))
}

export function mergeToolConnectionEnvironment(environment, snapshot) {
  const next = { ...environment }
  for (const names of [['OPENAI_API_KEY', 'OPENAI_BASE_URL'], ['ANTHROPIC_API_KEY', 'ANTHROPIC_AUTH_TOKEN', 'ANTHROPIC_BASE_URL'], ['GEMINI_API_KEY', 'GOOGLE_GEMINI_BASE_URL']]) {
    if (names.some((key) => Object.hasOwn(snapshot, key))) for (const key of names) delete next[key]
  }
  return { ...next, ...snapshot }
}

const secretName = /api.?key|token|authorization|password|secret|credential|cookie/i
const secretContainer = /^(env|headers|http_headers|args|hooks|permissions)$/i
export function redactToolContent(content = '', hiddenMessage = toolMessages.en.maskedNativeContent, sensitivePaths = []) {
  if (!String(content).trim()) return ''
  const hideURLSecrets = (value) => value
    .replace(/([a-z][a-z0-9+.-]*:\/\/)[^/?#\s]*@/gi, '$1••••@')
    .replace(/([?&](?:[^=&#]*(?:key|token|secret|password)[^=&#]*)=)[^&#"\s]+/gi, '$1••••')
  try {
    const redact = (value, path = []) => {
      if (Array.isArray(value)) return value.map((entry) => redact(entry, path))
      if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([key, field]) => [key, secretName.test(key) || secretContainer.test(key) || sensitivePaths.includes([...path, key].join('.')) ? '••••' : redact(field, [...path, key])]))
      return typeof value === 'string' ? hideURLSecrets(value) : value
    }
    return JSON.stringify(redact(JSON.parse(content)), null, 2)
  } catch {
    // TOML permits multiline strings and inline tables. Without a TOML parser,
    // line-based replacement cannot safely conceal their credential values.
    return hiddenMessage
  }
}
