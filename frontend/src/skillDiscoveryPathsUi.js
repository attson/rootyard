function normalizeOne(value) {
  const original = String(value ?? '')
  const path = original.trim().replaceAll('\\', '/')
  if (!path) return { error: 'required' }
  if (path === '.' || path.startsWith('/') || /^[a-zA-Z]:/.test(path) || path.includes('\0')) return { error: 'relative' }
  if (/[*?[\]{}]/.test(path)) return { error: 'glob' }
  if (path.split('/').some((part) => !part || part === '.' || part === '..')) return { error: 'unsafeSegment' }
  return { path }
}

export function validateSkillDiscoveryPaths(values = [], builtInPaths = []) {
  const paths = []
  const seen = new Set(builtInPaths)
  for (let index = 0; index < values.length; index += 1) {
    const normalized = normalizeOne(values[index])
    if (normalized.error) return { valid: false, paths: [], error: { code: normalized.error, index } }
    if (seen.has(normalized.path)) return { valid: false, paths: [], error: { code: 'duplicate', index } }
    seen.add(normalized.path)
    paths.push(normalized.path)
  }
  return { valid: true, paths, error: null }
}
