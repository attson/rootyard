<script setup>
import { useI18n } from 'vue-i18n'
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { FolderTree, FolderOpen, Library, SlidersHorizontal } from 'lucide-vue-next'
import AppIcon from '../ui/AppIcon.vue'
import EnvironmentResourcePoolManager from './EnvironmentResourcePoolManager.vue'
import EnvironmentPresetManager from './EnvironmentPresetManager.vue'
import EnvironmentRuleManager from './EnvironmentRuleManager.vue'
import EnvironmentGlobalRedistribution from './EnvironmentGlobalRedistribution.vue'
import EnvironmentTargetManager from './EnvironmentTargetManager.vue'
import EnvironmentDiffPanel from './EnvironmentDiffPanel.vue'
import EnvironmentToolApply from './EnvironmentToolApply.vue'
import {
  AcceptEnvironmentTargetCandidate,
  AddEnvironmentTarget,
  ApplyEnvironmentRulePlans,
  DeleteEnvironmentTarget,
  GetEnvironmentTargetHistory,
  GetEnvironmentTargets,
  GetEnvironmentRuleScopes,
  PickEnvironmentTargetDirectory,
  InspectEnvironmentTargets,
  InspectEnvironmentRuleScope,
  PreviewEnvironmentRuleOperation,
  PrepareEnvironmentRuleReclaim,
  ApplyEnvironmentRuleReclaim,
  PrepareEnvironmentRulePublish,
  ApplyEnvironmentRulePublish,
  GetEnvironmentRuleOperationHistory,
  RestoreEnvironmentRuleOperation,
  PrepareEnvironmentGlobalRedistribution,
  ApplyEnvironmentGlobalRedistribution,
  GetEnvironmentGlobalRedistributionHistory,
  RecoverEnvironmentGlobalRedistribution,
  PlanEnvironmentRule,
  RollbackEnvironmentTarget,
  UpdateEnvironmentTarget,
  CancelEnvironmentScan,
  CloneEnvironmentPreset,
  DeleteEnvironmentPoolItem,
  DeleteEnvironmentPoolScanRoot,
  DeleteEnvironmentPreset,
  DeleteEnvironmentRule,
  EstimateEnvironmentTokens,
  GetEnvironmentDocument,
  GetEnvironmentPoolScanRoots,
  GetEnvironmentPoolScanSources,
  GetEnvironmentSkillDiscoveryPaths,
  GetEnvironmentState,
  IgnoreEnvironmentPoolItem,
  OpenEnvironmentSkillArtifact,
  ReadEnvironmentSkillFile,
  PickDirectoryFrom,
  ReplaceEnvironmentPoolItem,
  RestoreIgnoredEnvironmentPoolItem,
  SaveEnvironmentDefaults,
  SaveEnvironmentSettingFields,
  SaveEnvironmentPoolItem,
  SaveEnvironmentPoolScanRoots,
  SaveEnvironmentPoolScanSources,
  SaveEnvironmentSkillDiscoveryPaths,
  SaveEnvironmentPreset,
  SaveEnvironmentRule,
  StartEnvironmentPoolScan,
  StartEnvironmentResourceScan,
  StartEnvironmentScan,
} from '../../../wailsjs/go/main/App'
import { EventsOff, EventsOn } from '../../../wailsjs/runtime/runtime'
import { codexModelSuggestions, environmentResourceSummary, isEnvironmentStaleError, normalizeEnvironmentDocument, canApplyTarget, normalizeTargetView, repositoryTargetStatus } from '../../projectEnvironmentUi.js'

const { t, locale } = useI18n()
const emit = defineEmits(['summary'])

