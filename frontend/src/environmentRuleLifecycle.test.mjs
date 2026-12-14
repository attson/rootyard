import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as ui from './projectEnvironmentUi.js'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'

async function mount(overrides = {}) {
  const button = vue.defineComponent({
    props: ['disabled'],
    emits: ['click'],
    setup: (props, { slots, emit }) => () => vue.h('button', { disabled: props.disabled, onClick: () => emit('click') }, slots.default?.()),
  })
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentRuleLifecycle.vue', import.meta.url), 'utf8'), {
    vue,
    'vue-i18n': { useI18n },
    '../ui/AppButton.vue': button,
    '../../projectEnvironmentUi.js': ui,
  })
  const en = (await import('./i18n/messages/en.js')).default
  const applied = []
  const changed = []
  const host = mountVueComponent(component, {
    props: {
      scope: {
        id: 'company', kind: 'directory', name: 'Company',
        targets: [{ id: 'target-one', kind: 'directory', path: '/work/one', available: true }],
        capabilities: [
          { resourceKind: 'settings', inspect: true, reclaim: true, publish: true },
          { resourceKind: 'skills', inspect: true, reclaim: true, publish: true },
          { resourceKind: 'mcp', inspect: true, reclaim: true, publish: true },
        ],
      },
      revision: 'rev-1',
      inspect: async () => ({ targets: [] }),
      preview: async () => ({}),
      prepareReclaim: async request => ({
        authorizationId: 'reclaim-auth', fingerprint: 'reclaim-fp',
        preview: { operation: 'reclaim', targets: [{ targetId: request.targetIds[0], resources: [] }], blockers: [] },
      }),
      applyReclaim: async request => { applied.push(request); return { id: 'operation-1', status: 'success' } },
      preparePublish: async () => ({}),
      applyPublish: async () => ({}),
      loadHistory: async () => [],
      restoreReclaim: async id => ({ id, status: 'restored' }),
      onChanged: value => changed.push(value),
      ...overrides,
    },
    i18n: createI18n({ legacy: false, locale: 'en', messages: { en }, missingWarn: false, fallbackWarn: false }),
  })
  await vue.nextTick()
  return { host, applied, changed }
}

test('rule lifecycle uses the same preview, opaque authorization, confirmation, and restore flow', async () => {
  const restored = []
  const { host, applied, changed } = await mount({
    loadHistory: async () => [{ id: 'operation-old', createdAt: '2026-12-14', status: 'recovery_required' }],
    restoreReclaim: async id => { restored.push(id); return { id, status: 'restored' } },
  })
  try {
    await host.state.previewOperation('reclaim')
    assert.equal(host.state.previewPlan.operation, 'reclaim')
    await host.state.executeReclaim()
    assert.deepEqual(applied, [])
    await host.state.executeReclaim()
    assert.deepEqual(applied, [{ authorizationId: 'reclaim-auth', fingerprint: 'reclaim-fp' }])
    assert.equal(changed.at(-1).status, 'success')

    await host.state.refreshHistory()
    await host.state.restore(host.state.history[0])
    assert.deepEqual(restored, ['operation-old'])
    assert.equal(changed.at(-1).status, 'restored')
  } finally {
    host.unmount()
  }
})

test('changing the selected targets invalidates the prepared authorization', async () => {
  const applied = []
  const { host } = await mount({
    scope: {
      id: 'company', kind: 'directory', name: 'Company',
      targets: [
        { id: 'target-one', kind: 'directory', path: '/work/one', available: true },
        { id: 'target-two', kind: 'directory', path: '/work/two', available: true },
      ],
      capabilities: [],
    },
    applyReclaim: async request => { applied.push(request); return { status: 'success' } },
  })
  try {
    await host.state.previewOperation('reclaim')
    assert.ok(host.state.reclaimPlan)
    host.state.selectedTargetIds = ['target-one']
    await vue.nextTick()
    assert.equal(host.state.reclaimPlan, null)
    assert.equal(host.state.previewPlan, null)
    await host.state.executeReclaim()
    await host.state.executeReclaim()
    assert.deepEqual(applied, [])
  } finally {
    host.unmount()
  }
})

test('editing a rule after preview invalidates the prepared authorization', async () => {
  const applied = []
  const { host } = await mount({
    applyReclaim: async request => { applied.push(request); return { status: 'success' } },
  })
  try {
    await host.state.previewOperation('reclaim')
    assert.ok(host.state.reclaimPlan)
    host.props.dirty = true
    await vue.nextTick()
    assert.equal(host.state.reclaimPlan, null)
    assert.equal(host.state.previewPlan, null)
    await host.state.executeReclaim()
    await host.state.executeReclaim()
    assert.deepEqual(applied, [])
  } finally {
    host.unmount()
  }
})
