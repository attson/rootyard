import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import { transform } from 'esbuild'

// Break: Wails' default map-of-slices conversion wraps histories in another array.
test('generated StateDocument preserves Go-shaped target history arrays', async () => {
  const source = await readFile(new URL('../wailsjs/go/models.ts', import.meta.url), 'utf8')
  const { code } = await transform(source, { loader: 'ts', format: 'esm', target: 'es2020' })
  const { projectenv } = await import(`data:text/javascript;base64,${Buffer.from(code).toString('base64')}`)
  const raw = {
    version: 2, ruleScans: [], repositories: [],
    targetHistory: {
      target_user: [{ applyId: 'apply_user', targetId: 'target_user', status: 'success', providerResults: [], issues: [] }],
      target_empty: [],
      target_directory: [
        { applyId: 'apply_directory_1', targetId: 'target_directory', status: 'success', providerResults: [], issues: [] },
        { applyId: 'apply_directory_2', targetId: 'target_directory', status: 'rolled_back', providerResults: [], issues: [] },
      ],
    },
  }
  const model = new projectenv.StateDocument(raw)
  assert.equal(model.targetHistory.target_user[0].applyId, 'apply_user')
  assert.equal(model.targetHistory.target_user.length, 1)
  assert.deepEqual(model.targetHistory.target_empty, [])
  assert.deepEqual(model.targetHistory.target_directory.map((result) => result.applyId), ['apply_directory_1', 'apply_directory_2'])
  assert.ok(model.targetHistory.target_user[0] instanceof projectenv.TargetApplyResult)
  assert.equal(new projectenv.StateDocument(JSON.stringify(raw)).targetHistory.target_user[0].applyId, 'apply_user')
})