const document = ref(normalizeEnvironmentDocument())
const state = ref({ version: 1, ruleScans: [], repositories: [] })
const activeView = ref('pool')
const poolKind = ref('setting')
const ruleView = ref('rules')
const initialRuleId = ref('')
const previewRuleId = ref('')
const inspections = shallowRef([])
const inspecting = ref(false)
let previewGeneration = 0
const loading = ref(true)
const error = ref('')
const errorMessage = computed(() => isEnvironmentStaleError(error.value) ? t('environments.pool.errors.stale') : error.value)
const scanError = ref('')
const scanErrorMessage = computed(() => isEnvironmentStaleError(scanError.value) ? t('environments.pool.errors.stale') : String(scanError.value?.message || scanError.value || ''))
const settingsScanError = ref('')
const skillScanError = ref('')
const scanPhaseError = (value) => isEnvironmentStaleError(value) ? t('environments.pool.errors.stale') : String(value?.message || value || '')
const settingsScanErrorMessage = computed(() => scanPhaseError(settingsScanError.value))
const skillScanErrorMessage = computed(() => scanPhaseError(skillScanError.value))
const scanID = ref('')
const scanStarting = ref(false)
const scanKind = ref('')
const poolScanSummary = ref(null)
const settingsScanResult = ref(null)
const resourceScanResult = ref(null)
const unifiedResourceScan = ref(null)
const scanPhases = ref({ setting: 'idle', skill: 'idle' })
const pendingScanCompletions = new Map()
const acceptingCandidates = new Map()
let scanGeneration = 0

function updateScanPhase(kind, status) {
  scanPhases.value = { ...scanPhases.value, [kind]: status }
}
let targetReadGeneration = 0
let inspectionRequest = 0
const latestInspectionRequests = new Map()
const scanProgress = ref({})
const plans = shallowRef([])
const targets = ref([])
const ruleScopes = ref([])
const plannedTargetsAvailable = computed(() => {
  const availableIDs = new Set(targets.value.map(normalizeTargetView).filter((view) => view.capabilities.available).map((view) => view.target.id))
  return plans.value.every((plan) => availableIDs.has((plan.target || plan.Target).id || (plan.target || plan.Target).ID))
})
const targetError = ref('')
const targetErrorMessage = computed(() => isEnvironmentStaleError(targetError.value) ? t('environments.pool.errors.stale') : String(targetError.value?.message || targetError.value || ''))
const applyResults = ref([])
const planning = ref(false)
const applying = ref(false)
const repositoryAttention = computed(() => targets.value.map(normalizeTargetView).filter((row) => row.target.kind === 'directory').filter((row) => {
  const inspection = inspections.value.find((item) => (item.targetId || item.TargetID) === row.target.id)
  return ['invalid', 'unavailable'].includes(repositoryTargetStatus(row, inspection))
}).length)
const headerSummary = computed(() => ({
  ...environmentResourceSummary(document.value, previewRuleId.value ? plans.value : [], applyResults.value),
  phase: applying.value ? 'applying' : scanStarting.value || scanID.value || unifiedResourceScan.value ? 'scanning' : planning.value ? 'planning' : loading.value ? 'loading' : error.value || targetError.value || settingsScanError.value || skillScanError.value ? 'error' : 'ready',
}))
watch(headerSummary, (summary) => emit('summary', summary), { immediate: true })
const modelSuggestions = computed(() => codexModelSuggestions(document.value, plans.value))

const views = [
  { id: 'pool', labelKey: 'environments.views.pool', icon: Library },
  { id: 'presets', labelKey: 'environments.views.presets', icon: SlidersHorizontal },
  { id: 'rules', labelKey: 'environments.views.rules', icon: FolderTree },
  { id: 'targets', labelKey: 'environments.views.targets', icon: FolderOpen },
]

function manageMCPResources() {
  poolKind.value = 'mcpServer'
  activeView.value = 'pool'
}

function openView(id) {
  if (id === 'pool') poolKind.value = 'setting'
  activeView.value = id
}

async function refreshEnvironmentData(generation = scanGeneration) {
  error.value = ''
  try {
    const [nextDocument, nextState] = await Promise.all([GetEnvironmentDocument(), GetEnvironmentState()])
    if (generation !== scanGeneration) return
    document.value = normalizeEnvironmentDocument(nextDocument)
    state.value = nextState || { version: 1, ruleScans: [], repositories: [] }
    await refreshTargets()
  } catch (cause) {
    if (generation === scanGeneration) error.value = String(cause)
  } finally {
    if (generation === scanGeneration) loading.value = false
  }
}

async function startScan(ruleIDs = []) {
  if (scanStarting.value || scanID.value) return
  scanGeneration++
  scanStarting.value = true
  scanKind.value = 'repositories'
  error.value = ''
  scanProgress.value = {}
  try {
    scanID.value = await StartEnvironmentScan(ruleIDs)
    const completion = pendingScanCompletions.get(scanID.value)
    if (completion) await onScanComplete(completion)
  } catch (cause) {
    error.value = String(cause)
    scanKind.value = ''
  } finally {
    scanStarting.value = false
    pendingScanCompletions.clear()
  }
}

