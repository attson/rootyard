import assert from 'node:assert/strict'
import test from 'node:test'
import * as mock from './mockWailsApp.mjs'
import { EventsOn } from './mockWailsRuntime.mjs'
import { effectiveSettingFields } from '../../../../../frontend/src/settingFields.js'

async function scan(doc) {
 let done
 const complete=new Promise(resolve=>{done=resolve})
 const stop=EventsOn('projectenv:scan-complete',done)
 try {await mock.StartEnvironmentPoolScan([],doc.revision);return await complete} finally {stop()}
}

test('field preferences preserve records and drive typed custom previews and scans',async()=>{
 let doc=await mock.GetEnvironmentDocument()
 const savedBefore=structuredClone(doc.config.resources.settings)
 const fields=effectiveSettingFields(doc.config.settingFields).map(field=>({...field,enabled:false}))
 fields.push({adapter:'claude',key:'statusLine.command',type:'string',enabled:true,sensitive:true,custom:true},{adapter:'codex',key:'features.extra',type:'boolean',enabled:true,sensitive:false,custom:true},{adapter:'git',key:'core.autocrlf',type:'boolean',enabled:true,sensitive:false,custom:true})
 doc=await mock.SaveEnvironmentSettingFields({revision:doc.revision,fields})
 assert.deepEqual(doc.config.resources.settings,savedBefore)
 const emptyScan=await scan(doc)
 assert.equal(emptyScan.result.poolImport.addedItemIds.length,0)
 doc=await mock.GetEnvironmentDocument()
 doc=await mock.SaveEnvironmentPoolItem({revision:doc.revision,adapter:'claude',field:'statusLine.command',value:'synthetic-custom-status'})
 const item=doc.config.resources.settings.at(-1)
 doc=await mock.SaveEnvironmentPreset({revision:doc.revision,name:'Custom managed keys',tools:{claude:{settings:{},poolItemIds:{'statusLine.command':item.id},mcpServerIds:[]},codex:{settings:{'features.extra':false},mcpServerIds:[]}}})
 const presetId=doc.config.presets.at(-1).id
 const claude=await mock.PlanEnvironmentTool({targetId:'target_user',presetId,tool:'claude'})
 assert.equal(claude.blockers.length,0)
 assert.equal(JSON.parse(claude.files[0].afterContent).statusLine.command,'synthetic-custom-status')
 await mock.ApplyEnvironmentToolPlan(claude)
 const codex=await mock.PlanEnvironmentTool({targetId:'target_user',presetId,tool:'codex'})
 assert.equal(codex.blockers.length,0)
 assert.ok(codex.files[0].afterContent.includes('"features"."extra" = false'))
 await mock.ApplyEnvironmentToolPlan(codex)
 const scanned=await scan(await mock.GetEnvironmentDocument())
 assert.ok(scanned.result.poolImport.existing>=1)
 doc=await mock.GetEnvironmentDocument()
 assert.ok(doc.config.resources.settings.some(row=>row.adapter==='codex'&&row.field==='features.extra'&&row.value==='false'))
 await assert.rejects(mock.SaveEnvironmentSettingFields({revision:doc.revision,fields:doc.config.settingFields.filter(field=>field.key!=='statusLine.command')}),/saved values|in_use/)
 await assert.rejects(mock.SaveEnvironmentSettingFields({revision:'old',fields:doc.config.settingFields}),/stale/)
 await assert.rejects(mock.SaveEnvironmentPoolItem({revision:doc.revision,adapter:'git',field:'core.autocrlf',value:'yes'}),/boolean/)
 await assert.rejects(mock.SaveEnvironmentSettingFields({revision:doc.revision,fields:[...doc.config.settingFields,{adapter:'claude',key:'__proto__.invalid',type:'string',enabled:true,sensitive:false,custom:true}]}),/custom/)
})


test('custom JSON resource metadata saves retain exact large numbers', async () => {
  let doc = await mock.GetEnvironmentDocument()
  const fields = [...effectiveSettingFields(doc.config.settingFields), { adapter: 'claude', key: 'custom.precise', type: 'json', enabled: true, sensitive: false, custom: true }]
  doc = await mock.SaveEnvironmentSettingFields({ revision: doc.revision, fields })
  doc = await mock.SaveEnvironmentPoolItem({ revision: doc.revision, adapter: 'claude', field: 'custom.precise', value: '{"n":9007199254740993,"a":1e0}' })
  const item = doc.config.resources.settings.at(-1)
  assert.equal(item.value, '{"a":1,"n":9007199254740993}')
  doc = await mock.SaveEnvironmentPoolItem({ revision: doc.revision, id: item.id, name: 'Metadata only' })
  assert.equal(doc.config.resources.settings.find(row => row.id === item.id).value, '{"a":1,"n":9007199254740993}')
})
