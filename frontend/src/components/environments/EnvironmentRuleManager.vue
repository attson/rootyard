<script setup>
import { useI18n } from 'vue-i18n'
import { computed, getCurrentInstance, nextTick, onUnmounted, ref, watch } from 'vue'
import { FolderOpen, Plus, Radar, RefreshCw, Save, Trash2 } from 'lucide-vue-next'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import CodexEnvironmentFieldEditor from './CodexEnvironmentFieldEditor.vue'
import EnvironmentFieldEditor from './EnvironmentFieldEditor.vue'
import EnvironmentCurrentConfiguration from './EnvironmentCurrentConfiguration.vue'
import EnvironmentPresetSkills from './EnvironmentPresetSkills.vue'
import EnvironmentMCPSourceEditor from './EnvironmentMCPSourceEditor.vue'
import EnvironmentToolPresetEditor from './EnvironmentToolPresetEditor.vue'
import EnvironmentRuleLifecycle from './EnvironmentRuleLifecycle.vue'
import { toolNames, toolEnvironmentText } from '../../toolPresetUi.js'
import { ClipboardSetText } from '../../../wailsjs/runtime/runtime'
import { environmentIssueMessage, isEnvironmentStaleError, mergeCodexFields, nativeRuleFieldObservations, normalizeTargetView, ruleInheritedFields, ruleNavigationEntries, validateDefaultsDraft, validateRuleDraft } from '../../projectEnvironmentUi.js'

const { t } = useI18n()
const saveHintID = `rule-save-hint-${getCurrentInstance().uid}`

const props = defineProps({
  document: { type: Object, required: true },
  state: { type: Object, required: true },
  saveDefaults: { type: Function, required: true },
  saveRule: { type: Function, required: true },
  deleteRule: { type: Function, required: true },
  pickDirectory: { type: Function, required: true },
  scanRule: { type: Function, required: true },
  modelSuggestions: { type: Array, default: () => [] },
  targets: { type: Array, default: () => [] },
  saveTarget: { type: Function, default: null },
  previewRule: { type: Function, default: null },
  rollback: { type: Function, default: null },
  inspectTargets: { type: Function, default: null },
  ruleScopes: { type: Array, default: () => [] },
  inspectRuleScope: { type: Function, default: null },
  previewRuleOperation: { type: Function, default: null },
  prepareRuleReclaim: { type: Function, default: null },
  applyRuleReclaim: { type: Function, default: null },
  prepareRulePublish: { type: Function, default: null },
  applyRulePublish: { type: Function, default: null },
  loadRuleOperationHistory: { type: Function, default: null },
  restoreRuleReclaim: { type: Function, default: null },
  busy: Boolean,
  initialRuleId: { type: String, default: '' },
})
const emit = defineEmits(['invalidate-preview', 'lifecycle-changed'])

