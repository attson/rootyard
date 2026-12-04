import assert from 'node:assert/strict'
import test from 'node:test'
import { launchEnvPresetText, parseLaunchEnvText, launchEnvDraftRequest, validateLaunchEnvDraft } from './launchEnvPresets.js'
import { envTextToMap } from './envVars.js'
import * as launchEnv from './launchEnvPresets.js'

test('command ENV choices come from unified presets including explicit empty snapshots', () => {
 const document = {config:{presets:[{id:'git',name:'Git only'},{id:'env',name:'Work',launchEnv:{APP_ENV:'test'}},{id:'empty',name:'Empty',launchEnv:{}}]}}
 const choices = launchEnv.launchEnvPresetOptions(document)
 assert.deepEqual(choices,[{id:'env',name:'Work',env:{APP_ENV:'test'}},{id:'empty',name:'Empty',env:{}}])
 choices[0].env.APP_ENV='mutated'
 assert.equal(document.config.presets[1].launchEnv.APP_ENV,'test')
})

test('selection copies sorted ENV text and manual edits stay independent from preset changes and deletion', () => {
 const preset = { id:'p', name:'Local', env:{ Z:'a=b', EMPTY:'', A:'one' } }
 const command = { envText:launchEnvPresetText(preset) }
 assert.equal(command.envText,'A=one\nEMPTY=\nZ=a=b')
 command.envText += '\nMANUAL=yes'
 preset.env.A = 'changed'
 preset.env.NEW = 'new'
 assert.deepEqual(envTextToMap(command.envText),{ A:'one',EMPTY:'',Z:'a=b',MANUAL:'yes' })
 assert.equal('launchEnvPresetId' in command,false)
 assert.equal(launchEnvPresetText({env:{}}),'')
})

test('strict preset parser preserves empty values, equals and spaces, rejecting invalid or ambiguous lines', () => {
 assert.deepEqual(parseLaunchEnvText('EMPTY=\nTOKEN=a=b\r\nPAD= spaces \n'),{env:{EMPTY:'',TOKEN:'a=b',PAD:' spaces '},issue:''})
 for (const text of ['BAD-NAME=x','1BAD=x','MISSING_EQUALS','GOOD=a\nGOOD=b','GOOD=a\u0000b','GOOD=a\rb']) {
  assert.ok(parseLaunchEnvText(text).issue,text)
 }
 assert.deepEqual(parseLaunchEnvText('__proto__=safe').env,JSON.parse('{"__proto__":"safe"}'))
})

test('save requests are independent snapshots and validation rejects duplicate or invalid names', () => {
 const draft={id:'',name:' Local ',envText:'A=one\nEMPTY=\nTOKEN=a=b'}
 const request=launchEnvDraftRequest(draft,'revision')
 assert.deepEqual(request,{revision:'revision',id:'',name:'Local',env:{A:'one',EMPTY:'',TOKEN:'a=b'}})
 draft.envText='A=changed'
 assert.equal(request.env.A,'one')
 assert.equal(validateLaunchEnvDraft(draft,[{id:'existing',name:'Local'}]),'launchEnv.duplicateName')
 for (const name of ['', '  ', 'bad\nname','bad\rname','bad\u0000name']) assert.equal(validateLaunchEnvDraft({...draft,name}),'launchEnv.invalidName')
 assert.equal(validateLaunchEnvDraft({id:'same',name:'Local',envText:''},[{id:'same',name:'Local'}]),'')
 assert.equal(validateLaunchEnvDraft({name:'Valid',envText:'BAD-NAME=x'}),'launchEnv.invalidVariables')
})
