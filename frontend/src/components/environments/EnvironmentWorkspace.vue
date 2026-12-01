<script setup>
import { useI18n } from 'vue-i18n'
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { FolderTree, FolderOpen, LayoutDashboard, Library, SlidersHorizontal } from 'lucide-vue-next'
import AppIcon from '../ui/AppIcon.vue'
import EnvironmentOverview from './EnvironmentOverview.vue'
import EnvironmentResourcePoolManager from './EnvironmentResourcePoolManager.vue'
import EnvironmentPresetManager from './EnvironmentPresetManager.vue'
import EnvironmentRuleManager from './EnvironmentRuleManager.vue'
import EnvironmentTargetManager from './EnvironmentTargetManager.vue'
import EnvironmentDiffPanel from './EnvironmentDiffPanel.vue'
import {
  AcceptEnvironmentTargetCandidate,
  AddEnvironmentTarget,
  ApplyEnvironmentTargetPlans,
  DeleteEnvironmentTarget,
  GetEnvironmentTargetHistory,
  GetEnvironmentTargets,
  PickEnvironmentTargetDirectory,
  PlanEnvironmentTargets,
  RollbackEnvironmentTarget,
  UpdateEnvironmentTarget,
  CancelEnvironmentScan,
  CloneEnvironmentPreset,
  DeleteEnvironmentPoolItem,
  DeleteEnvironmentPoolScanRoot,
  DeleteEnvironmentPreset,
  DeleteEnvironmentRule,
  GetEnvironmentDocument,
  GetEnvironmentPoolScanRoots,
  GetEnvironmentState,
  IgnoreEnvironmentPoolItem,
  OpenEnvironmentSkillArtifact,
  ReadEnvironmentSkillFile,
  PickDirectoryFrom,
  ReplaceEnvironmentPoolItem,
  RestoreIgnoredEnvironmentPoolItem,
  SaveEnvironmentDefaults,
  SaveEnvironmentPoolItem,
  SaveEnvironmentPoolScanRoots,
  SaveEnvironmentPreset,
  SaveEnvironmentRule,
  StartEnvironmentPoolScan,
  StartEnvironmentResourceScan,
  StartEnvironmentScan,
} from '../../../wailsjs/go/main/App'
import { EventsOff, EventsOn } from '../../../wailsjs/runtime/runtime'
import { codexModelSuggestions, environmentResourceSummary, isEnvironmentStaleError, normalizeEnvironmentDocument, canApplyTarget, normalizeTargetView } from '../../projectEnvironmentUi.js'

const { t, locale } = useI18n()
const emit = defineEmits(['summary'])

const document = ref(normalizeEnvironmentDocument())
const state = ref({ version: 1, ruleScans: [], repositories: [] })
const activeView = ref('overview')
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
const scanProgress = ref({})
const plans = shallowRef([])
const targets = ref([])
const plannedTargetsAvailable = computed(() => {
  const availableIDs = new Set(targets.value.map(normalizeTargetView).filter((view) => view.capabilities.available).map((view) => view.target.id))
  return plans.value.every((plan) => availableIDs.has((plan.target || plan.Target).id || (plan.target || plan.Target).ID))
})
const targetError = ref('')
const targetErrorMessage = computed(() => isEnvironmentStaleError(targetError.value) ? t('environments.pool.errors.stale') : String(targetError.value?.message || targetError.value || ''))
const applyResults = ref([])
const planning = ref(false)
const applying = ref(false)
const headerSummary = computed(() => ({
  ...environmentResourceSummary(document.value, plans.value, applyResults.value),
  phase: applying.value ? 'applying' : scanStarting.value || scanID.value || unifiedResourceScan.value ? 'scanning' : planning.value ? 'planning' : loading.value ? 'loading' : error.value || targetError.value || settingsScanError.value || skillScanError.value ? 'error' : 'ready',
}))
watch(headerSummary, (summary) => emit('summary', summary), { immediate: true })
const modelSuggestions = computed(() => codexModelSuggestions(document.value, plans.value))

