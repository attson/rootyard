<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowDown, ArrowUp, ArrowUpDown, ChevronRight, Folder, FolderOpen, History, List, ListTree, Plus, RefreshCw, Search, Workflow } from 'lucide-vue-next'
import AppIcon from '../ui/AppIcon.vue'
import AppButton from '../ui/AppButton.vue'
import EnvironmentTargetDrawer from './EnvironmentTargetDrawer.vue'
import { normalizeTargetView, targetStatus, repositoryTargetStatus, isEnvironmentStaleError, mergeTargetHistory, buildRepositoryTree, flattenRepositoryTree, readRepositoryView, writeRepositoryView } from '../../projectEnvironmentUi.js'
import { availableEstimateForResponse, availableSkillSnapshot, formatTokenCount, tokenEstimateRows } from '../../tokenEstimateUi.js'
const props = defineProps({
  targets: { type: Array, default: () => [] }, document: { type: Object, required: true }, plans: { type: Array, default: () => [] }, results: { type: Array, default: () => [] }, planning: Boolean,
  pickDirectory: { type: Function, required: true }, addTarget: { type: Function, required: true }, saveTarget: { type: Function, required: true }, removeTarget: { type: Function, required: true }, refreshTargets: { type: Function, required: true }, loadHistory: { type: Function, required: true }, rollback: { type: Function, required: true },
  estimateTokens: { type: Function, default: null },
  directoryOnly: Boolean, inspections: { type: Array, default: () => [] }, history: { type: Object, default: () => ({}) }, inspecting: Boolean, inspectTarget: { type: Function, default: async () => {} },
})
const emit = defineEmits(['preview', 'open-rule'])
const { t, n, locale } = useI18n()
const search = ref(''), selectedId = ref(''), pendingPath = ref(''), pendingName = ref(''), busy = ref(false), error = ref(''), history = ref([]), historyError = ref('')
const errorMessage = computed(() => isEnvironmentStaleError(error.value) ? t('environments.pool.errors.stale') : String(error.value?.message || error.value || ''))
const reading = ref(false)
const drawerTab = ref('configuration')
const storage = (() => { try { return globalThis.localStorage } catch { return null } })()
const viewMode = ref(readRepositoryView(storage)), collapsed = ref(new Set())
const treeMode = computed(() => props.directoryOnly && viewMode.value === 'tree')
const filtering = computed(() => Boolean(search.value.trim()) || statusFilter.value !== 'all')
const displayRows = computed(() => treeMode.value
  ? flattenRepositoryTree(buildRepositoryTree(rows.value, new Set(visible.value.map(row => row.target.id)), compareRows), collapsed.value, filtering.value).map(entry => ({ ...entry, row: entry.node.row, key: entry.node.key }))
  : visible.value.map(row => ({ row, key: row.target.id, depth: 0 })))
