<script setup>
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { FolderOpen, History, Plus, RefreshCw, Search, Workflow } from 'lucide-vue-next'
import AppIcon from '../ui/AppIcon.vue'
import AppButton from '../ui/AppButton.vue'
import EnvironmentTargetDrawer from './EnvironmentTargetDrawer.vue'
import { normalizeTargetView, targetStatus, isEnvironmentStaleError, mergeTargetHistory } from '../../projectEnvironmentUi.js'
const props = defineProps({
  targets: { type: Array, default: () => [] }, document: { type: Object, required: true }, plans: { type: Array, default: () => [] }, results: { type: Array, default: () => [] }, planning: Boolean,
  pickDirectory: { type: Function, required: true }, addTarget: { type: Function, required: true }, saveTarget: { type: Function, required: true }, removeTarget: { type: Function, required: true }, refreshTargets: { type: Function, required: true }, loadHistory: { type: Function, required: true }, rollback: { type: Function, required: true },
})
const emit = defineEmits(['preview'])
const { t } = useI18n()
const search = ref(''), selectedId = ref(''), pendingPath = ref(''), pendingName = ref(''), busy = ref(false), error = ref(''), history = ref([]), historyError = ref('')
const errorMessage = computed(() => isEnvironmentStaleError(error.value) ? t('environments.pool.errors.stale') : String(error.value?.message || error.value || ''))
const historyErrorMessage = computed(() => isEnvironmentStaleError(historyError.value) ? t('environments.pool.errors.stale') : String(historyError.value?.message || historyError.value || ''))
const label = (view) => view.target.kind === 'directory' ? view.target.name || view.target.path : t(`environments.targets.${view.target.kind}`)
const effectiveLocation = (view) => view.locations.find((location) => location.role === 'primary')?.path || view.target.path
const rows = computed(() => props.targets.map(normalizeTargetView).sort((a, b) => {
  const rank = { user: 0, system: 1, directory: 2 }
  return (rank[a.target.kind] ?? 3) - (rank[b.target.kind] ?? 3) || (a.target.name || a.target.path).localeCompare(b.target.name || b.target.path, 'en', { numeric: true, sensitivity: 'base' }) || a.target.path.localeCompare(b.target.path, 'en') || a.target.id.localeCompare(b.target.id, 'en')
}))
const visible = computed(() => rows.value.filter((row) => [label(row), ...row.locations.map((location) => location.path)].some((value) => value.toLowerCase().includes(search.value.trim().toLowerCase()))))
const selected = computed(() => rows.value.find((row) => row.target.id === selectedId.value))
const planFor = (id) => props.plans.find((plan) => (plan.target || plan.Target)?.id === id || (plan.target || plan.Target)?.ID === id)
const visibleHistory = computed(() => mergeTargetHistory(history.value, props.results.filter((result) => (result.targetId || result.TargetID) === selectedId.value)))
const resultFor = (id) => props.results.find((result) => (result.targetId || result.TargetID) === id)
const status = (row) => targetStatus(row, planFor(row.target.id), resultFor(row.target.id))
const source = (row) => {
  const value = row.effectiveSource
  if (value.kind === 'target') return t('environments.targets.manual')
  if (value.kind === 'rule') return [t('environments.targets.rule'), value.name || value.id, props.document.config.rules.find((rule) => rule.id === value.id)?.path].filter(Boolean).join(' · ')
  return t('environments.targets.unbound')
}
async function open(row) {
  selectedId.value = row.target.id; history.value = []; historyError.value = ''
  try {
    const records = await props.loadHistory(row.target.id)
    if (selectedId.value === row.target.id) history.value = records || []
  } catch (cause) { if (selectedId.value === row.target.id) historyError.value = cause }
}
async function pick() {
  if (busy.value) return
  busy.value = true; error.value = ''
  try { const path = await props.pickDirectory(); if (path) { pendingPath.value = path; pendingName.value = path.split(/[\\/]/).filter(Boolean).at(-1) || '' } }
  catch (cause) { error.value = cause }
  finally { busy.value = false }
}
async function confirmAdd() {
  if (!pendingPath.value || busy.value) return
  busy.value = true; error.value = ''
  try { await props.addTarget({ path: pendingPath.value, name: pendingName.value }); pendingPath.value = '' }
  catch (cause) { error.value = cause }
  finally { busy.value = false }
}
async function refresh() {
  if (busy.value) return
  busy.value = true; error.value = ''
  try { await props.refreshTargets() } catch (cause) { error.value = cause } finally { busy.value = false }
}
function preview(row) {
  if (!props.planning && row.capabilities.available && status(row) !== 'blocked') emit('preview', [row.target.id])
}
</script>
<template>
  <section class="target-manager">
    <div class="target-toolbar">
      <label class="target-search"><AppIcon :icon="Search" :size="14" /><input v-model="search" :aria-label="t('environments.targets.search')" :placeholder="t('environments.targets.search')"></label>
      <AppButton icon-only size="sm" :disabled="busy" :title="t('environments.targets.rescan')" :aria-label="t('environments.targets.rescan')" @click="refresh"><template #icon><AppIcon :icon="RefreshCw" :size="14" /></template></AppButton>
      <AppButton icon-only size="sm" :disabled="busy" :title="t('environments.targets.add')" :aria-label="t('environments.targets.add')" @click="pick"><template #icon><AppIcon :icon="Plus" :size="14" /></template></AppButton>
    </div>
    <div v-if="errorMessage && !pendingPath" class="target-error" role="alert">{{ errorMessage }}</div>
    <div class="target-table" role="table" :aria-label="t('environments.views.targets')">
      <div class="target-header" role="row"><span>{{ t('environments.targets.target') }}</span><span>{{ t('environments.targets.binding') }}</span><span>{{ t('environments.targets.capabilities') }}</span><span>{{ t('environments.repositories.status') }}</span><span></span></div>
      <div v-for="row in visible" :key="row.target.id" :data-target-id="row.target.id" class="target-row" role="row">
        <div class="target-identity" role="cell"><strong :title="label(row)">{{ label(row) }}</strong><code :title="effectiveLocation(row)">{{ effectiveLocation(row) }}</code></div>
        <div class="target-binding" role="cell"><span :title="document.config.presets.find((preset) => preset.id === row.effectivePresetId)?.name">{{ document.config.presets.find((preset) => preset.id === row.effectivePresetId)?.name || t('environments.targets.unbound') }}</span><small :title="source(row)">{{ source(row) }}</small></div>
        <div class="target-capabilities" role="cell"><span v-if="row.capabilities.git">{{ t('environments.targets.git') }}</span><span v-if="row.capabilities.codex">{{ t('environments.targets.codex') }}</span><span v-if="row.capabilities.skills">{{ t('environments.targets.skills') }}</span></div>
        <span class="target-status" role="cell" :class="status(row)">{{ t(`environments.status.${status(row)}`) }}</span>
        <div class="target-actions" role="cell">
          <AppButton icon-only size="sm" :title="t('environments.targets.openAction', { name: label(row) })" :aria-label="t('environments.targets.openAction', { name: label(row) })" @click="open(row)"><template #icon><AppIcon :icon="FolderOpen" :size="14" /></template></AppButton>
          <AppButton icon-only size="sm" :disabled="planning || !row.capabilities.available || status(row) === 'blocked'" :title="t('environments.targets.previewAction', { name: label(row) })" :aria-label="t('environments.targets.previewAction', { name: label(row) })" @click="preview(row)"><template #icon><AppIcon :icon="Workflow" :size="14" /></template></AppButton>
          <AppButton icon-only size="sm" :title="t('environments.targets.historyAction', { name: label(row) })" :aria-label="t('environments.targets.historyAction', { name: label(row) })" @click="open(row)"><template #icon><AppIcon :icon="History" :size="14" /></template></AppButton>
        </div>
      </div>
      <div v-if="!visible.length" class="target-empty">{{ t('environments.targets.empty') }}</div>
    </div>
    <EnvironmentTargetDrawer v-if="selected" :view="selected" :document="document" :plan="planFor(selectedId)" :result="resultFor(selectedId)" :history="visibleHistory" :history-error="historyErrorMessage" :save="saveTarget" :remove="removeTarget" :rollback="rollback" @close="selectedId = ''" />
    <div v-if="pendingPath" class="add-target-mask">
      <form class="add-target-dialog" role="dialog" :aria-label="t('environments.targets.add')" @submit.prevent="confirmAdd">
        <strong>{{ t('environments.targets.add') }}</strong><code :title="pendingPath">{{ pendingPath }}</code>
        <input v-model="pendingName" :disabled="busy" :aria-label="t('environments.targets.name')">
        <div v-if="errorMessage" role="alert">{{ errorMessage }}</div>
        <div class="add-target-actions"><AppButton size="sm" :disabled="busy" @click="pendingPath = ''">{{ t('common.cancel') }}</AppButton><AppButton size="sm" variant="primary" :disabled="busy" @click="confirmAdd">{{ t('common.confirm') }}</AppButton></div>
      </form>
    </div>
  </section>
