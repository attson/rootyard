import assert from 'node:assert/strict'
import test from 'node:test'
import * as mock from './mockWailsApp.mjs'
import { EventsOn } from './mockWailsRuntime.mjs'
import { effectiveSettingFields } from '../../../../../frontend/src/settingFields.js'

async function completeDemoScan(start) {
 let finish
 const done = new Promise(resolve => { finish = resolve })
 const stop = EventsOn('projectenv:scan-complete', finish)
 try { await start(); return await done } finally { stop() }
}

test('saved rule tool overrides resolve per client, preserve target edits, and bound destinations', async () => {
 let document = await mock.GetEnvironmentDocument()
 document = await mock.SaveEnvironmentPreset({revision:document.revision,name:'Rule connection fallback',tools:{codex:{settings:{},mcpServerIds:[],connection:{apiKey:'synthetic-openai-key',baseUrl:'https://api.example.test'}},claude:{settings:{model:'fallback-model'},mcpServerIds:[]}}})
 const presetId = document.config.presets.at(-1).id
 document = await mock.AddEnvironmentTarget({revision:document.revision,path:'/Users/demo/rule-connections/project',name:'Rule project'})
 const targetId = document.config.targets.at(-1).id
 const inline = {claude:{settings:{model:'inline-model'},mcpServerIds:[],connection:{token:'synthetic-claude-token'}}}
 document = await mock.SaveEnvironmentRule({revision:document.revision,path:'/Users/demo/rule-connections',recursive:true,presetId,tools:inline})
 const ruleId = document.config.rules.at(-1).id
 const claude = await mock.PlanEnvironmentTool({ruleId,targetId,tool:'claude'})
 assert.equal(claude.blockers.length,0)
 assert.equal(claude.ruleId,ruleId)
 assert.equal(claude.presetId,presetId)
 assert.deepEqual(claude.environment,{ANTHROPIC_AUTH_TOKEN:'synthetic-claude-token'})
 assert.equal(JSON.parse(claude.files[0].afterContent).model,'inline-model')
 assert.ok(claude.files.every(file=>!file.afterContent.includes('synthetic-claude-token')))
 const fallback = await mock.PlanEnvironmentTool({ruleId,targetId,tool:'codex'})
 assert.deepEqual(fallback.environment,{OPENAI_API_KEY:'synthetic-openai-key',OPENAI_BASE_URL:'https://api.example.test'})
 assert.deepEqual(fallback.files,[])
 const forged = structuredClone(claude); forged.environment.ANTHROPIC_AUTH_TOKEN='forged'
 await assert.rejects(mock.ApplyEnvironmentToolPlan(forged),/stale_plan/)
 const applied = await mock.ApplyEnvironmentToolPlan(claude)
 assert.equal((await mock.GetEnvironmentToolHistory(targetId,'claude'))[0].ruleId,ruleId)
 await mock.RollbackEnvironmentTool(applied.id)
 assert.ok((await mock.PlanEnvironmentTool({ruleId,targetId:'target_user',tool:'claude'})).blockers.length)
 assert.ok((await mock.PlanEnvironmentTool({ruleId,targetId,presetId,tool:'claude'})).blockers.length)
 document = await mock.UpdateEnvironmentTarget({revision:document.revision,id:'target_user',tools:inline})
 document = await mock.UpdateEnvironmentTarget({revision:document.revision,id:'target_user',git:{}})
 assert.deepEqual(document.config.targets.find(target=>target.id==='target_user').tools,inline)
 const global = await mock.PlanEnvironmentTool({ruleId:'target_user',targetId:'target_user',tool:'claude'})
 assert.equal(global.blockers.length,0)
 assert.deepEqual(global.environment,{ANTHROPIC_AUTH_TOKEN:'synthetic-claude-token'})
 document = await mock.SaveEnvironmentDefaults({revision:document.revision,presetId,tools:{claude:{settings:{},mcpServerIds:[],connection:{apiKey:'synthetic-default-key'}}}})
 assert.deepEqual((await mock.PlanEnvironmentTool({ruleId:'defaults',targetId,tool:'claude'})).environment,{ANTHROPIC_API_KEY:'synthetic-default-key'})
})

