<script setup>
import { useI18n } from 'vue-i18n'
import { computed, ref, watch, onBeforeUnmount } from 'vue'
import { AlertTriangle, CheckCircle2, ChevronRight, Folder, RefreshCw, ShieldAlert, X } from 'lucide-vue-next'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import { planChangeCount, plansHaveIssueCode, sharedTargetConflict, summarizeApplyResults, targetPlanSummary, canApplyTarget, environmentIssueMessage, activateDialogFocus } from '../../projectEnvironmentUi.js'

const { t } = useI18n()

const props = defineProps({
  settingFields: { type: Array, default: () => [] },
  presets: { type: Array, default: () => [] },
  plans: { type: Array, required: true },
  results: { type: Array, default: () => [] },
  applying: { type: Boolean, default: false },
  targetsAvailable: { type: Boolean, default: true },
  readOnly: Boolean,
  modal: Boolean,
})
const emit = defineEmits(['apply', 'close', 'repreview', 'manage-rule'])
const dialogRef = ref(null)
function close() { if (!props.applying) emit('close') }
let releaseFocus = () => {}
watch(dialogRef, (element) => { releaseFocus(); if (props.modal && element) releaseFocus = activateDialogFocus(element, close) }, { flush: 'post' })
onBeforeUnmount(() => releaseFocus())
const showValues = ref(false)
const sensitiveValue = (change, plan) => !showValues.value && props.settingFields.some(field => field.adapter === planAdapter(plan) && field.key === valueFor(change, 'key', 'Key', '') && field.sensitive)
const confirmed = ref(false)
const dangerousConfirmed = ref(false)
const isTargetPlan = (plan) => Object.hasOwn(plan, 'settingPlans') || Object.hasOwn(plan, 'SettingPlans')
const changes = computed(() => props.plans.reduce((count, plan) => count + (isTargetPlan(plan) ? targetPlanSummary(plan).total : planChangeCount([plan])), 0))
const highRisk = computed(() => plansHaveIssueCode(props.plans.flatMap((plan) => [plan, ...(plan.settingPlans || plan.SettingPlans || [])]), 'dangerous_codex_permissions'))
const blockers = computed(() => props.plans.flatMap((plan) => isTargetPlan(plan) ? targetPlanSummary(plan).blockers : plan.blockers || plan.Blockers || []))
const authorizationRequired = computed(() => props.plans.some((plan) => plan.authorizationRequired || plan.AuthorizationRequired))
const targetApplyDisabled = computed(() => !props.targetsAvailable || props.plans.some((plan) => isTargetPlan(plan) && !canApplyTarget(plan)) || (props.plans.some(isTargetPlan) && props.results.length > 0))
const summary = computed(() => summarizeApplyResults(props.results))
function targetSkillSource(plan) {
  const target = valueFor(plan, 'target', 'Target', {})
  if (valueFor(target, 'kind', 'Kind', '') !== 'user') return null
  const source = valueFor(target, 'skillSource', 'SkillSource', {}) || {}
  const mode = valueFor(source, 'mode', 'Mode', 'inherit') || 'inherit'
  const resourceIDs = valueFor(source, 'resourceIds', 'ResourceIDs', []) || []
  const presetID = valueFor(plan, 'effectivePresetId', 'EffectivePresetID', '')
  return { mode, count: mode === 'custom' ? resourceIDs.length : 0, presetName: props.presets.find((preset) => (preset.id || preset.ID) === presetID)?.name || props.presets.find((preset) => (preset.id || preset.ID) === presetID)?.Name || '' }
}
function skillSourceDetail(source) {
  if (source.mode === 'inherit') return source.presetName || t('environments.rules.noPreset')
  if (source.mode === 'custom') return t('environments.diff.customSkillCount', { count: source.count })
  return t('environments.diff.unmanagedSkillSource')
}
const groups = computed(() => {
  const grouped = new Map()
  for (const plan of props.plans) {
    const worktree = targetLabel(plan)
    if (isTargetPlan(plan)) {
      grouped.set(valueFor(plan, 'id', 'ID', worktree), { worktree, targetPlan: plan, plans: valueFor(plan, 'settingPlans', 'SettingPlans', []), skills: valueFor(plan, 'skills', 'Skills', {}), skillSource: targetSkillSource(plan) })
    } else {
      if (!grouped.has(worktree)) grouped.set(worktree, { worktree, plans: [] })
      grouped.get(worktree).plans.push(plan)
    }
  }
  return [...grouped.values()].map((group) => ({
    ...group, key: group.targetPlan ? valueFor(group.targetPlan, 'id', 'ID', group.worktree) : group.worktree,
    count: group.targetPlan ? targetPlanSummary(group.targetPlan).total : planChangeCount(group.plans),
    warnings: group.targetPlan ? valueFor(group.targetPlan, 'warnings', 'Warnings', []) || [] : group.plans.flatMap((plan) => valueFor(plan, 'warnings', 'Warnings', []) || []),
    blockers: group.targetPlan ? targetPlanSummary(group.targetPlan).blockers : group.plans.flatMap((plan) => valueFor(plan, 'blockers', 'Blockers', []) || []),
  }))
})