async function startPoolScan(scope = {}) {
  if (scanStarting.value || scanID.value) return
  scanGeneration++
  scanStarting.value = true
  scanKind.value = 'pool'
  poolScanSummary.value = null
  scanError.value = ''
  error.value = ''
  scanProgress.value = {}
  try {
    const roots = scope.roots || []
    const sources = scope.sources || []
    scanID.value = await StartEnvironmentPoolScan({ roots, revision: document.value.revision, sources })
    const completion = pendingScanCompletions.get(scanID.value)
    if (completion) await onScanComplete(completion)
  } catch (cause) {
    error.value = String(cause)
    scanKind.value = ''
  } finally {
    scanStarting.value = false
    pendingScanCompletions.clear()
  }
}

async function startResourceScan(scope) {
  if (scanStarting.value || scanID.value) return
  scanGeneration++
  scanStarting.value = true
  scanKind.value = 'resources'
  resourceScanResult.value = null
  scanError.value = ''
  error.value = ''
  scanProgress.value = {}
  try {
    scanID.value = await StartEnvironmentResourceScan({ ...scope, revision: document.value.revision })
    const completion = pendingScanCompletions.get(scanID.value)
    if (completion) await onScanComplete(completion)
  } catch (cause) {
    scanKind.value = ''
    // Keep the Resource Pool mounted so pending candidates and local dismissal survive errors.
    throw cause
  } finally {
    scanStarting.value = false
    pendingScanCompletions.clear()
  }
}

async function startUnifiedSkillPhase(generation) {
  const unified = unifiedResourceScan.value
  if (!unified || unified.generation !== generation) return
  updateScanPhase('skill', 'running')
  scanStarting.value = true
  scanKind.value = 'resources'
  scanProgress.value = {}
  try {
    scanID.value = await StartEnvironmentResourceScan({ ...unified.scope, revision: document.value.revision })
    const completion = pendingScanCompletions.get(scanID.value)
    if (completion) {
      pendingScanCompletions.delete(scanID.value)
      await onScanComplete(completion)
    }
  } catch (cause) {
    scanID.value = ''
    scanKind.value = ''
    skillScanError.value = cause
    updateScanPhase('skill', 'failed')
    unifiedResourceScan.value = null
  } finally {
    scanStarting.value = false
  }
}

async function startUnifiedResourceScan(scope) {
  if (scanStarting.value || scanID.value || unifiedResourceScan.value) return
  const generation = ++scanGeneration
  unifiedResourceScan.value = { scope: { ...scope }, generation }
  scanStarting.value = true
  scanKind.value = 'pool'
  poolScanSummary.value = null
  settingsScanResult.value = null
  resourceScanResult.value = null
  scanPhases.value = { setting: 'running', skill: 'pending' }
  settingsScanError.value = ''
  skillScanError.value = ''
  scanError.value = ''
  error.value = ''
  scanProgress.value = {}
  try {
    const roots = scope.roots || []
    const sources = scope.sources || []
    scanID.value = await StartEnvironmentPoolScan({ roots, revision: document.value.revision, sources })
    const completion = pendingScanCompletions.get(scanID.value)
    if (completion) {
      pendingScanCompletions.delete(scanID.value)
      await onScanComplete(completion)
    }
  } catch (cause) {
    scanID.value = ''
    scanKind.value = ''
    settingsScanError.value = cause
    updateScanPhase('setting', 'failed')
    await startUnifiedSkillPhase(generation)
  } finally {
    scanStarting.value = false
  }
}

function dismissCandidate(id) {
  const result = resourceScanResult.value
  if (!result) return
  const key = Array.isArray(result.candidates) ? 'candidates' : 'Candidates'
  const candidates = result[key] || []
  const remaining = candidates.filter((candidate) => (candidate.id ?? candidate.ID) !== id)
  if (remaining.length === candidates.length) return
  resourceScanResult.value = { ...result, [key]: remaining }
}