test('demo connections validate before saving and Antigravity previews follow CLI user scope', async () => {
 let document = await mock.GetEnvironmentDocument()
 await assert.rejects(mock.SaveEnvironmentPreset({revision:document.revision,name:'Invalid dual credentials',tools:{claude:{settings:{},mcpServerIds:[],connection:{apiKey:'synthetic',token:'synthetic'}}}}),/invalid_environment/)
 await assert.rejects(mock.SaveEnvironmentDefaults({revision:document.revision,tools:{codex:{settings:{},mcpServerIds:[],connection:{baseUrl:'https://embedded:credentials@example.test'}}}}),/invalid_environment/)
 document = await mock.SaveEnvironmentPreset({revision:document.revision,name:'Demo Antigravity CLI',tools:{antigravity:{settings:{modelProvider:'gemini',model:'demo-gemini',agentMode:'plan',notifications:false},mcpServerIds:['mcp-demo-context'],connection:{apiKey:'synthetic-gemini-key',baseUrl:'https://gemini.example.test'}}}})
 const presetId = document.config.presets.at(-1).id
 const plan = await mock.PlanEnvironmentTool({targetId:'target_user',presetId,tool:'antigravity'})
 assert.equal(plan.blockers.length,0)
 assert.deepEqual(plan.environment,{GEMINI_API_KEY:'synthetic-gemini-key',GOOGLE_GEMINI_BASE_URL:'https://gemini.example.test'})
 assert.deepEqual(plan.files.map(file=>file.path),['/Users/demo/.gemini/config/mcp_config.json','/Users/demo/.gemini/antigravity-cli/settings.json'])
 assert.equal(JSON.parse(plan.files[1].afterContent).modelProvider,'gemini')
 assert.equal(JSON.parse(plan.files[1].afterContent).notifications,false)
 assert.ok(plan.files.every(file=>!file.afterContent.includes('synthetic-gemini-key')))
 const applied = await mock.ApplyEnvironmentToolPlan(plan)
 await mock.RollbackEnvironmentTool(applied.id)
 document = await mock.AddEnvironmentTarget({revision:document.revision,path:'/Users/demo/agy-project'})
 assert.ok((await mock.PlanEnvironmentTool({targetId:document.config.targets.at(-1).id,presetId,tool:'antigravity'})).blockers.some(item=>/user scope/.test(item.message)))
 for (const config of [{settings:{},connection:{apiKey:'synthetic-gemini-key'}},{settings:{modelProvider:'gemini'},connection:{token:'synthetic-token'}}]) {
  document = await mock.SaveEnvironmentPreset({revision:document.revision,id:presetId,tools:{antigravity:{mcpServerIds:[],...config}}})
  assert.ok((await mock.PlanEnvironmentTool({targetId:'target_user',presetId,tool:'antigravity'})).blockers.length)
 }
})

test('demo Settings and native discoveries register scopes while keeping repeated Skills pending until acceptance', async () => {
 let document = await mock.GetEnvironmentDocument()
 const path = '/Users/demo/scan-parity-project'
 const settings = await completeDemoScan(()=>mock.StartEnvironmentPoolScan([path],document.revision))
 assert.equal(settings.error,undefined)
 document = await mock.GetEnvironmentDocument()
 const target = document.config.targets.find(target=>target.path===path)
 assert.ok(target)
 assert.equal(target.pendingSkillImport,true)
 assert.ok((await mock.GetEnvironmentTargets()).some(view=>view.target.id===target.id))
 for (let i=0;i<2;i++) {
  const scanned = await completeDemoScan(()=>mock.StartEnvironmentResourceScan({revision:document.revision,roots:[path]}))
  assert.equal(scanned.result.candidates.length,1)
  assert.deepEqual(scanned.result.imported,[])
  document = await mock.GetEnvironmentDocument()
  if (i===1) {
   const candidate = scanned.result.candidates[0]
   document = await mock.AcceptEnvironmentTargetCandidate({revision:document.revision,candidateId:candidate.id,skillPaths:candidate.skills.map(skill=>skill.path)})
   assert.equal(document.config.targets.filter(target=>target.path===path).length,1)
   assert.equal(document.config.targets.find(item=>item.id===target.id)?.pendingSkillImport,false)
  }
 }
 const accepted = await completeDemoScan(()=>mock.StartEnvironmentResourceScan({revision:document.revision,roots:[path]}))
 assert.deepEqual(accepted.result.candidates,[])
 assert.ok(accepted.result.existing.some(skill=>skill.name==='review'))
 const nativePath = '/Users/demo/native-only-project'
 document = await mock.GetEnvironmentDocument()
 const native = await completeDemoScan(()=>mock.StartEnvironmentResourceScan({revision:document.revision,roots:[nativePath]}))
 const after = await mock.GetEnvironmentDocument()
 assert.ok(after.config.targets.some(target=>target.path===nativePath && target.pendingSkillImport))
 await assert.rejects(mock.AcceptEnvironmentTargetCandidate({revision:document.revision,candidateId:native.result.candidates[0].id,skillPaths:[]}),/environment_stale/)
})

