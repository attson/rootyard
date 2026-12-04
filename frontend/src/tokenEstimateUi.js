export const tokenEstimateTabs = ['configuration', 'history']

export function nextTokenEstimateTab(current, key) {
  if (key === 'Home') return tokenEstimateTabs[0]
  if (key === 'End') return tokenEstimateTabs.at(-1)
  const delta = key === 'ArrowRight' ? 1 : key === 'ArrowLeft' ? -1 : 0
  return tokenEstimateTabs[(Math.max(0, tokenEstimateTabs.indexOf(current)) + delta + tokenEstimateTabs.length) % tokenEstimateTabs.length]
}

export function skillEstimateBatches(skills) {
  const unique = [...new Map((skills || []).filter(skill => skill.id).map(skill => [skill.id, skill])).values()]
  return Array.from({ length: Math.ceil(unique.length / 256) }, (_, index) => unique.slice(index * 256, (index + 1) * 256))
}

function validateResponse(response, revision) {
  if (!response || response.revision !== revision) throw new Error('token_estimate_stale')
  if (response.method !== 'local-text-v1') throw new Error('token_estimate_method_unavailable')
}

export function skillEstimatesForResponse(response, revision, skills) {
  validateResponse(response, revision)
  const estimates = new Map((response.skills || []).map(estimate => [estimate.skillId, estimate]))
  return Object.fromEntries(skills.map(skill => {
    const estimate = estimates.get(skill.id)
    if (!estimate) throw new Error('token_estimate_incomplete_response')
    if (estimate.contentHash !== skill.contentHash) throw new Error('token_estimate_stale')
    return [skill.id, { ...estimate, method: response.method }]
  }))
}

export function targetEstimateForResponse(response, revision, targetId) {
  validateResponse(response, revision)
  if (response.target?.targetId !== targetId) throw new Error('token_estimate_stale')
  return { ...response.target, method: response.method }
}

// Native paths identify displayed Skill sources; equal names at different paths remain distinct.
export function availableSkillSnapshot(inspection) {
  return (inspection?.skills || inspection?.Skills || []).map(skill => ({
    path: skill.path ?? skill.Path ?? '', name: skill.name ?? skill.Name ?? '',
    description: skill.description ?? skill.Description ?? '', scope: skill.scope ?? skill.Scope ?? '',
  })).sort((a, b) => a.path.localeCompare(b.path))
}

export function availableEstimateForResponse(response, revision, targetId, inspection) {
  const target = targetEstimateForResponse(response, revision, targetId)
  if (target.source !== 'available') throw new Error('token_estimate_stale')
  const observed = availableSkillSnapshot(inspection)
  const returned = availableSkillSnapshot({ skills: response.availableSkills })
  if (JSON.stringify(observed) !== JSON.stringify(returned)) throw new Error('token_estimate_stale')
  return { ...target, availableSkills: Object.fromEntries((response.availableSkills || []).map(skill => [skill.path, { ...skill, source: 'available', method: response.method }])) }
}

export function tokenEstimateRows(estimate, target = false) {
  const count = key => Number.isSafeInteger(estimate?.[key]) && estimate[key] >= 0 ? estimate[key] : null
  const keys = ['entry', 'body', 'additional', ...(target ? ['config'] : [])]
  const rows = keys.map(key => ({ key, count: count(`${key}Tokens`) }))
  return [...rows, { key: 'allRead', count: rows.every(row => row.count !== null) ? rows.reduce((total, row) => total + row.count, 0) : null }]
}

export function tokenEstimateErrorKey(error) {
  const message = String(error?.message || error || '')
  if (message.includes('token_estimate_unavailable')) return 'tokenEstimates.unavailable'
  const code = error?.code ?? error?.Code ?? error?.error?.code ?? error?.error?.Code
  if (code === 'environment_stale' || message.includes('environment_stale') || message.includes('configuration changed') || message.includes('token_estimate_stale')) return 'tokenEstimates.stale'
  if (message.includes('token_estimate_method_unavailable')) return 'tokenEstimates.unsupportedMethod'
  if (message.includes('token_estimate_incomplete_response')) return 'tokenEstimates.incompleteResponse'
  return ''
}

// These backend diagnostics repeat status text already rendered in the active locale.
// Retain unknown diagnostics verbatim so a new backend failure remains reviewable.
export function tokenEstimateDiagnostics(estimate, target = false) {
  const warnings = (estimate?.warnings || []).filter(warning => {
    if (!estimate.complete && warning === 'One or more Skill artifacts could not be fully estimated.') return false
    if (target && !estimate.managed && warning === 'This scope has no managed AI context.') return false
    return true
  })
  const error = !estimate?.complete && estimate?.error === 'Skill artifact unavailable, changed, or exceeds the estimate limit.' ? '' : estimate?.error || ''
  return { warnings, error }
}


export function formatTokenCount(count, locale = 'en') {
  if (!Number.isSafeInteger(count) || count < 0) return '—'
  let divisor = 1, suffix = ''
  if (count >= 999950) { divisor = 1000000; suffix = 'M' }
  else if (count >= 1000) { divisor = 1000; suffix = 'K' }
  return new Intl.NumberFormat(locale, { maximumFractionDigits: divisor === 1 ? 0 : 1 }).format(count / divisor) + suffix
}