</template>
<style scoped>
.target-manager { flex: 1; width: 100%; min-width: 0; min-height: 0; position: relative; display: flex; flex-direction: column; }
.target-toolbar { display: flex; gap: var(--space-4); align-items: center; padding: var(--space-5) var(--space-6); border-bottom: 1px solid var(--border); }
.target-search { flex: 1; min-width: 0; height: 28px; display: flex; align-items: center; gap: var(--space-3); border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0 var(--space-4); color: var(--text-muted); }
.target-search input { width: 100%; min-width: 0; border: 0; background: transparent; outline: 0; color: var(--text); }
.target-table { min-height: 0; overflow: auto; }
.target-header, .target-row { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) minmax(70px, .8fr) 74px 92px; align-items: center; gap: var(--space-4); padding: var(--space-4) var(--space-6); border-bottom: 1px solid var(--border); }
.target-header { color: var(--text-muted); font-size: var(--fs-xs); }
.target-row { min-height: 42px; font-size: var(--fs-xs); }
.target-row:hover { background: var(--elevated); }
.target-identity, .target-binding { min-width: 0; display: grid; gap: var(--space-2); }
.target-identity > *, .target-binding > *, .target-status { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.target-identity code, .target-binding small { color: var(--text-muted); }
.target-capabilities { min-width: 0; display: flex; gap: var(--space-3); flex-wrap: wrap; color: var(--text-secondary); }
.target-actions { display: flex; gap: var(--space-2); }
.target-status.blocked, .target-status.failed, .target-error { color: var(--danger); }
.target-status.drifted, .target-status.stale { color: var(--warning); }
.target-status.consistent { color: var(--success); }
.target-empty, .target-error { padding: var(--space-6); }
.add-target-mask { position: absolute; inset: 0; z-index: var(--z-modal); display: flex; align-items: center; justify-content: center; background: var(--overlay); }
.add-target-dialog { box-sizing: border-box; min-width: 0; width: min(380px, 95%); display: grid; gap: var(--space-5); padding: var(--space-6); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--surface); box-shadow: var(--shadow-lg); }
.add-target-dialog code { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.add-target-dialog input { box-sizing: border-box; width: 100%; min-width: 0; height: 30px; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); padding: 0 var(--space-4); }
.add-target-actions { display: flex; justify-content: flex-end; gap: var(--space-4); }
@media (max-width: 900px) { .target-header, .target-row { grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr) 74px 92px; } .target-capabilities { grid-column: 1 / 3; grid-row: 2; } .target-header > :nth-child(3) { display: none; } .target-actions { grid-column: 4; grid-row: 1 / 3; } .target-status { grid-column: 3; grid-row: 1 / 3; } }
</style>