test('demo scan registration respects cancellation and revisions at publication', async () => {
 for (const kind of ['settings','native']) {
  const path = `/Users/demo/stale-${kind}-scan`
  const document = await mock.GetEnvironmentDocument()
  const result = await completeDemoScan(async () => {
   if (kind==='settings') await mock.StartEnvironmentPoolScan([path],document.revision)
   else await mock.StartEnvironmentResourceScan({revision:document.revision,roots:[path]})
   await mock.SaveEnvironmentDefaults({revision:document.revision,git:{}})
  })
  assert.equal(result.error,'environment_stale')
  assert.equal((await mock.GetEnvironmentDocument()).config.targets.some(target=>target.path===path),false)
 }
 const document = await mock.GetEnvironmentDocument()
 const path = '/Users/demo/canceled-parity-scan'
 const canceled = await completeDemoScan(async () => {
  const id = await mock.StartEnvironmentResourceScan({revision:document.revision,roots:[path]})
  assert.equal(await mock.CancelEnvironmentScan(id),true)
 })
 assert.equal(canceled.result.canceled,true)
 assert.deepEqual(await mock.GetEnvironmentDocument(),document)
})

// These API fixtures must remain entirely in memory: even the command and URL
// below are inert values, never executable demo integrations.
test('launch ENV demo CRUD is revision safe, validates input, and returns isolated snapshots', async () => {
 let document=await mock.GetEnvironmentDocument()
 const before=document.revision
 document=await mock.SaveEnvironmentLaunchEnvPreset({revision:before,name:' Demo snapshot ',env:{EMPTY:'',TOKEN:'a=b'}})
 const preset=document.config.presets.at(-1)
 assert.equal(preset.name,'Demo snapshot')
 assert.deepEqual(preset.launchEnv,{EMPTY:'',TOKEN:'a=b'})
 preset.launchEnv.TOKEN='changed locally'
 assert.equal((await mock.GetEnvironmentDocument()).config.presets.at(-1).launchEnv.TOKEN,'a=b')
 await assert.rejects(mock.DeleteEnvironmentLaunchEnvPreset({revision:before,id:preset.id}),/environment_stale/)
 await assert.rejects(mock.SaveEnvironmentLaunchEnvPreset({revision:document.revision,name:'Demo snapshot',env:{}}),/invalid_environment/)
 await assert.rejects(mock.SaveEnvironmentLaunchEnvPreset({revision:document.revision,name:'Invalid',env:{'BAD-KEY':'x'}}),/invalid_environment/)
 document=await mock.SaveEnvironmentLaunchEnvPreset({revision:document.revision,id:preset.id,name:'Demo empty',env:{}})
 assert.deepEqual(document.config.presets.find((item)=>item.id===preset.id).launchEnv,{})
 document=await mock.DeleteEnvironmentLaunchEnvPreset({revision:document.revision,id:preset.id})
 assert.equal(document.config.presets.find((item)=>item.id===preset.id).launchEnv,null)
})

