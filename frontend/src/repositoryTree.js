// Presentation only: construct ancestors from registered paths, without filesystem discovery.
function pathParts(path) {
  const value = path.replace(/\\/g, '/')
  if (value.startsWith('//')) {
    const parts = value.split('/').filter(Boolean)
    return { root: `//${parts.slice(0, 2).join('/')}`, parts: parts.slice(2) }
  }
  const drive = value.match(/^([a-z]:)(?:\/|$)/i)
  if (drive) return { root: `${drive[1]}/`, parts: value.slice(drive[0].length).split('/').filter(Boolean) }
  return { root: value.startsWith('/') ? '/' : '', parts: value.split('/').filter(Boolean) }
}
const compare = (a, b, rowCompare = null) => Number(Boolean(b.children.length)) - Number(Boolean(a.children.length)) || (a.row && b.row && rowCompare ? rowCompare(a.row, b.row) : 0) || (a.row?.target.name || a.label).localeCompare(b.row?.target.name || b.label, 'en', { numeric: true, sensitivity: 'base' }) || a.key.localeCompare(b.key)
const branch = (name, path) => ({ name, path, rows: [], children: new Map() })

export function buildRepositoryTree(rows, visibleIds = null, rowCompare = null) {
  const roots = new Map(), seen = new Set()
  for (const row of rows) {
    if (row.target.kind !== 'directory' || !row.target.path || seen.has(row.target.id)) continue
    seen.add(row.target.id)
    const { root, parts } = pathParts(row.target.path)
    if (!roots.has(root)) roots.set(root, branch(root, root))
    let current = roots.get(root)
    for (const name of parts) {
      const path = current.path + (current.path && !current.path.endsWith('/') ? '/' : '') + name
      if (!current.children.has(name)) current.children.set(name, branch(name, path))
      current = current.children.get(name)
    }
    current.rows.push(row)
  }
  function finish(current) {
    let label = current.name
    while (!current.rows.length && current.children.size === 1) {
      current = current.children.values().next().value
      label = label && !label.endsWith('/') ? `${label}/${current.name}` : `${label}${current.name}`
    }
    const children = [...current.children.values()].map(finish)
    const row = current.rows.length === 1 ? current.rows[0] : null
    if (current.rows.length > 1) children.push(...current.rows.map(row => ({ key: `target:${row.target.id}`, row, path: current.path, label: current.name, children: [], count: 1 })))
    children.sort((a, b) => compare(a, b, rowCompare))
    return { key: row ? `target:${row.target.id}` : `directory:${current.path}`, row, path: current.path, label, children, count: Number(Boolean(row)) + children.reduce((sum, child) => sum + child.count, 0) }
  }
  function filter(node) {
    const children = node.children.map(filter).filter(Boolean)
    const row = node.row && visibleIds.has(node.row.target.id) ? node.row : null
    if (!row && !children.length) return null
    return { ...node, row, key: row ? node.key : `directory:${node.path}`, children, count: Number(Boolean(row)) + children.reduce((sum, child) => sum + child.count, 0) }
  }
  const tree = [...roots.values()].map(finish).map(node => visibleIds ? filter(node) : node).filter(Boolean).sort((a, b) => compare(a, b, rowCompare))
  for (const node of tree) if (!node.row) node.label = node.path
  return tree
}

export function flattenRepositoryTree(nodes, collapsed = new Set(), forceExpanded = false) {
  const entries = []
  function visit(node, depth) {
    const expanded = node.children.length > 0 && (forceExpanded || !collapsed.has(node.path))
    entries.push({ node, depth, expanded })
    if (expanded) for (const child of node.children) visit(child, depth + 1)
  }
  for (const node of nodes) visit(node, 0)
  return entries
}

const viewKey = 'environments.repositoryView'
export function readRepositoryView(storage) {
  try { return storage?.getItem(viewKey) === 'tree' ? 'tree' : 'list' } catch { return 'list' }
}
export function writeRepositoryView(storage, value) {
  const mode = value === 'tree' ? 'tree' : 'list'
  try { storage?.setItem(viewKey, mode) } catch { /* A display preference must not block navigation. */ }
  return mode
}
