import assert from 'node:assert/strict'
import fs from 'node:fs'
import test from 'node:test'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as appSettings from './appSettings.js'
import en from './i18n/messages/en.js'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'

const read = (name) => fs.readFileSync(new URL(name, import.meta.url), 'utf8')
const appButton = compileComponent(read('./components/ui/AppButton.vue'), { vue })
const settingsDialogSource = read('./components/SettingsDialog.vue')
  .replace('<Transition name="dlg-fade">', '<template>')
  .replace('<Transition name="dlg-pop" appear>', '<template>')
  .replaceAll('</Transition>', '</template>')
const settingsDialog = compileComponent(settingsDialogSource, {
  vue,
  'vue-i18n': { useI18n },
  '../appSettings.js': appSettings,
  './ui/AppButton.vue': appButton,
})

test('factory reset requires a second confirmation before emitting', async () => {
  let resets = 0
  const host = mountVueComponent(settingsDialog, {
    props: {
      show: true,
      settings: appSettings.normalizeAppSettings(),
      onFactoryReset: () => { resets += 1 },
    },
    i18n: createI18n({ legacy: false, locale: 'en', messages: { en } }),
  })
  try {
    const dangerButton = () => host.find((element) => element.type === 'button' && String(element.props.class).includes('variant-danger'))
    assert.ok(dangerButton())
    assert.equal(host.find((element) => element.props.role === 'alertdialog'), undefined)
    dangerButton().props.onClick(new Event('click'))
    await vue.nextTick()
    assert.equal(resets, 0)
    assert.ok(host.find((element) => element.props.role === 'alertdialog'))
    dangerButton().props.onClick(new Event('click'))
    assert.equal(resets, 1)
  } finally { host.unmount() }
})
