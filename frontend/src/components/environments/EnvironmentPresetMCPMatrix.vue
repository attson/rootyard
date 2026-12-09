<script setup>
import { computed, ref } from 'vue'
import { ExternalLink, Search } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import AppIcon from '../ui/AppIcon.vue'
import { environmentTools, toolNames } from '../../toolPresetUi.js'

const props = defineProps({
  modelValue: { type: Object, default: () => ({}) },
  servers: { type: Array, default: () => [] },
})
const emit = defineEmits(['update:modelValue', 'manage'])
const { t } = useI18n()
const search = ref('')

const filteredServers = computed(() => {
  const query = search.value.trim().toLocaleLowerCase()
  if (!query) return props.servers
  return props.servers.filter((server) => [server.name, server.description, server.command, server.url]
    .some((value) => String(value || '').toLocaleLowerCase().includes(query)))
})

function selectedIDs(client) {
  return props.modelValue?.[client]?.mcpServerIds || []
}

function selectedCount(client) {
  return new Set(selectedIDs(client)).size
}

function missingIDs(client) {
  const available = new Set(props.servers.map((server) => server.id))
  return [...new Set(selectedIDs(client).filter((id) => !available.has(id)))]
}

function endpoint(server) {
  return server.transport === 'http' ? server.url : server.command
}

function toggle(client, serverID, checked) {
  const next = { ...props.modelValue }
  const configuration = next[client] ? { ...next[client] } : { settings: {} }
  const ids = [...new Set(configuration.mcpServerIds || [])]
  configuration.mcpServerIds = checked
    ? ids.includes(serverID) ? ids : [...ids, serverID]
    : ids.filter((id) => id !== serverID)
  next[client] = configuration
  emit('update:modelValue', next)
}
</script>

<template>
  <section class="mcp-matrix">
    <div class="mcp-toolbar">
      <label class="mcp-search">
        <AppIcon :icon="Search" :size="14" />
        <input v-model="search" :aria-label="t('environmentTools.search')" :placeholder="t('environmentTools.search')">
      </label>
      <span v-if="servers.length" class="mcp-total">{{ t('environmentTools.matrix.serverCount', { count: servers.length }) }}</span>
    </div>

    <div v-for="client in environmentTools" :key="client" class="mcp-warning-wrap">
      <p v-if="missingIDs(client).length" class="mcp-warning" role="alert">
        <strong>{{ toolNames[client] }}</strong>
        {{ t('environmentTools.missingServers', { ids: missingIDs(client).join(', ') }) }}
      </p>
    </div>

    <div v-if="servers.length" class="mcp-scroll">
      <div class="mcp-table" role="table" :aria-label="t('environmentTools.matrix.label')">
        <div class="mcp-row mcp-head" role="row">
          <span role="columnheader">{{ t('environmentTools.matrix.server') }}</span>
          <span role="columnheader">{{ t('environmentTools.matrix.connection') }}</span>
          <span v-for="client in environmentTools" :key="client" class="client-head" role="columnheader">
            <strong>{{ toolNames[client] }}</strong>
            <small>{{ selectedCount(client) }}</small>
          </span>
        </div>
        <div v-for="server in filteredServers" :key="server.id" class="mcp-row" role="row">
          <span class="server-cell" role="cell">
            <strong :title="server.name">{{ server.name }}</strong>
            <small :title="server.description">{{ server.description || '—' }}</small>
          </span>
          <span class="endpoint-cell" role="cell">
            <span class="transport">{{ server.transport }}</span>
            <code :title="endpoint(server)">{{ endpoint(server) || '—' }}</code>
          </span>
          <label v-for="client in environmentTools" :key="client" class="choice-cell" role="cell">
            <input
              type="checkbox"
              :checked="selectedIDs(client).includes(server.id)"
              :aria-label="t('environmentTools.matrix.useServer', { client: toolNames[client], server: server.name })"
              @change="toggle(client, server.id, $event.target.checked)"
            >
          </label>
        </div>
        <p v-if="!filteredServers.length" class="mcp-no-results">{{ t('environmentTools.matrix.noResults') }}</p>
      </div>
    </div>

    <div v-else class="mcp-empty">
      <p>{{ t('environmentTools.noServers') }}</p>
      <button type="button" @click="emit('manage')">
        {{ t('environmentTools.matrix.manage') }}
        <AppIcon :icon="ExternalLink" :size="14" />
      </button>
    </div>
  </section>
