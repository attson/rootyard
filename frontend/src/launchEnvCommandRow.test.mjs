import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'
import * as launchEnvHelpers from './launchEnvPresets.js'
import * as environmentHelpers from './projectEnvironmentUi.js'
import * as scriptHelpers from './scriptComplete.js'
import { launchEnvMessages } from './launchEnvMessages.js'
import en from './i18n/messages/en.js'

async function mount(bindings) {
  const button = vue.defineComponent({ props: ['disabled'], emits: ['click'], setup: (props, { slots, emit }) => () => vue.h('button', { disabled: props.disabled, onClick: () => emit('click') }, slots.default?.()) })
  const component = compileComponent(await readFile(new URL('./components/CommandRow.vue', import.meta.url), 'utf8'), {
    vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': { FolderOpen: {} },
    '../launchEnvPresets.js': launchEnvHelpers, '../projectEnvironmentUi.js': environmentHelpers, '../scriptComplete.js': scriptHelpers,
    '../../wailsjs/go/main/App': new Proxy(bindings, { get: (object, name) => {
      assert.ok(Object.hasOwn(object, name), `unexpected binding import ${String(name)}`)
      return object[name]
    } }), './ui/AppButton.vue': button, './ui/AppIcon.vue': () => null,
  })
  const host = mountVueComponent(component, { props: { cmd: { id:'default', name:'Dev', cwd:'/project',line:'npm run dev', envText:'ORIGINAL=yes',isDefault:true }, projectPath:'/project' }, i18n:createI18n({ legacy:false,locale:'en',messages:{en:{...en,launchEnv:launchEnvMessages.en}},missingWarn:false,fallbackWarn:false }) })
  await vue.nextTick()
  await vue.nextTick()
  return host
}

const document = () => ({ revision:'r1',config:{ presets:[{id:'env1',name:'Local',launchEnv:{Z:'a=b',EMPTY:'',A:'one'}}] } })
const basicBindings = () => ({ GetEnvironmentDocument:async () => document(), SaveEnvironmentLaunchEnvPreset:async () => { throw new Error('unexpected save') },PickDirectoryFrom:async () => '',ListPackageScripts:async () => [] })

test('CommandRow selection fills its editable textarea and preset changes never rewrite the command snapshot', async () => {
  const host=await mount(basicBindings())
  try {
    assert.equal(host.props.cmd.envText,'ORIGINAL=yes')
    host.state.envChoice='env1'
    host.state.chooseEnvPreset()
    await vue.nextTick()
    assert.equal(host.find((element) => element.type==='textarea').props.value,'A=one\nEMPTY=\nZ=a=b')
    assert.equal(host.state.envChoice,'')
    host.props.cmd.envText+='\nMANUAL=mine'
    host.state.envDocument.config.presets[0].launchEnv.A='changed'
    host.state.envDocument.config.presets=[]
    await vue.nextTick()
    assert.equal(host.props.cmd.envText,'A=one\nEMPTY=\nZ=a=b\nMANUAL=mine')
    assert.equal(Object.hasOwn(host.props.cmd,'launchEnvPresetId'),false)
  } finally { host.unmount() }
})

test('CommandRow save-as sends current text with its document revision and leaves the command editable', async () => {
  const requests=[]
  const bindings=basicBindings()
  bindings.SaveEnvironmentLaunchEnvPreset=async (request) => {
    requests.push(structuredClone(request))
    return {revision:'r2',config:{presets:[...document().config.presets,{id:'created',name:request.name,launchEnv:request.env}]}}
  }
  const host=await mount(bindings)
  try {
    host.props.cmd.envText='TOKEN=a=b\nEMPTY=\nMANUAL=yes'
    host.state.envSaveOpen=true
    host.state.envPresetName=' Snapshot '
    await host.state.saveEnvPreset()
    assert.deepEqual(requests,[{revision:'r1',id:'',name:'Snapshot',env:{TOKEN:'a=b',EMPTY:'',MANUAL:'yes'}}])
    assert.equal(host.props.cmd.envText,'TOKEN=a=b\nEMPTY=\nMANUAL=yes')
    assert.equal(host.state.envSaveOpen,false)
    host.props.cmd.envText+='\nLATER=edit'
    assert.equal(requests[0].env.LATER,undefined)
  } finally { host.unmount() }
})

test('CommandRow stale save retains manual edits and requires reload before another save', async () => {
  const requests=[]
  const bindings=basicBindings()
  bindings.SaveEnvironmentLaunchEnvPreset=async (request) => { requests.push(request);throw new Error('environment configuration changed') }
  const host=await mount(bindings)
  try {
    host.props.cmd.envText='MANUAL=mine'
    host.state.envPresetName='New'
    await host.state.saveEnvPreset()
    assert.equal(host.state.envConflict,true)
    await host.state.saveEnvPreset()
    assert.equal(requests.length,1)
    assert.equal(host.props.cmd.envText,'MANUAL=mine')
    await host.state.loadEnvPresets()
    assert.equal(host.state.envConflict,false)
    assert.equal(host.props.cmd.envText,'MANUAL=mine')
  } finally { host.unmount() }
})