const onlyChanges = ref(true)
const selectedKey = ref('')
const visibleGroups = computed(() => groups.value.filter((group) => !onlyChanges.value || group.count > 0 || group.blockers.length || group.warnings.length || group.skillSource))
const selectedGroup = computed(() => visibleGroups.value.find((group) => group.key === selectedKey.value) || visibleGroups.value[0])
const changedDirectories = computed(() => groups.value.filter((group) => group.count > 0).length)
const reviewGroups = computed(() => selectedGroup.value ? [selectedGroup.value] : [])
const directoryName = (path) => path.split(/[\\/]/).filter(Boolean).at(-1) || path
const relativePath = (path, directory) => path.startsWith(`${directory}/`) ? path.slice(directory.length + 1) : path
const usefulPlans = (group) => group.plans.filter((plan) => displayChanges(plan).length || (plan.blockers || plan.Blockers || []).length || (plan.warnings || plan.Warnings || []).length)
function desiredValue(change, plan) {
  if (sensitiveValue(change, plan)) return '••••'
  const desired = valueFor(change, 'desired', 'Desired', {})
  return valueFor(change, 'operation', 'Operation', '') === 'clear' ? t('environments.diff.clear') : valueFor(desired, 'value', 'Value', '') || t('environments.diff.emptyValue')
}

const statusKeys = {
  all: 'environments.status.all', pending: 'environments.status.pending',
  consistent: 'environments.status.consistent', drifted: 'environments.status.drifted',
  blocked: 'environments.status.blocked', failed: 'environments.status.failed',
  success: 'environments.status.success', unchanged: 'environments.status.unchanged', stale: 'environments.status.stale', rolled_back: 'environments.status.rolled_back',
}
function statusLabel(status) {
  return Object.hasOwn(statusKeys, status) ? t(statusKeys[status]) : status
}

const operationKeys = {
  set: 'environments.operation.set', replace: 'environments.operation.replace',
  clear: 'environments.operation.clear', unchanged: 'environments.operation.unchanged',
  unmanaged: 'environments.operation.unmanaged', blocked: 'environments.operation.blocked',
  add_snapshot: 'environments.operation.add_snapshot', replace_snapshot: 'environments.operation.replace_snapshot',
  add_link: 'environments.operation.add_link', replace_link: 'environments.operation.replace_link', archive_entry: 'environments.operation.archive_entry',
}
function operationLabel(operation) {
  return Object.hasOwn(operationKeys, operation) ? t(operationKeys[operation]) : operation
}

function valueFor(value, lower, upper, fallback) {
  return value?.[lower] ?? value?.[upper] ?? fallback
}

