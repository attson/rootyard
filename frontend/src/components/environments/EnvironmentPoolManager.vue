<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { ChevronRight, Copy, Edit3, Library, ListPlus, Plus, Radar, RotateCcw, Search, Settings2, Trash2, X, XCircle } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import EnvironmentSettingFieldsDrawer from './EnvironmentSettingFieldsDrawer.vue'
import EnvironmentPoolItemDialog from './EnvironmentPoolItemDialog.vue'
import EnvironmentPoolScanDialog from './EnvironmentPoolScanDialog.vue'
import EnvironmentPoolReplaceDialog from './EnvironmentPoolReplaceDialog.vue'
import EnvironmentPoolAddToPresetDialog from './EnvironmentPoolAddToPresetDialog.vue'
import { poolAdapterOptions, poolAdapterNames, poolDisplayValue, poolValueIsSensitive } from '../../toolPoolUi.js'
import {
  filterPoolEntries,
  isEnvironmentStaleError,
  normalizePoolColumnWidths,
  poolItemUsage,
  poolSelectionConflicts,
  readPoolColumnWidths,
  resolveBrowserStorage,
  resizePoolColumns,
  writePoolColumnWidths,
} from '../../projectEnvironmentUi.js'

const { t } = useI18n()

const props = defineProps({
  document: { type: Object, required: true },
  saveFields: { type: Function, default: null },
  saveItem: { type: Function, required: true },
  deleteItem: { type: Function, required: true },
  ignoreItem: { type: Function, required: true },
  restoreItem: { type: Function, required: true },
  replaceItem: { type: Function, required: true },
  savePreset: { type: Function, required: true },
  startScan: { type: Function, required: true },
  loadScanRoots: { type: Function, required: true },
  saveScanRoots: { type: Function, required: true },
  loadScanSources: { type: Function, default: async () => [] },
  saveScanSources: { type: Function, default: async () => undefined },
  deleteScanRoot: { type: Function, required: true },
  pickScanRoot: { type: Function, required: true },
  openScan: { type: Function, default: null },
  scanSummary: { type: Object, default: null },
  scanning: { type: Boolean, default: false },
})

const fieldsOpen = ref(false)
const scopeFilter = ref('managed')
const definitions = computed(() => props.document.config.settingFields)
const displayValue = (item, revealed = false) => poolDisplayValue(item, revealed, definitions.value)
const sensitiveValue = (item) => poolValueIsSensitive(item, definitions.value)
const search = ref('')
const adapterFilter = ref('all')
const fieldFilter = ref('all')
const usageFilter = ref('all')
const statusFilter = ref('active')
const selectedKey = ref('')
const revealed = ref(false)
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
const scanScopeOpen = ref(false)
const drawerRef = ref(null)
const columnHeaderRef = ref(null)
const columnStorage = resolveBrowserStorage()
const poolColumnWidths = ref(readPoolColumnWidths(columnStorage))
const columnResize = ref(null)

const poolColumnStyle = computed(() => ({
  '--pool-column-configuration': `${poolColumnWidths.value.configuration}fr`,
  '--pool-column-value': `${poolColumnWidths.value.value}fr`,
  '--pool-column-presets': `${poolColumnWidths.value.presets}fr`,
  '--pool-column-directories': `${poolColumnWidths.value.directories}fr`,
}))

const entries = computed(() => filterPoolEntries(props.document, {
  search: search.value,
  scope: scopeFilter.value,
  adapter: adapterFilter.value,
  field: fieldFilter.value,
  usage: usageFilter.value,
  status: statusFilter.value,
}))
const entryRows = computed(() => entries.value.map((entry) => ({
  ...entry,
  usage: entry.status === 'active'
    ? poolItemUsage(props.document, entry.id)
    : { presets: [], defaults: false, rules: [], total: 0 },
})))
const selected = computed(() => entryRows.value.find((entry) => entryKey(entry) === selectedKey.value) || null)
watch(() => selected.value?.value, () => { revealed.value = false })
const usage = computed(() => selected.value?.usage || { presets: [], defaults: false, rules: [], total: 0 })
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
  revealed.value = false
  selectedKey.value = entryKey(entry)
  confirmAction.value = ''
  clearError()
}