function acceptCandidate(request) {
  const pending = acceptingCandidates.get(request.candidateId)
  if (pending) return pending
  const candidates = resourceScanResult.value?.candidates || resourceScanResult.value?.Candidates || []
  if (!candidates.some((candidate) => (candidate.id ?? candidate.ID) === request.candidateId)) return Promise.resolve(document.value)
  const acceptance = acceptDocumentMutation(() => AcceptEnvironmentTargetCandidate({ ...request, revision: document.value.revision }))
    .then((saved) => {
      dismissCandidate(request.candidateId)
      return saved
    })
    .finally(() => acceptingCandidates.delete(request.candidateId))
  acceptingCandidates.set(request.candidateId, acceptance)
  return acceptance
}

function readSkillFile(request) {
  return ReadEnvironmentSkillFile(request)
}

function openSkillArtifact(request) {
  return OpenEnvironmentSkillArtifact(request)
}

async function acceptDocumentMutation(operation) {
  clearPreview()
  inspections.value = []
  targetReadGeneration++
  try {
    const next = await operation()
    document.value = normalizeEnvironmentDocument(next)
    return document.value
  } catch (cause) {
    if (isEnvironmentStaleError(cause)) await refreshEnvironmentData()
    throw cause
  }
}

function savePreset(draft) {
  return acceptDocumentMutation(() => SaveEnvironmentPreset({
    revision: document.value.revision,
    id: draft.id || '',
    name: draft.name,
    description: draft.description || '',
    skillIds: draft.skillIds ?? document.value.config.presets.find((preset) => preset.id === draft.id)?.skillIds ?? [],
    git: draft.git || {},
    codex: draft.codex || {},
    tools: draft.tools ?? document.value.config.presets.find((preset) => preset.id === draft.id)?.tools ?? {},
    ...(draft.launchEnv != null ? { launchEnv: draft.launchEnv } : {}),
  }))
}

function clonePreset(id, name) {
  return acceptDocumentMutation(() => CloneEnvironmentPreset({ revision: document.value.revision, id, name }))
}

function acceptSavedDocument(next) {
  clearPreview()
  document.value = normalizeEnvironmentDocument(next)
}

function deletePreset(id) {
  return acceptDocumentMutation(() => DeleteEnvironmentPreset({ revision: document.value.revision, id }))
}

function saveDefaults(draft) {
  return acceptDocumentMutation(() => SaveEnvironmentDefaults({
    revision: document.value.revision,
    presetId: draft.presetId || '',
    git: draft.git || {},
    codex: draft.codex || {},
    tools: draft.tools ?? document.value.config.defaults.tools ?? {},
  }))
}

async function saveRule(draft) {
  const saved = await acceptDocumentMutation(() => SaveEnvironmentRule({
    revision: document.value.revision,
    id: draft.id || '',
    name: draft.name,
    path: draft.path,
    recursive: Boolean(draft.recursive),
    autoDiscover: Boolean(draft.autoDiscover),
    presetId: draft.presetId || '',
    git: draft.git || {},
    codex: draft.codex || {},
    tools: draft.tools ?? document.value.config.rules.find((rule) => rule.id === draft.id)?.tools ?? {},
  }))
  const savedRule = draft.id
    ? saved.config.rules.find((rule) => rule.id === draft.id)
    : saved.config.rules.at(-1)
  if (savedRule?.autoDiscover) await startScan([savedRule.id])
  return saved
}

function deleteRule(id) {
  return acceptDocumentMutation(() => DeleteEnvironmentRule({ revision: document.value.revision, id }))
}

function saveSettingFields(request) {
  return acceptDocumentMutation(() => SaveEnvironmentSettingFields({ ...request, revision: document.value.revision }))
}

function savePoolItem(request) {
  return acceptDocumentMutation(() => SaveEnvironmentPoolItem({ ...request, revision: document.value.revision }))
}

function replacePoolItem(request) {
  return acceptDocumentMutation(() => ReplaceEnvironmentPoolItem({ ...request, revision: document.value.revision }))
}

function deletePoolItem(request) {
  return acceptDocumentMutation(() => DeleteEnvironmentPoolItem({ ...request, revision: document.value.revision }))
}

function ignorePoolItem(request) {
  return acceptDocumentMutation(() => IgnoreEnvironmentPoolItem({ ...request, revision: document.value.revision }))
}

function restorePoolItem(request) {
  return acceptDocumentMutation(() => RestoreIgnoredEnvironmentPoolItem({ ...request, revision: document.value.revision }))
}

function pickDirectory(path) {
  return PickDirectoryFrom(path || '')
}