test('MCP demo resources are cloned, validated and protected by tool preset references', async () => {
 let document=await mock.GetEnvironmentDocument()
 const request={revision:document.revision,server:{name:'demo-inert',transport:'stdio',command:'demo-never-run',args:['--demo'],env:{TOKEN:'synthetic'}}}
 document=await mock.SaveEnvironmentMCPServer(request)
 const server=document.config.resources.mcpServers.at(-1)
 request.server.args.push('--changed')
 assert.deepEqual(server.args,['--demo'])
 document=await mock.SaveEnvironmentPreset({revision:document.revision,name:'Demo tools',tools:{claude:{settings:{model:'demo-model'},mcpServerIds:[server.id]}}})
 const preset=document.config.presets.at(-1)
 await assert.rejects(mock.DeleteEnvironmentMCPServer(document.revision,server.id),/preset_in_use/)
 document=await mock.SaveEnvironmentPreset({revision:document.revision,id:preset.id,tools:{}})
 document=await mock.DeleteEnvironmentMCPServer(document.revision,server.id)
 assert.equal(document.config.resources.mcpServers.some((item)=>item.id===server.id),false)
 await assert.rejects(mock.SaveEnvironmentMCPServer({revision:document.revision,server:{name:'bad',transport:'http',url:'file:///tmp/demo'}}),/invalid_environment/)
})

test('tool demo previews are exact, revision checked, independently retained and guarded on rollback', async () => {
 let document=await mock.GetEnvironmentDocument()
 document=await mock.SaveEnvironmentPreset({revision:document.revision,name:'Demo native tools',tools:{claude:{settings:{model:'synthetic-model'},mcpServerIds:[]}}})
 const presetId=document.config.presets.at(-1).id
 const request={targetId:'target_user',presetId,tool:'claude'}
 const plan=await mock.PlanEnvironmentTool(request)
 assert.equal(plan.revision,document.revision)
 assert.ok(plan.files.length)
 assert.ok(plan.files.every((file)=>file.path.startsWith('/Users/demo/')))
 const forged=structuredClone(plan);forged.files[0].afterContent='forged'
 await assert.rejects(mock.ApplyEnvironmentToolPlan(forged),/stale_plan/)
 const result=await mock.ApplyEnvironmentToolPlan(plan)
 assert.equal(result.status,'success')
 await assert.rejects(mock.ApplyEnvironmentToolPlan(plan),/stale_plan/)
 const history=await mock.GetEnvironmentToolHistory('target_user','claude')
 assert.equal(history[0].id,result.id)
 history[0].plan.files[0].afterContent='local mutation'
 assert.equal((await mock.GetEnvironmentToolHistory('target_user','claude'))[0].plan.files[0].afterContent,plan.files[0].afterContent)
 const stale=await mock.PlanEnvironmentTool(request)
 document=await mock.SaveEnvironmentPreset({revision:document.revision,id:presetId,name:'Renamed native tools'})
 await assert.rejects(mock.ApplyEnvironmentToolPlan(stale),/environment_stale/)
 const second=await mock.PlanEnvironmentTool(request)
 await mock.ApplyEnvironmentToolPlan(second)
 assert.equal((await mock.RollbackEnvironmentTool(result.id)).status,'success')
 const blocked=await mock.PlanEnvironmentTool({...request,targetId:'target_system'})
 assert.ok(blocked.blockers.length)
 await assert.rejects(mock.ApplyEnvironmentToolPlan(blocked),/stale_plan/)
 assert.equal((await mock.GetEnvironmentToolHistory('target_user','codex')).length,0)
})

test('shared resource scan imports synthetic MCP from the requested scope and deduplicates repeats', async () => {
 const scan = async (includeUser) => {
  const document=await mock.GetEnvironmentDocument()
  let finish
  const done=new Promise(resolve=>{finish=resolve})
  const stop=EventsOn('projectenv:scan-complete',finish)
  try {await mock.StartEnvironmentResourceScan({revision:document.revision,includeUser,roots:[]});return await done}
  finally {stop()}
 }
 const skipped=await scan(false)
 assert.deepEqual(skipped.result.mcpImported,[])
 const scanned=await scan(true)
 assert.ok(scanned.result.mcpImported.some(server=>server.name==='demo-native-context'))
 const document=await mock.GetEnvironmentDocument()
 assert.ok(document.config.resources.mcpServers.some(server=>server.name==='demo-native-context'))
 const repeated=await scan(true)
 assert.deepEqual(repeated.result.mcpImported,[])
 assert.ok(repeated.result.mcpExisting.some(server=>server.name==='demo-native-context'))
})