const views = [
  { id: 'overview', labelKey: 'environments.views.overview', icon: LayoutDashboard },
  { id: 'pool', labelKey: 'environments.views.pool', icon: Library },
  { id: 'presets', labelKey: 'environments.views.presets', icon: SlidersHorizontal },
  { id: 'rules', labelKey: 'environments.views.rules', icon: FolderTree },
  { id: 'targets', labelKey: 'environments.views.targets', icon: FolderOpen },
]

async function refreshEnvironmentData(generation = scanGeneration) {
  error.value = ''
  try {
    const [nextDocument, nextState] = await Promise.all([GetEnvironmentDocument(), GetEnvironmentState()])
    if (generation !== scanGeneration) return
    document.value = normalizeEnvironmentDocument(nextDocument)
    state.value = nextState || { version: 1, ruleScans: [], repositories: [] }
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

async function startPoolScan(roots = []) {
  if (scanStarting.value || scanID.value) return
  scanGeneration++
  scanStarting.value = true
  scanKind.value = 'pool'
  poolScanSummary.value = null
  scanError.value = ''
  error.value = ''
  scanProgress.value = {}
  try {
    scanID.value = await StartEnvironmentPoolScan(roots, document.value.revision)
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
    scanID.value = await StartEnvironmentPoolScan(scope.roots || [], document.value.revision)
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
  }))
}

function clonePreset(id, name) {
  return acceptDocumentMutation(() => CloneEnvironmentPreset({ revision: document.value.revision, id, name }))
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

function deletePoolScanRoot(path) {
  return DeleteEnvironmentPoolScanRoot(path)
}

function pickPoolScanRoot() {
  return PickDirectoryFrom('')
}

async function refreshTargets() {
  const generation = ++targetReadGeneration
  try {
    const next = await GetEnvironmentTargets()
    if (generation === targetReadGeneration) targets.value = next || []
  } catch (cause) {
    if (generation === targetReadGeneration) throw cause
  }
}

watch(activeView, async (view) => {
  if (view !== 'targets') return
  targetError.value = ''
  try { await refreshTargets() } catch (cause) { targetError.value = cause }
})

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
  return result
}

async function previewTargets(targetIds) {
  if (planning.value || applying.value) return
  planning.value = true
  targetError.value = ''
  try {
    const next = await PlanEnvironmentTargets({ targetIds }) || []
    plans.value = next
    applyResults.value = []
  } catch (cause) {
    targetError.value = cause
  } finally {
    planning.value = false
  }
}

async function applyDisplayedPlans(displayedPlans) {
  if (applying.value || planning.value || !plannedTargetsAvailable.value || displayedPlans !== plans.value || !displayedPlans.length || !displayedPlans.every(canApplyTarget) || applyResults.value.length) return
  applying.value = true
  targetReadGeneration++
  targetError.value = ''
  try {
    applyResults.value = await ApplyEnvironmentTargetPlans(displayedPlans) || []
    await refreshTargets()
  } catch (cause) {
    targetError.value = cause
  } finally {
    applying.value = false
  }
}