function loadPoolScanRoots() {
  return GetEnvironmentPoolScanRoots()
}

function savePoolScanRoots(roots) {
  return SaveEnvironmentPoolScanRoots(roots)
}

function loadPoolScanSources() {
  return GetEnvironmentPoolScanSources()
}

function savePoolScanSources(sources) {
  return SaveEnvironmentPoolScanSources(sources)
}

function loadSkillDiscoveryPaths() {
  return GetEnvironmentSkillDiscoveryPaths()
}

function saveSkillDiscoveryPaths(paths) {
  return acceptDocumentMutation(() => SaveEnvironmentSkillDiscoveryPaths({ revision: document.value.revision, paths }))
}

function deletePoolScanRoot(path) {
  return DeleteEnvironmentPoolScanRoot(path)
}

function pickPoolScanRoot() {
  return PickDirectoryFrom('')
}

async function refreshTargets() {
  const generation = ++targetReadGeneration
  try {
    const [next, scopes] = await Promise.all([GetEnvironmentTargets(), GetEnvironmentRuleScopes()])
    if (generation === targetReadGeneration) { targets.value = next || []; ruleScopes.value = scopes || []; return true }
  } catch (cause) {
    if (generation === targetReadGeneration) throw cause
  }
}

watch(activeView, async (view) => {
  clearPreview()
  if (view !== 'targets') return
  targetError.value = ''
  try { await inspectRepositories() } catch (cause) { targetError.value = cause }
})

function clearPreview() {
  previewGeneration++
  plans.value = []; applyResults.value = []; previewRuleId.value = ''
}

async function inspectRepositories() {
  if (inspecting.value) return
  inspecting.value = true
  inspections.value = []
  try {
    if (!await refreshTargets()) return
    const ids = targets.value.map(normalizeTargetView).filter((row) => row.target.kind === 'directory').map((row) => row.target.id)
    if (ids.length) {
      await inspectCurrentTargets(ids, true)
      await inspectCurrentTargets(ids)
    }
  } finally { inspecting.value = false }
}

async function inspectCurrentTargets(ids, metricsOnly = false) {
  const generation = targetReadGeneration, request = ++inspectionRequest
  for (const id of ids) latestInspectionRequests.set(id, request)
  const next = await InspectEnvironmentTargets({ targetIds: ids, ...(metricsOnly ? { metricsOnly: true } : {}) }) || []
  if (generation !== targetReadGeneration) return
  const current = new Map(inspections.value.map((item) => [item.targetId || item.TargetID, item]))
  for (const item of next) {
    const id = item.targetId || item.TargetID
    if (latestInspectionRequests.get(id) === request) current.set(id, item)
  }
  inspections.value = [...current.values()]
}

function openRule(id) { initialRuleId.value = id; ruleView.value = 'rules'; activeView.value = 'rules' }

async function previewRule(request) {
  if (planning.value || applying.value) return
  const generation = ++previewGeneration
  planning.value = true; targetError.value = ''
  try {
    const next = await PlanEnvironmentRule(request) || []
    if (generation !== previewGeneration) return
    await refreshEnvironmentData()
    if (generation !== previewGeneration) return
    plans.value = next; applyResults.value = []; previewRuleId.value = request.ruleId
  } catch (cause) { targetError.value = cause; throw cause }
  finally { planning.value = false }
}

async function refreshTargetsAfterMutation() {
  try { await refreshTargets() } catch (cause) { targetError.value = cause }
}

async function mutateTarget(operation) {
  let saved
  try {
    saved = await acceptDocumentMutation(operation)
  } catch (cause) {
    if (isEnvironmentStaleError(cause)) await refreshTargetsAfterMutation()
    throw cause
  }
  await refreshTargetsAfterMutation()
  state.value = await GetEnvironmentState()
  return saved
}

function addTarget(draft) {
  return mutateTarget(() => AddEnvironmentTarget({ ...draft, revision: document.value.revision }))
}

function saveTarget(draft) {
  return mutateTarget(() => UpdateEnvironmentTarget({ ...draft, revision: document.value.revision }))
}

function removeTarget(id) {
  return mutateTarget(() => DeleteEnvironmentTarget({ revision: document.value.revision, id }))
}

function loadTargetHistory(targetId) {
  return GetEnvironmentTargetHistory({ targetId })
}

