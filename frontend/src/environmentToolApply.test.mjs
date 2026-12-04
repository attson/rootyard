import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'
import * as helpers from './toolPresetUi.js'
import * as ui from './projectEnvironmentUi.js'

async function mount(bindings, props = {}) {
  const button = vue.defineComponent({ props: ['disabled'], emits: ['click'], setup: (props, { slots, emit }) => () => vue.h('button', { disabled: props.disabled, onClick: () => emit('click') }, slots.default?.()) })
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentToolApply.vue', import.meta.url), 'utf8'), {
    vue, 'vue-i18n': { useI18n }, '../../toolPresetUi.js': helpers, '../../projectEnvironmentUi.js': ui,
    '../../../wailsjs/go/main/App': bindings, '../ui/AppButton.vue': button,
    '../../../wailsjs/runtime/runtime': { ClipboardSetText: async () => {} },
  })
  const en = (await import('./i18n/messages/en.js')).default
  const host = mountVueComponent(component, { props: { document: { revision: 'r1', config: { targets: [{ id: 'target_user', kind: 'user', path: '/home/skills' }], presets: [{ id: 'preset_one', name: 'Work', tools: { claude: { settings: {}, mcpServerIds: [] } } }] } }, ...props }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en }, missingWarn: false, fallbackWarn: false }) })
  await vue.nextTick()
  return host
}

test('tool application requires confirmation and sends the exact displayed plan once', async () => {
  const calls = []
  const plan = { id: 'plan1', revision: 'r1', tool: 'claude', targetId: 'target_user', presetId: 'preset_one', files: [{ path: '/safe/.mcp.json', beforeContent: '{}', afterContent: '{"mcpServers":{}}' }], blockers: [] }
  const host = await mount({ PlanEnvironmentTool: async () => plan, ApplyEnvironmentToolPlan: async (value) => { calls.push(JSON.parse(JSON.stringify(value))); return { status: 'success', files: [] } }, GetEnvironmentToolHistory: async () => [], RollbackEnvironmentTool: async () => ({}) })
  try {
    await host.state.preview()
    await host.state.apply()
    assert.equal(calls.length, 0)
    host.state.confirmed = true
    await host.state.apply()
    await host.state.apply()
    assert.deepEqual(calls, [plan])
  } finally { host.unmount() }
})

test('embedded rule tool preview uses only saved rule context, constrains destinations and blocks unsaved changes', async () => {
  const calls = []
  const host = await mount({ PlanEnvironmentTool: async (request) => { calls.push(request); return { id: 'rule-plan', files: [], blockers: [] } }, GetEnvironmentToolHistory: async () => [], ApplyEnvironmentToolPlan: async () => ({}), RollbackEnvironmentTool: async () => ({}) }, {
    ruleId: 'work', fixedTool: 'antigravity', disabled: true,
    document: { revision: 'r1', config: { presets: [], rules: [{ id: 'work', path: '/work', recursive: true, tools: { antigravity: { settings: {}, mcpServerIds: [] } } }], targets: [{ id: 'inside', kind: 'directory', path: '/work/repo' }, { id: 'outside', kind: 'directory', path: '/other' }] } },
  })
  try {
    await host.state.preview()
    assert.equal(calls.length, 0)
    host.props.disabled = false
    await vue.nextTick()
    assert.deepEqual(host.state.targets.map((target) => target.id), ['inside'])
    await host.state.preview()
    assert.deepEqual(calls, [{ ruleId: 'work', targetId: 'inside', tool: 'antigravity' }])
    host.props.disabled = true
    await vue.nextTick()
    assert.equal(host.state.plan, null)
    assert.equal(host.state.canApply, false)
  } finally { host.unmount() }
})

test('changing a destination invalidates a completed preview and ignores an old in-flight response', async () => {
  let complete
  const host = await mount({ PlanEnvironmentTool: () => new Promise((resolve) => { complete = resolve }), GetEnvironmentToolHistory: async () => [], ApplyEnvironmentToolPlan: async () => ({}), RollbackEnvironmentTool: async () => ({}) })
  try {
    const pending = host.state.preview()
    host.state.targetId = 'other'
    await vue.nextTick()
    complete({ id: 'old', files: [], blockers: [] })
    await pending
    assert.equal(host.state.plan, null)
    assert.equal(host.state.confirmed, false)
  } finally { host.unmount() }
})
