import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'

async function mount(overrides = {}) {
  const button = vue.defineComponent({ props: ['disabled'], emits: ['click'], setup: (props, { slots, emit }) => () => vue.h('button', { disabled: props.disabled, onClick: () => emit('click') }, slots.default?.()) })
  const component = compileComponent(await readFile(new URL('./components/environments/EnvironmentGlobalRedistribution.vue', import.meta.url), 'utf8'), {
    vue, 'vue-i18n': { useI18n }, '../ui/AppButton.vue': button,
  })
  const en = (await import('./i18n/messages/en.js')).default
  const changed = []
  const host = mountVueComponent(component, { props: {
    revision: 'rev-1', busy: false,
    prepare: async () => ({ authorizationId: 'auth-1', fingerprint: 'fp-1', ruleCount: 4, targetIds: ['user', 'repo'], reclaimChanges: 2, publishChanges: 1, blockers: [] }),
    apply: async () => ({ id: 'batch-1', phase: 'verified', status: 'success' }),
    loadHistory: async () => [], recover: async () => ({ phase: 'recovering', status: 'restored' }),
    onChanged: value => changed.push(value), ...overrides,
  }, i18n: createI18n({ legacy: false, locale: 'en', messages: { en }, missingWarn: false, fallbackWarn: false }) })
  await vue.nextTick()
  return { host, changed }
}

test('global redistribution previews, requires a second confirmation, and sends only opaque authorization', async () => {
  const applied = []
  const { host, changed } = await mount({ apply: async request => { applied.push(request); return { id: 'batch-1', phase: 'verified', status: 'success' } } })
  try {
    await host.state.prepareOperation()
    await host.state.executeOperation()
    assert.deepEqual(applied, [])
    await host.state.executeOperation()
    assert.deepEqual(applied, [{ authorizationId: 'auth-1', fingerprint: 'fp-1' }])
    assert.equal(changed.at(-1).status, 'success')
    assert.match(host.visibleText(), /verified/)
  } finally { host.unmount() }
})

test('global redistribution history exposes explicit recovery', async () => {
  const recovered = []
  const { host, changed } = await mount({
    loadHistory: async () => [{ id: 'batch-old', createdAt: '2026-12-14', phase: 'publishing', status: 'recovery_required' }],
    recover: async id => { recovered.push(id); return { id, phase: 'recovering', status: 'restored' } },
  })
  try {
    await host.state.refreshHistory()
    await host.state.recoverOperation(host.state.history[0])
    assert.deepEqual(recovered, ['batch-old'])
    assert.equal(changed.at(-1).status, 'restored')
  } finally { host.unmount() }
})