async function rollbackTarget(request) {
  targetReadGeneration++
  const result = await RollbackEnvironmentTarget(request)
  const targetId = result.targetId || result.TargetID
  applyResults.value = [...applyResults.value.filter((item) => (item.targetId || item.TargetID) !== targetId), result]
  await refreshTargetsAfterMutation()
  state.value = await GetEnvironmentState()
  try { await inspectCurrentTargets([targetId]) } catch (cause) { targetError.value = cause }
  return result
}

async function applyDisplayedPlans(displayedPlans) {
  if (activeView.value !== 'rules' || !previewRuleId.value || applying.value || planning.value || !plannedTargetsAvailable.value || displayedPlans !== plans.value || !displayedPlans.length || !displayedPlans.every(canApplyTarget) || applyResults.value.length) return
  applying.value = true
  targetReadGeneration++
  targetError.value = ''
  try {
    applyResults.value = await ApplyEnvironmentRulePlans({ ruleId: previewRuleId.value, plans: displayedPlans }) || []
    await refreshTargets()
    state.value = await GetEnvironmentState()
    inspections.value = []
  } catch (cause) {
    targetError.value = cause
  } finally {
    applying.value = false
  }
}

async function repreviewStale() {
  const staleIDs = new Set(applyResults.value.filter((result) => (result.status || result.Status) === 'stale').map((result) => result.targetId || result.TargetID))
  const ids = plans.value.map((plan) => (plan.target || plan.Target).id || (plan.target || plan.Target).ID).filter((id) => staleIDs.has(id))
  if (!ids.length) return
  try {
    if (previewRuleId.value) await previewRule({ ruleId: previewRuleId.value, targetIds: ids })
  } catch (cause) { targetError.value = cause }
}

function onScanProgress(payload) {
  if (!payload || payload.scanId !== scanID.value) return
  scanProgress.value = payload.progress || {}
}

async function onScanComplete(payload) {
  if (!payload?.scanId) return
  if (scanStarting.value && !scanID.value) {
    pendingScanCompletions.set(payload.scanId, payload)
    return
  }
  if (payload.scanId !== scanID.value) return
  const generation = scanGeneration
  const completedKind = scanKind.value
  const unified = unifiedResourceScan.value?.generation === generation
  scanID.value = ''
  scanKind.value = ''
  if (completedKind === 'pool') {
    settingsScanResult.value = payload.result || null
    poolScanSummary.value = payload.result?.poolImport || payload.result?.PoolImport || null
  }
  if (completedKind === 'resources') resourceScanResult.value = payload.result || null
  if (unified) {
    const phase = completedKind === 'pool' ? 'setting' : 'skill'
    const status = payload.result?.canceled || payload.result?.Canceled ? 'canceled' : payload.error ? 'failed' : 'complete'
    updateScanPhase(phase, status)
  }
  await refreshEnvironmentData(generation)
  if (generation !== scanGeneration) return
  if (payload.error && !payload.result?.canceled) {
    if (unified && completedKind === 'pool') settingsScanError.value = payload.error
    else if (unified && completedKind === 'resources') skillScanError.value = payload.error
    else if (completedKind === 'pool' || completedKind === 'resources') scanError.value = payload.error
    else error.value = payload.error
  }
  if (unified && completedKind === 'pool') {
    if (payload.result?.canceled) unifiedResourceScan.value = null
    else await startUnifiedSkillPhase(generation)
  } else if (unified && completedKind === 'resources') unifiedResourceScan.value = null
}

onMounted(async () => {
  EventsOn('projectenv:scan-progress', onScanProgress)
  EventsOn('projectenv:scan-complete', onScanComplete)
  await refreshEnvironmentData()
})

onUnmounted(() => {
  clearPreview()
  targetReadGeneration++
  EventsOff('projectenv:scan-progress')
  EventsOff('projectenv:scan-complete')
  if (scanID.value) CancelEnvironmentScan(scanID.value)
})
</script>