const selectedID = ref('target_user')
const draft = ref(null)
const saving = ref(false)
const conflict = ref(false)
const message = ref('')
const saveSucceeded = ref(false)
const confirmDelete = ref(false)
const fieldTab = ref('git')
const toolValid = ref(true)
const toolField = computed(() => ['claude', 'antigravity'].includes(fieldTab.value))
const connectionField = computed(() => ['codex', 'claude', 'antigravity'].includes(fieldTab.value))
const connectionMessage = ref('')
watch([selectedID, fieldTab], () => { connectionMessage.value = '' })
async function copyConnectionEnv(environment) {
  try { await ClipboardSetText(toolEnvironmentText(environment)); connectionMessage.value = t('environmentTools.environmentCopied') }
  catch (cause) { connectionMessage.value = String(cause) }
}
const rules = computed(() => props.document.config.rules || [])
const navigationRows = computed(() => ruleNavigationEntries(props.document, props.targets))
const selectedScope = computed(() => props.ruleScopes.find((scope) => (scope.id || scope.ID) === selectedID.value) || null)
function selectEntry(entry) {
  confirmDelete.value = false
  if (entry.kind === 'defaults') selectDefaults()
  else if (entry.protected) selectBuiltin(entry.id)
  else selectRule(rules.value.find((rule) => rule.id === entry.id))
}
const presets = computed(() => props.document.config.presets || [])
const selectedPreset = computed(() => presets.value.find((preset) => preset.id === draft.value?.presetId))
const effectiveTools = computed(() => ({ ...selectedPreset.value?.tools, ...draft.value?.tools }))
function updateTools(next) {
  const tools = { ...draft.value.tools }
  for (const [name, value] of Object.entries(next)) {
    if (JSON.stringify(value) !== JSON.stringify(effectiveTools.value[name])) tools[name] = value
  }
  draft.value.tools = tools
}
const selectedSkills = computed(() => (selectedPreset.value?.skillIds || []).map((id) => props.document.config.resources?.skills?.find((skill) => skill.id === id)).filter(Boolean))
const isDefaults = computed(() => selectedID.value === 'defaults')
const builtin = computed(() => props.targets.find((view) => (view.target || view.Target)?.id === selectedID.value || (view.target || view.Target)?.ID === selectedID.value || selectedID.value === 'target_user' && (view.target || view.Target)?.kind === 'user' || selectedID.value === 'target_system' && (view.target || view.Target)?.kind === 'system'))
const builtinKind = computed(() => selectedID.value === 'target_user' || selectedID.value === 'target_system' ? selectedID.value.slice(7) : (builtin.value?.target || builtin.value?.Target)?.kind)
const isBuiltin = computed(() => ['user', 'system'].includes(builtinKind.value))
const isUserBuiltin = computed(() => builtinKind.value === 'user')
const skillSourceMode = computed(() => draft.value?.skillSource?.mode || 'inherit')
const customSkillIDs = ref([])
function setSkillSourceMode(mode) {
  if (!isUserBuiltin.value || !draft.value) return
  if (skillSourceMode.value === 'custom') customSkillIDs.value = [...(draft.value.skillSource.resourceIds || [])]
  if (mode === 'custom') {
    const ids = skillSourceMode.value === 'inherit' ? selectedPreset.value?.skillIds || [] : customSkillIDs.value
    customSkillIDs.value = [...ids]
    draft.value.skillSource = { mode, resourceIds: [...ids] }
  } else draft.value.skillSource = { mode, resourceIds: [] }
}
function updateCustomSkills(ids) {
  customSkillIDs.value = [...ids]
  draft.value.skillSource = { mode: 'custom', resourceIds: [...ids] }
}
const mcpCustomIDs = ref({})
const mcpSourceMode = computed(() => draft.value?.mcpSources?.[fieldTab.value]?.mode || 'legacy')
const mcpSourceIDs = computed(() => draft.value?.mcpSources?.[fieldTab.value]?.resourceIds || [])
const inheritedMCPIDs = computed(() => selectedPreset.value?.tools?.[fieldTab.value]?.mcpServerIds || [])
const legacyMCPIDs = computed(() => effectiveTools.value?.[fieldTab.value]?.mcpServerIds || [])
function setMCPSourceMode(mode) {
  if (!isUserBuiltin.value || !draft.value || !connectionField.value) return
  const tool = fieldTab.value
  if (mcpSourceMode.value === 'custom') mcpCustomIDs.value[tool] = [...mcpSourceIDs.value]
  if (mode === 'custom') {
    const fallback = mcpSourceMode.value === 'inherit' ? inheritedMCPIDs.value : mcpSourceMode.value === 'legacy' ? legacyMCPIDs.value : []
    const ids = Object.hasOwn(mcpCustomIDs.value, tool) ? mcpCustomIDs.value[tool] : fallback
    mcpCustomIDs.value[tool] = [...ids]
    draft.value.mcpSources[tool] = { mode, resourceIds: [...ids] }
  } else draft.value.mcpSources[tool] = { mode, resourceIds: [] }
}
function updateCustomMCP(ids) {
  const tool = fieldTab.value
  mcpCustomIDs.value[tool] = [...ids]
  draft.value.mcpSources[tool] = { mode: 'custom', resourceIds: [...ids] }
}
const nativeInspection = ref(null), systemInspection = ref(undefined)
const nativeReading = ref(false), nativeReadError = ref('')
let nativeReadGeneration = 0
const nativeScope = computed(() => isBuiltin.value && builtin.value ? normalizeTargetView(builtin.value) : null)
const nativeInspectionKey = computed(() => nativeScope.value ? JSON.stringify([nativeScope.value.target.id, nativeScope.value.locations, props.targets.map(normalizeTargetView).find(view => view.target.kind === 'system')?.target.id]) : '')
const currentFields = computed(() => nativeInspection.value ? nativeRuleFieldObservations(nativeInspection.value, systemInspection.value, props.document.config.settingFields) : null)
const nativeIssues = computed(() => [nativeInspection.value, systemInspection.value].flatMap(inspection => inspection?.issues || inspection?.Issues || []))
async function readNativeConfiguration() {
  const generation = ++nativeReadGeneration
  nativeInspection.value = null; systemInspection.value = undefined; nativeReadError.value = ''; nativeReading.value = false
  if (!nativeScope.value || !props.inspectTargets) return
  const ownId = nativeScope.value.target.id
  const systemId = nativeScope.value.target.kind === 'user' ? props.targets.map(normalizeTargetView).find(view => view.target.kind === 'system')?.target.id : ''
  nativeReading.value = true
  try {
    const result = await props.inspectTargets([ownId, ...(systemId ? [systemId] : [])]) || []
    if (generation !== nativeReadGeneration) return
    nativeInspection.value = result.find(inspection => (inspection.targetId || inspection.TargetID) === ownId) || null
    if (!nativeInspection.value) throw new Error(t('environments.rules.nativeReadFailed'))
    systemInspection.value = nativeScope.value.target.kind === 'user' ? result.find(inspection => (inspection.targetId || inspection.TargetID) === systemId) || null : undefined
  } catch (error) {
    if (generation === nativeReadGeneration) nativeReadError.value = String(error?.message || error)
  } finally { if (generation === nativeReadGeneration) nativeReading.value = false }
}
onUnmounted(() => { nativeReadGeneration++ })
const dirty = computed(() => {
  if (isBuiltin.value) {
    const saved = builtin.value?.target || builtin.value?.Target || {}
    const savedView = normalizeTargetView(saved).target
    return JSON.stringify([draft.value?.presetId || '', draft.value?.git || {}, draft.value?.codex || {}, draft.value?.tools || {}, draft.value?.skillSource || null, draft.value?.mcpSources || {}]) !== JSON.stringify([savedView.presetId || '', savedView.git || {}, savedView.codex || {}, savedView.tools || {}, savedView.skillSource || null, savedView.mcpSources || {}])
  }
  if (isDefaults.value) return JSON.stringify([draft.value?.presetId || '', draft.value?.git || {}, draft.value?.codex || {}, draft.value?.tools || {}]) !== JSON.stringify([props.document.config.defaults.presetId || '', props.document.config.defaults.git || {}, props.document.config.defaults.codex || {}, props.document.config.defaults.tools || {}])
  const saved = rules.value.find((rule) => rule.id === selectedID.value)
  return !saved || JSON.stringify(draft.value) !== JSON.stringify(saved)
})
const draftName = computed({
  get: () => isBuiltin.value ? t(`environments.rules.${builtinKind.value}Native`) : isDefaults.value ? t('environments.globalDefaults') : draft.value?.name || '',
  set: (name) => { if (draft.value && !isDefaults.value && !isBuiltin.value) draft.value.name = name },
})
const inheritedFields = computed(() => ruleInheritedFields(props.document, draft.value || {}, isDefaults.value))
const effectiveCodex = computed(() => {
  if (!draft.value) return {}
  const inherited = Object.fromEntries(Object.entries(inheritedFields.value.codex).map(([key, field]) => [key, field.intent]))
  return mergeCodexFields(inherited, draft.value.codex)
})
const validation = computed(() => isBuiltin.value || isDefaults.value
  ? validateDefaultsDraft({ git: draft.value?.git || {}, codex: draft.value?.codex || {} }, props.document.config.settingFields)
  : validateRuleDraft(draft.value || {}, props.document.config.settingFields))
