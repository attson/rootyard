<script setup>
import { computed, ref, watch } from 'vue'
import { Copy, Edit3, Library, ListPlus, Plus, Radar, RotateCcw, Search, Trash2, XCircle } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import EnvironmentPoolItemDialog from './EnvironmentPoolItemDialog.vue'
import EnvironmentPoolReplaceDialog from './EnvironmentPoolReplaceDialog.vue'
import EnvironmentPoolAddToPresetDialog from './EnvironmentPoolAddToPresetDialog.vue'
import { filterPoolEntries, isEnvironmentStaleError, poolIdentity, poolItemUsage, poolSelectionConflicts } from '../../projectEnvironmentUi.js'

const { t } = useI18n()

const props = defineProps({
  document: { type: Object, required: true },
  saveItem: { type: Function, required: true },
  deleteItem: { type: Function, required: true },
  ignoreItem: { type: Function, required: true },
  restoreItem: { type: Function, required: true },
  replaceItem: { type: Function, required: true },
  savePreset: { type: Function, required: true },
  startScan: { type: Function, required: true },
  scanSummary: { type: Object, default: null },
  scanning: { type: Boolean, default: false },
})

const search = ref('')
const adapterFilter = ref('all')
const fieldFilter = ref('all')
const usageFilter = ref('all')
const statusFilter = ref('active')
const selectedKey = ref('')
const dialogOpen = ref(false)
const dialogMode = ref('create')
const dialogItem = ref(null)
const saving = ref(false)
const confirmAction = ref('')
const errorKey = ref('')
const rawError = ref('')
const selectedIDs = ref(new Set())
const replaceOpen = ref(false)
const addToPresetOpen = ref(false)
const relationshipSaving = ref(false)
const savedWithoutApply = ref(false)

const entries = computed(() => filterPoolEntries(props.document, {
  search: search.value,
  adapter: adapterFilter.value,
  field: fieldFilter.value,
  usage: usageFilter.value,
  status: statusFilter.value,
}))
const selected = computed(() => entries.value.find((entry) => entryKey(entry) === selectedKey.value) || null)
const usage = computed(() => selected.value?.status === 'active'
  ? poolItemUsage(props.document, selected.value.id)
  : { presets: [], defaults: false, rules: [], total: 0 })
const fields = computed(() => {
  const source = statusFilter.value === 'ignored' ? props.document.config.pool.ignored : props.document.config.pool.items
  return [...new Set((source || []).filter((item) => adapterFilter.value === 'all' || item.adapter === adapterFilter.value).map((item) => item.field))].sort()
})
const errorMessage = computed(() => errorKey.value ? t(errorKey.value) : rawError.value)
const selectedItems = computed(() => props.document.config.pool.items.filter((item) => selectedIDs.value.has(item.id)))
const selectionConflicts = computed(() => poolSelectionConflicts(selectedItems.value))

function entryKey(entry) {
  return entry.status === 'active' ? entry.id : entry.identity
}

function selectEntry(entry) {
  selectedKey.value = entryKey(entry)
  confirmAction.value = ''
  clearError()
}

function clearError() {
  errorKey.value = ''
  rawError.value = ''
}

function captureError(error) {
  const code = error?.code ?? error?.Code ?? error?.error?.code
  const keys = {
    duplicate_pool_item: 'environments.pool.errors.duplicate',
    pool_item_in_use: 'environments.pool.errors.inUse',
    pool_reference_mismatch: 'environments.pool.errors.reference',
    pool_item_not_found: 'environments.pool.errors.notFound',
    ignored_pool_item_not_found: 'environments.pool.errors.notFound',
    invalid_environment: 'environments.pool.errors.invalid',
  }
  if (isEnvironmentStaleError(error)) errorKey.value = 'environments.pool.errors.stale'
  else if (keys[code]) errorKey.value = keys[code]
  else rawError.value = String(error?.message || error || '')
}

function openCreate() {
  dialogMode.value = 'create'
  dialogItem.value = null
  dialogOpen.value = true
  clearError()
}

function openEdit() {
  if (!selected.value || selected.value.status !== 'active') return
  if (usage.value.presets.length) {
    replaceOpen.value = true
    clearError()
    return
  }
  dialogMode.value = 'edit'
  dialogItem.value = selected.value
  dialogOpen.value = true
  clearError()
}