function sourceLabel(change) {
  const source = valueFor(change, 'source', 'Source', {})
  const kind = valueFor(source, 'kind', 'Kind', '')
  if (kind === 'default') return t('environments.globalDefaults')
  if (kind === 'session') return t('environments.sessionOverrides')
  return valueFor(source, 'name', 'Name', '')
}

function targetLabel(plan) {
  const target = valueFor(plan, 'target', 'Target', {})
  return valueFor(target, 'path', 'Path', '') || valueFor(target, 'worktreePath', 'WorktreePath', '') || valueFor(plan, 'repoPath', 'RepoPath', '')
}

function currentValues(change, plan) {
  if (sensitiveValue(change, plan)) return '••••'
  const current = valueFor(change, 'current', 'Current', []) || []
  if (!current.length) return t(planAdapter(plan) === 'git' ? 'environments.diff.localUnset' : 'environments.diff.absent')
  return current.map((item) => valueFor(item, 'value', 'Value', '')).join(', ') || t('environments.diff.emptyValue')
}

function planAdapter(plan) {
  return valueFor(plan, 'adapter', 'Adapter', 'unknown')
}

function displayChanges(plan) {
  return (valueFor(plan, 'changes', 'Changes', []) || []).filter((change) =>
    !['unchanged', 'unmanaged'].includes(valueFor(change, 'operation', 'Operation', '')))
}

function nativeSkillPath(skills) { return skills?.nativePath || skills?.NativePath || '' }
function skillChanges(skills) {
  return displayChanges(skills).map((change) => ({
    name: change.name || change.Name, path: change.path || change.Path,
    operation: change.operation || change.Operation, linkTarget: change.linkTarget || change.LinkTarget,
    resourceId: change.resourceId || change.ResourceID,
  }))
}

function configPath(plan) {
  const target = valueFor(plan, 'target', 'Target', {})
  return target.configPath || target.ConfigPath || ''
}

function apply() {
  if (props.readOnly || !confirmed.value || (highRisk.value && !dangerousConfirmed.value) || props.applying || blockers.value.length || targetApplyDisabled.value) return
  emit('apply', props.plans)
  confirmed.value = false
  dangerousConfirmed.value = false
}

watch(() => props.plans, () => {
  showValues.value = false;
  confirmed.value = false
  dangerousConfirmed.value = false
}, { deep: true })
</script>