const saveHint = computed(() => {
  if (saving.value) return t('common.saving')
  if (validation.value.errors.name) return t('environments.rules.nameRequired')
  if (validation.value.errors.path) return t('environments.rules.directoryRequired')
  if (!validation.value.valid) return t('environments.rules.checkFields')
  return t(isDefaults.value ? 'environments.rules.saveDefaultsHint' : 'environments.rules.saveHint')
})
const matchedCount = computed(() => (props.state.repositories || props.state.Repositories || []).filter((repository) => {
  const ids = repository.matchingRuleIds || repository.MatchingRuleIDs || []
  return ids.includes(selectedID.value)
}).length)

function selectDefaults() {
  selectedID.value = 'defaults'
  draft.value = {
    id: 'defaults', name: 'Global Defaults', presetId: props.document.config.defaults.presetId,
    git: JSON.parse(JSON.stringify(props.document.config.defaults.git || {})),
    codex: JSON.parse(JSON.stringify(props.document.config.defaults.codex || {})),
    tools: JSON.parse(JSON.stringify(props.document.config.defaults.tools || {})),
  }
  conflict.value = false
  saveSucceeded.value = false
  message.value = ''
}

function selectBuiltin(id) {
  selectedID.value = id
  const view = props.targets.find((view) => (view.target || view.Target)?.id === id || id === 'target_user' && (view.target || view.Target)?.kind === 'user' || id === 'target_system' && (view.target || view.Target)?.kind === 'system')
  setBuiltinDraft(id, view?.target || view?.Target || {})
}

function setBuiltinDraft(id, value) {
  const target = normalizeTargetView(value).target
  const skillSource = target.kind === 'user' ? target.skillSource || { mode: 'inherit', resourceIds: [] } : null
  draft.value = { id, presetId: target.presetId || '', git: JSON.parse(JSON.stringify(target.git || {})), codex: JSON.parse(JSON.stringify(target.codex || {})), tools: JSON.parse(JSON.stringify(target.tools || {})), ...(skillSource ? { skillSource: JSON.parse(JSON.stringify(skillSource)), mcpSources: JSON.parse(JSON.stringify(target.mcpSources || {})) } : {}) }
  customSkillIDs.value = skillSource?.mode === 'custom'
    ? [...skillSource.resourceIds]
    : [...(props.document.config.presets.find((preset) => preset.id === target.presetId)?.skillIds || [])]
  mcpCustomIDs.value = Object.fromEntries(Object.entries(target.mcpSources || {}).filter(([, source]) => source.mode === 'custom').map(([tool, source]) => [tool, [...source.resourceIds]]))
  message.value = ''; saveSucceeded.value = false; conflict.value = false
}