function toggleSelection(id) {
  const next = new Set(selectedIDs.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selectedIDs.value = next
  savedWithoutApply.value = false
}

function openAddToPreset() {
  if (!selectedItems.value.length || selectionConflicts.value.length) return
  addToPresetOpen.value = true
  clearError()
}

function openCopy() {
  if (!selected.value || selected.value.status !== 'active') return
  dialogMode.value = 'copy'
  dialogItem.value = selected.value
  dialogOpen.value = true
  clearError()
}

async function saveItem(item) {
  saving.value = true
  clearError()
  try {
    const request = { revision: props.document.revision, ...item }
    if (!request.id) delete request.id
    await props.saveItem(request)
    dialogOpen.value = false
  } catch (error) {
    captureError(error)
  } finally {
    saving.value = false
  }
}

async function deleteItem(id) {
  clearError()
  try {
    await props.deleteItem({ revision: props.document.revision, id })
    selectedKey.value = ''
    confirmAction.value = ''
  } catch (error) {
    captureError(error)
  }
}

async function ignoreItem(id) {
  clearError()
  try {
    await props.ignoreItem({ revision: props.document.revision, id })
    selectedKey.value = ''
    confirmAction.value = ''
  } catch (error) {
    captureError(error)
  }
}

async function restoreItem(item) {
  clearError()
  try {
    await props.restoreItem({
      revision: props.document.revision,
      adapter: item.adapter,
      field: item.field,
      value: item.value,
    })
    selectedKey.value = ''
  } catch (error) {
    captureError(error)
  }
}

async function saveReplacement(request) {
  relationshipSaving.value = true
  clearError()
  try {
    const saved = await props.replaceItem({ revision: props.document.revision, ...request })
    const identity = poolIdentity(request)
    const target = saved.config.pool.items.find((item) => poolIdentity(item) === identity)
    if (target) selectedKey.value = target.id
    replaceOpen.value = false
    savedWithoutApply.value = true
  } catch (error) {
    captureError(error)
  } finally {
    relationshipSaving.value = false
  }
}

async function saveSelectedToPreset(preset) {
  relationshipSaving.value = true
  clearError()
  try {
    await props.savePreset({ revision: props.document.revision, ...preset })
    selectedIDs.value = new Set()
    addToPresetOpen.value = false
    savedWithoutApply.value = true
  } catch (error) {
    captureError(error)
  } finally {
    relationshipSaving.value = false
  }
}

function requestDelete() {
  if (!selected.value || usage.value.total) return
  if (confirmAction.value !== 'delete') {
    confirmAction.value = 'delete'
    return
  }
  deleteItem(selected.value.id)
}

function requestIgnore() {
  if (!selected.value || usage.value.total) return
  if (confirmAction.value !== 'ignore') {
    confirmAction.value = 'ignore'
    return
  }
  ignoreItem(selected.value.id)
}

async function scanPool() {
  clearError()
  try {
    await props.startScan([])
  } catch (error) {
    captureError(error)
  }
}

watch(entries, (next) => {
  if (!next.some((entry) => entryKey(entry) === selectedKey.value)) selectedKey.value = next.length ? entryKey(next[0]) : ''
}, { immediate: true })
</script>

<template>
  <section class="pool-manager">
    <aside class="pool-list-pane">
      <div class="pool-toolbar">
        <label class="pool-search">
          <AppIcon :icon="Search" :size="14" />
          <input v-model="search" :aria-label="t('environments.pool.search')" :placeholder="t('environments.pool.search')">
        </label>
        <AppButton size="sm" icon-only :title="t('environments.pool.actions.new')" :aria-label="t('environments.pool.actions.new')" @click="openCreate">
          <template #icon><AppIcon :icon="Plus" :size="14" /></template>
        </AppButton>
        <AppButton size="sm" icon-only :disabled="scanning" :title="t('environments.pool.actions.scan')" :aria-label="t('environments.pool.actions.scan')" @click="scanPool">
          <template #icon><AppIcon :icon="Radar" :size="14" /></template>
        </AppButton>
        <AppButton size="sm" icon-only :disabled="!selectedItems.length || selectionConflicts.length > 0" :title="t('environments.pool.actions.addToPreset')" :aria-label="t('environments.pool.actions.addToPreset')" @click="openAddToPreset">
          <template #icon><AppIcon :icon="ListPlus" :size="14" /></template>
        </AppButton>
      </div>
      <div class="pool-status-tabs" role="tablist" :aria-label="t('environments.pool.filters.status')">
        <button type="button" role="tab" :aria-selected="statusFilter === 'active'" :class="{ active: statusFilter === 'active' }" @click="statusFilter = 'active'">{{ t('environments.pool.status.active') }}</button>
        <button type="button" role="tab" :aria-selected="statusFilter === 'ignored'" :class="{ active: statusFilter === 'ignored' }" @click="statusFilter = 'ignored'">{{ t('environments.pool.status.ignored') }}</button>
      </div>
      <div class="pool-filters">
        <select v-model="adapterFilter" :aria-label="t('environments.pool.filters.adapter')">
          <option value="all">{{ t('environments.pool.filters.allAdapters') }}</option>
          <option value="git">{{ t('environments.fields.git') }}</option>
          <option value="codex">{{ t('environments.fields.codex') }}</option>
        </select>
        <select v-model="fieldFilter" :aria-label="t('environments.pool.filters.field')">
          <option value="all">{{ t('environments.pool.filters.allFields') }}</option>
          <option v-for="field in fields" :key="field" :value="field">{{ field }}</option>
        </select>
        <select v-model="usageFilter" :aria-label="t('environments.pool.filters.usage')">
          <option value="all">{{ t('environments.pool.filters.allUsage') }}</option>
          <option value="used">{{ t('environments.pool.filters.used') }}</option>
          <option value="unused">{{ t('environments.pool.filters.unused') }}</option>
        </select>
      </div>
      <div class="pool-list">
        <div v-for="entry in entries" :key="entryKey(entry)" class="pool-row-wrap" :class="{ active: entryKey(entry) === selectedKey, ignored: entry.status !== 'active' }">
          <input v-if="entry.status === 'active'" type="checkbox" :checked="selectedIDs.has(entry.id)" :aria-label="t('environments.pool.selection.select', { value: entry.value })" @change="toggleSelection(entry.id)">
          <button type="button" class="pool-row" @click="selectEntry(entry)">
            <span class="pool-row-field">{{ entry.field }}</span>
            <span class="pool-row-value" :title="entry.value">{{ entry.value }}</span>
            <span v-if="entry.name" class="pool-row-name">{{ entry.name }}</span>
          </button>
        </div>
        <p v-if="!entries.length" class="pool-empty">{{ t(statusFilter === 'active' ? 'environments.pool.empty.active' : 'environments.pool.empty.ignored') }}</p>
      </div>
    </aside>

    <div class="pool-detail">
      <div v-if="scanSummary" class="pool-scan-summary" aria-live="polite">
        <span>{{ t('environments.pool.scan.added', { count: scanSummary.addedItemIds?.length || 0 }) }}</span>
        <span>{{ t('environments.pool.scan.existing', { count: scanSummary.existing || 0 }) }}</span>
        <span>{{ t('environments.pool.scan.ignored', { count: scanSummary.ignored || 0 }) }}</span>
        <span>{{ t('environments.pool.scan.invalid', { count: scanSummary.invalid || 0 }) }}</span>
      </div>
      <p v-if="errorMessage" class="pool-error" role="alert">{{ errorMessage }}</p>
      <p v-else-if="savedWithoutApply" class="pool-saved" role="status">{{ t('environments.pool.savedWithoutApply') }}</p>
      <p v-if="selectionConflicts.length" class="pool-confirm">{{ t('environments.pool.selection.conflict') }}</p>
      <template v-if="selected">
        <header class="pool-detail-header">
          <div>
            <div class="pool-detail-kind"><AppIcon :icon="Library" :size="14" /> {{ selected.adapter }} · {{ selected.field }}</div>
            <h2 :title="selected.value">{{ selected.value }}</h2>
            <p v-if="selected.name">{{ selected.name }}</p>
          </div>
          <div v-if="selected.status === 'active'" class="pool-actions">
            <AppButton size="sm" icon-only :title="t(usage.presets.length ? 'environments.pool.actions.replace' : 'environments.pool.actions.edit')" :aria-label="t(usage.presets.length ? 'environments.pool.actions.replace' : 'environments.pool.actions.edit')" @click="openEdit">
              <template #icon><AppIcon :icon="Edit3" :size="14" /></template>
            </AppButton>
            <AppButton size="sm" icon-only :title="t('environments.pool.actions.copy')" :aria-label="t('environments.pool.actions.copy')" @click="openCopy">
              <template #icon><AppIcon :icon="Copy" :size="14" /></template>
            </AppButton>
            <AppButton size="sm" icon-only :disabled="usage.total > 0" :title="t('environments.pool.actions.ignore')" :aria-label="t('environments.pool.actions.ignore')" @click="requestIgnore">
              <template #icon><AppIcon :icon="XCircle" :size="14" /></template>
            </AppButton>
            <AppButton variant="danger" size="sm" icon-only :disabled="usage.total > 0" :title="t('environments.pool.actions.delete')" :aria-label="t('environments.pool.actions.delete')" @click="requestDelete">
              <template #icon><AppIcon :icon="Trash2" :size="14" /></template>
            </AppButton>
          </div>
          <AppButton v-else size="sm" :title="t('environments.pool.actions.restore')" :aria-label="t('environments.pool.actions.restore')" @click="restoreItem(selected)">
            <template #icon><AppIcon :icon="RotateCcw" :size="14" /></template>
            {{ t('environments.pool.actions.restore') }}
          </AppButton>
        </header>
        <p v-if="confirmAction" class="pool-confirm">
          {{ t(confirmAction === 'delete' ? 'environments.pool.confirm.delete' : 'environments.pool.confirm.ignore') }}
        </p>
        <p v-if="selected.description" class="pool-description">{{ selected.description }}</p>
        <section v-if="selected.status === 'active'" class="pool-usage">
          <h3>{{ t('environments.pool.usage.title') }}</h3>
          <p v-if="!usage.total">{{ t('environments.pool.usage.unused') }}</p>
          <div v-else class="pool-usage-groups">
            <div>
              <strong>{{ t('environments.pool.usage.presets') }}</strong>
              <span v-for="preset in usage.presets" :key="preset.id">{{ preset.name }}</span>
            </div>
            <div v-if="usage.defaults">
              <strong>{{ t('environments.pool.usage.defaults') }}</strong>
            </div>
            <div v-if="usage.rules.length">
              <strong>{{ t('environments.pool.usage.rules') }}</strong>
              <span v-for="rule in usage.rules" :key="rule.id" :title="rule.path">{{ rule.name }} · {{ rule.path }}</span>
            </div>
          </div>
        </section>
      </template>
      <div v-else class="pool-detail-empty">{{ t('environments.pool.empty.selection') }}</div>
    </div>

    <EnvironmentPoolItemDialog :open="dialogOpen" :mode="dialogMode" :item="dialogItem" :saving="saving" @save="saveItem" @close="dialogOpen = false" />
    <EnvironmentPoolReplaceDialog :open="replaceOpen" :source="selected" :usage="usage" :saving="relationshipSaving" @save="saveReplacement" @close="replaceOpen = false" />
    <EnvironmentPoolAddToPresetDialog :open="addToPresetOpen" :items="selectedItems" :presets="document.config.presets" :saving="relationshipSaving" @save="saveSelectedToPreset" @close="addToPresetOpen = false" />
  </section>
</template>

<style scoped>
.pool-manager { width: 100%; min-width: 0; min-height: 0; display: grid; grid-template-columns: minmax(280px, 340px) minmax(0, 1fr); }
.pool-list-pane { min-width: 0; min-height: 0; display: flex; flex-direction: column; border-right: 1px solid var(--border); }
.pool-toolbar { display: flex; gap: var(--space-3); padding: var(--space-6); border-bottom: 1px solid var(--border); }
.pool-search { min-width: 0; flex: 1; display: flex; align-items: center; gap: var(--space-3); padding: 0 var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); }
.pool-search input { min-width: 0; width: 100%; height: 28px; padding: 0; border: 0; outline: 0; background: transparent; color: var(--text); font: inherit; font-size: var(--fs-sm); box-sizing: border-box; }
.pool-status-tabs { display: grid; grid-template-columns: 1fr 1fr; padding: var(--space-4) var(--space-6) 0; }
.pool-status-tabs button { height: 28px; border: 1px solid var(--border); background: transparent; color: var(--text-muted); font: inherit; font-size: var(--fs-xs); cursor: pointer; }
.pool-status-tabs button:first-child { border-radius: var(--radius-sm) 0 0 var(--radius-sm); }
.pool-status-tabs button:last-child { border-left: 0; border-radius: 0 var(--radius-sm) var(--radius-sm) 0; }
.pool-status-tabs button.active { background: var(--elevated); color: var(--text); }
.pool-filters { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-3); padding: var(--space-4) var(--space-6); border-bottom: 1px solid var(--border); }
.pool-filters select { min-width: 0; width: 100%; height: 28px; padding: 0 var(--space-3); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); font: inherit; font-size: var(--fs-xs); box-sizing: border-box; }
.pool-list { min-height: 0; flex: 1; overflow: auto; }
.pool-row-wrap { width: 100%; display: grid; grid-template-columns: 24px minmax(0, 1fr); align-items: center; padding-left: var(--space-4); border-bottom: 1px solid var(--border); box-sizing: border-box; }
.pool-row-wrap.ignored { grid-template-columns: minmax(0, 1fr); padding-left: 0; }
.pool-row-wrap > input { width: 15px; height: 15px; }
.pool-row { width: 100%; display: grid; grid-template-columns: minmax(90px, .8fr) minmax(0, 1.4fr); gap: var(--space-3); padding: var(--space-5) var(--space-6); border: 0; background: transparent; color: var(--text); text-align: left; cursor: pointer; box-sizing: border-box; }
.pool-row-wrap:hover, .pool-row-wrap.active { background: var(--elevated); }
.pool-row-field { color: var(--text-secondary); font-size: var(--fs-xs); }
.pool-row-value, .pool-row-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--fs-sm); }
.pool-row-name { grid-column: 1 / -1; color: var(--text-muted); font-size: var(--fs-xs); }
.pool-empty, .pool-detail-empty { margin: auto; padding: var(--space-8); color: var(--text-muted); font-size: var(--fs-sm); }
.pool-detail { min-width: 0; min-height: 0; overflow: auto; padding: var(--space-8); box-sizing: border-box; }
.pool-scan-summary { display: flex; flex-wrap: wrap; gap: var(--space-5); margin-bottom: var(--space-6); padding-bottom: var(--space-5); border-bottom: 1px solid var(--border); color: var(--text-secondary); font-size: var(--fs-xs); }
.pool-error, .pool-confirm, .pool-saved { padding: var(--space-4) var(--space-5); border-left: 2px solid var(--warning); color: var(--text-secondary); font-size: var(--fs-sm); }
.pool-error { border-left-color: var(--danger); color: var(--danger); }
.pool-saved { border-left-color: var(--accent); }
.pool-detail-header { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--space-7); }
.pool-detail-kind { display: flex; align-items: center; gap: var(--space-3); color: var(--text-muted); font-size: var(--fs-xs); text-transform: uppercase; }
.pool-detail h2 { max-width: min(720px, 70vw); margin: var(--space-3) 0 0; overflow-wrap: anywhere; font-family: var(--font-mono); font-size: var(--fs-lg); letter-spacing: 0; }
.pool-detail-header p, .pool-description { color: var(--text-muted); font-size: var(--fs-sm); }
.pool-actions { display: flex; gap: var(--space-3); }
.pool-usage { margin-top: var(--space-9); border-top: 1px solid var(--border); padding-top: var(--space-7); }
.pool-usage h3 { margin: 0 0 var(--space-5); font-size: var(--fs-sm); letter-spacing: 0; }
.pool-usage p { color: var(--text-muted); font-size: var(--fs-sm); }
.pool-usage-groups { display: grid; gap: var(--space-6); }
.pool-usage-groups > div { display: grid; gap: var(--space-3); }
.pool-usage-groups strong { color: var(--text-secondary); font-size: var(--fs-xs); }
.pool-usage-groups span { overflow-wrap: anywhere; color: var(--text); font-size: var(--fs-sm); }
@media (max-width: 920px) { .pool-manager { grid-template-columns: minmax(240px, 300px) minmax(0, 1fr); } .pool-filters { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 680px) { .pool-manager { grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(250px, .8fr) minmax(320px, 1.2fr); overflow: auto; } .pool-list-pane { border-right: 0; border-bottom: 1px solid var(--border); } .pool-detail-header { flex-direction: column; } }
</style>