<template>
  <div class="environment-workspace">
    <aside class="environment-sidebar" :aria-label="t('environments.views.label')">
      <button
        v-for="view in views"
        :key="view.id"
        type="button"
        class="environment-nav-item"
        :title="t(view.labelKey)"
        :aria-label="t(view.labelKey)"
        :class="{ active: activeView === view.id }"
        @click="openView(view.id)"
      >
        <AppIcon :icon="view.icon" :size="15" />
        <span>{{ t(view.labelKey) }}</span>
        <small v-if="view.id === 'targets' && repositoryAttention" class="nav-count">{{ repositoryAttention }}</small>
      </button>
    </aside>

    <div class="environment-content">
      <div v-if="loading" class="environment-state-message">{{ t('environments.loading') }}</div>
      <div v-else-if="errorMessage" class="environment-state-message error" role="alert">{{ errorMessage }}</div>
      <EnvironmentResourcePoolManager
        v-else-if="activeView === 'pool'"
        :initial-kind="poolKind"
        :document="document"
        :estimate-tokens="EstimateEnvironmentTokens"
        :save-fields="saveSettingFields"
        :save-item="savePoolItem"
        :delete-item="deletePoolItem"
        :ignore-item="ignorePoolItem"
        :restore-item="restorePoolItem"
        :replace-item="replacePoolItem"
        :save-preset="savePreset"
        :start-scan="startUnifiedResourceScan"
        :accept-candidate="acceptCandidate"
        @dismiss-candidate="dismissCandidate"
        @saved="acceptSavedDocument"
        :read-skill-file="readSkillFile"
        :open-skill-artifact="openSkillArtifact"
        :resource-scan-result="resourceScanResult"
        :settings-scan-result="settingsScanResult"
        :scan-progress="scanProgress"
        :scan-phases="scanPhases"
        :scan-error="scanErrorMessage"
        :settings-scan-error="settingsScanErrorMessage"
        :skill-scan-error="skillScanErrorMessage"
        :load-scan-roots="loadPoolScanRoots"
        :save-scan-roots="savePoolScanRoots"
        :load-scan-sources="loadPoolScanSources"
        :save-scan-sources="savePoolScanSources"
        :load-skill-discovery-paths="loadSkillDiscoveryPaths"
        :save-skill-discovery-paths="saveSkillDiscoveryPaths"
        :delete-scan-root="deletePoolScanRoot"
        :pick-scan-root="pickPoolScanRoot"
        :scan-summary="poolScanSummary"
        :scanning="Boolean(unifiedResourceScan) || ((scanKind === 'pool' || scanKind === 'resources') && (scanStarting || Boolean(scanID)))"
      />
      <EnvironmentPresetManager
        v-else-if="activeView === 'presets'"
        :document="document"
        :state="state"
        :save-preset="savePreset"
        :clone-preset="clonePreset"
        :delete-preset="deletePreset"
        :save-pool-item="savePoolItem"
        :model-suggestions="modelSuggestions"
        @manage-mcp="manageMCPResources"
      />
      <div v-else-if="activeView === 'rules'" class="repository-flow rule-flow">
      <div class="rule-types app-tabs" role="group" :aria-label="t('environments.views.rules')">
        <button type="button" :aria-pressed="ruleView === 'rules'" :class="{ active: ruleView === 'rules' }" @click="ruleView = 'rules'; clearPreview()">{{ t('environments.views.rules') }}</button>
        <button type="button" :aria-pressed="ruleView === 'tools'" :class="{ active: ruleView === 'tools' }" @click="ruleView = 'tools'; clearPreview()">{{ t('environmentTools.title') }}</button>
      </div>
      <EnvironmentToolApply v-if="ruleView === 'tools'" :document="document" />
      <div v-else class="target-list-flow">
      <div v-if="targetErrorMessage" class="target-error" role="alert">{{ targetErrorMessage }}</div>
      <EnvironmentGlobalRedistribution
        :revision="document.revision"
        :prepare="PrepareEnvironmentGlobalRedistribution"
        :apply="ApplyEnvironmentGlobalRedistribution"
        :load-history="GetEnvironmentGlobalRedistributionHistory"
        :recover="RecoverEnvironmentGlobalRedistribution"
        :busy="planning || applying || scanStarting || Boolean(scanID)"
        @changed="refreshEnvironmentData()"
      />
      <EnvironmentRuleManager
        :document="document"
        :state="state"
        :save-defaults="saveDefaults"
        :save-rule="saveRule"
        :delete-rule="deleteRule"
        :pick-directory="pickDirectory"
        :scan-rule="(id) => startScan([id])"
        :model-suggestions="modelSuggestions"
        :targets="targets" :save-target="saveTarget" :preview-rule="previewRule" :rollback="rollbackTarget"
        :inspect-targets="(ids) => InspectEnvironmentTargets({ targetIds: ids })"
        :rule-scopes="ruleScopes" :inspect-rule-scope="InspectEnvironmentRuleScope" :preview-rule-operation="PreviewEnvironmentRuleOperation"
        :prepare-rule-reclaim="PrepareEnvironmentRuleReclaim" :apply-rule-reclaim="ApplyEnvironmentRuleReclaim"
        :prepare-rule-publish="PrepareEnvironmentRulePublish" :apply-rule-publish="ApplyEnvironmentRulePublish"
        :load-rule-operation-history="GetEnvironmentRuleOperationHistory" :restore-rule-reclaim="RestoreEnvironmentRuleOperation"
        :busy="planning || applying || scanStarting || Boolean(scanID)" :initial-rule-id="initialRuleId"
        @invalidate-preview="clearPreview"
        @lifecycle-changed="refreshEnvironmentData()"
      />
      </div>
      <EnvironmentDiffPanel v-if="plans.length" modal :setting-fields="document.config.settingFields" :presets="document.config.presets" :plans="plans" :results="applyResults" :applying="applying" :targets-available="plannedTargetsAvailable" @apply="applyDisplayedPlans" @close="clearPreview" @repreview="repreviewStale" />
      </div>
      <div v-else-if="activeView === 'targets'" class="repository-flow">
        <div class="target-list-flow">
          <div v-if="targetErrorMessage" class="target-error" role="alert">{{ targetErrorMessage }}</div>
          <EnvironmentTargetManager
            :targets="targets" :document="document" :estimate-tokens="EstimateEnvironmentTokens" :plans="plans" :results="applyResults" :planning="planning || applying"
            :pick-directory="() => PickEnvironmentTargetDirectory(locale)" :add-target="addTarget" :save-target="saveTarget" :remove-target="removeTarget"
            :refresh-targets="inspectRepositories" :load-history="loadTargetHistory" :rollback="rollbackTarget"
            directory-only :inspections="inspections" :history="state.targetHistory || {}" :inspecting="inspecting"
            :inspect-target="(id) => inspectCurrentTargets([id])"
            @open-rule="openRule"
          />
        </div>

      </div>
    </div>
  </div>
