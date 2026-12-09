import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import * as vue from 'vue'
import { createI18n, useI18n } from 'vue-i18n'
import * as icons from 'lucide-vue-next'
import { compileComponent, mountVueComponent } from './testUtils/vueComponentHarness.mjs'
import en from './i18n/messages/en.js'
import zhCN from './i18n/messages/zh-CN.js'
import * as toolPresetUi from './toolPresetUi.js'

const flush = async () => { for (let index = 0; index < 4; index++) await vue.nextTick() }
const elementText = (element) => element.type === '#comment' ? '' : element.text + element.children.map(elementText).join('')

async function mountMatrix(modelValue, servers) {
  const source = await readFile(new URL('./components/environments/EnvironmentPresetMCPMatrix.vue', import.meta.url), 'utf8')
  const icon = vue.defineComponent({ setup: () => () => vue.h('span') })
  const component = compileComponent(source, {
    vue,
    'vue-i18n': { useI18n },
    'lucide-vue-next': icons,
    '../ui/AppIcon.vue': icon,
    '../../toolPresetUi.js': toolPresetUi,
  })
  const updates = []
  const managed = []
  let host
  host = mountVueComponent(component, {
    props: {
      modelValue: structuredClone(modelValue),
      servers,
      'onUpdate:modelValue': (value) => {
        updates.push(JSON.parse(JSON.stringify(value)))
        host.props.modelValue = value
      },
      onManage: () => managed.push(true),
    },
    i18n: createI18n({ legacy: false, locale: 'en', messages: { en, 'zh-CN': zhCN } }),
  })
  await flush()
  return { host, updates, managed }
}

const servers = [
  { id: 'readonly-db', name: 'Readonly DB', description: 'Query databases', transport: 'stdio', command: 'readonly-db' },
  { id: 'docs', name: 'Docs', description: 'Search docs', transport: 'http', url: 'https://docs.example.test/mcp' },
]

test('MCP matrix updates one client exactly while preserving settings, references, clients, and missing IDs', async () => {
  const original = {
    codex: { settings: { model: 'gpt-5' }, poolItemIds: { OPENAI_API_KEY: 'key' }, mcpServerIds: ['missing-codex'] },
    claude: { settings: { model: 'sonnet' }, mcpServerIds: ['docs'] },
  }
  const { host, updates } = await mountMatrix(original, servers)
  try {
    assert.deepEqual(updates, [], 'mounting the matrix does not edit the preset')
    assert.match(host.visibleText(), /missing-codex/)

    host.state.search = 'readonly'
    await flush()
    assert.deepEqual(updates, [], 'searching changes only visible rows')

    host.state.toggle('codex', 'readonly-db', true)
    await flush()
    assert.deepEqual(updates.at(-1), {
      codex: {
        settings: { model: 'gpt-5' },
        poolItemIds: { OPENAI_API_KEY: 'key' },
        mcpServerIds: ['missing-codex', 'readonly-db'],
      },
      claude: original.claude,
    })

    host.state.toggle('antigravity', 'readonly-db', true)
    await flush()
    assert.deepEqual(updates.at(-1).antigravity, { settings: {}, mcpServerIds: ['readonly-db'] })
    assert.deepEqual(updates.at(-1).codex.mcpServerIds, ['missing-codex', 'readonly-db'])

    host.state.toggle('antigravity', 'readonly-db', false)
    await flush()
    assert.deepEqual(updates.at(-1).antigravity, { settings: {}, mcpServerIds: [] })
    assert.deepEqual(updates.at(-1).claude, original.claude)
  } finally { host.unmount() }
})

test('MCP matrix renders server rows by client, localizes labels, and manages the empty state', async () => {
  const { host, updates, managed } = await mountMatrix({ claude: { settings: {}, mcpServerIds: ['docs'] } }, servers)
  try {
    const checkbox = (client, server) => host.find((element) => element.type === 'input' && element.props['aria-label'] === `${client} uses ${server}`)
    assert.equal(checkbox('Claude Code', 'Docs').props.checked, true)
    assert.equal(checkbox('Codex', 'Docs').props.checked, false)
    assert.match(host.visibleText(), /Claude Code1/)
    assert.match(host.visibleText(), /Readonly DB/)
    assert.match(host.visibleText(), /https:\/\/docs\.example\.test\/mcp/)
    assert.deepEqual(updates, [])
  } finally { host.unmount() }

  const empty = await mountMatrix({}, [])
  try {
    assert.match(empty.host.visibleText(), /No MCP resources/)
    const action = empty.host.find((element) => element.type === 'button' && elementText(element).includes('Manage MCP resources'))
    assert.ok(action)
    action.props.onClick()
    assert.deepEqual(empty.managed, [true])
  } finally { empty.host.unmount() }
})
