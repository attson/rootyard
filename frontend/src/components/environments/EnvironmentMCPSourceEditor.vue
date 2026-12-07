<script setup>
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps({
  mode: { type: String, default: 'legacy' },
  resourceIds: { type: Array, default: () => [] },
  inheritedIds: { type: Array, default: () => [] },
  legacyIds: { type: Array, default: () => [] },
  servers: { type: Array, default: () => [] },
  presetName: { type: String, default: '' },
})
const emit = defineEmits(['mode', 'update:resourceIds'])
const { t } = useI18n()
const search = ref('')
const selected = computed(() => new Set(props.resourceIds))
const visibleServers = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return props.servers
  return props.servers.filter((server) => [server.name, server.description, server.transport, server.command, server.url].filter(Boolean).join(' ').toLowerCase().includes(query))
})
const displayedIDs = computed(() => props.mode === 'inherit' ? props.inheritedIds : props.mode === 'legacy' ? props.legacyIds : props.resourceIds)
const displayedServers = computed(() => displayedIDs.value.map((id) => props.servers.find((server) => server.id === id)).filter(Boolean))

function toggle(id, checked) {
  const next = new Set(props.resourceIds)
  if (checked) next.add(id)
  else next.delete(id)
  emit('update:resourceIds', [...next])
}
</script>

<template>
  <section class="mcp-source" :aria-label="t('environments.rules.mcpSource')">
    <h4>{{ t('environments.rules.mcpSource') }}</h4>
    <div class="source-options segmented" role="group" :aria-label="t('environments.rules.mcpSource')">
      <button v-for="value in ['inherit', 'custom', 'unmanaged']" :key="value" type="button" :class="{ active: mode === value }" :aria-pressed="mode === value" @click="emit('mode', value)">{{ t(`environments.rules.skillSourceModes.${value}`) }}</button>
    </div>

    <p v-if="mode === 'legacy'" class="source-message legacy" role="status">{{ t('environments.rules.legacyMCPSource') }}</p>
    <p v-else-if="mode === 'inherit'" class="source-message">{{ presetName ? t('environments.rules.inheritedMCPSummary', { name: presetName, count: inheritedIds.length }) : t('environments.rules.inheritedMCPUnbound') }}</p>
    <p v-else-if="mode === 'unmanaged'" class="source-message">{{ t('environments.rules.unmanagedMCPSummary') }}</p>
    <template v-else>
      <p class="exact-warning">{{ t('environments.rules.customMCPExact') }}</p>
      <p v-if="!resourceIds.length" class="empty-warning" role="alert">{{ t('environments.rules.customMCPEmpty') }}</p>
      <input v-model="search" class="search" type="search" :placeholder="t('environments.rules.searchMCP')" :aria-label="t('environments.rules.searchMCP')">
      <div v-if="!servers.length" class="source-message">{{ t('environmentTools.noServers') }}</div>
      <div v-else-if="!visibleServers.length" class="source-message">{{ t('environments.rules.noMCPMatches') }}</div>
      <label v-for="server in visibleServers" :key="server.id" class="server-option">
        <input type="checkbox" :checked="selected.has(server.id)" :aria-label="t('environments.rules.includeMCP', { name: server.name })" @change="toggle(server.id, $event.target.checked)">
        <span><strong>{{ server.name }}</strong><small :title="server.description || server.command || server.url">{{ server.description || server.command || server.url }}</small></span>
        <small>{{ server.transport }}</small>
      </label>
    </template>
    <div v-if="mode === 'legacy' || mode === 'inherit'" class="resolved-list">
      <div v-for="server in displayedServers" :key="server.id" class="resolved-row"><strong>{{ server.name }}</strong><small>{{ server.transport }}</small></div>
    </div>
  </section>
</template>

<style scoped>
.mcp-source { display: flex; flex-direction: column; gap: var(--space-4); min-width: 0; padding-block: var(--space-5); border-bottom: 1px solid var(--border); }
h4 { margin: 0; font-size: var(--fs-sm); font-weight: var(--fw-medium); color: var(--text-secondary); }
.source-options { width: fit-content; max-width: 100%; }
.segmented { display: flex; border: 1px solid var(--border); border-radius: var(--radius-sm); overflow: hidden; }
.segmented button { height: 28px; border: 0; border-right: 1px solid var(--border); background: transparent; color: var(--text-muted); cursor: pointer; }
.segmented button:last-child { border-right: 0; }
.segmented button.active { background: var(--selection-bg); color: var(--selection-fg); box-shadow: inset 0 -2px var(--selection-border); font-weight: var(--fw-semibold); }
.source-options button { min-width: 112px; padding-inline: var(--space-5); }
.source-message, .exact-warning, .empty-warning { margin: 0; padding: var(--space-5); overflow-wrap: anywhere; font-size: var(--fs-sm); }
.source-message { border-left: 2px solid var(--border-strong); background: var(--elevated); color: var(--text-muted); }
.legacy { border-color: var(--warning); }
.exact-warning, .empty-warning { border: 1px solid var(--danger-line); border-radius: var(--radius-sm); background: var(--danger-soft); color: var(--danger); }
.search { box-sizing: border-box; width: 100%; height: 32px; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); padding: 0 var(--space-5); font: inherit; }
.server-option { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: var(--space-4); padding: var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-sm); font-size: var(--fs-sm); }
.server-option > span { min-width: 0; display: flex; flex-direction: column; gap: var(--space-1); }
.server-option strong { overflow-wrap: anywhere; }
.server-option small, .resolved-row small { color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.resolved-list { display: grid; gap: var(--space-2); }
.resolved-row { display: flex; justify-content: space-between; gap: var(--space-4); padding: var(--space-3) var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-sm); font-size: var(--fs-sm); }
@media (max-width: 600px) { .source-options { width: 100%; flex-direction: column; } .source-options button { width: 100%; border-right: 0; border-bottom: 1px solid var(--border); } .source-options button:last-child { border-bottom: 0; } }
</style>