</template>

<style scoped>
.rule-types { display: flex; gap: var(--space-5); flex: 0 0 auto; padding: 0 var(--space-6); border-bottom: 1px solid var(--border); }
.environment-workspace { width: 100%; min-width: 0; min-height: 0; display: grid; grid-template-columns: 200px minmax(0, 1fr); background: var(--bg); }
.environment-sidebar { padding: var(--space-6); border-right: 1px solid var(--border); background: var(--surface); }
.environment-nav-item { width: 100%; height: 34px; display: grid; grid-template-columns: 20px minmax(0, 1fr) auto; align-items: center; gap: var(--space-4); padding: 0 var(--space-5); border: 1px solid transparent; border-radius: var(--radius-sm); background: transparent; color: var(--text-muted); font: inherit; font-size: var(--fs-sm); text-align: left; cursor: pointer; }
.nav-count { color: var(--warning); font-size: var(--fs-xs); }
.environment-nav-item > span { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.environment-nav-item:hover { color: var(--text); background: var(--elevated); }
.environment-nav-item.active { color: var(--text); background: var(--elevated); border-color: var(--border); }
.environment-content { min-width: 0; min-height: 0; display: flex; overflow: hidden; }
.environment-state-message { margin: auto; color: var(--text-muted); }
.environment-state-message.error { color: var(--danger); }
.target-list-flow { min-width: 0; min-height: 0; overflow: hidden; display: flex; flex-direction: column; position: relative; }
.target-error { color: var(--danger); padding: var(--space-5); overflow-wrap: anywhere; }
.repository-flow { width: 100%; min-width: 0; min-height: 0; display: grid; grid-template-columns: minmax(0, 1fr); }
.rule-flow { grid-template-rows: auto minmax(0, 1fr); }
@media (max-width: 760px) { .environment-workspace { grid-template-columns: 52px minmax(0, 1fr); } .environment-nav-item { grid-template-columns: 20px; justify-content: center; padding: 0; } .environment-nav-item span { display: none; } }
</style>
