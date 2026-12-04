<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, Radar, Search, X } from 'lucide-vue-next'
import { SaveEnvironmentMCPServer, DeleteEnvironmentMCPServer, GetEnvironmentDocument } from '../../../wailsjs/go/main/App'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import { activateDialogFocus } from '../../projectEnvironmentUi.js'
import { mcpDraft, mcpServerFromDraft, mcpPresetReferences } from '../../toolPresetUi.js'

const props = defineProps({ document: { type: Object, required: true }, scanning: { type: Boolean, default: false } })
const emit = defineEmits(['saved', 'scan'])
const { t } = useI18n()
const draft = ref(mcpDraft())
const search = ref('')
const busy = ref(false)
const error = ref('')
const saved = ref(false)
const confirmDelete = ref(false)
const editorOpen = ref(false)
const drawerRef = ref(null)
const servers = computed(() => props.document.config.resources.mcpServers || [])
const filtered = computed(() => servers.value.filter((server) => `${server.name} ${server.description || ''} ${server.command || ''} ${server.url || ''}`.toLowerCase().includes(search.value.trim().toLowerCase()))
  .map((server) => ({ ...server, presets: mcpPresetReferences(props.document, server.id) })))
const references = computed(() => mcpPresetReferences(props.document, draft.value.id))
function select(server) { if (busy.value) return; draft.value = mcpDraft(server); error.value = ''; saved.value = false; confirmDelete.value = false; editorOpen.value = true }
function closeEditor() { if (!busy.value) { editorOpen.value = false; error.value = ''; confirmDelete.value = false } }
async function mutate(operation) {
  if (busy.value) return
  busy.value = true; error.value = ''; saved.value = false
  try { const next = await operation(); emit('saved', next); saved.value = true; return next }
  catch (cause) {
    error.value = String(cause)
    if (/environment_stale/.test(error.value)) {
      try { emit('saved', await GetEnvironmentDocument()) } catch { /* Preserve original failure for retry. */ }
    }
  } finally { busy.value = false }
}
async function save() {
  let server
  try { server = mcpServerFromDraft(draft.value) }
  catch (cause) { error.value = t(`environmentTools.errors.${cause.message}`); return }
  const next = await mutate(() => SaveEnvironmentMCPServer({ revision: props.document.revision, server }))
  if (next) {
    const current = next.config.resources.mcpServers.find((item) => item.id === server.id) || next.config.resources.mcpServers.at(-1)
    if (current) draft.value = mcpDraft(current)
  }
}
async function remove() {
  if (!draft.value.id || references.value.length) return
  if (!confirmDelete.value) { confirmDelete.value = true; return }
  const next = await mutate(() => DeleteEnvironmentMCPServer(props.document.revision, draft.value.id))
  if (next) closeEditor()
}
let releaseFocus = () => {}
watch(drawerRef, (element) => { releaseFocus(); releaseFocus = activateDialogFocus(element, closeEditor) }, { flush: 'post' })
onBeforeUnmount(() => releaseFocus())
</script>