test('MCP import reads synthetic native state and only saves document resources', async () => {
 let document=await mock.GetEnvironmentDocument()
 document=await mock.ImportEnvironmentToolMCPServers({revision:document.revision,targetId:'target_user',tool:'claude'})
 assert.ok(document.config.resources.mcpServers.some((server)=>server.name==='demo-native-context'))
 const count=document.config.resources.mcpServers.length
 document=await mock.ImportEnvironmentToolMCPServers({revision:document.revision,targetId:'target_user',tool:'claude'})
 assert.equal(document.config.resources.mcpServers.length,count)
 await assert.rejects(mock.ImportEnvironmentToolMCPServers({revision:'stale',targetId:'target_user',tool:'claude'}),/environment_stale/)
})

test('all tool formats preview synthetic MCP and rollback rejects later native changes', async () => {
 let document=await mock.GetEnvironmentDocument()
 document=await mock.SaveEnvironmentMCPServer({revision:document.revision,server:{name:'demo-format',transport:'http',url:'https://format.example.test/mcp',headers:{'X-Demo':'synthetic'}}})
 const server=document.config.resources.mcpServers.at(-1)
 document=await mock.SaveEnvironmentPreset({revision:document.revision,name:'Demo formats',tools:Object.fromEntries(['codex','claude','antigravity'].map((tool)=>[tool,{settings:{},mcpServerIds:[server.id]}]))})
 const presetId=document.config.presets.at(-1).id
 for (const tool of ['codex','claude','antigravity']) {
  const plan=await mock.PlanEnvironmentTool({targetId:'target_user',presetId,tool})
  assert.equal(plan.blockers.length,0)
  assert.match(plan.files[0].afterContent,tool==='codex'?/mcp_servers\./: /mcpServers/)
  if (tool==='antigravity') assert.match(plan.files[0].afterContent,/serverUrl/)
  if (tool==='codex') assert.match(plan.files[0].afterContent,/http_headers/)
  const applied=await mock.ApplyEnvironmentToolPlan(plan)
  document=await mock.SaveEnvironmentMCPServer({revision:document.revision,server:{...server,url:`https://${tool}.example.test/updated`}})
  const changed=await mock.PlanEnvironmentTool({targetId:'target_user',presetId,tool})
  const later=await mock.ApplyEnvironmentToolPlan(changed)
  await assert.rejects(mock.RollbackEnvironmentTool(applied.id),/stale_plan/)
  await mock.RollbackEnvironmentTool(later.id)
  await mock.RollbackEnvironmentTool(applied.id)
  assert.equal((await mock.GetEnvironmentToolHistory('target_user',tool)).find((item)=>item.id===applied.id).rolledBack,true)
 }
})

test('Settings demo scan imports typed AI fields and exact pool references override cached snapshots', async () => {
 let document = await mock.GetEnvironmentDocument()
 document = await mock.SaveEnvironmentSettingFields({ revision: document.revision, fields: effectiveSettingFields(document.config.settingFields).map(field => ({ ...field, enabled: true })) })
 const scanned = await completeDemoScan(() => mock.StartEnvironmentPoolScan([], document.revision))
 assert.equal(scanned.error, undefined)
 document = await mock.GetEnvironmentDocument()
 const added = document.config.resources.settings.filter(item => ['claude', 'antigravity', 'codex'].includes(item.adapter))
 assert.ok(added.some(item => item.adapter === 'claude' && item.field === 'alwaysThinkingEnabled' && item.value === 'true'))
 assert.ok(added.some(item => item.adapter === 'antigravity' && item.field === 'permissions'))
 assert.ok(added.some(item => item.adapter === 'codex' && item.field === 'connection.apiKey'))
 const key = document.config.resources.settings.find(item => item.adapter === 'codex' && item.field === 'connection.apiKey')
 const model = document.config.resources.settings.find(item => item.adapter === 'claude' && item.field === 'model')
 const thinking = document.config.resources.settings.find(item => item.adapter === 'claude' && item.field === 'alwaysThinkingEnabled')
 document = await mock.SaveEnvironmentPreset({revision: document.revision, name:'Exact scanned tool pool', tools:{
  codex:{connection:{apiKey:'stale-cache'},poolItemIds:{'connection.apiKey':key.id}},
  claude:{settings:{model:'stale-cache',alwaysThinkingEnabled:false},poolItemIds:{model:model.id,alwaysThinkingEnabled:thinking.id}},
 }})
 const presetId = document.config.presets.at(-1).id
 assert.deepEqual((await mock.PlanEnvironmentTool({targetId:'target_user',presetId,tool:'codex'})).environment,{OPENAI_API_KEY:key.value})
 const plan = await mock.PlanEnvironmentTool({targetId:'target_user',presetId,tool:'claude'})
 assert.equal(plan.blockers.length,0)
 assert.equal(JSON.parse(plan.files[0].afterContent).model,model.value)
 assert.equal(JSON.parse(plan.files[0].afterContent).alwaysThinkingEnabled,true)
 const repeated = await completeDemoScan(() => mock.StartEnvironmentPoolScan([], document.revision))
 assert.deepEqual(repeated.result.poolImport.addedItemIds,[])
 assert.ok(repeated.result.poolImport.existing > 0)
 assert.equal((await mock.GetEnvironmentDocument()).config.resources.settings.length,document.config.resources.settings.length)
})