</template>

<style scoped>
.mcp-matrix { min-width: 0; padding-top: var(--space-5); }
.mcp-toolbar { min-width: 0; display: flex; align-items: center; gap: var(--space-5); margin-bottom: var(--space-5); }
.mcp-search { min-width: 140px; max-width: 420px; flex: 1; height: 32px; display: flex; align-items: center; gap: var(--space-3); padding: 0 var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-sm); color: var(--text-muted); background: var(--bg); }
.mcp-search input { width: 100%; min-width: 0; border: 0; outline: 0; background: transparent; color: var(--text); font: inherit; font-size: var(--fs-sm); }
.mcp-total { color: var(--text-muted); font-size: var(--fs-xs); white-space: nowrap; }
.mcp-warning-wrap:empty { display: none; }
.mcp-warning { margin: 0 0 var(--space-3); padding: var(--space-3) var(--space-4); border-left: 2px solid var(--warning); color: var(--text-secondary); font-size: var(--fs-xs); overflow-wrap: anywhere; }
.mcp-warning strong { margin-right: var(--space-2); color: var(--text); }
.mcp-scroll { width: 100%; max-height: min(60vh, 640px); min-width: 0; overflow: auto; border: 1px solid var(--border); border-radius: var(--radius-sm); box-sizing: border-box; }
.mcp-table { min-width: 720px; }
.mcp-row { min-height: 52px; display: grid; grid-template-columns: minmax(180px, 1.3fr) minmax(220px, 1.7fr) repeat(3, 108px); align-items: center; border-bottom: 1px solid var(--border); }
.mcp-row:last-of-type { border-bottom: 0; }
.mcp-row > * { min-width: 0; padding: var(--space-3) var(--space-5); }
.mcp-head { min-height: 44px; position: sticky; top: 0; z-index: 1; color: var(--text-muted); background: var(--elevated); font-size: var(--fs-xs); }
.client-head { height: 44px; display: flex; align-items: center; justify-content: center; gap: var(--space-2); border-left: 1px solid var(--border); box-sizing: border-box; }
.client-head strong { color: var(--text-secondary); font-weight: var(--fw-medium); }
.client-head small { min-width: 20px; height: 20px; display: inline-flex; align-items: center; justify-content: center; padding: 0 var(--space-2); border: 1px solid var(--border); border-radius: 999px; color: var(--text-muted); box-sizing: border-box; }
.server-cell { display: flex; flex-direction: column; gap: var(--space-1); overflow: hidden; }
.server-cell strong, .server-cell small, .endpoint-cell code { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.server-cell strong { color: var(--text); font-size: var(--fs-sm); font-weight: var(--fw-medium); }
.server-cell small { color: var(--text-muted); font-size: var(--fs-xs); }
.endpoint-cell { display: flex; align-items: center; gap: var(--space-3); overflow: hidden; }
.endpoint-cell code { color: var(--text-secondary); font-size: var(--fs-xs); }
.transport { flex: 0 0 auto; color: var(--text-muted); font-size: var(--fs-xs); text-transform: uppercase; }
.choice-cell { align-self: stretch; display: flex; align-items: center; justify-content: center; border-left: 1px solid var(--border); cursor: pointer; }
.choice-cell:hover { background: var(--elevated); }
.choice-cell input { width: 16px; height: 16px; accent-color: var(--accent); cursor: pointer; }
.mcp-no-results { margin: 0; padding: var(--space-8); color: var(--text-muted); text-align: center; font-size: var(--fs-sm); }
.mcp-empty { padding: var(--space-9); border: 1px dashed var(--border); border-radius: var(--radius-sm); color: var(--text-muted); text-align: center; }
.mcp-empty p { margin: 0 0 var(--space-4); }
.mcp-empty button { display: inline-flex; align-items: center; gap: var(--space-2); padding: 0; border: 0; background: transparent; color: var(--accent); font: inherit; font-size: var(--fs-sm); cursor: pointer; }
.mcp-empty button:hover, .mcp-empty button:focus-visible { text-decoration: underline; }
@media (max-width: 680px) {
  .mcp-toolbar { align-items: stretch; flex-direction: column; gap: var(--space-3); }
  .mcp-search { width: 100%; max-width: none; box-sizing: border-box; }
}
</style>