<template>
  <div :class="modal ? 'diff-modal-mask' : 'diff-inline'">
  <aside ref="dialogRef" tabindex="-1" class="diff-panel" :class="{ 'diff-modal': modal }" :role="modal ? 'dialog' : undefined" :aria-modal="modal ? 'true' : undefined" :aria-label="t('environments.diff.title')">
    <div class="diff-heading">
      <div><strong>{{ t(readOnly ? 'environments.diff.inspectTitle' : 'environments.diff.title') }}</strong><span>{{ t('environments.diff.summary', { changed: changedDirectories, total: groups.length, changes }) }}</span></div>
      <button type="button" :disabled="applying" :title="t('environments.diff.close')" :aria-label="t('environments.diff.close')" @click="close"><AppIcon :icon="X" :size="16" /></button>
    </div>

    <AppButton v-if="settingFields.some(field => field.sensitive)" size="sm" @click="showValues = !showValues">{{ t(showValues ? 'environments.pool.actions.hideValue' : 'environments.pool.actions.revealValue') }}</AppButton>
    <div v-if="blockers.length" class="diff-blockers" :aria-label="t('environments.diff.blockers')">
      <AppIcon :icon="ShieldAlert" :size="16" />
      <div>
        <div v-for="(blocker, index) in blockers" :key="index">{{ environmentIssueMessage(blocker, t) }}<pre v-if="blocker.detail || blocker.Detail">{{ blocker.detail || blocker.Detail }}</pre></div>
      </div>
    </div>

    <div v-if="highRisk" class="diff-risk" role="alert" :aria-label="t('environments.diff.warnings')">
      <AppIcon :icon="AlertTriangle" :size="16" />
      <span>{{ t('environments.diff.risk') }}</span>
    </div>

    <div v-if="authorizationRequired" class="diff-risk" role="status"><AppIcon :icon="ShieldAlert" :size="16" /><span>{{ t('environments.targets.authorizationRequired') }}</span></div>

    <div class="diff-body">
      <nav class="preview-directories" :aria-label="t('environments.diff.directories')">
        <div class="directory-tools">
          <strong>{{ t('environments.diff.directories') }} <span>{{ groups.length }}</span></strong>
          <label><input v-model="onlyChanges" type="checkbox" :aria-label="t('environments.diff.onlyChanges')">{{ t('environments.diff.onlyChanges') }}</label>
        </div>
        <div class="directory-list">
          <button v-for="group in visibleGroups" :key="group.key" type="button" class="preview-directory" :class="{ active: selectedGroup?.key === group.key }" :aria-current="selectedGroup?.key === group.key ? 'true' : undefined" :aria-label="t('environments.diff.directoryAction', { path: group.worktree })" :title="group.worktree" @click="selectedKey = group.key">
            <AppIcon :icon="Folder" :size="16" />
            <span><strong>{{ directoryName(group.worktree) }}</strong><small>{{ t(group.count ? 'environments.diff.changes' : 'environments.diff.noChanges', { count: group.count }) }}</small></span>
            <AppIcon v-if="group.blockers.length || group.warnings.length" :icon="AlertTriangle" :size="14" />
            <AppIcon v-else-if="selectedGroup?.key === group.key" :icon="ChevronRight" :size="14" />
          </button>
          <p v-if="!visibleGroups.length" class="preview-empty">{{ t('environments.diff.noChangedDirectories') }}</p>
        </div>
      </nav>
      <div class="diff-plans">
      <section v-for="group in reviewGroups" :key="group.key" class="diff-target">
        <header class="selected-directory"><div><h2>{{ directoryName(group.worktree) }}</h2><code :title="group.worktree">{{ group.worktree }}</code></div><span>{{ t('environments.diff.changes', { count: group.count }) }}</span></header>
        <div v-if="usefulPlans(group).length" class="setting-plans">
        <h3>{{ t('environments.targets.settings') }}</h3>
        <div v-for="plan in usefulPlans(group)" :key="`${planAdapter(plan)}-${(plan.target || plan.Target).id || (plan.target || plan.Target).ID}`" class="adapter-plan">
          <div class="adapter-heading"><strong>{{ planAdapter(plan) }}</strong><code :title="configPath(plan)">{{ relativePath(configPath(plan), group.worktree) }}</code><span>{{ t('environments.diff.changes', { count: planChangeCount([plan]) }) }}</span></div>
          <p v-if="planAdapter(plan) === 'git'" class="inspection-note">{{ t('environments.diff.gitLocalNote') }}</p>
          <div v-if="sharedTargetConflict(plan)" class="shared-conflict"><AppIcon :icon="AlertTriangle" :size="14" /><span v-for="path in sharedTargetConflict(plan).paths" :key="path" :title="path">{{ path }}</span></div>
          <div class="change-table" role="table" :aria-label="planAdapter(plan)">
            <div class="change-columns" role="row"><span role="columnheader">{{ t('environments.diff.field') }}</span><span role="columnheader">{{ t('environments.diff.currentValue') }}</span><span role="columnheader">{{ t('environments.diff.action') }}</span><span role="columnheader">{{ t('environments.diff.afterValue') }}</span></div>
            <div v-for="change in displayChanges(plan)" :key="change.key || change.Key" class="diff-change" role="row">
              <div class="change-key" role="cell"><code>{{ change.key || change.Key }}</code><small v-if="sourceLabel(change)" class="change-source">{{ t('environments.diff.fromPreset', { name: sourceLabel(change) }) }}</small></div>
              <span class="current-value" role="cell">{{ currentValues(change, plan) }}</span>
              <span class="change-operation" :class="change.operation || change.Operation" role="cell">{{ operationLabel(change.operation || change.Operation) }}</span>
              <strong class="desired-value" role="cell">{{ desiredValue(change, plan) }}</strong>
            </div>
          </div>
          <details v-if="(plan.nativeDiff || plan.NativeDiff || []).length" class="native-diff-details"><summary>{{ t('environments.diff.fileDiff') }}</summary><pre class="native-diff"><code>{{ (plan.nativeDiff || plan.NativeDiff).join('\n') }}</code></pre></details>
        </div>
        </div>
        <section v-if="group.skillSource" class="skill-source-preview" :aria-label="t('environments.rules.skillSource')">
          <h3>{{ t('environments.rules.skillSource') }}</h3>
          <strong>{{ t(`environments.rules.skillSourceModes.${group.skillSource.mode}`) }}</strong>
          <span>{{ skillSourceDetail(group.skillSource) }}</span>
        </section>
        <section v-if="group.skills && skillChanges(group.skills).length" class="skill-plan">
          <div class="adapter-heading"><h3>{{ t('environments.targets.skills') }}</h3><code :title="nativeSkillPath(group.skills)">{{ relativePath(nativeSkillPath(group.skills), group.worktree) }}</code><span>{{ t('environments.diff.changes', { count: skillChanges(group.skills).length }) }}</span></div>
          <div v-for="change in skillChanges(group.skills)" :key="change.path" class="skill-change">
            <strong :title="change.name">{{ change.name }}</strong><span class="change-operation" :class="change.operation">{{ operationLabel(change.operation) }}</span>
            <code :title="change.path">{{ relativePath(change.path, group.worktree) }}</code>
            <details v-if="change.linkTarget || change.resourceId"><summary>{{ t('environments.diff.skillDetails') }}</summary><code v-if="change.linkTarget" :title="change.linkTarget">{{ change.linkTarget }}</code><code v-if="change.resourceId" :title="change.resourceId">{{ change.resourceId }}</code></details>
          </div>
        </section>
        <p v-if="!group.count && !group.blockers.length && !group.warnings.length" class="directory-unchanged"><AppIcon :icon="CheckCircle2" :size="18" />{{ t('environments.diff.noChanges') }}</p>
        <div v-for="(issue, index) in group.warnings" :key="index" class="plan-warning"><AppIcon :icon="AlertTriangle" :size="14" /> {{ environmentIssueMessage(issue, t) }}<pre v-if="issue.detail || issue.Detail">{{ issue.detail || issue.Detail }}</pre></div>
      </section>
      <div v-if="!reviewGroups.length" class="preview-empty">{{ t('environments.diff.noChangedDirectories') }}</div>
      </div>
    </div>

    <div v-if="results.length" class="apply-results">
      <div><AppIcon :icon="CheckCircle2" :size="15" /><span>{{ t('environments.diff.applied', { count: summary.success }) }}</span></div>
      <div v-for="result in results" :key="result.applyId || result.ApplyID || result.targetId || result.TargetID || (result.target || result.Target)?.id || (result.target || result.Target)?.ID" class="result-row">
        <code :title="result.targetId || result.TargetID || (result.target || result.Target)?.id || (result.target || result.Target)?.ID">{{ result.targetId || result.TargetID || (result.target || result.Target)?.id || (result.target || result.Target)?.ID }}</code>
        <strong :class="result.status || result.Status">{{ statusLabel(result.status || result.Status) }}</strong>
        <span v-if="result.rolledBack || result.RolledBack" class="result-detail">{{ t('environments.status.rolled_back') }}</span>
        <div v-for="(issue, index) in result.issues || result.Issues || []" :key="index" class="result-detail"><strong>{{ issue.code || issue.Code }}</strong> {{ environmentIssueMessage(issue, t) }}<pre v-if="issue.detail || issue.Detail">{{ issue.detail || issue.Detail }}</pre></div>
      </div>
      <AppButton v-if="summary.stale" variant="secondary" size="sm" @click="$emit('repreview')">
        <template #icon><AppIcon :icon="RefreshCw" :size="14" /></template>
        {{ t('environments.diff.repreview') }}
      </AppButton>
    </div>

    <div v-if="readOnly" class="diff-confirmation">
      <span class="inspection-note">{{ t('environments.diff.inspectOnly') }}</span>
      <AppButton size="sm" @click="$emit('manage-rule')">{{ t('environments.diff.manageRule') }}</AppButton>
    </div>
    <div v-else class="diff-confirmation">
      <div class="confirmation-checks">
        <label>
          <input v-model="confirmed" type="checkbox" :aria-label="t('environments.diff.reviewed')">
          <span>{{ t('environments.diff.reviewed') }}</span>
        </label>
        <label v-if="highRisk" class="dangerous-confirmation">
          <input v-model="dangerousConfirmed" type="checkbox" :aria-label="t('environments.diff.dangerousConfirmed')">
          <span>{{ t('environments.diff.dangerousConfirmed') }}</span>
        </label>
      </div>
      <AppButton variant="primary" size="sm" :title="t('environments.diff.apply')" :disabled="!confirmed || (highRisk && !dangerousConfirmed) || applying || blockers.length > 0 || targetApplyDisabled" @click="apply">
        <template #icon><AppIcon :icon="CheckCircle2" :size="14" /></template>
        {{ t('environments.diff.apply') }}
      </AppButton>
    </div>
  </aside>
  </div>
