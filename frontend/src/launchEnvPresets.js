import { envMapToText } from './envVars.js'

export function launchEnvPresetText(preset) {
  return envMapToText(preset?.env || {})
}

export function launchEnvPresetOptions(document) {
  return (document?.config?.presets || [])
    .filter((preset) => preset.launchEnv != null)
    .map((preset) => ({ id: preset.id, name: preset.name, env: { ...preset.launchEnv } }))
}

// Preset saving is stricter than command editing: no silent loss of invalid
// lines, duplicate variables or multiline values. Values remain literal.
export function parseLaunchEnvText(text) {
  const entries = []
  const keys = new Set()
  for (const line of String(text || '').split(/\r?\n/)) {
    if (!line.trim()) continue
    const equals = line.indexOf('=')
    const key = line.slice(0, equals).trim()
    const value = line.slice(equals + 1)
    if (equals < 0 || !/^[A-Za-z_][A-Za-z0-9_]*$/.test(key) || /[\u0000\r\n]/.test(value) || keys.has(key)) {
      return { env: {}, issue: 'launchEnv.invalidVariables' }
    }
    keys.add(key)
    entries.push([key, value])
  }
  return { env: Object.fromEntries(entries), issue: '' }
}

export function validateLaunchEnvDraft(draft, presets = []) {
  const name = String(draft.name || '')
  if (!name.trim() || /[\u0000\r\n]/.test(name)) return 'launchEnv.invalidName'
  if (presets.some((preset) => preset.id !== draft.id && preset.name.trim() === name.trim())) return 'launchEnv.duplicateName'
  return parseLaunchEnvText(draft.envText).issue
}

export function launchEnvDraftRequest(draft, revision) {
  const issue = validateLaunchEnvDraft(draft)
  if (issue) throw new Error(issue)
  return { revision, id: draft.id || '', name: draft.name.trim(), env: parseLaunchEnvText(draft.envText).env }
}
