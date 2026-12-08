import assert from 'node:assert/strict'
import test from 'node:test'
import * as mock from './mockWailsApp.mjs'
import { estimateDemoTokens } from './mockTokenEstimates.mjs'

function fixture() {
  return { revision: 'estimate-1', config: {
    resources: { skills: [{ id: 'review', name: 'Review', description: 'Review changes', contentHash: 'abc', files: ['SKILL.md', 'references/check.md', 'image.png'] }], settings: [{ id: 'model', adapter: 'claude', field: 'model', value: 'exact-model' }], mcpServers: [{ id: 'mcp', name: 'context', transport: 'http', url: 'https://context.test/mcp?key=private', headers: { Authorization: 'private' } }] },
    presets: [{ id: 'work', skillIds: ['review'], codex: { model: { mode: 'set', value: 'native-model' } }, tools: { claude: { settings: { model: 'stale', ANTHROPIC_AUTH_TOKEN: 'private' }, poolItemIds: { model: 'model' }, mcpServerIds: ['mcp'] } } }, { id: 'empty', skillIds: [], tools: {} }],
    targets: [{ id: 'repo', kind: 'directory', path: '/work/repo' }, { id: 'explicit', kind: 'directory', path: '/work/explicit', presetId: 'empty' }],
    defaults: {}, rules: [{ id: 'rule', path: '/work', recursive: true, presetId: 'work' }],
  } }
}
const read = async (_skill, path) => path === 'SKILL.md' ? '---\nname: Review\ndescription: Review changes\n---\n检查 changes.\n' : path.endsWith('.png') ? '\0binary' : 'Additional instructions.'

test('demo estimates split entry, body and optional text while skipping binary data', async () => {
  const doc = fixture(), before = JSON.stringify(doc)
  const result = await estimateDemoTokens(doc, { revision: doc.revision, skillIds: ['review', 'review'] }, read)
  assert.equal(result.method, 'local-text-v1')
  assert.equal(result.skills.length, 1)
  const skill = result.skills[0]
  assert.ok(skill.entryTokens > 0 && skill.bodyTokens > 0 && skill.additionalTokens > 0)
  assert.equal(skill.textFiles, 2)
  assert.equal(skill.skippedFiles, 1)
  assert.equal(skill.complete, true)
  assert.equal(JSON.stringify(doc), before)
})

test('demo repository estimates follow bindings, exact references and exclude credential values', async () => {
  const doc = fixture()
  const first = await estimateDemoTokens(doc, { targetId: 'repo' }, read)
  assert.equal(first.target.presetId, 'work')
  assert.equal(first.target.skillCount, 1)
  assert.ok(first.target.configTokens > 0)
  assert.ok(!JSON.stringify(first).includes('private'))
  const altered = structuredClone(doc)
  altered.config.presets[0].tools.claude.settings.ANTHROPIC_AUTH_TOKEN = 'changed-secret'.repeat(500)
  altered.config.resources.mcpServers[0].headers.Authorization = 'changed-secret'.repeat(500)
  altered.config.resources.mcpServers[0].url = 'https://context.test/mcp?other=changed-secret'
  altered.config.presets[0].tools.claude.settings.model = 'stale-cache'.repeat(500)
  assert.equal((await estimateDemoTokens(altered, { targetId: 'repo' }, read)).target.configTokens, first.target.configTokens)
  const explicit = await estimateDemoTokens(doc, { targetId: 'explicit' }, read)
  assert.equal(explicit.target.skillCount, 0)
  assert.equal(explicit.target.configTokens, 0)
})

test('demo stale, missing and unreadable estimates remain distinct from measured zero', async () => {
  const doc = fixture()
  await assert.rejects(estimateDemoTokens(doc, { revision: 'old', skillIds: ['review'] }, read), /stale/)
  await assert.rejects(estimateDemoTokens(doc, { targetId: 'unknown' }, read), /target_not_found/)
  const result = await estimateDemoTokens(doc, { skillIds: ['review'] }, async () => { throw new Error('private file bytes') })
  assert.equal(result.skills[0].complete, false)
  assert.ok(!JSON.stringify(result).includes('private file bytes'))
})