</template>

<style scoped>
.diff-blockers pre, .plan-warning pre, .result-detail pre { margin: var(--space-2) 0 0; white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; }
.diff-panel { min-width: 0; min-height: 0; display: flex; flex-direction: column; border-left: 1px solid var(--border); background: var(--surface); }
.diff-inline { min-width: 0; min-height: 0; display: flex; flex-direction: column; }
.diff-inline > .diff-panel { flex: 1; }
.diff-modal-mask { position: fixed; inset: 0; z-index: var(--z-modal); display: flex; align-items: center; justify-content: center; padding: var(--space-7); background: var(--overlay); }
.diff-modal { box-sizing: border-box; width: min(1440px, 100%); height: min(960px, 100%); border: 1px solid var(--border); border-radius: var(--radius-lg); box-shadow: var(--shadow-lg); overflow: hidden; }
.diff-heading, .diff-confirmation, .diff-risk, .diff-blockers, .apply-results { flex-shrink: 0; }
.diff-modal .diff-target > code, .diff-modal .config-path { white-space: normal; overflow-wrap: anywhere; }
@media (max-width: 760px) { .diff-modal-mask { padding: var(--space-3); } .diff-modal { height: 100%; } }
.diff-heading { height: 48px; display: flex; align-items: center; justify-content: space-between; padding: 0 var(--space-7); border-bottom: 1px solid var(--border); }
.diff-heading div { display: flex; gap: var(--space-4); align-items: baseline; }
.diff-heading span { color: var(--text-muted); font-size: var(--fs-xs); }
.diff-heading button { border: 0; background: transparent; color: var(--text-muted); font-size: 20px; cursor: pointer; }
.diff-blockers { display: grid; grid-template-columns: 20px 1fr; gap: var(--space-4); max-height: 150px; overflow: auto; padding: var(--space-5) var(--space-7); border-bottom: 1px solid var(--border); color: var(--danger); }
.diff-blockers div { display: grid; }
.diff-risk { display: grid; grid-template-columns: 20px minmax(0, 1fr); gap: var(--space-4); padding: var(--space-5) var(--space-7); border-bottom: 1px solid var(--border); color: var(--warning); }
.diff-body { flex: 1; min-width: 0; min-height: 0; display: grid; grid-template-columns: 256px minmax(0, 1fr); }
.preview-directories { min-width: 0; min-height: 0; display: flex; flex-direction: column; border-right: 1px solid var(--border); background: var(--bg); }
.directory-tools { display: grid; gap: var(--space-5); padding: var(--space-7); border-bottom: 1px solid var(--border); font-size: var(--fs-sm); }
.directory-tools strong { display: flex; justify-content: space-between; }
.directory-tools strong span, .directory-tools label { color: var(--text-muted); font-size: var(--fs-xs); }
.directory-tools label { display: flex; align-items: center; gap: var(--space-3); }
.directory-list { flex: 1; min-height: 0; overflow: auto; padding: var(--space-4); }
.preview-directory { width: 100%; min-width: 0; display: grid; grid-template-columns: 18px minmax(0, 1fr) 14px; gap: var(--space-4); align-items: center; padding: var(--space-6); margin-bottom: var(--space-2); border: 1px solid transparent; border-radius: var(--radius-sm); background: transparent; color: var(--text-secondary); text-align: left; cursor: pointer; font: inherit; }
.preview-directory:hover { background: var(--elevated); }
.preview-directory.active { color: var(--accent-strong); border-color: var(--selection-border); background: var(--selection-bg); box-shadow: inset 3px 0 0 var(--accent); }
.preview-directory > span { min-width: 0; display: grid; gap: var(--space-3); }
.preview-directory strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--fs-sm); }
.preview-directory small { color: var(--text-muted); font-size: var(--fs-xs); }
.preview-directory:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.diff-plans { flex: 1; min-width: 0; min-height: 0; overflow: auto; }
.diff-target { padding: var(--space-7) var(--space-8); }
.selected-directory { display: flex; align-items: center; justify-content: space-between; gap: var(--space-6); padding-bottom: var(--space-7); margin-bottom: var(--space-7); border-bottom: 1px solid var(--border); }
.selected-directory > div { min-width: 0; display: grid; gap: var(--space-3); }
.selected-directory h2 { margin: 0; font-size: var(--fs-lg); }
.selected-directory code { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-muted); font-size: var(--fs-xs); }
.selected-directory > span { flex-shrink: 0; color: var(--text-muted); font-size: var(--fs-xs); }
h3 { margin: 0 0 var(--space-5); font-size: var(--fs-sm); }
.adapter-plan { min-width: 0; margin-bottom: var(--space-8); }
.adapter-heading { display: flex; align-items: center; gap: var(--space-4); margin-bottom: var(--space-5); font-size: var(--fs-sm); }
.adapter-heading > strong { text-transform: capitalize; }
.adapter-heading code { min-width: 0; flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-muted); font-size: var(--fs-xs); }
.adapter-heading > span { margin-left: auto; flex-shrink: 0; color: var(--text-muted); font-size: var(--fs-xs); }
.inspection-note { color: var(--text-muted); font-size: var(--fs-xs); margin: 0 0 var(--space-5); }
.change-table { overflow-x: auto; border: 1px solid var(--border); border-radius: var(--radius-sm); }
.change-columns, .diff-change { min-width: 560px; display: grid; grid-template-columns: minmax(140px, 1fr) minmax(120px, 1fr) 80px minmax(160px, 1.2fr); align-items: start; gap: var(--space-6); padding: var(--space-6); font-size: var(--fs-sm); }
.change-columns { color: var(--text-muted); background: var(--elevated); font-size: var(--fs-xs); }
.diff-change { border-top: 1px solid var(--border); }
.diff-change > * { min-width: 0; overflow-wrap: anywhere; white-space: pre-wrap; }
.change-key { display: grid; gap: var(--space-3); }
.change-key small, .current-value { color: var(--text-muted); }
.change-key small { font-size: var(--fs-xs); }
.change-operation { justify-self: start; padding: var(--space-1) var(--space-4); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text-secondary); font-size: var(--fs-xs); white-space: nowrap; }
.change-operation.set, .change-operation.add_link, .change-operation.add_snapshot, .desired-value { color: var(--accent-strong); }
.change-operation.clear, .change-operation.archive_entry, .change-operation.replace, .change-operation.replace_link, .change-operation.replace_snapshot { color: var(--warning); }
.native-diff-details, .skill-change details { margin-top: var(--space-4); color: var(--text-muted); font-size: var(--fs-xs); }
summary { cursor: pointer; }
.native-diff { max-width: 100%; margin: var(--space-5) 0 0; padding: var(--space-5); background: var(--bg); overflow: auto; color: var(--text-secondary); font-size: var(--fs-xs); }
.skill-plan { margin-top: var(--space-8); }
.skill-plan h3 { margin: 0; }
.skill-source-preview { display: grid; grid-template-columns: minmax(120px, auto) minmax(0, 1fr); align-items: center; gap: var(--space-3) var(--space-6); padding: var(--space-6) 0; margin-top: var(--space-6); border-block: 1px solid var(--border); font-size: var(--fs-sm); }
.skill-source-preview h3 { grid-column: 1 / -1; margin: 0; }
.skill-source-preview span { min-width: 0; color: var(--text-muted); overflow-wrap: anywhere; }
.skill-change { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--space-3); padding: var(--space-6) 0; border-top: 1px solid var(--border); font-size: var(--fs-sm); }
.skill-change > code, .skill-change details { grid-column: 1 / -1; }
.skill-change code { display: block; overflow-wrap: anywhere; color: var(--text-muted); font-size: var(--fs-xs); }
.plan-warning { padding: var(--space-5); margin-top: var(--space-5); color: var(--warning); border: 1px solid var(--border); border-radius: var(--radius-sm); overflow-wrap: anywhere; font-size: var(--fs-xs); }
.result-detail { grid-column: 1 / -1; overflow-wrap: anywhere; color: var(--danger); font-size: var(--fs-xs); }
.shared-conflict { display: grid; grid-template-columns: 20px minmax(0, 1fr); gap: var(--space-2); margin-bottom: var(--space-5); color: var(--danger); }
.shared-conflict span { grid-column: 2; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.directory-unchanged { display: flex; gap: var(--space-4); align-items: center; padding: var(--space-8) 0; color: var(--text-muted); font-size: var(--fs-sm); }
.preview-empty { padding: var(--space-7); color: var(--text-muted); font-size: var(--fs-sm); }
@media (max-width: 900px) { .diff-body { grid-template-columns: 208px minmax(0, 1fr); } .diff-target { padding: var(--space-6); } }
@media (max-width: 600px) { .diff-body { grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(120px, 30%) minmax(0, 1fr); } .preview-directories { border-right: 0; border-bottom: 1px solid var(--border); } .directory-tools { padding: var(--space-4); } .preview-directory { padding: var(--space-4); } .diff-heading div { flex-wrap: wrap; gap: var(--space-2); } }
.apply-results { max-height: 180px; overflow: auto; padding: var(--space-5) var(--space-7); border-top: 1px solid var(--border); }
.apply-results > div:first-child { display: flex; align-items: center; gap: var(--space-3); }
.result-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; padding: var(--space-3) 0; }
.result-row code { overflow: hidden; text-overflow: ellipsis; }
.result-row .failed, .result-row .stale, .result-row .blocked { color: var(--danger); }
.diff-confirmation { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-6); padding: var(--space-6) var(--space-7); border-top: 1px solid var(--border); }
.confirmation-checks { min-width: 0; display: grid; gap: var(--space-3); }
.diff-confirmation label { display: flex; align-items: center; gap: var(--space-4); color: var(--text-secondary); font-size: var(--fs-sm); }
.dangerous-confirmation { color: var(--warning) !important; }
@media (max-width: 1100px) { .diff-panel { border-top: 1px solid var(--border); border-left: 0; } }
</style>