function closeDetails() {
  revealed.value = false
  selectedKey.value = ''
  confirmAction.value = ''
}

function presetNames(entry) {
  return entry.usage.presets.map((preset) => preset.name).filter(Boolean).join(' · ')
}

function directoryPaths(entry) {
  return [...entry.usage.rules, ...(entry.usage.targets || [])].map((rule) => rule.path).filter(Boolean).join(' · ')
}

function presetUsageLabel(entry) {
  return t('environments.pool.usage.listPresetAria', {
    count: entry.usage.presets.length,
    names: presetNames(entry) || '—',
  })
}

function directoryUsageLabel(entry) {
  return t('environments.pool.usage.listDirectoryAria', {
    count: entry.usage.rules.length + (entry.usage.targets?.length || 0),
    paths: directoryPaths(entry) || '—',
  })
}

function columnContainerWidth() {
  const columns = Array.from(columnHeaderRef.value?.children || []).slice(0, 4)
  const width = columns.reduce((total, column) => total + (column.getBoundingClientRect?.().width || 0), 0)
  return width > 0 ? width : 1000
}

function persistPoolColumnWidths() {
  poolColumnWidths.value = writePoolColumnWidths(
    columnStorage,
    poolColumnWidths.value,
  )
}

function separatorPosition(index) {
  const widths = poolColumnWidths.value
  const ordered = [widths.configuration, widths.value, widths.presets, widths.directories]
  return Math.round(ordered.slice(0, index + 1).reduce((sum, width) => sum + width, 0) / 10)
}

function startColumnResize(index, event) {
  if (event.button != null && event.button !== 0) return
  columnResize.value = {
    index,
    pointerId: event.pointerId,
    startX: event.clientX,
    startWidths: { ...poolColumnWidths.value },
    containerWidth: columnContainerWidth(),
  }
  event.currentTarget?.setPointerCapture?.(event.pointerId)
}

function moveColumnResize(event) {
  const state = columnResize.value
  if (!state || event.pointerId !== state.pointerId) return
  poolColumnWidths.value = resizePoolColumns(
    state.startWidths,
    state.index,
    event.clientX - state.startX,
    state.containerWidth,
  )
}

function finishColumnResize(event) {
  const state = columnResize.value
  if (!state || event.pointerId !== state.pointerId) return
  event.currentTarget?.releasePointerCapture?.(event.pointerId)
  columnResize.value = null
  persistPoolColumnWidths()
}

function resizeColumnWithKeyboard(index, event) {
  if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
  event.preventDefault()
  poolColumnWidths.value = resizePoolColumns(
    poolColumnWidths.value,
    index,
    event.key === 'ArrowLeft' ? -16 : 16,
    columnContainerWidth(),
  )
  persistPoolColumnWidths()
}