test('the real demo binding returns local estimates without editing its environment document', async () => {
  const before = await mock.GetEnvironmentDocument()
  assert.equal(typeof mock.EstimateEnvironmentTokens, 'function')
  const result = await mock.EstimateEnvironmentTokens({ revision: before.revision, skillIds: [before.config.resources.skills[0].id] })
  assert.ok(result.skills[0].bodyTokens > 0)
  assert.deepEqual(await mock.GetEnvironmentDocument(), before)
})


test('Codex defaults and rules without a Preset are managed configuration only', async () => {
  const doc = fixture()
  doc.config.rules = [{ id: 'inline', path: '/work', recursive: true, codex: { model: { mode: 'set', value: 'inline-model' } } }]
  doc.config.defaults = { codex: { web_search: { mode: 'set', value: 'cached' } } }
  const result = await estimateDemoTokens(doc, { targetId: 'repo' }, read)
  assert.equal(result.target.managed, true)
  assert.equal(result.target.skillCount, 0)
  assert.ok(result.target.configTokens > 0)
  doc.config.targets.find(t => t.id === 'explicit').codex = { model: { mode: 'set', value: 'unused'.repeat(100) } }
  const explicit = await estimateDemoTokens(doc, { targetId: 'explicit' }, read)
  assert.equal(explicit.target.configTokens, 0)
  doc.config.rules[0].codex.model = { mode: 'clear' }
  doc.config.defaults = {}
  const cleared = await estimateDemoTokens(doc, { targetId: 'repo' }, read)
  assert.equal(cleared.target.managed, true)
  assert.equal(cleared.target.configTokens, 0)
})

test('available estimates follow observed paths without presets and exclude native credentials', async () => {
  const { estimateDemoAvailableTokens } = await import('./mockTokenEstimates.mjs')
  assert.equal(typeof estimateDemoAvailableTokens, 'function')
  const doc = fixture(); doc.config.rules = []; doc.config.defaults = {}; doc.config.presets = []
  const observation = { targetId:'repo', skills:[{name:'Review',description:'Review changes',scope:'user',path:'/user/skills/review'},{name:'Review',description:'Review changes',scope:'builtin',path:'/codex/.system/review'}], settings:[{target:{adapter:'codex'},values:{model:[{value:'native-model'}],OPENAI_API_KEY:[{value:'private'}],env:[{value:'private'}]}}],issues:[] }
  const reader = async (_skill,path)=>path==='SKILL.md'?'---\nname: Review\ndescription: Review changes\n---\nNative instructions.\n':'Extra instructions.'
  const before=JSON.stringify(doc)
  const first=await estimateDemoAvailableTokens(doc,{targetId:'repo',scope:'available'},observation,reader,()=>['SKILL.md','references/check.md'])
  assert.equal(first.target.source,'available');assert.equal(first.target.skillCount,2)
  assert.equal(first.availableSkills.length,2)
  assert.equal(first.target.entryTokens,first.availableSkills[0].entryTokens*2)
  assert.ok(first.target.bodyTokens>0&&first.target.additionalTokens>0&&first.target.configTokens>0)
  assert.ok(!JSON.stringify(first).includes('private'))
  observation.settings[0].values.OPENAI_API_KEY[0].value='secret'.repeat(1000)
  assert.equal((await estimateDemoAvailableTokens(doc,{targetId:'repo',scope:'available'},observation,reader)).target.configTokens,first.target.configTokens)
  assert.equal(JSON.stringify(doc),before)
  const failed=await estimateDemoAvailableTokens(doc,{targetId:'repo',scope:'available'},observation,async()=>{throw new Error('private bytes')})
  assert.equal(failed.target.complete,false);assert.ok(!JSON.stringify(failed).includes('private bytes'))
})

test('demo native estimate binding matches Current configuration for unbound targets',async()=>{
  let doc=await mock.GetEnvironmentDocument()
  doc=await mock.AddEnvironmentTarget({revision:doc.revision,path:'/Users/demo/native-token-test'})
  const target=doc.config.targets.find(t=>t.path==='/Users/demo/native-token-test')
  const [inspection]=await mock.InspectEnvironmentTargets({targetIds:[target.id]})
  const result=await mock.EstimateEnvironmentTokens({revision:doc.revision,targetId:target.id,scope:'available'})
  assert.ok(inspection.skills.length>0)
  assert.equal(result.target.skillCount,inspection.skills.length)
  assert.deepEqual(result.availableSkills.map(skill=>skill.path),inspection.skills.map(skill=>skill.path))
  assert.equal(result.target.source,'available')
})