function selectRule(rule) {
  selectedID.value = rule.id
  draft.value = JSON.parse(JSON.stringify(rule))
  conflict.value = false
  saveSucceeded.value = false
  message.value = ''
  confirmDelete.value = false
}

function createRule() {
  selectedID.value = ''
  draft.value = { id: '', name: '', path: '', recursive: false, autoDiscover: false, presetId: '', git: {}, codex: {}, tools: {} }
}

async function chooseDirectory() {
  const path = await props.pickDirectory(draft.value?.path || '')
  if (path) draft.value.path = path
}

async function save() {
  if (!validation.value.valid || !toolValid.value || saving.value || props.busy) return
  saving.value = true
  conflict.value = false
  saveSucceeded.value = false
  message.value = ''
  try {
    if (isBuiltin.value) {
      const target = builtin.value?.target || builtin.value?.Target
      const saved = await props.saveTarget({ id: target?.id || target?.ID || draft.value.id, presetId: draft.value.presetId || '', git: draft.value.git, codex: draft.value.codex, tools: draft.value.tools, ...(isUserBuiltin.value ? { skillSource: draft.value.skillSource, mcpSources: draft.value.mcpSources } : {}) })
      const savedTarget = saved?.config?.targets?.find((candidate) => candidate.id === (target?.id || target?.ID) || candidate.kind === builtinKind.value)
      if (savedTarget) {
        setBuiltinDraft(selectedID.value, savedTarget)
        await nextTick()
      }
      saveSucceeded.value = true
      return
    }
    const saved = isDefaults.value ? await props.saveDefaults(draft.value) : await props.saveRule(draft.value)
    if (isDefaults.value) {
      draft.value = {
        id: 'defaults', name: 'Global Defaults',
        presetId: saved.config.defaults.presetId,
        git: JSON.parse(JSON.stringify(saved.config.defaults.git || {})),
        codex: JSON.parse(JSON.stringify(saved.config.defaults.codex || {})),
        tools: JSON.parse(JSON.stringify(saved.config.defaults.tools || {})),
      }
    }
    else {
      const current = saved.config.rules.find((rule) => rule.id === draft.value.id) || saved.config.rules.at(-1)
      if (current) selectRule(current)
    }
    saveSucceeded.value = true
  } catch (error) {
    conflict.value = isEnvironmentStaleError(error)
    saveSucceeded.value = false
    message.value = conflict.value ? '' : String(error)
  } finally {
    saving.value = false
  }
}

async function remove() {
  if (props.busy || saving.value || isDefaults.value || isBuiltin.value) return
  if (!confirmDelete.value) {
    confirmDelete.value = true
    return
  }
  try {
    await props.deleteRule(draft.value.id)
    selectBuiltin('target_user')
  } catch (error) {
    conflict.value = isEnvironmentStaleError(error)
    saveSucceeded.value = false
    message.value = String(error)
  }
}

watch(() => props.document.revision, () => {
  if (!draft.value) selectBuiltin('target_user')
})
watch(draft, () => emit('invalidate-preview'), { deep: true })
watch(() => props.initialRuleId, (id) => {
  const rule = rules.value.find((rule) => rule.id === id)
  if (rule) selectRule(rule)
}, { immediate: true })
if (!draft.value) selectBuiltin('target_user')
watch([nativeInspectionKey, () => props.state], readNativeConfiguration, { immediate: true })
</script>