<template>
  <section class="mcp-manager">
    <div class="mcp-toolbar">
      <label class="mcp-search"><AppIcon :icon="Search" :size="14" /><input v-model="search" :placeholder="t('environmentTools.search')" :aria-label="t('environmentTools.search')" /></label>
      <AppButton variant="secondary" size="sm" :disabled="busy" :aria-label="t('common.add')" :title="t('common.add')" @click="select()"><template #icon><AppIcon :icon="Plus" :size="14" /></template>{{ t('common.add') }}</AppButton>
      <AppButton variant="secondary" size="sm" :disabled="busy || scanning" :aria-label="t('environments.resources.scan')" @click="emit('scan')"><template #icon><AppIcon :icon="Radar" :size="14" /></template>{{ t('environments.resources.scan') }}</AppButton>
    </div>
    <p v-if="saved && !editorOpen" class="mcp-feedback muted" role="status">{{ t('environments.saved') }}</p>
    <div class="mcp-scroll">
      <div class="mcp-table" role="table" :aria-label="t('environmentTools.resources')">
        <div class="mcp-row mcp-head" role="row">
          <span role="columnheader">{{ t('common.name') }}</span><span role="columnheader" class="description-cell">{{ t('environmentTools.description') }}</span><span role="columnheader">{{ t('environmentTools.transport') }}</span><span role="columnheader" class="endpoint-cell">{{ t('environmentTools.endpoint') }}</span><span role="columnheader">{{ t('environments.resources.presets') }}</span>
        </div>
        <div v-for="server in filtered" :key="server.id" class="mcp-row" role="row" @click="select(server)">
          <span role="cell"><button type="button" class="mcp-name" :title="server.name" :disabled="busy" @click.stop="select(server)">{{ server.name }}</button></span>
          <span role="cell" class="description-cell" :title="server.description">{{ server.description || '—' }}</span>
          <span role="cell">{{ server.transport }}</span>
          <code role="cell" class="endpoint-cell" :title="server.command || server.url">{{ server.command || server.url }}</code>
          <span role="cell" :title="server.presets.map((preset) => preset.name).join(', ')">{{ server.presets.length }}</span>
        </div>
      </div>
      <p v-if="!filtered.length" class="mcp-empty muted">{{ t('environmentTools.noServers') }}</p>
    </div>
    <div v-if="editorOpen" class="mcp-backdrop" @click.self="closeEditor">
      <section ref="drawerRef" class="mcp-editor" role="dialog" aria-modal="true" tabindex="-1" :aria-label="t(draft.id ? 'environmentTools.editServer' : 'environmentTools.newServer')">
      <header class="editor-heading"><h2>{{ t(draft.id ? 'environmentTools.editServer' : 'environmentTools.newServer') }}</h2><AppButton icon-only size="sm" :disabled="busy" :title="t('common.close')" :aria-label="t('common.close')" @click="closeEditor"><template #icon><AppIcon :icon="X" :size="14" /></template></AppButton></header>
      <div class="editor-body">
      <div v-if="error" class="error" role="alert">{{ error }}</div>
      <div v-if="saved" class="muted" role="status">{{ t('environments.saved') }}</div>
      <fieldset :disabled="busy">
        <label>{{ t('common.name') }}<input v-model="draft.name" /></label>
        <label>{{ t('environmentTools.description') }}<input v-model="draft.description" /></label>
        <label>{{ t('environmentTools.transport') }}<select v-model="draft.transport"><option value="stdio">stdio</option><option value="http">HTTP</option></select></label>
        <template v-if="draft.transport === 'stdio'">
          <label>{{ t('environmentTools.command') }}<input v-model="draft.command" spellcheck="false" placeholder="npx" /></label>
          <label>{{ t('environmentTools.arguments') }}<textarea v-model="draft.argsText" spellcheck="false" :placeholder="t('environmentTools.argumentsHint')" /></label>
          <label>{{ t('environmentTools.variables') }}<textarea v-model="draft.envText" spellcheck="false" placeholder="KEY=value" /></label>
        </template>
        <template v-else>
          <label>{{ t('environmentTools.url') }}<input v-model="draft.url" spellcheck="false" placeholder="https://example.com/mcp" /></label>
          <label>{{ t('environmentTools.headers') }}<textarea v-model="draft.headersText" spellcheck="false" placeholder="Authorization=Bearer ..." /></label>
        </template>
      </fieldset>
      <div v-if="references.length" class="muted">{{ t('environmentTools.referencedBy', { names: references.map((preset) => preset.name).join(', ') }) }}</div>
      </div>
      <footer class="editor-actions"><AppButton v-if="draft.id" variant="secondary" :disabled="busy || references.length > 0" :aria-label="t(confirmDelete ? 'environmentTools.confirmDelete' : 'common.remove')" @click="remove">{{ t(confirmDelete ? 'environmentTools.confirmDelete' : 'common.remove') }}</AppButton><span class="action-spacer"></span><AppButton variant="secondary" :disabled="busy" @click="closeEditor">{{ t('common.cancel') }}</AppButton><AppButton variant="primary" :disabled="busy" @click="save">{{ t('common.save') }}</AppButton></footer>
      </section>
    </div>
  </section>