test('tool pool demo validates typed values, canonical objects and exact references before saving', async () => {
 let document = await mock.GetEnvironmentDocument()
 document = await mock.SaveEnvironmentPoolItem({revision:document.revision,adapter:'claude',field:'env',value:'{ "Z": "last", "A": "first" }'})
 const env = document.config.resources.settings.at(-1)
 assert.equal(env.value,'{"A":"first","Z":"last"}')
 await assert.rejects(mock.SaveEnvironmentPoolItem({revision:document.revision,adapter:'claude',field:'env',value:'{"Z":"last","A":"first"}'}),/duplicate_pool_item/)
 for (const item of [
  {adapter:'claude',field:'alwaysThinkingEnabled',value:'"true"'},
  {adapter:'claude',field:'env',value:'[]'},
  {adapter:'antigravity',field:'permissions',value:'{"allow":[3]}'},
  {adapter:'codex',field:'connection.baseUrl',value:'file:///tmp/demo'},
 ]) await assert.rejects(mock.SaveEnvironmentPoolItem({revision:document.revision,...item}),/invalid_environment/)
 for (const refs of [{model:env.id},{env:'missing-pool-resource'}]) {
  await assert.rejects(mock.SaveEnvironmentPreset({revision:document.revision,name:'Invalid exact refs',tools:{claude:{poolItemIds:refs}}}),/pool_reference_mismatch|pool_item_not_found/)
 }
 assert.equal((await mock.GetEnvironmentDocument()).revision,document.revision)
})

test('inline tool pool owners protect resources while replacements move only selected preset references', async () => {
 let document = await mock.GetEnvironmentDocument()
 document = await mock.SaveEnvironmentPoolItem({revision:document.revision,adapter:'claude',field:'model',value:'demo-inline-pool-model'})
 const source = document.config.resources.settings.at(-1)
 const tool = {claude:{settings:{model:'stale'},poolItemIds:{model:source.id}}}
 document = await mock.SaveEnvironmentPreset({revision:document.revision,name:'Selected pool consumer',tools:tool})
 const presetId = document.config.presets.at(-1).id
 document = await mock.SaveEnvironmentDefaults({revision:document.revision,tools:tool})
 for (const operation of [mock.DeleteEnvironmentPoolItem,mock.IgnoreEnvironmentPoolItem]) {
  await assert.rejects(operation({revision:document.revision,id:source.id}),/pool_item_in_use/)
 }
 await assert.rejects(mock.SaveEnvironmentPoolItem({revision:document.revision,...source,value:'demo-forbidden-edit'}),/pool_item_in_use/)
 const replacement = {revision:document.revision,id:source.id,adapter:'claude',field:'model',value:'demo-replacement-model',presetIds:[presetId]}
 await assert.rejects(mock.ReplaceEnvironmentPoolItem({...replacement,deleteSource:true}),/pool_item_in_use/)
 document = await mock.ReplaceEnvironmentPoolItem({...replacement,deleteSource:false})
 const target = document.config.resources.settings.find(item => item.value === replacement.value)
 assert.equal(document.config.presets.find(item => item.id === presetId).tools.claude.poolItemIds.model,target.id)
 assert.equal(document.config.defaults.tools.claude.poolItemIds.model,source.id)
 const preview = await mock.PlanEnvironmentTool({targetId:'target_user',presetId,tool:'claude'})
 assert.equal(JSON.parse(preview.files[0].afterContent).model,target.value)
 document = await mock.SaveEnvironmentDefaults({revision:document.revision,tools:{}})
 document = await mock.DeleteEnvironmentPoolItem({revision:document.revision,id:source.id})
 assert.ok(!document.config.resources.settings.some(item => item.id === source.id))
})