<template>
  <section class="rule-layout">
    <aside class="rule-list" :aria-label="t('environments.directoryRules')">
      <div class="rule-list-heading">
        <span>{{ t('environments.directoryRules') }}</span>
        <AppButton variant="secondary" size="sm" icon-only :title="t('environments.rules.new')" :aria-label="t('environments.rules.new')" @click="createRule">
          <template #icon><AppIcon :icon="Plus" :size="14" /></template>
        </AppButton>
      </div>
      <button v-for="entry in navigationRows" :key="entry.id" :data-rule-id="entry.id" type="button" class="rule-row" :class="{ active: selectedID === entry.id }" :aria-current="selectedID === entry.id ? 'true' : undefined" :aria-label="entry.labelKey ? t(entry.labelKey) : entry.name" @click="selectEntry(entry)">
        <span class="rule-row-title"><span>{{ entry.labelKey ? t(entry.labelKey) : entry.name }}</span><small v-if="entry.protected">{{ t('environments.rules.builtIn') }}</small></span>
        <code v-if="entry.path" :title="entry.path">{{ entry.path }}</code>
        <small v-else-if="entry.kind === 'defaults'">{{ t('environments.rules.defaultsScope') }}</small>
      </button>
    </aside>

    <div v-if="draft" class="rule-editor">
      <div class="rule-heading">
        <label class="rule-name">
          <span>{{ t('environments.rules.name') }} <small v-if="isDefaults || isBuiltin">{{ t('environments.rules.builtInName') }}</small></span>
          <input v-model="draftName" class="title-input" :aria-label="t('environments.rules.name')" :readonly="isDefaults || isBuiltin" :placeholder="t('environments.rules.namePlaceholder')">
        </label>
        <div class="rule-actions">
          <AppButton v-if="draft.id && !isDefaults && !isBuiltin" variant="secondary" size="sm" :disabled="busy || dirty" @click="scanRule(draft.id)">
            <template #icon><AppIcon :icon="Radar" :size="14" /></template>
            {{ t('environments.rules.scan') }}
          </AppButton>
          <AppButton v-if="draft.id && !isDefaults && !isBuiltin" variant="secondary" size="sm" @click="remove">
            <template #icon><AppIcon :icon="Trash2" :size="14" /></template>
            {{ confirmDelete ? t('environments.presets.confirmDelete') : t('environments.presets.delete') }}
          </AppButton>
          <span class="rule-save" role="group" :aria-label="t('common.save')" :aria-describedby="saveHintID" :tabindex="!validation.valid || saving ? 0 : undefined">
            <AppButton variant="primary" size="sm" :disabled="!validation.valid || !toolValid || saving || busy" :aria-describedby="saveHintID" :aria-busy="saving" @click="save">
              <template #icon><AppIcon :icon="Save" :size="14" /></template>
              {{ t(saving ? 'common.saving' : 'common.save') }}
            </AppButton>
            <span :id="saveHintID" class="rule-save-tooltip" role="tooltip">{{ saveHint }}</span>
          </span>
        </div>
      </div>
      <div v-if="conflict" class="conflict-banner">{{ t('environments.conflict') }}</div>
      <div v-else-if="message || saveSucceeded" class="rule-message">{{ saveSucceeded ? t('environments.saved') : message }}</div>

      <EnvironmentRuleLifecycle
        v-if="draft.id && selectedScope && inspectRuleScope && previewRuleOperation"
        :scope="selectedScope" :revision="document.revision" :dirty="dirty" :busy="busy || saving"
        :inspect="inspectRuleScope" :preview="previewRuleOperation"
        :prepare-reclaim="prepareRuleReclaim" :apply-reclaim="applyRuleReclaim"
        :prepare-publish="prepareRulePublish" :apply-publish="applyRulePublish"
        :load-history="loadRuleOperationHistory" :restore-reclaim="restoreRuleReclaim"
        @changed="$emit('lifecycle-changed', $event)"
      />

      <div v-if="isBuiltin" class="builtin-locations">
        <p>{{ t(builtinKind === 'system' ? 'environments.rules.systemNativeHint' : 'environments.rules.userNativeHint') }}</p>
        <details v-if="builtin?.locations?.length"><summary>{{ t('environments.rules.nativeLocations') }}</summary><label v-for="location in builtin?.locations || []" :key="location.path"><span>{{ t(location.provider ? `environments.fields.${location.provider}` : location.role === 'discovery' ? 'environments.targets.discoveryLocation' : 'environments.targets.primaryLocation') }}</span><input class="path-input" readonly :value="location.path" :title="location.path" :aria-label="t(location.provider ? `environments.fields.${location.provider}` : location.role === 'discovery' ? 'environments.targets.discoveryLocation' : 'environments.targets.primaryLocation')"></label></details>
      </div>
      <template v-if="!isDefaults && !isBuiltin">
        <div class="path-row">
          <input v-model="draft.path" class="path-input" :title="t('environments.rules.directory')" :placeholder="t('environments.rules.directory')">
          <AppButton variant="secondary" size="sm" icon-only :title="t('environments.rules.chooseDirectory')" :aria-label="t('environments.rules.chooseDirectory')" @click="chooseDirectory">
            <template #icon><AppIcon :icon="FolderOpen" :size="14" /></template>
          </AppButton>
        </div>
        <div class="rule-options">
          <div class="segmented" :aria-label="t('environments.rules.scope')">
            <button type="button" :aria-pressed="!draft.recursive" :class="{ active: !draft.recursive }" @click="draft.recursive = false">{{ t('environments.rules.exact') }}</button>
            <button type="button" :aria-pressed="draft.recursive" :class="{ active: draft.recursive }" @click="draft.recursive = true">{{ t('environments.rules.recursive') }}</button>
          </div>
          <label><input v-model="draft.autoDiscover" type="checkbox"> {{ t('environments.rules.autoDiscover') }}</label>
          <span>{{ t('environments.rules.matched', { count: matchedCount }) }}</span>
        </div>
      </template>

      <label class="preset-row">
        <span>{{ t('environments.rules.preset') }}</span>
        <select v-model="draft.presetId" :aria-label="t('environments.rules.preset')">
          <option value="">{{ t('environments.rules.noPreset') }}</option>
          <option v-for="preset in presets" :key="preset.id" :value="preset.id">{{ preset.name }}</option>
        </select>
      </label>
      <div class="field-tabs app-tabs" role="tablist" :aria-label="t('environments.fields.label')">
        <button type="button" role="tab" :aria-selected="fieldTab === 'git'" :class="{ active: fieldTab === 'git' }" @click="fieldTab = 'git'">{{ t('environments.fields.git') }}</button>
        <button type="button" role="tab" :aria-selected="fieldTab === 'codex'" :class="{ active: fieldTab === 'codex' }" @click="fieldTab = 'codex'">{{ t('environments.fields.codex') }}</button>
        <button v-for="name in ['claude', 'antigravity']" :key="name" type="button" role="tab" :aria-selected="fieldTab === name" :class="{ active: fieldTab === name }" @click="fieldTab = name">{{ toolNames[name] }}</button>
        <button type="button" role="tab" :aria-selected="fieldTab === 'skills'" :class="{ active: fieldTab === 'skills' }" @click="fieldTab = 'skills'">{{ t('environments.targets.skills') }}</button>
      </div>
      <section v-if="isBuiltin && inspectTargets && !toolField" class="native-observation" :aria-label="t('environments.repositoryStatus.current')" :aria-busy="nativeReading">
        <div class="native-observation-heading">
          <span>{{ t('environments.rules.nativeCurrent') }}</span>
          <AppButton size="sm" variant="secondary" :disabled="nativeReading || busy" :aria-label="t('environments.rules.refreshCurrent')" @click="readNativeConfiguration"><template #icon><AppIcon :icon="RefreshCw" :size="14" /></template>{{ t('common.refresh') }}</AppButton>
        </div>
        <p>{{ t(builtinKind === 'system' ? 'environments.rules.systemCurrentHint' : 'environments.rules.nativeCurrentHint') }}</p>
        <p v-if="nativeReading" role="status">{{ t('environments.repositoryStatus.inspecting') }}</p>
        <p v-if="nativeReadError" role="alert">{{ nativeReadError }}</p>
        <div v-for="(issue, index) in nativeIssues" :key="index" class="native-read-issue" role="alert">{{ environmentIssueMessage(issue, t) }}<pre v-if="issue.detail || issue.Detail">{{ issue.detail || issue.Detail }}</pre></div>
      </section>
      <EnvironmentFieldEditor :setting-fields="document.config.settingFields" v-if="fieldTab === 'git'" v-model="draft.git" :inherited-fields="inheritedFields.git" :current-fields="isBuiltin ? currentFields?.git : null" />
      <CodexEnvironmentFieldEditor
        :setting-fields="document.config.settingFields"
        v-else-if="fieldTab === 'codex'"
        v-model="draft.codex"
        :effective-fields="effectiveCodex"
        :inherited-fields="inheritedFields.codex"
        :model-suggestions="modelSuggestions"
        :current-fields="isBuiltin ? currentFields?.codex : null"
      />
      <section v-else-if="fieldTab === 'skills'" class="rule-skills" :aria-label="t('environments.targets.skills')">
        <EnvironmentCurrentConfiguration v-if="isBuiltin && nativeInspection" :setting-fields="document.config.settingFields" :inspection="nativeInspection" skills-only native-scope />
        <template v-if="isUserBuiltin">
          <h4>{{ t('environments.rules.skillSource') }}</h4>
          <div class="skill-source-options segmented" role="group" :aria-label="t('environments.rules.skillSource')">
            <button v-for="mode in ['inherit', 'custom', 'unmanaged']" :key="mode" type="button" :class="{ active: skillSourceMode === mode }" :aria-pressed="skillSourceMode === mode" @click="setSkillSourceMode(mode)">{{ t(`environments.rules.skillSourceModes.${mode}`) }}</button>
          </div>
          <template v-if="skillSourceMode === 'inherit'">
            <p class="skill-source-message">{{ selectedPreset ? t('environments.rules.inheritedSkillSummary', { name: selectedPreset.name, count: selectedSkills.length }) : t('environments.rules.inheritedSkillUnbound') }}</p>
            <ul v-if="selectedSkills.length">
              <li v-for="skill in selectedSkills" :key="skill.id"><strong>{{ skill.name }}</strong><span>{{ skill.description }}</span></li>
            </ul>
          </template>
          <template v-else-if="skillSourceMode === 'custom'">
            <p v-if="!draft.skillSource.resourceIds.length" class="skill-empty-warning" role="alert">{{ t('environments.rules.customSkillEmpty') }}</p>
            <EnvironmentPresetSkills :model-value="draft.skillSource.resourceIds" :skills="document.config.resources?.skills || []" :skill-packages="document.config.resources?.skillPackages || []" @update:model-value="updateCustomSkills" />
          </template>
          <p v-else class="skill-source-message">{{ t('environments.rules.unmanagedSkillSummary') }}</p>
        </template>
        <template v-else>
          <h4 v-if="isBuiltin">{{ t('environments.rules.presetSkills') }}</h4>
          <p>{{ t('environments.rules.presetSkillsHint') }}</p>
          <ul v-if="selectedSkills.length">
            <li v-for="skill in selectedSkills" :key="skill.id"><strong>{{ skill.name }}</strong><span>{{ skill.description }}</span></li>
          </ul>
          <p v-else>{{ t('environments.rules.noPresetSkills') }}</p>
        </template>
      </section>
      <div v-show="connectionField" class="rule-tools">
        <p v-if="selectedPreset?.tools?.[fieldTab] && !draft.tools?.[fieldTab]" class="rule-message">{{ t('environmentTools.inheritedPreset', { name: selectedPreset.name }) }}</p>
        <EnvironmentToolPresetEditor :setting-fields="document.config.settingFields" :key="`${selectedID}:${draft.presetId || ''}:${document.revision}`" :model-value="effectiveTools" :fixed-tool="connectionField ? fieldTab : 'claude'" :show-mcp="toolField && !isUserBuiltin" launch-env-enabled connection-action-label="copyEnvironment" :servers="document.config.resources?.mcpServers || []" :pool-items="document.config.pool?.items || document.config.resources?.settings || []" @update:model-value="updateTools" @validity="toolValid = $event" @connection-env="copyConnectionEnv" />
        <EnvironmentMCPSourceEditor v-if="isUserBuiltin && connectionField" :key="`${selectedID}:${fieldTab}`" :mode="mcpSourceMode" :resource-ids="mcpSourceIDs" :inherited-ids="inheritedMCPIDs" :legacy-ids="legacyMCPIDs" :servers="document.config.resources?.mcpServers || []" :preset-name="selectedPreset?.name || ''" @mode="setMCPSourceMode" @update:resource-ids="updateCustomMCP" />
        <p v-if="connectionMessage" class="rule-message" role="status">{{ connectionMessage }}</p>
      </div>
    </div>
  </section>