function setViewMode(mode) { viewMode.value = writeRepositoryView(storage, mode) }
function toggleDirectory(path) {
  const next = new Set(collapsed.value)
  if (next.has(path)) next.delete(path)
  else next.add(path)
  collapsed.value = next
}
const disclosureLabel = entry => t(`environments.repositoryStatus.${entry.expanded ? 'collapseDirectory' : 'expandDirectory'}`, { path: entry.node.path })
const treeLabel = entry => (entry.depth > 0 && entry.node.label.includes('/') ? entry.node.label.slice(0, entry.node.label.lastIndexOf('/') + 1) : '') + label(entry.row)
function directoryKeydown(event, entry) {
  if (event.key === 'ArrowLeft' && entry.expanded || event.key === 'ArrowRight' && !entry.expanded) {
    event.preventDefault()
    toggleDirectory(entry.node.path)
  }
}
let openGeneration = 0
const historyErrorMessage = computed(() => isEnvironmentStaleError(historyError.value) ? t('environments.pool.errors.stale') : String(historyError.value?.message || historyError.value || ''))
const label = (view) => view.target.kind === 'directory' ? view.target.name || view.target.path.split(/[\\/]/).filter(Boolean).at(-1) || view.target.path : t(`environments.targets.${view.target.kind}`)
const effectiveLocation = (view) => view.locations.find((location) => location.role === 'primary')?.path || view.target.path
const rows = computed(() => props.targets.map(normalizeTargetView).sort((a, b) => {
  const rank = { user: 0, system: 1, directory: 2 }
  return (rank[a.target.kind] ?? 3) - (rank[b.target.kind] ?? 3) || (a.target.name || a.target.path).localeCompare(b.target.name || b.target.path, 'en', { numeric: true, sensitivity: 'base' }) || a.target.path.localeCompare(b.target.path, 'en') || a.target.id.localeCompare(b.target.id, 'en')
}).filter((row) => !props.directoryOnly || row.target.kind === 'directory'))
const statusFilter = ref('all')
const filteredRows = computed(() => rows.value.filter((row) => (statusFilter.value === 'all' || status(row) === statusFilter.value) && [label(row), row.target.path, ...row.locations.map((location) => location.path)].some((value) => value.toLowerCase().includes(search.value.trim().toLowerCase()))))
const sortState = ref({ key: '', direction: '' })
const pendingTokenSort = ref(null)
const tokenStates = ref(new Map())
const targetTable = ref(null)
const activeTokenTooltip = ref(null)
const tokenTooltipTarget = globalThis.document?.body || null
const repositoryRowElements = new Map()
const intersectingTargetIDs = new Set()
let tokenObserver = null
const inspectionSkillCount = (id) => {
  const inspection = inspectionFor(id)
  if (!inspection) return null
  return (inspection.skills || inspection.Skills || []).length
}
const tokenStateFor = (id) => tokenStates.value.get(id)
const tokenEntry = (id) => tokenEstimateRows(tokenStateFor(id)?.estimate, true).find(row => row.key === 'entry')?.count ?? null
const tokenSortProgress = computed(() => pendingTokenSort.value ? { total: pendingTokenSort.value.ids.length, done: pendingTokenSort.value.ids.filter(tokenEstimateSettled).length } : null)
const compareRows = (left, right) => {
  if (!sortState.value.key) return 0
  const value = sortState.value.key === 'skills' ? inspectionSkillCount : tokenEntry
  const a = value(left.target.id), b = value(right.target.id)
  if (a === null || b === null) return a === null && b === null ? 0 : a === null ? 1 : -1
  return (a - b) * (sortState.value.direction === 'asc' ? 1 : -1)
}
const visible = computed(() => filteredRows.value.map((row, index) => ({ row, index })).sort((a, b) => compareRows(a.row, b.row) || a.index - b.index).map(item => item.row))
const presentedSort = (key) => key === 'tokens' && pendingTokenSort.value ? pendingTokenSort.value : sortState.value.key === key ? sortState.value : null
const sortIcon = (key) => !presentedSort(key) ? ArrowUpDown : presentedSort(key).direction === 'asc' ? ArrowUp : ArrowDown
const sortAria = (key) => !presentedSort(key) ? 'none' : presentedSort(key).direction === 'asc' ? 'ascending' : 'descending'
const nextSortDirection = (key) => presentedSort(key)?.direction === 'desc' ? 'asc' : 'desc'
function setSort(key) {
  const direction = nextSortDirection(key)
  if (key === 'skills') {
    pendingTokenSort.value = null
    sortState.value = { key, direction }
    return
  }
  const ids = filteredRows.value.map(row => row.target.id)
  if (ids.every(tokenEstimateSettled)) {
    pendingTokenSort.value = null
    sortState.value = { key, direction }
    return
  }
  pendingTokenSort.value = { key, direction, ids, signature: ids.join('\u0000') }
  for (const id of ids) enqueueRepositoryToken(id)
  applyPendingTokenSort()
}
const tokenRowsFor = (id) => tokenEstimateRows(tokenStateFor(id)?.estimate, true)
const tokenValueLabel = (count) => count === null ? t('tokenEstimates.unavailable') : t('tokenEstimates.exact', { count: n(count) })
const tokenSummaryLabel = (id) => tokenRowsFor(id).map(row => `${t(`tokenEstimates.${row.key}`)}: ${tokenValueLabel(row.count)}`).join('. ')
const tokenTooltipStyle = computed(() => activeTokenTooltip.value ? {
  left: `${activeTokenTooltip.value.left}px`,
  top: `${activeTokenTooltip.value.top}px`,
} : undefined)
function showTokenTooltip(event, id) {
  const rect = event.currentTarget?.getBoundingClientRect?.()
  if (!rect) return
  const gap = 6, edge = 8, expectedHeight = 320
  const viewportWidth = Math.max(0, globalThis.innerWidth || 1024)
  const viewportHeight = Math.max(0, globalThis.innerHeight || 768)
  const width = Math.min(260, Math.max(0, viewportWidth - edge * 2))
  const left = Math.max(edge, Math.min(rect.right - width, viewportWidth - width - edge))
  const top = viewportHeight - rect.bottom >= expectedHeight + gap
    ? rect.bottom + gap
    : Math.max(edge, rect.top - expectedHeight - gap)
  activeTokenTooltip.value = { id, left, top }
}
function hideTokenTooltip() { activeTokenTooltip.value = null }
const inspectionSnapshotKey = computed(() => JSON.stringify({
  revision: props.document.revision,
  inspections: props.inspections.map(inspection => ({ id: inspection.targetId || inspection.TargetID, skills: availableSkillSnapshot(inspection) })),
}))
const filteredTargetSignature = computed(() => filteredRows.value.map(row => row.target.id).join('\u0000'))
let activeTokenRequests = 0
let tokenQueue = []
let tokenDisposed = false
const repositoryTokenKey = (id, inspection) => JSON.stringify({ revision: props.document.revision, id, skills: availableSkillSnapshot(inspection) })
const tokenEstimateSettled = (id) => ['ready', 'error'].includes(tokenStateFor(id)?.status)
function setTokenState(id, state) { tokenStates.value = new Map(tokenStates.value).set(id, state) }
function enqueueRepositoryToken(id) {
  const inspection = inspectionFor(id)
  if (!inspection) return
  const key = repositoryTokenKey(id, inspection)
  const current = tokenStateFor(id)
  if (current?.key === key && ['queued', 'loading', 'ready', 'error'].includes(current.status)) return
  setTokenState(id, { key, status: 'queued' })
  tokenQueue.push({ id, inspection, key, revision: props.document.revision })
  pumpTokenQueue()
}
function pumpTokenQueue() {
  while (!tokenDisposed && activeTokenRequests < 3 && tokenQueue.length) {
    const task = tokenQueue.shift()
    if (tokenStateFor(task.id)?.key !== task.key) continue
    activeTokenRequests++
    setTokenState(task.id, { key: task.key, status: 'loading' })
    void runTokenEstimate(task)
  }
}
async function runTokenEstimate(task) {
  try {
    if (!props.estimateTokens) throw new Error('token_estimate_unavailable')
    const response = await props.estimateTokens({ targetId: task.id, revision: task.revision, scope: 'available' })
    const estimate = availableEstimateForResponse(response, task.revision, task.id, task.inspection)
    if (tokenDisposed || tokenStateFor(task.id)?.key !== task.key) return
    setTokenState(task.id, { key: task.key, status: 'ready', estimate })
  } catch (cause) {
    if (tokenDisposed || tokenStateFor(task.id)?.key !== task.key) return
    setTokenState(task.id, { key: task.key, status: 'error', error: cause })
  } finally {
    activeTokenRequests--
    pumpTokenQueue()
    applyPendingTokenSort()
  }
}
function applyPendingTokenSort() {
  const pending = pendingTokenSort.value
  if (!pending || pending.signature !== pending.ids.join('\u0000') || !pending.ids.every(tokenEstimateSettled)) return
  sortState.value = { key: 'tokens', direction: pending.direction }
  pendingTokenSort.value = null
}
function targetIDForElement(element) {
  return element?.dataset?.targetId || element?.getAttribute?.('data-target-id') || element?.props?.['data-target-id'] || ''
}
function setRepositoryRowElement(row, element) {
  if (!props.directoryOnly) return
  const id = row.target.id
  const previous = repositoryRowElements.get(id)
  if (previous && previous !== element) tokenObserver?.unobserve(previous)
  if (!element) {
    repositoryRowElements.delete(id)
    intersectingTargetIDs.delete(id)
    return
  }
  repositoryRowElements.set(id, element)
  tokenObserver?.observe(element)
}
onMounted(() => {
  globalThis.addEventListener?.('resize', hideTokenTooltip)
  globalThis.addEventListener?.('scroll', hideTokenTooltip, true)
  if (!props.directoryOnly || typeof globalThis.IntersectionObserver !== 'function') return
  tokenObserver = new globalThis.IntersectionObserver((entries) => {
    for (const entry of entries) {
      const id = targetIDForElement(entry.target)
      if (!id) continue
      if (!entry.isIntersecting) { intersectingTargetIDs.delete(id); continue }
      intersectingTargetIDs.add(id)
      enqueueRepositoryToken(id)
    }
  }, { root: targetTable.value, rootMargin: '120px 0px' })
  for (const element of repositoryRowElements.values()) tokenObserver.observe(element)
})
onBeforeUnmount(() => {
  tokenDisposed = true; tokenQueue = []; tokenObserver?.disconnect()
  globalThis.removeEventListener?.('resize', hideTokenTooltip)
  globalThis.removeEventListener?.('scroll', hideTokenTooltip, true)
})
const selected = computed(() => rows.value.find((row) => row.target.id === selectedId.value))
const planFor = (id) => props.plans.find((plan) => (plan.target || plan.Target)?.id === id || (plan.target || plan.Target)?.ID === id)
const visibleHistory = computed(() => mergeTargetHistory(history.value, props.results.filter((result) => (result.targetId || result.TargetID) === selectedId.value)))
const resultFor = (id) => props.results.find((result) => (result.targetId || result.TargetID) === id)
const inspectionFor = (id) => props.inspections.find((item) => (item.targetId || item.TargetID) === id)
watch(inspectionSnapshotKey, () => {
  const nextStates = new Map()
  for (const row of rows.value) {
    const inspection = inspectionFor(row.target.id)
    if (!inspection) continue
    const key = repositoryTokenKey(row.target.id, inspection)
    const current = tokenStateFor(row.target.id)
    if (current?.key === key) nextStates.set(row.target.id, current)
  }
  tokenStates.value = nextStates
  tokenQueue = tokenQueue.filter(task => nextStates.get(task.id)?.key === task.key)
  if (!props.directoryOnly) return
  if (typeof globalThis.IntersectionObserver === 'function') {
    for (const id of intersectingTargetIDs) enqueueRepositoryToken(id)
  } else {
    for (const row of rows.value) enqueueRepositoryToken(row.target.id)
  }
  for (const id of pendingTokenSort.value?.ids || []) enqueueRepositoryToken(id)
  pumpTokenQueue()
}, { immediate: true })
watch(filteredTargetSignature, (signature) => {
  const ids = filteredRows.value.map(row => row.target.id)
  if (pendingTokenSort.value) {
    pendingTokenSort.value = { ...pendingTokenSort.value, ids, signature }
  } else if (sortState.value.key === 'tokens' && !ids.every(tokenEstimateSettled)) {
    pendingTokenSort.value = { ...sortState.value, ids, signature }
    sortState.value = { key: '', direction: '' }
  } else {
    return
  }
  for (const id of ids) enqueueRepositoryToken(id)
  applyPendingTokenSort()
})
const latest = (row) => mergeTargetHistory(props.history[row.target.id] || [], props.results.filter((result) => (result.targetId || result.TargetID) === row.target.id))[0]
const status = (row) => {
  if (!props.directoryOnly) return targetStatus(row, planFor(row.target.id), resultFor(row.target.id))
  return repositoryTargetStatus(row, inspectionFor(row.target.id))
}
const statusCounts = computed(() => ['invalid', 'unavailable'].map((value) => ({ value, count: rows.value.filter((row) => status(row) === value).length })).filter((item) => item.count))
const source = (row) => {
  const value = row.effectiveSource
  if (value.kind === 'target') return t('environments.targets.manual')
  if (value.kind === 'rule') return [t('environments.targets.rule'), value.name || value.id, props.document.config.rules.find((rule) => rule.id === value.id)?.path].filter(Boolean).join(' · ')
  return t('environments.targets.unbound')
}
async function open(row, tab = 'configuration') {
  drawerTab.value = tab
  const generation = ++openGeneration
  selectedId.value = row.target.id; history.value = []; historyError.value = ''
  reading.value = props.directoryOnly
  try {
    const results = await Promise.allSettled([props.loadHistory(row.target.id), props.directoryOnly ? props.inspectTarget(row.target.id) : Promise.resolve()])
    if (generation !== openGeneration || selectedId.value !== row.target.id) return
    if (results[0].status === 'fulfilled') history.value = results[0].value || []
    else historyError.value = results[0].reason
    if (results[1].status === 'rejected') historyError.value = results[1].reason
  } catch (cause) { if (selectedId.value === row.target.id) historyError.value = cause }
  finally { if (generation === openGeneration) reading.value = false }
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
    <div v-if="directoryOnly" class="repository-summary"><strong>{{ t('environments.views.targets') }}</strong><span>{{ t('environments.rules.destinations', { count: rows.length }) }}</span><span v-if="inspecting">{{ t('environments.repositoryStatus.inspecting') }}</span><span v-if="tokenSortProgress" role="status">{{ t('environments.repositoryStatus.preparingTokenSort', tokenSortProgress) }}</span><span v-for="item in statusCounts" :key="item.value">{{ t(`environments.status.${item.value}`) }} {{ item.count }}</span></div>
    <div class="target-toolbar">
      <label class="target-search"><AppIcon :icon="Search" :size="14" /><input v-model="search" :aria-label="t('environments.targets.search')" :placeholder="t('environments.targets.search')"></label>
      <div v-if="directoryOnly" class="repository-view-switch app-tabs" role="group" :aria-label="t('environments.repositoryStatus.viewMode')">
        <button v-for="mode in ['list', 'tree']" :key="mode" type="button" :aria-pressed="viewMode === mode" :aria-label="t(`environments.repositoryStatus.${mode}View`)" :title="t(`environments.repositoryStatus.${mode}View`)" @click="setViewMode(mode)"><AppIcon :icon="mode === 'tree' ? ListTree : List" :size="14" /><span>{{ t(`environments.repositoryStatus.${mode}View`) }}</span></button>
      </div>
      <AppButton icon-only size="sm" :disabled="busy" :title="t('environments.targets.rescan')" :aria-label="t('environments.targets.rescan')" @click="refresh"><template #icon><AppIcon :icon="RefreshCw" :size="14" /></template></AppButton>
      <AppButton icon-only size="sm" :disabled="busy" :title="t('environments.targets.add')" :aria-label="t('environments.targets.add')" @click="pick"><template #icon><AppIcon :icon="Plus" :size="14" /></template></AppButton>
      <select v-if="directoryOnly" v-model="statusFilter" :aria-label="t('environments.repositories.filterStatus')"><option value="all">{{ t('environments.repositoryStatus.all') }}</option><option v-for="value in ['ready', 'invalid', 'unavailable', 'uninspected']" :key="value" :value="value">{{ t(`environments.status.${value}`) }}</option></select>
    </div>
    <div v-if="errorMessage && !pendingPath" class="target-error" role="alert">{{ errorMessage }}</div>
    <div ref="targetTable" class="target-table" :class="{ 'repository-mode': directoryOnly }" role="table" :aria-label="t('environments.views.targets')">
      <div class="target-header" role="row">
        <span role="columnheader">{{ t('environments.targets.target') }}</span>
        <span role="columnheader">{{ t(directoryOnly ? 'environments.repositoryStatus.lastApplication' : 'environments.targets.binding') }}</span>
        <template v-if="directoryOnly">
          <span role="columnheader" :aria-sort="sortAria('skills')"><button type="button" class="column-sort" :aria-label="t('environments.repositoryStatus.sortSkillCount')" @click="setSort('skills')">{{ t('environments.repositoryStatus.skillCount') }}<AppIcon :icon="sortIcon('skills')" :size="12" /></button></span>
          <span role="columnheader" :aria-sort="sortAria('tokens')" :aria-busy="pendingTokenSort ? 'true' : undefined"><button type="button" class="column-sort" :aria-label="t('environments.repositoryStatus.sortTokens')" @click="setSort('tokens')">{{ t('environments.repositoryStatus.tokens') }}<AppIcon :icon="sortIcon('tokens')" :size="12" /></button></span>
        </template>
        <template v-else><span role="columnheader">{{ t('environments.targets.capabilities') }}</span><span role="columnheader">{{ t('environments.repositories.status') }}</span></template>
        <span role="columnheader"></span>
      </div>
      <template v-for="entry in displayRows" :key="entry.key">
      <div v-if="!entry.row" class="directory-row" role="row" :data-directory-path="entry.node.path">
        <div role="cell" aria-colspan="5"><button type="button" class="directory-disclosure" :style="{ '--tree-depth': Math.min(entry.depth, 6) }" :aria-label="disclosureLabel(entry)" :aria-expanded="entry.expanded" :title="entry.node.path" @click="toggleDirectory(entry.node.path)" @keydown="directoryKeydown($event, entry)"><AppIcon :icon="ChevronRight" :size="14" class="tree-chevron" :class="{ expanded: entry.expanded }" /><AppIcon :icon="entry.expanded ? FolderOpen : Folder" :size="14" /><strong>{{ entry.node.label }}</strong><small>{{ entry.node.count }}</small></button></div>
      </div>
      <template v-else v-for="row in [entry.row]" :key="row.target.id">
      <div :ref="element => setRepositoryRowElement(row, element)" :data-target-id="row.target.id" class="target-row" role="row">
        <div class="target-identity" :class="{ 'tree-identity': treeMode }" :style="treeMode ? { '--tree-depth': Math.min(entry.depth, 6) } : undefined" role="cell">
          <div v-if="treeMode" class="target-tree-name"><button v-if="entry.node.children.length" type="button" class="target-disclosure" :title="entry.node.path" :aria-label="disclosureLabel(entry)" :aria-expanded="entry.expanded" @click="toggleDirectory(entry.node.path)" @keydown="directoryKeydown($event, entry)"><AppIcon :icon="ChevronRight" :size="14" class="tree-chevron" :class="{ expanded: entry.expanded }" /></button><span v-else class="tree-spacer"></span><AppIcon :icon="FolderOpen" :size="14" /><strong :title="effectiveLocation(row)">{{ treeLabel(entry) }}</strong><small v-if="entry.node.children.length">{{ entry.node.count }}</small></div>
          <strong v-else :title="label(row)">{{ label(row) }}</strong><code v-if="!treeMode" :title="effectiveLocation(row)">{{ effectiveLocation(row) }}</code>
        </div>
        <div v-if="directoryOnly" class="target-binding" role="cell"><span>{{ latest(row) ? t(`environments.status.${latest(row).status || latest(row).Status}`) : t('environments.repositoryStatus.noApplication') }}</span><small v-if="latest(row)?.createdAt">{{ latest(row).createdAt }}</small></div>
        <div v-else class="target-binding" role="cell"><span :title="document.config.presets.find((preset) => preset.id === row.effectivePresetId)?.name">{{ document.config.presets.find((preset) => preset.id === row.effectivePresetId)?.name || t('environments.targets.unbound') }}</span><button v-if="directoryOnly && row.effectiveSource.kind === 'rule'" type="button" class="source-link" :title="t('environments.repositoryStatus.openRule')" @click="$emit('open-rule', row.effectiveSource.id)">{{ source(row) }}</button><small v-else-if="row.effectivePresetId" :title="source(row)">{{ source(row) }}</small><small v-if="directoryOnly && latest(row)?.createdAt">{{ t('environments.repositoryStatus.lastApplied', { time: latest(row).createdAt }) }} · {{ t(`environments.status.${latest(row).status || latest(row).Status}`) }}</small></div>
        <template v-if="directoryOnly">
          <div class="target-metric skill-count" role="cell"><strong v-if="inspectionSkillCount(row.target.id) !== null">{{ inspectionSkillCount(row.target.id) }}</strong><span v-else :aria-label="t('environments.repositoryStatus.inspecting')">—</span></div>
          <div class="target-metric target-token" role="cell">
            <span v-if="tokenStateFor(row.target.id)?.status === 'loading'" class="target-token-state" role="status">{{ t('environments.repositoryStatus.estimatingTokens') }}</span>
            <span v-else-if="tokenStateFor(row.target.id)?.status === 'error'" class="target-token-state" :title="t('tokenEstimates.unavailable')">—</span>
            <div v-else-if="tokenStateFor(row.target.id)?.estimate" class="token-trigger" tabindex="0" :aria-label="tokenSummaryLabel(row.target.id)" :aria-describedby="activeTokenTooltip?.id === row.target.id ? 'repository-token-breakdown' : undefined" @mouseenter="showTokenTooltip($event, row.target.id)" @mouseleave="hideTokenTooltip" @focus="showTokenTooltip($event, row.target.id)" @blur="hideTokenTooltip">
              <strong :aria-label="tokenValueLabel(tokenEntry(row.target.id))">≈ {{ formatTokenCount(tokenEntry(row.target.id), locale) }}</strong>
            </div>
            <span v-else class="target-token-state" :aria-label="t('environments.repositoryStatus.estimatingTokens')">—</span>
          </div>
        </template>
        <template v-else>
          <div class="target-capabilities" role="cell"><span v-if="row.capabilities.git">{{ t('environments.targets.git') }}</span><span v-if="row.capabilities.codex">{{ t('environments.targets.codex') }}</span><span v-if="row.capabilities.skills">{{ t('environments.targets.skills') }}</span></div>
          <span class="target-status" role="cell" :class="status(row)">{{ t(`environments.status.${status(row)}`) }}</span>
        </template>
        <div class="target-actions" role="cell">
          <AppButton v-if="directoryOnly" size="sm" :title="t('environments.repositoryStatus.detailsAction', { name: label(row) })" :aria-label="t('environments.repositoryStatus.detailsAction', { name: label(row) })" @click="open(row)"><template #icon><AppIcon :icon="FolderOpen" :size="14" /></template>{{ t('environments.repositoryStatus.details') }}</AppButton>
          <template v-else>
          <AppButton icon-only size="sm" :title="t('environments.targets.openAction', { name: label(row) })" :aria-label="t('environments.targets.openAction', { name: label(row) })" @click="open(row)"><template #icon><AppIcon :icon="FolderOpen" :size="14" /></template></AppButton>
          <AppButton :icon-only="!directoryOnly" size="sm" :disabled="planning || !row.capabilities.available" :title="t(directoryOnly ? 'environments.repositoryStatus.currentAction' : 'environments.targets.previewAction', { name: label(row) })" :aria-label="t(directoryOnly ? 'environments.repositoryStatus.currentAction' : 'environments.targets.previewAction', { name: label(row) })" @click="directoryOnly ? open(row) : preview(row)"><template #icon><AppIcon :icon="Workflow" :size="14" /></template><template v-if="directoryOnly">{{ t('environments.repositoryStatus.current') }}</template></AppButton>
          <AppButton icon-only size="sm" :title="t('environments.targets.historyAction', { name: label(row) })" :aria-label="t('environments.targets.historyAction', { name: label(row) })" @click="open(row)"><template #icon><AppIcon :icon="History" :size="14" /></template></AppButton>
          </template>
        </div>
      </div>
      </template>
      </template>
      <div v-if="!visible.length" class="target-empty">{{ t('environments.targets.empty') }}</div>
    </div>
    <Teleport :to="tokenTooltipTarget" :disabled="!tokenTooltipTarget">
      <div v-if="activeTokenTooltip" id="repository-token-breakdown" class="token-breakdown" role="tooltip" :style="tokenTooltipStyle">
        <strong>{{ t('environments.repositoryStatus.tokenBreakdown') }}</strong>
        <dl><template v-for="metric in tokenRowsFor(activeTokenTooltip.id)" :key="metric.key"><dt>{{ t(`tokenEstimates.${metric.key}`) }}</dt><dd :title="tokenValueLabel(metric.count)" :aria-label="tokenValueLabel(metric.count)">{{ metric.count === null ? '—' : `≈ ${formatTokenCount(metric.count, locale)}` }}</dd></template></dl>
        <small v-if="!tokenStateFor(activeTokenTooltip.id)?.estimate?.complete">{{ t('tokenEstimates.incomplete') }}</small>
      </div>
    </Teleport>
    <EnvironmentTargetDrawer v-if="selected" :view="selected" :read-only="directoryOnly" :initial-tab="drawerTab" :estimate-tokens="estimateTokens" :inspection="inspectionFor(selectedId)" :inspecting="inspecting || reading" :document="document" :plan="planFor(selectedId)" :result="resultFor(selectedId)" :history="visibleHistory" :history-error="historyErrorMessage" :save="saveTarget" :remove="removeTarget" :rollback="rollback" @close="selectedId = ''" />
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
.repository-summary { display: flex; flex-wrap: wrap; gap: var(--space-6); align-items: center; padding: var(--space-6); font-size: var(--fs-sm); }
.repository-summary span { color: var(--text-muted); }
.source-link { padding: 0; border: 0; background: transparent; color: var(--accent-strong); font: inherit; font-size: var(--fs-xs); text-align: left; cursor: pointer; }
.target-toolbar select { min-width: 0; height: 28px; background: var(--elevated); color: var(--text); border: 1px solid var(--border); border-radius: var(--radius-sm); }
.target-toolbar { display: flex; flex-wrap: wrap; gap: var(--space-4); align-items: center; padding: var(--space-5) var(--space-6); border-bottom: 1px solid var(--border); }
.target-search { flex: 1 1 200px; min-width: 0; height: 28px; display: flex; align-items: center; gap: var(--space-3); border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0 var(--space-4); color: var(--text-muted); }
.repository-view-switch { flex: 0 0 auto; gap: var(--space-4); }
.repository-view-switch > button { display: inline-flex; align-items: center; gap: var(--space-3); white-space: nowrap; }
.target-search input { width: 100%; min-width: 0; border: 0; background: transparent; outline: 0; color: var(--text); }
.target-table { min-height: 0; overflow: auto; }
.target-header, .target-row { box-sizing: border-box; display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) minmax(70px, .8fr) 74px 220px; align-items: center; gap: var(--space-4); padding: var(--space-4) var(--space-6); border-bottom: 1px solid var(--border); }
.repository-mode .target-header, .repository-mode .target-row { grid-template-columns: minmax(0, 1.5fr) minmax(0, .8fr) 92px 112px 116px; }
.target-header { color: var(--text-muted); font-size: var(--fs-xs); }
.column-sort { display: inline-flex; align-items: center; gap: var(--space-2); padding: 0; border: 0; background: transparent; color: inherit; font: inherit; cursor: pointer; }
.column-sort:hover { color: var(--text); }
.column-sort:focus-visible { outline: 2px solid var(--focus-ring); outline-offset: 2px; border-radius: var(--radius-sm); }
.target-row { min-height: 42px; font-size: var(--fs-xs); }
.target-row:hover { background: var(--elevated); }
.directory-row { padding: 0 var(--space-6); border-bottom: 1px solid var(--border); background: var(--surface); }
.directory-disclosure { box-sizing: border-box; display: flex; align-items: center; gap: var(--space-4); width: 100%; min-width: 0; min-height: 34px; padding: var(--space-4) 0; padding-inline-start: calc(var(--tree-depth) * var(--space-7)); border: 0; background: transparent; color: var(--text-secondary); font: inherit; font-size: var(--fs-xs); text-align: left; cursor: pointer; }
.directory-disclosure > strong { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.directory-disclosure > small { flex: 0 0 auto; color: var(--text-muted); font-weight: var(--fw-regular); font-size: var(--fs-xs); }
.directory-disclosure:hover { color: var(--text); }
.directory-disclosure :deep(svg), .target-tree-name :deep(svg) { flex: 0 0 auto; }
.tree-chevron { transition: transform var(--dur-fast); }
.tree-chevron.expanded { transform: rotate(90deg); }
.tree-identity { padding-inline-start: calc(var(--tree-depth) * var(--space-7)); }
.target-tree-name { display: flex; align-items: center; gap: var(--space-3); min-width: 0; }
.target-tree-name > small { flex: 0 0 auto; color: var(--text-muted); font-size: var(--fs-xs); }
.target-tree-name > strong { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.target-disclosure, .tree-spacer { flex: 0 0 18px; width: 18px; height: 22px; }
.target-disclosure { display: inline-flex; align-items: center; justify-content: center; border: 0; padding: 0; background: transparent; color: var(--text-secondary); cursor: pointer; }
.target-disclosure:focus-visible, .directory-disclosure:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.target-identity, .target-binding { min-width: 0; display: grid; gap: var(--space-2); }
.target-identity > *, .target-binding > *, .target-status { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.target-identity code, .target-binding small { color: var(--text-muted); }
.target-capabilities { min-width: 0; display: flex; gap: var(--space-3); flex-wrap: wrap; color: var(--text-secondary); }
.target-metric { min-width: 0; font-variant-numeric: tabular-nums; }
.target-metric > strong { font-weight: var(--fw-semibold); }
.target-token { position: relative; }
.target-token-state { color: var(--text-muted); }
.token-trigger { display: inline-grid; max-width: 100%; outline: 0; }
.token-trigger:focus-visible > strong { outline: 2px solid var(--focus-ring); outline-offset: 2px; border-radius: var(--radius-sm); }
.token-breakdown { position: fixed; z-index: var(--z-menu); box-sizing: border-box; display: grid; gap: var(--space-4); width: min(260px, calc(100vw - 16px)); max-height: calc(100vh - 16px); overflow: auto; padding: var(--space-5) var(--space-6); border: 1px solid var(--border-strong); border-radius: var(--radius-sm); background: var(--surface); color: var(--text-secondary); box-shadow: var(--shadow-md); pointer-events: none; }
.token-breakdown > strong { color: var(--text); }
.token-breakdown dl { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--space-3) var(--space-6); margin: 0; }
.token-breakdown dt { min-width: 0; color: var(--text-muted); }
.token-breakdown dd { margin: 0; color: var(--text); white-space: nowrap; }
.token-breakdown small { color: var(--warning); line-height: 1.5; }
.target-actions { flex-wrap: wrap; min-width: 0; display: flex; justify-content: flex-end; gap: var(--space-2); }
.target-status.invalid, .target-status.blocked, .target-status.failed, .target-error { color: var(--danger); }
.target-status.drifted, .target-status.stale { color: var(--warning); }
.target-status.ready, .target-status.consistent { color: var(--success); }
.target-empty, .target-error { padding: var(--space-6); }
.add-target-mask { position: absolute; inset: 0; z-index: var(--z-modal); display: flex; align-items: center; justify-content: center; background: var(--overlay); }
.add-target-dialog { box-sizing: border-box; min-width: 0; width: min(380px, 95%); display: grid; gap: var(--space-5); padding: var(--space-6); border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--surface); box-shadow: var(--shadow-lg); }
.add-target-dialog code { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.add-target-dialog input { box-sizing: border-box; width: 100%; min-width: 0; height: 30px; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); padding: 0 var(--space-4); }
.add-target-actions { display: flex; justify-content: flex-end; gap: var(--space-4); }
@media (max-width: 900px) {
  .target-table:not(.repository-mode) .target-header, .target-table:not(.repository-mode) .target-row { grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr) 74px 220px; }
  .target-table:not(.repository-mode) .target-capabilities { grid-column: 1 / 3; grid-row: 2; }
  .target-table:not(.repository-mode) .target-header > :nth-child(3) { display: none; }
  .target-table:not(.repository-mode) .target-actions { grid-column: 4; grid-row: 1 / 3; }
  .target-table:not(.repository-mode) .target-status { grid-column: 3; grid-row: 1 / 3; }
  .repository-mode .target-header, .repository-mode .target-row { grid-template-columns: minmax(0, 1fr) 78px 104px 116px; }
  .repository-mode .target-header > :nth-child(2), .repository-mode .target-row > .target-binding { display: none; }
}
@media (max-width: 640px) {
  .target-search { flex-basis: 100%; }
  .target-table:not(.repository-mode) .target-header, .target-table:not(.repository-mode) .target-row { grid-template-columns: minmax(0, 1fr) 130px; }
  .target-table:not(.repository-mode) .target-header > :nth-child(2), .target-table:not(.repository-mode) .target-header > :last-child { display: none; }
  .target-table:not(.repository-mode) .target-header > :nth-child(4) { grid-column: 2; text-align: right; }
  .target-table:not(.repository-mode) .target-identity { grid-column: 1; grid-row: 1; }
  .target-table:not(.repository-mode) .target-binding { grid-column: 1; grid-row: 2; }
  .target-table:not(.repository-mode) .target-capabilities { grid-column: 1; grid-row: 3; }
  .target-table:not(.repository-mode) .target-status { grid-column: 2; grid-row: 1; text-align: right; }
  .target-table:not(.repository-mode) .target-actions { grid-column: 2; grid-row: 2 / 4; flex-direction: column; align-items: flex-end; }
  .repository-mode .target-header, .repository-mode .target-row { grid-template-columns: minmax(0, 1fr) 66px 96px; }
  .repository-mode .target-header > :last-child { display: none; }
  .repository-mode .target-row { min-height: 62px; }
  .repository-mode .target-identity { grid-column: 1; grid-row: 1 / 3; }
  .repository-mode .skill-count { grid-column: 2; grid-row: 1; }
  .repository-mode .target-token { grid-column: 3; grid-row: 1; }
  .repository-mode .target-actions { grid-column: 2 / 4; grid-row: 2; }
}
</style>
