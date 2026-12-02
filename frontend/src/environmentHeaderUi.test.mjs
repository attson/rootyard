import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import en from './i18n/messages/en.js'
import zhCN from './i18n/messages/zh-CN.js'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'

test('environment header shows resource and scope counts, updates task status and follows locale', async () => {
  const source = readFileSync(new URL('./components/environments/EnvironmentHeaderStatus.vue', import.meta.url), 'utf8')
  const component = compileComponent(source, { vue, 'vue-i18n': { useI18n } })
  const i18n = createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } })
  const host = mountVueComponent(component, { props: { summary: { settings: 9, skills: 31, presets: 1, targets: 2, changes: 3, phase: 'ready' } }, i18n })
  try {
    assert.match(host.visibleText(), /Settings 9/)
    assert.match(host.visibleText(), /Skills 31/)
    assert.match(host.visibleText(), /Presets 1/)
    assert.match(host.visibleText(), /Locations 2/)
    assert.match(host.visibleText(), /3 changes to apply/)
    host.props.summary = { ...host.props.summary, phase: 'scanning' }; await vue.nextTick()
    assert.match(host.visibleText(), /Scanning/)
    i18n.global.locale.value = 'zh-CN'; await vue.nextTick()
    assert.match(host.visibleText(), /扫描中/)
    assert.match(host.visibleText(), /配置 9/)
    host.props.summary = { ...host.props.summary, phase: 'ready', changes: 0 }; await vue.nextTick()
    assert.match(host.visibleText(), /就绪/)
    assert.doesNotMatch(host.visibleText(), /扫描中|待应用/)
  } finally { host.unmount() }
})
