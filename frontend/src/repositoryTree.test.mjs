import test from 'node:test'
import assert from 'node:assert/strict'
import * as ui from './projectEnvironmentUi.js'

const row = (id, path, name = id) => ({ target: { id, path, name, kind: 'directory' } })
const all = nodes => nodes.flatMap(node => [node, ...all(node.children)])

test('repository hierarchy compresses shared ancestors and retains registered parent repositories', () => {
  assert.equal(typeof ui.buildRepositoryTree, 'function')
  const rows = [row('nested', '/Users/demo/Projects/alpha/packages/api'), row('alpha', '/Users/demo/Projects/alpha'), row('beta', '/Users/demo/Projects/beta'), row('other', '/Users/demo/Projects/team/beta')]
  const before = JSON.stringify(rows)
  const tree = ui.buildRepositoryTree(rows)
  assert.equal(tree.length, 1)
  assert.equal(tree[0].path, '/Users/demo/Projects')
  assert.equal(tree[0].count, 4)
  const parent = all(tree).find(node => node.row?.target.id === 'alpha')
  assert.equal(parent.children[0].row.target.id, 'nested')
  assert.equal(parent.count, 2)
  assert.deepEqual(all(tree).filter(node => node.row).map(node => node.row.target.id).sort(), ['alpha', 'beta', 'nested', 'other'])
  assert.equal(JSON.stringify(rows), before)
})

test('repository filtering keeps ancestry while disclosure state yields to active filters', () => {
  assert.equal(typeof ui.buildRepositoryTree, 'function')
  const rows = [row('parent', '/work/app'), row('child', '/work/app/packages/api'), row('other', '/work/other')]
  const filtered = ui.buildRepositoryTree(rows, new Set(['child']))
  assert.equal(filtered[0].path, '/work')
  assert.equal(filtered[0].count, 1)
  assert.deepEqual(all(filtered).filter(node => node.row).map(node => node.row.target.id), ['child'])
  const collapsed = new Set(['/work'])
  assert.equal(ui.flattenRepositoryTree(filtered, collapsed).length, 1)
  assert.equal(ui.flattenRepositoryTree(filtered, collapsed, true).filter(entry => entry.node.row).length, 1)
  assert.deepEqual(ui.buildRepositoryTree(rows, new Set()), [])
})

test('repository hierarchy keeps POSIX, Windows drives and UNC shares separate', () => {
  assert.equal(typeof ui.buildRepositoryTree, 'function')
  const rows = [row('unix', '/work/api'), row('c', 'C:\\work\\api'), row('d', 'D:\\work\\api'), row('unc', '\\\\server\\share\\work\\api')]
  const tree = ui.buildRepositoryTree(rows)
  assert.equal(tree.length, 4)
  assert.deepEqual(all(tree).filter(node => node.row).map(node => node.row.target.id).sort(), ['c', 'd', 'unc', 'unix'])
  assert.equal(ui.buildRepositoryTree([]).length, 0)
})

test('repository view preference defaults to list and survives storage failures', () => {
  assert.equal(typeof ui.readRepositoryView, 'function')
  const values = new Map(), storage = { getItem: key => values.get(key), setItem: (key, value) => values.set(key, value) }
  assert.equal(ui.readRepositoryView(storage), 'list')
  assert.equal(ui.writeRepositoryView(storage, 'tree'), 'tree')
  assert.equal(ui.readRepositoryView(storage), 'tree')
  assert.equal(ui.writeRepositoryView(storage, 'invalid'), 'list')
  const unavailable = { getItem() { throw Error('blocked') }, setItem() { throw Error('quota') } }
  assert.equal(ui.readRepositoryView(unavailable), 'list')
  assert.equal(ui.writeRepositoryView(unavailable, 'tree'), 'tree')
})
