import test from 'node:test'
import * as tokenUi from './tokenEstimateUi.js'
import assert from 'node:assert/strict'
import { skillEstimateBatches, skillEstimatesForResponse, targetEstimateForResponse, tokenEstimateRows, nextTokenEstimateTab, tokenEstimateErrorKey } from './tokenEstimateUi.js'

test('Skill requests deduplicate and respect the backend batch limit', () => {
  const skills = Array.from({ length: 513 }, (_, n) => ({ id: `s${n}`, contentHash: `h${n}` }))
  const batches = skillEstimateBatches([...skills, skills[0]])
  assert.deepEqual(batches.map(batch => batch.length), [256, 256, 1])
})
test('Skill counts require the requested revision and immutable artifact hash', () => {
  const skills = [{ id: 's', contentHash: 'hash' }]
  const response = { revision: 'r', method: 'local-text-v1', skills: [{ skillId: 's', contentHash: 'hash', entryTokens: 12 }] }
  assert.equal(skillEstimatesForResponse(response, 'r', skills).s.entryTokens, 12)
  assert.throws(() => skillEstimatesForResponse({ ...response, revision: 'old' }, 'r', skills), /stale/)
  assert.throws(() => skillEstimatesForResponse({ ...response, skills: [{ skillId: 's', contentHash: 'old' }] }, 'r', skills), /stale/)
  assert.throws(() => skillEstimatesForResponse({ ...response, skills: [] }, 'r', skills), /incomplete_response/)
})
test('target counts reject wrong targets and stale revisions', () => {
  const response = { revision: 'r', method: 'local-text-v1', target: { targetId: 'target', managed: true } }
  assert.equal(targetEstimateForResponse(response, 'r', 'target').managed, true)
  assert.throws(() => targetEstimateForResponse(response, 'r', 'other'), /stale/)
  assert.throws(() => targetEstimateForResponse(response, 'new', 'target'), /stale/)
})
test('scenario totals keep entry, body, optional files and config distinct', () => {
  const estimate = { entryTokens: 10, bodyTokens: 20, additionalTokens: 30, configTokens: 40 }
  assert.deepEqual(tokenEstimateRows(estimate, false).map(row => [row.key, row.count]), [['entry',10],['body',20],['additional',30],['allRead',60]])
  assert.deepEqual(tokenEstimateRows(estimate, true).map(row => [row.key, row.count]), [['entry',10],['body',20],['additional',30],['config',40],['allRead',100]])
  assert.equal(tokenEstimateRows({ entryTokens: NaN, bodyTokens: -5 }, false)[0].count, null)
})
test('drawer tabs wrap across configuration and history only', () => {
  assert.equal(nextTokenEstimateTab('configuration','ArrowRight'),'history')
  assert.equal(nextTokenEstimateTab('history','ArrowRight'),'configuration')
  assert.equal(nextTokenEstimateTab('configuration','ArrowLeft'),'history')
  assert.equal(nextTokenEstimateTab('configuration','End'),'history')
})

test('backend stale errors stay localizable and unknown diagnostics remain raw', () => {
  assert.equal(tokenEstimateErrorKey({ code: 'environment_stale' }), 'tokenEstimates.stale')
  assert.equal(tokenEstimateErrorKey(new Error('environment_stale: configuration changed')), 'tokenEstimates.stale')
  assert.equal(tokenEstimateErrorKey(new Error('disk read failed')), '')
})


test('token counts use K/M in both locales with stable rounding across unit boundaries', () => {
  assert.equal(typeof tokenUi.formatTokenCount, 'function')
  for (const locale of ['en', 'zh-CN']) {
    for (const [count, expected] of [[0,'0'],[145,'145'],[999,'999'],[1000,'1K'],[4663,'4.7K'],[26484,'26.5K'],[31292,'31.3K'],[999949,'999.9K'],[999950,'1M'],[1200000,'1.2M']]) {
      assert.equal(tokenUi.formatTokenCount(count, locale), expected)
    }
    for (const count of [null, undefined, NaN, -1, 0.5, Infinity]) assert.equal(tokenUi.formatTokenCount(count, locale), '—')
  }
})

test('available estimates validate exact observed metadata and keep same-name native paths distinct', () => {
  const skills = [{ path:'/user/review',name:'review',description:'User review',scope:'user' },{path:'/system/review',name:'review',description:'System review',scope:'system'}]
  const response = {revision:'r',method:'local-text-v1',target:{targetId:'target',source:'available'},availableSkills:skills.map((skill,index)=>({...skill,entryTokens:10+index}))}
  const estimate = tokenUi.availableEstimateForResponse(response,'r','target',{skills})
  assert.equal(estimate.availableSkills['/user/review'].entryTokens,10)
  assert.equal(estimate.availableSkills['/system/review'].entryTokens,11)
  for (const change of [{path:'/other/review'},{name:'renamed'},{description:'Changed'},{scope:'project'}]) {
    assert.throws(()=>tokenUi.availableEstimateForResponse({...response,availableSkills:[{...response.availableSkills[0],...change},response.availableSkills[1]]},'r','target',{skills}),/stale/)
  }
  assert.throws(()=>tokenUi.availableEstimateForResponse({...response,target:{targetId:'target',managed:true}},'r','target',{skills}),/stale/)
  assert.throws(()=>tokenUi.availableEstimateForResponse({...response,availableSkills:[response.availableSkills[0]]},'r','target',{skills}),/stale/)
})