</template>

<style scoped>
.rule-tools { display: flex; flex-direction: column; gap: var(--space-5); min-width: 0; }
.rule-tools :deep(.tool-apply) { padding: var(--space-6) 0; overflow: visible; }
.rule-layout { flex: 1; width: 100%; min-width: 0; min-height: 0; overflow: hidden; display: grid; grid-template-columns: 260px minmax(0, 1fr); }
.rule-list { padding: var(--space-6); border-right: 1px solid var(--border); overflow: auto; }
.rule-list-heading { display: flex; align-items: center; justify-content: space-between; margin: var(--space-7) var(--space-3) var(--space-3); color: var(--text-muted); font-size: var(--fs-xs); text-transform: uppercase; }
.rule-row { width: 100%; min-width: 0; display: grid; gap: 2px; padding: var(--space-5); border: 1px solid transparent; border-radius: var(--radius-sm); background: transparent; color: var(--text-secondary); font: inherit; text-align: left; cursor: pointer; }
.rule-row.active { background: var(--elevated); border-color: var(--border); color: var(--text); }
.rule-row span, .rule-row code { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.rule-row code { color: var(--text-muted); font-size: var(--fs-xs); }
.rule-row-title { display: flex; min-width: 0; justify-content: space-between; align-items: center; gap: var(--space-3); }
.rule-row-title > span { min-width: 0; }
.rule-row small { color: var(--text-muted); }
.builtin-locations { margin-block: var(--space-6); color: var(--text-muted); font-size: var(--fs-sm); }
.builtin-locations label { display: grid; gap: var(--space-3); margin-top: var(--space-5); }
.native-observation { min-width: 0; padding: var(--space-5) 0; color: var(--text-muted); font-size: var(--fs-xs); }
.native-observation-heading { display: flex; justify-content: space-between; align-items: center; gap: var(--space-4); color: var(--text-secondary); }
.native-observation p { margin: var(--space-3) 0 0; line-height: 1.6; }
.native-observation [role='alert'] { color: var(--danger); overflow-wrap: anywhere; }
.native-observation pre { white-space: pre-wrap; font: inherit; }
.builtin-locations summary { cursor: pointer; margin-top: var(--space-4); }
.rule-skills { color: var(--text-secondary); font-size: var(--fs-sm); margin-block: var(--space-6); }
.rule-skills ul { list-style: none; padding: 0; display: grid; gap: var(--space-4); }
.rule-skills li { display: grid; gap: var(--space-2); padding: var(--space-5); border: 1px solid var(--border); border-radius: var(--radius-sm); }
.rule-skills li span { color: var(--text-muted); overflow-wrap: anywhere; }
.skill-source-options { width: fit-content; max-width: 100%; margin: var(--space-5) 0; }
.skill-source-options button { min-width: 112px; padding-inline: var(--space-5); }
.skill-source-message { padding: var(--space-5); border-left: 2px solid var(--border-strong); background: var(--elevated); overflow-wrap: anywhere; }
.skill-empty-warning { padding: var(--space-5); border: 1px solid var(--danger-line); border-radius: var(--radius-sm); background: var(--danger-soft); color: var(--danger); overflow-wrap: anywhere; }
.builtin-locations input { width: 100%; }
.builtin-locations code { overflow-wrap: anywhere; }
.rule-editor { min-width: 0; min-height: 0; padding: var(--space-8) var(--space-9); overflow: auto; }
.rule-heading { display: flex; align-items: flex-end; gap: var(--space-7); }
.rule-title { flex: 1; margin: 0; font-size: var(--fs-lg); }
.rule-name { flex: 1; min-width: 0; display: grid; gap: var(--space-3); color: var(--text-secondary); font-size: var(--fs-sm); }
.title-input { width: 100%; min-width: 0; height: 34px; box-sizing: border-box; border: 1px solid var(--border-strong); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); font: inherit; font-size: var(--fs-md); padding: 0 var(--space-5); }
.title-input::placeholder { color: var(--text-muted); opacity: 1; font-size: var(--fs-sm); }
.title-input[readonly] { background: var(--surface); border-color: var(--border); color: var(--text-secondary); cursor: default; }
.rule-name small { margin-left: var(--space-3); color: var(--text-muted); font-size: var(--fs-xs); }
.title-input:hover { border-color: var(--accent-line); }
.title-input:focus-visible { outline: 0; border-color: var(--accent-line); box-shadow: 0 0 0 3px var(--focus-ring); }
.rule-actions { display: flex; gap: var(--space-4); }
.rule-save { position: relative; display: inline-flex; }
.rule-save :deep(button:disabled) { pointer-events: none; }
.rule-save:focus-visible { outline: 2px solid var(--focus-ring); outline-offset: 2px; border-radius: var(--radius-sm); }
.rule-save-tooltip { position: absolute; right: 0; top: calc(100% + var(--space-4)); z-index: var(--z-menu); box-sizing: border-box; width: max-content; max-width: min(280px, calc(100vw - 64px)); padding: var(--space-4) var(--space-5); border: 1px solid var(--border-strong); border-radius: var(--radius-sm); background: var(--surface); color: var(--text-secondary); box-shadow: var(--shadow-md); font-size: var(--fs-xs); line-height: 1.5; opacity: 0; visibility: hidden; pointer-events: none; }
.rule-save:hover .rule-save-tooltip, .rule-save:focus-within .rule-save-tooltip { opacity: 1; visibility: visible; }
.path-row { display: grid; grid-template-columns: minmax(0, 1fr) 32px; gap: var(--space-4); margin-top: var(--space-7); }
.path-input, select { height: 32px; box-sizing: border-box; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); padding: 0 var(--space-5); font: inherit; }
.path-input { min-width: 0; font-family: var(--font-mono); }
.rule-options { display: flex; align-items: center; gap: var(--space-7); padding: var(--space-6) 0; color: var(--text-secondary); }
.segmented { display: flex; border: 1px solid var(--border); border-radius: var(--radius-sm); overflow: hidden; }
.segmented button { height: 28px; border: 0; border-right: 1px solid var(--border); background: transparent; color: var(--text-muted); cursor: pointer; }
.segmented button:last-child { border-right: 0; }
.segmented button.active { background: var(--selection-bg); color: var(--selection-fg); box-shadow: inset 0 -2px var(--selection-border); font-weight: var(--fw-semibold); }
.preset-row { display: grid; grid-template-columns: 130px minmax(180px, 320px); align-items: center; gap: var(--space-6); padding: var(--space-6) 0; border-top: 1px solid var(--border); }
.field-tabs { width: fit-content; max-width: 100%; margin: var(--space-5) 0; border-bottom: 1px solid var(--border); }
.conflict-banner, .rule-message { margin-top: var(--space-5); padding: var(--space-4) var(--space-5); border-left: 2px solid var(--warning); color: var(--text-secondary); }
@media (max-width: 820px) { .rule-layout { grid-template-columns: 200px minmax(0, 1fr); } .rule-heading { align-items: stretch; flex-direction: column; } .rule-actions { justify-content: flex-end; } }
@media (max-width: 600px) { .skill-source-options { width: 100%; flex-direction: column; } .skill-source-options button { width: 100%; border-right: 0; border-bottom: 1px solid var(--border); } .skill-source-options button:last-child { border-bottom: 0; } }
</style>