</template>

<style scoped>
.mcp-manager { width: 100%; min-width: 0; min-height: 0; display: flex; flex-direction: column; overflow: hidden; }
.mcp-toolbar { flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-4); padding: var(--space-5) var(--space-6); }
.mcp-search { flex: 1; min-width: 160px; display: flex; flex-direction: row; align-items: center; gap: var(--space-4); }
.mcp-search input { flex: 1; height: 30px; }
.mcp-scroll { flex: 1; min-height: 0; overflow: auto; }
.mcp-row { display: grid; grid-template-columns: minmax(100px, 1fr) minmax(0, 1.4fr) 84px minmax(0, 1.6fr) 70px; gap: var(--space-6); align-items: center; min-height: 40px; padding: var(--space-3) var(--space-6); border-bottom: 1px solid var(--border); font-size: var(--fs-sm); cursor: pointer; }
.mcp-row > * { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.mcp-row:not(.mcp-head):hover { background: var(--elevated); }
.mcp-head { color: var(--text-muted); cursor: default; }
.mcp-name { max-width: 100%; overflow: hidden; text-overflow: ellipsis; border: 0; padding: 0; background: transparent; color: var(--text); text-align: left; font: inherit; cursor: pointer; }
.mcp-name:hover { color: var(--accent); }
.mcp-name:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.mcp-empty, .mcp-feedback { margin: 0; padding: var(--space-6); }
.mcp-backdrop { position: fixed; inset: 0; z-index: 35; background: var(--overlay); display: flex; justify-content: flex-end; }
.mcp-editor { box-sizing: border-box; width: min(640px, 100%); height: 100%; min-width: 0; display: flex; flex-direction: column; background: var(--surface); border-left: 1px solid var(--border); outline: none; font-size: var(--fs-sm); }
.editor-heading { display: flex; flex: 0 0 auto; align-items: center; justify-content: space-between; gap: var(--space-4); padding: var(--space-6); border-bottom: 1px solid var(--border); }
.editor-heading h2 { margin: 0; min-width: 0; overflow-wrap: anywhere; font-size: var(--fs-md); font-weight: var(--fw-semibold); }
.editor-body { flex: 1; min-height: 0; overflow: auto; display: flex; flex-direction: column; gap: var(--space-5); padding: var(--space-6); }
fieldset { margin: 0; padding: 0; border: 0; min-width: 0; display: flex; flex-direction: column; gap: var(--space-5); }
label { min-width: 0; display: flex; flex-direction: column; gap: var(--space-3); color: var(--text-secondary); font-size: var(--fs-sm); }
input, select, textarea { box-sizing: border-box; width: 100%; min-width: 0; border: 1px solid var(--border-strong); border-radius: var(--radius-md); color: var(--text); background: var(--bg); padding: var(--space-4); font: inherit; }
textarea { min-height: 76px; resize: vertical; font-family: var(--font-mono); }
.editor-actions { display: flex; flex: 0 0 auto; align-items: center; gap: var(--space-4); padding: var(--space-6); border-top: 1px solid var(--border); }
.action-spacer { flex: 1; }
.error { color: var(--danger); overflow-wrap: anywhere; font-size: var(--fs-sm); }
.muted { font-size: var(--fs-sm); color: var(--text-muted); overflow-wrap: anywhere; }
@media (max-width: 900px) { .mcp-row { grid-template-columns: minmax(100px, 1fr) 72px minmax(0, 1.5fr) 56px; gap: var(--space-4); } .description-cell { display: none; } }
@media (max-width: 560px) { .mcp-row { grid-template-columns: minmax(0, 1fr) 72px 48px; } .endpoint-cell { display: none; } }
</style>