test('rule and target inline exact references protect pool values independently of presets', async () => {
 for (const kind of ['rule','target']) {
  let document = await mock.GetEnvironmentDocument()
  document = await mock.SaveEnvironmentPoolItem({revision:document.revision,adapter:'claude',field:'language',value:`demo-${kind}-language`})
  const source = document.config.resources.settings.at(-1)
  const tools = {claude:{poolItemIds:{language:source.id}}}
  let ownerId
  if (kind === 'rule') {
   document = await mock.SaveEnvironmentRule({revision:document.revision,name:'Inline pool rule',path:'/Users/demo/inline-pool-rule',tools})
   ownerId = document.config.rules.at(-1).id
  } else {
   ownerId = 'target_user'
   document = await mock.UpdateEnvironmentTarget({revision:document.revision,id:ownerId,tools})
  }
  for (const operation of [mock.DeleteEnvironmentPoolItem,mock.IgnoreEnvironmentPoolItem]) {
   await assert.rejects(operation({revision:document.revision,id:source.id}),/pool_item_in_use/)
  }
  await assert.rejects(mock.ReplaceEnvironmentPoolItem({revision:document.revision,id:source.id,adapter:'claude',field:'language',value:`replacement-${kind}`,presetIds:[],deleteSource:true}),/pool_item_in_use/)
  document = kind === 'rule'
   ? await mock.SaveEnvironmentRule({revision:document.revision,id:ownerId,tools:{}})
   : await mock.UpdateEnvironmentTarget({revision:document.revision,id:ownerId,tools:{}})
  document = await mock.DeleteEnvironmentPoolItem({revision:document.revision,id:source.id})
 }
})

test('synthetic Settings scans respect ignored identities and restore exact typed resources', async () => {
 let document = await mock.GetEnvironmentDocument()
 const item = document.config.resources.settings.find(item => item.adapter === 'antigravity' && item.field === 'notifications')
 assert.ok(item)
 document = await mock.IgnoreEnvironmentPoolItem({revision:document.revision,id:item.id})
 const scanned = await completeDemoScan(() => mock.StartEnvironmentPoolScan([],document.revision))
 assert.ok(scanned.result.poolImport.ignored > 0)
 document = await mock.GetEnvironmentDocument()
 assert.ok(!document.config.resources.settings.some(candidate => candidate.adapter === item.adapter && candidate.field === item.field && candidate.value === item.value))
 document = await mock.RestoreIgnoredEnvironmentPoolItem({revision:document.revision,adapter:item.adapter,field:item.field,value:item.value})
 const restored = document.config.resources.settings.find(candidate => candidate.adapter === item.adapter && candidate.field === item.field && candidate.value === item.value)
 assert.ok(restored)
 assert.notEqual(restored.id,item.id)
 assert.ok(!document.config.resources.ignoredSettings.some(candidate => candidate.adapter === item.adapter && candidate.field === item.field && candidate.value === item.value))
})

test('Antigravity native empty settings remain valid pool resources in the demo', async () => {
 let document = await mock.GetEnvironmentDocument()
 for (const field of ['model','modelProvider','agentMode']) {
  document = await mock.SaveEnvironmentPoolItem({revision:document.revision,adapter:'antigravity',field,value:''})
  const item = document.config.resources.settings.at(-1)
  assert.equal(item.value,'')
  document = await mock.SaveEnvironmentPreset({revision:document.revision,name:`Empty agy ${field}`,tools:{antigravity:{poolItemIds:{[field]:item.id}}}})
  const presetId = document.config.presets.at(-1).id
  const plan = await mock.PlanEnvironmentTool({targetId:'target_user',presetId,tool:'antigravity'})
  assert.equal(plan.blockers.length,0)
  assert.equal(JSON.parse(plan.files[0].afterContent)[field],'')
 }
 await assert.rejects(mock.SaveEnvironmentPoolItem({revision:document.revision,adapter:'antigravity',field:'connection.apiKey',value:''}),/invalid_environment/)
})