function repreviewStale() {
  const staleIDs = new Set(applyResults.value.filter((result) => (result.status || result.Status) === 'stale').map((result) => result.targetId || result.TargetID))
  const ids = plans.value.map((plan) => (plan.target || plan.Target).id || (plan.target || plan.Target).ID).filter((id) => staleIDs.has(id))
  if (ids.length) return previewTargets(ids)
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
        @click="activeView = view.id"
      >
        <AppIcon :icon="view.icon" :size="15" />
        <span>{{ t(view.labelKey) }}</span>
      </button>
    </aside>

    <div class="environment-content">
      <div v-if="loading" class="environment-state-message">{{ t('environments.loading') }}</div>
      <div v-else-if="errorMessage" class="environment-state-message error" role="alert">{{ errorMessage }}</div>
      <EnvironmentOverview
        v-else-if="activeView === 'overview'"
        :document="document"
        :state="state"
        :plans="plans"
        :scanning="scanStarting || Boolean(scanID)"
        :progress="scanProgress"
        @scan="startScan"
        @open-repositories="activeView = 'targets'"
      />
      <EnvironmentResourcePoolManager
        v-else-if="activeView === 'pool'"
        :document="document"
        :save-item="savePoolItem"
        :delete-item="deletePoolItem"
        :ignore-item="ignorePoolItem"
        :restore-item="restorePoolItem"
        :replace-item="replacePoolItem"
        :save-preset="savePreset"
        :start-scan="startUnifiedResourceScan"
        :accept-candidate="acceptCandidate"
        @dismiss-candidate="dismissCandidate"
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
      />
      <EnvironmentRuleManager
        v-else-if="activeView === 'rules'"
        :document="document"
        :state="state"
        :save-defaults="saveDefaults"
        :save-rule="saveRule"
        :delete-rule="deleteRule"
        :pick-directory="pickDirectory"
        :scan-rule="(id) => startScan([id])"
        :model-suggestions="modelSuggestions"
      />
      <div v-else-if="activeView === 'targets'" class="repository-flow" :class="{ previewing: plans.length }">
        <div class="target-list-flow">
          <div v-if="targetErrorMessage" class="target-error" role="alert">{{ targetErrorMessage }}</div>
          <EnvironmentTargetManager
            :targets="targets" :document="document" :plans="plans" :results="applyResults" :planning="planning || applying"
            :pick-directory="() => PickEnvironmentTargetDirectory(locale)" :add-target="addTarget" :save-target="saveTarget" :remove-target="removeTarget"
            :refresh-targets="refreshTargets" :load-history="loadTargetHistory" :rollback="rollbackTarget"
            @preview="previewTargets"
          />
        </div>
        <EnvironmentDiffPanel
          v-if="plans.length"
          :plans="plans"
          :results="applyResults"
          :applying="applying"
          :targets-available="plannedTargetsAvailable"
          @apply="applyDisplayedPlans"
          @close="plans = []; applyResults = []"
          @repreview="repreviewStale"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.environment-workspace { width: 100%; min-width: 0; min-height: 0; display: grid; grid-template-columns: 188px minmax(0, 1fr); background: var(--bg); }
.environment-sidebar { padding: var(--space-6); border-right: 1px solid var(--border); background: var(--surface); }
.environment-nav-item { width: 100%; height: 34px; display: grid; grid-template-columns: 20px minmax(0, 1fr); align-items: center; gap: var(--space-4); padding: 0 var(--space-5); border: 1px solid transparent; border-radius: var(--radius-sm); background: transparent; color: var(--text-muted); font: inherit; font-size: var(--fs-sm); text-align: left; cursor: pointer; }
.environment-nav-item:hover { color: var(--text); background: var(--elevated); }
.environment-nav-item.active { color: var(--text); background: var(--elevated); border-color: var(--border); }
.environment-content { min-width: 0; min-height: 0; display: flex; overflow: hidden; }
.environment-state-message { margin: auto; color: var(--text-muted); }
.environment-state-message.error { color: var(--danger); }
.target-list-flow { min-width: 0; min-height: 0; display: flex; flex-direction: column; position: relative; }
.target-error { color: var(--danger); padding: var(--space-5); overflow-wrap: anywhere; }
.repository-flow { width: 100%; min-width: 0; min-height: 0; display: grid; grid-template-columns: minmax(0, 1fr); }
.repository-flow.previewing { grid-template-columns: minmax(420px, 1fr) minmax(400px, .9fr); }
@media (max-width: 1100px) { .repository-flow.previewing { grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(220px, .8fr) minmax(320px, 1.2fr); overflow: auto; } }
@media (max-width: 760px) { .environment-workspace { grid-template-columns: 52px minmax(0, 1fr); } .environment-nav-item { grid-template-columns: 20px; justify-content: center; padding: 0; } .environment-nav-item span { display: none; } }
</style>
