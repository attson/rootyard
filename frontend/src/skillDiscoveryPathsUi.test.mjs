import test from 'node:test'
import assert from 'node:assert/strict'
import { validateSkillDiscoveryPaths } from './skillDiscoveryPathsUi.js'
import { normalizeEnvironmentDocument } from './projectEnvironmentUi.js'

test('skill discovery drafts normalize separators and preserve order', () => {
  const result = validateSkillDiscoveryPaths(
    [' tools\\agent-skills ', '.cursor/skills'],
    ['.agents/skills', '.claude/skills'],
  )
  assert.deepEqual(result, {
    valid: true,
    paths: ['tools/agent-skills', '.cursor/skills'],
    error: null,
  })
})

test('skill discovery drafts reject unsafe, empty, globbed, and duplicate paths', () => {
  const builtIns = ['.agents/skills', '.claude/skills']
  const cases = [
    ['', 'required'],
    ['.', 'relative'],
    ['/tmp/skills', 'relative'],
    ['C:/skills', 'relative'],
    ['//server/skills', 'relative'],
    ['tools/../skills', 'unsafeSegment'],
    ['tools/*/skills', 'glob'],
    ['tools//skills', 'unsafeSegment'],
    ['.claude/skills', 'duplicate'],
  ]
  for (const [path, code] of cases) {
    const result = validateSkillDiscoveryPaths([path], builtIns)
    assert.equal(result.valid, false, path)
    assert.equal(result.error.code, code, path)
    assert.equal(result.error.index, 0, path)
  }
  assert.equal(validateSkillDiscoveryPaths(['tools/skills', 'tools\\skills'], builtIns).error.code, 'duplicate')
})

test('environment document normalization preserves persisted skill discovery paths', () => {
  const document = normalizeEnvironmentDocument({
    Revision: 'rev-paths',
    Config: { SkillDiscoveryPaths: ['tools/agent-skills', '.cursor/skills'] },
  })
  assert.equal(document.revision, 'rev-paths')
  assert.deepEqual(document.config.skillDiscoveryPaths, ['tools/agent-skills', '.cursor/skills'])
})