function resetPoolColumnWidths() {
  poolColumnWidths.value = normalizePoolColumnWidths(null)
  persistPoolColumnWidths()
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
  if (usage.value.total) {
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
		source: item.source,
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
    const existingIDs = new Set((props.document.config.pool.items || []).map((item) => item.id))
    const saved = await props.replaceItem({ revision: props.document.revision, ...request })
    const target = saved.config.pool.items.find((item) => !existingIDs.has(item.id) && item.adapter === request.adapter && item.field === request.field && item.value === request.value)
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
  if (props.openScan) {
    props.openScan()
    return
  }
  scanScopeOpen.value = true
}

async function startPoolScan(scope) {
  clearError()
  try {
    await props.startScan(scope)
    scanScopeOpen.value = false
  } catch (error) {
    captureError(error)
  }
}

watch(entries, (next) => {
  if (selectedKey.value && !next.some((entry) => entryKey(entry) === selectedKey.value)) closeDetails()
})

watch(selected, async (next) => {
  if (!next) return
  await nextTick()
  drawerRef.value?.focus()
})
</script>

<template>
  <section class="pool-manager" :style="poolColumnStyle">
    <div class="pool-list-pane">
      <div class="pool-toolbar">
        <label class="pool-search">
          <AppIcon :icon="Search" :size="14" />
          <input v-model="search" :aria-label="t('environments.pool.search')" :placeholder="t('environments.pool.search')">
        </label>
        <AppButton size="sm" icon-only :title="t('environments.pool.actions.new')" :aria-label="t('environments.pool.actions.new')" @click="openCreate">
          <template #icon><AppIcon :icon="Plus" :size="14" /></template>
        </AppButton>
        <AppButton v-if="saveFields" size="sm" icon-only :title="t('settingFields.title')" :aria-label="t('settingFields.title')" @click="fieldsOpen = true"><template #icon><AppIcon :icon="Settings2" :size="14" /></template></AppButton>
        <AppButton size="sm" icon-only :disabled="scanning" :title="t(openScan ? 'environments.resources.scan' : 'environments.pool.actions.scan')" :aria-label="t(openScan ? 'environments.resources.scan' : 'environments.pool.actions.scan')" @click="scanPool">
          <template #icon><AppIcon :icon="Radar" :size="14" /></template>
        </AppButton>
        <AppButton size="sm" icon-only :disabled="!selectedItems.length || selectionConflicts.length > 0" :title="t('environments.pool.actions.addToPreset')" :aria-label="t('environments.pool.actions.addToPreset')" @click="openAddToPreset">
          <template #icon><AppIcon :icon="ListPlus" :size="14" /></template>
        </AppButton>
      </div>
      <div class="pool-filterbar">
        <div class="pool-status-tabs app-tabs" role="tablist" :aria-label="t('environments.pool.filters.status')">
          <button type="button" role="tab" :aria-selected="statusFilter === 'active'" :class="{ active: statusFilter === 'active' }" @click="statusFilter = 'active'">{{ t('environments.pool.status.active') }}</button>
          <button type="button" role="tab" :aria-selected="statusFilter === 'ignored'" :class="{ active: statusFilter === 'ignored' }" @click="statusFilter = 'ignored'">{{ t('environments.pool.status.ignored') }}</button>
        </div>
        <div class="pool-filters">
          <select v-model="scopeFilter" :aria-label="t('settingFields.scope')"><option value="managed">{{ t('settingFields.managed') }}</option><option value="all">{{ t('settingFields.all') }}</option></select>
          <select v-model="adapterFilter" :aria-label="t('environments.pool.filters.adapter')">
            <option value="all">{{ t('environments.pool.filters.allAdapters') }}</option>
            <option v-for="adapter in poolAdapterOptions" :key="adapter" :value="adapter">{{ poolAdapterNames[adapter] }}</option>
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
      </div>
      <div v-if="scanSummary || errorMessage || savedWithoutApply || selectionConflicts.length" class="pool-feedback">
        <div v-if="scanSummary" class="pool-scan-summary" aria-live="polite">
          <span>{{ t('environments.pool.scan.added', { count: scanSummary.addedItemIds?.length || 0 }) }}</span>
          <span>{{ t('environments.pool.scan.existing', { count: scanSummary.existing || 0 }) }}</span>
          <span>{{ t('environments.pool.scan.ignored', { count: scanSummary.ignored || 0 }) }}</span>
          <span>{{ t('environments.pool.scan.invalid', { count: scanSummary.invalid || 0 }) }}</span>
        </div>
        <p v-if="errorMessage" class="pool-error" role="alert">{{ errorMessage }}</p>
        <p v-else-if="savedWithoutApply" class="pool-saved" role="status">{{ t('environments.pool.savedWithoutApply') }}</p>
        <p v-if="selectionConflicts.length" class="pool-confirm">{{ t('environments.pool.selection.conflict') }}</p>
      </div>
      <div class="pool-list" role="list" :aria-label="t('environments.pool.list.label')">
        <div class="pool-list-header">
          <span></span>
          <div ref="columnHeaderRef" class="pool-list-header-main">
            <span class="pool-column-header">
              <span>{{ t('environments.pool.list.configuration') }}</span>
              <button type="button" class="pool-column-resizer" role="separator" :tabindex="0" aria-orientation="vertical" :aria-label="t('environments.pool.list.resizeConfiguration')" :title="t('environments.pool.list.resizeConfiguration')" :aria-valuemin="0" :aria-valuemax="100" :aria-valuenow="separatorPosition(0)" :aria-valuetext="`${separatorPosition(0)}%`" @pointerdown="startColumnResize(0, $event)" @pointermove="moveColumnResize" @pointerup="finishColumnResize" @pointercancel="finishColumnResize" @keydown="resizeColumnWithKeyboard(0, $event)" @dblclick="resetPoolColumnWidths"></button>
            </span>
            <span class="pool-column-header">
              <span>{{ t('environments.pool.list.value') }}</span>
              <button type="button" class="pool-column-resizer" role="separator" :tabindex="0" aria-orientation="vertical" :aria-label="t('environments.pool.list.resizeValue')" :title="t('environments.pool.list.resizeValue')" :aria-valuemin="0" :aria-valuemax="100" :aria-valuenow="separatorPosition(1)" :aria-valuetext="`${separatorPosition(1)}%`" @pointerdown="startColumnResize(1, $event)" @pointermove="moveColumnResize" @pointerup="finishColumnResize" @pointercancel="finishColumnResize" @keydown="resizeColumnWithKeyboard(1, $event)" @dblclick="resetPoolColumnWidths"></button>
            </span>
            <span class="pool-column-header">
              <span>{{ t('environments.pool.usage.presets') }}</span>
              <button type="button" class="pool-column-resizer" role="separator" :tabindex="0" aria-orientation="vertical" :aria-label="t('environments.pool.list.resizePresets')" :title="t('environments.pool.list.resizePresets')" :aria-valuemin="0" :aria-valuemax="100" :aria-valuenow="separatorPosition(2)" :aria-valuetext="`${separatorPosition(2)}%`" @pointerdown="startColumnResize(2, $event)" @pointermove="moveColumnResize" @pointerup="finishColumnResize" @pointercancel="finishColumnResize" @keydown="resizeColumnWithKeyboard(2, $event)" @dblclick="resetPoolColumnWidths"></button>
            </span>
            <span>{{ t('environments.pool.list.directories') }}</span>
            <span></span>
          </div>
        </div>
        <div v-for="entry in entryRows" :key="entryKey(entry)" class="pool-row-wrap" :class="{ active: entryKey(entry) === selectedKey, ignored: entry.status !== 'active' }" role="listitem">
          <span class="pool-row-select">
            <input v-if="entry.status === 'active'" type="checkbox" :checked="selectedIDs.has(entry.id)" :aria-label="t('environments.pool.selection.select', { value: displayValue(entry) })" @change="toggleSelection(entry.id)">
          </span>
          <button type="button" class="pool-row" :aria-label="t('environments.pool.actions.viewDetails', { value: displayValue(entry) })" @click="selectEntry(entry)">
            <span class="pool-row-identity">
              <span>{{ entry.adapter }}</span>
              <strong :title="entry.field">{{ entry.field }}</strong>
            </span>
            <span class="pool-row-value-group">
              <code :title="displayValue(entry)">{{ displayValue(entry) }}</code>
              <span v-if="entry.name" class="pool-row-name">{{ entry.name }}</span>
			  <span v-if="entry.source?.label" class="pool-row-description" :title="entry.source.label">{{ entry.source.label }}</span>
              <span v-if="entry.description" class="pool-row-description">{{ entry.description }}</span>
            </span>
            <span class="pool-row-usage pool-row-presets" :aria-label="presetUsageLabel(entry)">
              <strong>{{ entry.usage.presets.length }}</strong>
              <span v-if="entry.usage.defaults">{{ t('environments.pool.usage.defaults') }}</span>
              <span :title="presetNames(entry)">{{ presetNames(entry) || '—' }}</span>
            </span>
            <span class="pool-row-usage pool-row-rules" :aria-label="directoryUsageLabel(entry)">
              <strong>{{ entry.usage.rules.length + (entry.usage.targets?.length || 0) }}</strong>
              <span :title="directoryPaths(entry)">{{ directoryPaths(entry) || '—' }}</span>
            </span>
            <AppIcon :icon="ChevronRight" :size="15" class="pool-row-chevron" />
          </button>
        </div>
        <p v-if="!entries.length" class="pool-empty">{{ t(statusFilter === 'active' ? 'environments.pool.empty.active' : 'environments.pool.empty.ignored') }}</p>
      </div>
    </div>

    <div v-if="selected" class="pool-drawer-backdrop" @click.self="closeDetails">
      <aside ref="drawerRef" class="pool-detail" role="dialog" :aria-label="t('environments.pool.drawer.label')" tabindex="-1" @keydown.esc="closeDetails">
        <header class="pool-detail-header">
          <div>
            <div class="pool-detail-kind"><AppIcon :icon="Library" :size="14" /> {{ selected.adapter }} · {{ selected.field }}</div>
            <h2 :title="displayValue(selected, revealed)">{{ displayValue(selected, revealed) }}</h2>
            <AppButton v-if="sensitiveValue(selected)" size="sm" :aria-label="t(revealed ? 'environments.pool.actions.hideValue' : 'environments.pool.actions.revealValue')" @click="revealed = !revealed">{{ t(revealed ? 'environments.pool.actions.hideValue' : 'environments.pool.actions.revealValue') }}</AppButton>
            <p v-if="selected.name">{{ selected.name }}</p>
			<p v-if="selected.source?.label"><code :title="selected.source.label">{{ selected.source.label }}</code></p>
          </div>
          <AppButton size="sm" icon-only :title="t('environments.pool.actions.closeDetails')" :aria-label="t('environments.pool.actions.closeDetails')" @click="closeDetails">
            <template #icon><AppIcon :icon="X" :size="15" /></template>
          </AppButton>
        </header>
        <div v-if="selected.status === 'active'" class="pool-actions">
          <AppButton size="sm" icon-only :title="t(usage.total ? 'environments.pool.actions.replace' : 'environments.pool.actions.edit')" :aria-label="t(usage.total ? 'environments.pool.actions.replace' : 'environments.pool.actions.edit')" @click="openEdit">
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
        <AppButton v-else class="pool-restore" size="sm" :title="t('environments.pool.actions.restore')" :aria-label="t('environments.pool.actions.restore')" @click="restoreItem(selected)">
          <template #icon><AppIcon :icon="RotateCcw" :size="14" /></template>
          {{ t('environments.pool.actions.restore') }}
        </AppButton>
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
            <div v-if="usage.rules.length || usage.targets?.length">
              <strong>{{ t('environments.pool.usage.rules') }}</strong>
              <span v-for="rule in [...usage.rules, ...(usage.targets || [])]" :key="rule.id" :title="rule.path">{{ rule.name }} · {{ rule.path }}</span>
            </div>
          </div>
        </section>
      </aside>
    </div>

    <EnvironmentSettingFieldsDrawer v-if="saveFields" :open="fieldsOpen" :document="document" :save-fields="saveFields" @close="fieldsOpen = false" />
    <EnvironmentPoolItemDialog :setting-fields="definitions" :open="dialogOpen" :mode="dialogMode" :item="dialogItem" :saving="saving" @save="saveItem" @close="dialogOpen = false" />
    <EnvironmentPoolScanDialog :setting-fields="definitions" :open="scanScopeOpen" :scanning="scanning" :load-roots="loadScanRoots" :save-roots="saveScanRoots" :load-sources="loadScanSources" :save-sources="saveScanSources" :delete-root="deleteScanRoot" :pick-directory="pickScanRoot" @scan="startPoolScan" @close="scanScopeOpen = false" />
    <EnvironmentPoolReplaceDialog :setting-fields="definitions" :open="replaceOpen" :source="selected" :usage="usage" :saving="relationshipSaving" @save="saveReplacement" @close="replaceOpen = false" />
    <EnvironmentPoolAddToPresetDialog :setting-fields="definitions" :open="addToPresetOpen" :items="selectedItems" :presets="document.config.presets" :saving="relationshipSaving" @save="saveSelectedToPreset" @close="addToPresetOpen = false" />
  </section>
</template>

<style scoped>
.pool-manager { position: relative; width: 100%; min-width: 0; min-height: 0; display: flex; overflow: hidden; }
.pool-list-pane { width: 100%; min-width: 0; min-height: 0; display: flex; flex-direction: column; }
.pool-toolbar { display: flex; gap: var(--space-3); padding: var(--space-6); border-bottom: 1px solid var(--border); }
.pool-search { min-width: 0; flex: 1; display: flex; align-items: center; gap: var(--space-3); padding: 0 var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); }
.pool-search input { min-width: 0; width: 100%; height: 28px; padding: 0; border: 0; outline: 0; background: transparent; color: var(--text); font: inherit; font-size: var(--fs-sm); box-sizing: border-box; }
.pool-filterbar { display: flex; align-items: center; gap: var(--space-5); padding: var(--space-4) var(--space-6); border-bottom: 1px solid var(--border); }
.pool-status-tabs { flex: 0 0 auto; }
.pool-filters { min-width: 0; flex: 1; display: grid; grid-template-columns: repeat(4, minmax(100px, 1fr)); gap: var(--space-3); }
.pool-filters select { min-width: 0; width: 100%; height: 28px; padding: 0 var(--space-3); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); font: inherit; font-size: var(--fs-xs); box-sizing: border-box; }
.pool-feedback { display: grid; gap: var(--space-3); padding: var(--space-4) var(--space-6); border-bottom: 1px solid var(--border); }
.pool-list { min-height: 0; flex: 1; overflow: auto; }
.pool-list-header, .pool-row-wrap { width: 100%; display: grid; grid-template-columns: 36px minmax(0, 1fr); align-items: stretch; padding: 0 var(--space-6); box-sizing: border-box; }
.pool-list-header { position: sticky; top: 0; z-index: 1; border-bottom: 1px solid var(--border); background: var(--surface); color: var(--text-muted); font-size: var(--fs-xs); }
.pool-list-header-main, .pool-row { min-width: 0; display: grid; grid-template-columns: minmax(100px, var(--pool-column-configuration)) minmax(140px, var(--pool-column-value)) minmax(72px, var(--pool-column-presets)) minmax(80px, var(--pool-column-directories)) 24px; align-items: center; gap: var(--space-5); }
.pool-list-header-main { min-height: 36px; }
.pool-column-header { position: relative; min-width: 0; align-self: stretch; display: flex; align-items: center; }
.pool-column-header > span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pool-column-resizer { position: absolute; top: 0; right: calc(-1 * var(--space-5)); z-index: 2; width: calc(2 * var(--space-5)); height: 100%; padding: 0; border: 0; outline: 0; background: transparent; cursor: col-resize; touch-action: none; }
.pool-column-resizer::after { content: ''; position: absolute; top: 8px; bottom: 8px; left: 50%; width: 1px; background: var(--border); transition: background-color var(--transition-fast); }
.pool-column-resizer:hover::after, .pool-column-resizer:focus-visible::after { width: 2px; background: var(--accent); }
.pool-row-wrap { border-bottom: 1px solid var(--border); }
.pool-row-select { display: grid; place-items: center start; }
.pool-row-select input { width: 15px; height: 15px; margin: 0; accent-color: var(--accent); }
.pool-row { width: 100%; padding: var(--space-4) 0; border: 0; background: transparent; color: var(--text); text-align: left; cursor: pointer; box-sizing: border-box; }
.pool-row-wrap:hover, .pool-row-wrap.active { background: var(--elevated); }
.pool-row-identity, .pool-row-value-group, .pool-row-usage { min-width: 0; display: grid; gap: var(--space-2); }
.pool-row-identity > span { color: var(--text-muted); font-size: var(--fs-xs); text-transform: uppercase; }
.pool-row-identity strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-secondary); font-size: var(--fs-sm); font-weight: 500; }
.pool-row-value-group code, .pool-row-name, .pool-row-description, .pool-row-usage > span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pool-row-value-group code { color: var(--text); font-family: var(--font-mono); font-size: var(--fs-sm); }
.pool-row-name { color: var(--text-secondary); font-size: var(--fs-xs); }
.pool-row-description { color: var(--text-muted); font-size: var(--fs-xs); }
.pool-row-usage strong { color: var(--text); font-size: var(--fs-sm); }
.pool-row-usage > span { color: var(--text-muted); font-size: var(--fs-xs); }
.pool-row-chevron { color: var(--text-muted); }
.pool-empty { margin: auto; padding: var(--space-8); color: var(--text-muted); font-size: var(--fs-sm); }
.pool-scan-summary { display: flex; flex-wrap: wrap; gap: var(--space-5); color: var(--text-secondary); font-size: var(--fs-xs); }
.pool-error, .pool-confirm, .pool-saved { margin: 0; padding: var(--space-3) var(--space-4); border-left: 2px solid var(--warning); color: var(--text-secondary); font-size: var(--fs-sm); }
.pool-error { border-left-color: var(--danger); color: var(--danger); }
.pool-saved { border-left-color: var(--accent); }
.pool-drawer-backdrop { position: absolute; inset: 0; z-index: 20; display: flex; justify-content: flex-end; background: rgba(0, 0, 0, .32); }
.pool-detail { width: min(520px, 100%); min-width: 0; height: 100%; overflow: auto; padding: var(--space-8); border-left: 1px solid var(--border-strong); outline: 0; background: var(--surface); box-shadow: var(--shadow-lg); box-sizing: border-box; }
.pool-detail-header { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--space-7); }
.pool-detail-kind { display: flex; align-items: center; gap: var(--space-3); color: var(--text-muted); font-size: var(--fs-xs); text-transform: uppercase; }
.pool-detail h2 { max-width: 100%; margin: var(--space-3) 0 0; overflow-wrap: anywhere; font-family: var(--font-mono); font-size: var(--fs-lg); letter-spacing: 0; }
.pool-detail-header p, .pool-description { color: var(--text-muted); font-size: var(--fs-sm); }
.pool-actions { display: flex; gap: var(--space-3); margin-top: var(--space-6); }
.pool-restore { margin-top: var(--space-6); }
.pool-usage { margin-top: var(--space-9); border-top: 1px solid var(--border); padding-top: var(--space-7); }
.pool-usage h3 { margin: 0 0 var(--space-5); font-size: var(--fs-sm); letter-spacing: 0; }
.pool-usage p { color: var(--text-muted); font-size: var(--fs-sm); }
.pool-usage-groups { display: grid; gap: var(--space-6); }
.pool-usage-groups > div { display: grid; gap: var(--space-3); }
.pool-usage-groups strong { color: var(--text-secondary); font-size: var(--fs-xs); }
.pool-usage-groups span { overflow-wrap: anywhere; color: var(--text); font-size: var(--fs-sm); }
@media (max-width: 920px) {
  .pool-filterbar { align-items: stretch; flex-direction: column; }
  .pool-list-header-main, .pool-row { grid-template-columns: minmax(90px, var(--pool-column-configuration)) minmax(120px, var(--pool-column-value)) minmax(64px, var(--pool-column-presets)) minmax(72px, var(--pool-column-directories)) 22px; gap: var(--space-3); }
  .pool-column-resizer { right: calc(-1 * var(--space-3)); width: calc(2 * var(--space-3)); }
  .pool-row-usage > span { display: none; }
}
@media (max-width: 680px) {
  .pool-toolbar { flex-wrap: wrap; }
  .pool-search { flex-basis: calc(100% - 120px); }
  .pool-filters { grid-template-columns: minmax(0, 1fr); }
  .pool-list-header, .pool-row-wrap { grid-template-columns: 28px minmax(0, 1fr); padding: 0 var(--space-4); }
  .pool-list-header-main, .pool-row { grid-template-columns: minmax(100px, .8fr) minmax(140px, 1.2fr) 54px 64px 18px; gap: var(--space-2); }
  .pool-column-resizer { display: none; }
  .pool-detail { width: 100%; padding: var(--space-6); border-left: 0; box-sizing: border-box; }
}
</style>
