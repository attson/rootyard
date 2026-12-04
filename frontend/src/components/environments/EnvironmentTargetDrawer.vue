<script setup>
import { onBeforeUnmount, computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Trash2, X } from 'lucide-vue-next'
import AppIcon from '../ui/AppIcon.vue'
import AppButton from '../ui/AppButton.vue'
import ConfirmDialog from '../ConfirmDialog.vue'
import { nextTokenEstimateTab, tokenEstimateTabs, availableEstimateForResponse, availableSkillSnapshot } from '../../tokenEstimateUi.js'
import EnvironmentTargetHistory from './EnvironmentTargetHistory.vue'
import EnvironmentCurrentConfiguration from './EnvironmentCurrentConfiguration.vue'
import { normalizeTargetView, targetPlanSummary, isEnvironmentStaleError, activateDialogFocus } from '../../projectEnvironmentUi.js'
const props = defineProps({ estimateTokens: { type: Function, default: null }, initialTab: { type: String, default: 'configuration' }, readOnly: Boolean, inspection: { type: Object, default: null }, inspecting: Boolean, view: { type: Object, required: true }, document: { type: Object, required: true }, plan: { type: Object, default: null }, result: { type: Object, default: null }, history: { type: Array, default: () => [] }, save: { type: Function, required: true }, remove: { type: Function, required: true }, rollback: { type: Function, required: true }, historyError: { type: String, default: '' } })
const emit = defineEmits(['close'])
const drawerRef = ref(null)
const activeTab = ref(props.initialTab)
function tabKeydown(event) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  activeTab.value = nextTokenEstimateTab(activeTab.value, event.key)
  drawerRef.value?.querySelector(`[data-detail-tab="${activeTab.value}"]`)?.focus()
}
const { t } = useI18n()
const view = computed(() => normalizeTargetView(props.view))
const name = ref(''), presetId = ref(''), busy = ref(false), removing = ref(false), error = ref('')
const errorMessage = computed(() => isEnvironmentStaleError(error.value) ? t('environments.pool.errors.stale') : String(error.value?.message || error.value || ''))
watch(() => view.value.target.id, () => { name.value = view.value.target.name; presetId.value = view.value.target.presetId; error.value = ''; removing.value = false; activeTab.value = tokenEstimateTabs.includes(props.initialTab) ? props.initialTab : 'configuration' }, { immediate: true })
const tokenEstimate = ref(null), tokenLoading = ref(false), tokenError = ref(''), skillsActive = ref(false)
let tokenGeneration = 0
function invalidateTokens() {
  ++tokenGeneration
  tokenEstimate.value = null; tokenError.value = ''; tokenLoading.value = false
}
async function loadTokens() {
  if (!props.readOnly || activeTab.value !== 'configuration' || !skillsActive.value || props.inspecting || !props.inspection || (props.inspection.targetId || props.inspection.TargetID) !== view.value.target.id) return
  const generation = ++tokenGeneration
  const targetId = view.value.target.id, revision = props.document.revision, inspection = props.inspection
  const snapshot = JSON.stringify(availableSkillSnapshot(inspection))
  const current = () => props.readOnly && skillsActive.value && activeTab.value === 'configuration' && generation === tokenGeneration && targetId === view.value.target.id && revision === props.document.revision && inspection === props.inspection && snapshot === JSON.stringify(availableSkillSnapshot(props.inspection)) && !props.inspecting
  tokenEstimate.value = null; tokenError.value = ''; tokenLoading.value = true
  try {
    if (!props.estimateTokens) throw new Error('token_estimate_unavailable')
    const response = await props.estimateTokens({ targetId, revision, scope: 'available' })
    if (current()) tokenEstimate.value = availableEstimateForResponse(response, revision, targetId, inspection)
  } catch (cause) { if (current()) tokenError.value = cause }
  finally { if (current()) tokenLoading.value = false }
}
watch([() => view.value.target.id, () => props.document.revision, () => props.inspection, () => props.inspecting], invalidateTokens, { immediate: true, deep: true })
watch([skillsActive, activeTab, () => props.inspection, () => props.inspecting, () => props.document.revision, () => view.value.target.id], () => {
  if ((!skillsActive.value || activeTab.value !== 'configuration') && tokenLoading.value) invalidateTokens()
  if (!tokenEstimate.value && !tokenLoading.value && !tokenError.value) loadTokens()
}, { immediate: true, deep: true })
watch(() => props.initialTab, tab => { if (tokenEstimateTabs.includes(tab)) activeTab.value = tab })
const draftName = computed({ get: () => view.value.target.kind === 'directory' ? name.value : t(`environments.targets.${view.value.target.kind}`), set: (value) => { if (view.value.target.kind === 'directory') name.value = value } })
const source = computed(() => view.value.effectiveSource)
const sourceRule = computed(() => props.document.config.rules.find((rule) => rule.id === source.value.id))
const sourceText = computed(() => source.value.kind === 'target' ? t('environments.targets.manual') : source.value.kind === 'rule' ? [t('environments.targets.rule'), source.value.name || source.value.id, sourceRule.value?.path].filter(Boolean).join(' · ') : t('environments.targets.unbound'))
const preset = computed(() => props.document.config.presets.find((item) => item.id === view.value.effectivePresetId))
const settings = computed(() => ['git', 'codex'].filter((adapter) => view.value.capabilities[adapter]).flatMap((adapter) => Object.entries(preset.value?.[adapter] || {}).filter(([, intent]) => intent.mode !== 'inherit').map(([key]) => `${adapter} · ${key}`)))
const skills = computed(() => (preset.value?.skillIds || []).map((id) => props.document.config.resources.skills.find((item) => item.id === id) || { id, name: id, contentHash: '' }))
const issues = computed(() => [...(props.plan ? targetPlanSummary(props.plan).blockers : []), ...(props.plan?.warnings || props.plan?.Warnings || []), ...(props.result?.issues || props.result?.Issues || [])])
async function save() {
  if (busy.value) return
  busy.value = true; error.value = ''
  try { await props.save({ id: view.value.target.id, ...(view.value.target.kind === 'directory' ? { name: name.value } : {}), presetId: presetId.value }) }
  catch (cause) { error.value = cause }
  finally { busy.value = false }
}
async function remove() {
  if (!removing.value || busy.value || view.value.target.kind !== 'directory') return
  removing.value = false; busy.value = true; error.value = ''
  try { await props.remove(view.value.target.id); emit('close') }
  catch (cause) { error.value = cause }
  finally { busy.value = false }
}

let releaseFocus = () => {}
watch(drawerRef, (element) => { releaseFocus(); releaseFocus = activateDialogFocus(element, () => emit('close')) }, { flush: 'post' })
onBeforeUnmount(() => { ++tokenGeneration; releaseFocus() })
</script>
<template>
  <div class="target-drawer-mask" @click.self="emit('close')">
    <aside ref="drawerRef" tabindex="-1" class="target-drawer" :class="{ 'repository-drawer': readOnly }" role="dialog" aria-modal="true" :aria-label="t('environments.targets.details')">
      <header><strong>{{ t('environments.targets.details') }}</strong><AppButton icon-only size="sm" :title="t('environments.targets.close')" :aria-label="t('environments.targets.close')" @click="emit('close')"><template #icon><AppIcon :icon="X" :size="15" /></template></AppButton></header>
      <div v-if="readOnly" class="drawer-context"><strong>{{ view.target.name || view.target.path.split(/[\\/]/).filter(Boolean).at(-1) }}</strong><code :title="view.target.path">{{ view.target.path }}</code></div>
      <nav v-if="readOnly" class="drawer-tabs app-tabs" role="tablist" :aria-label="t('environments.repositoryStatus.details')" @keydown="tabKeydown">
        <button v-for="tab in tokenEstimateTabs" :id="`target-${view.target.id}-${tab}-tab`" :key="tab" type="button" role="tab" :data-detail-tab="tab" :aria-selected="activeTab === tab" :aria-controls="`target-${view.target.id}-${tab}`" :tabindex="activeTab === tab ? 0 : -1" @click="activeTab = tab">{{ t(tab === 'configuration' ? 'environments.repositoryStatus.current' : 'environments.rules.applicationHistory') }}</button>
      </nav>
      <div class="drawer-body">
        <template v-if="!readOnly">
        <div v-for="location in view.locations" :key="`${location.role}:${location.path}`" class="detail-line native-location">
          <span>{{ t(location.role === 'discovery' ? 'environments.targets.discoveryLocation' : 'environments.targets.primaryLocation') }}</span>
          <code :title="location.path">{{ location.path }}</code>
        </div>
        <label>{{ t('common.name') }}<input v-model="draftName" :disabled="view.target.kind !== 'directory' || busy" :aria-label="t('environments.targets.name')"></label>
        <label>{{ t('environments.targets.binding') }}<select v-model="presetId" :disabled="busy" :aria-label="t('environments.targets.binding')"><option value="">{{ t('environments.targets.unbound') }}</option><option v-for="item in document.config.presets" :key="item.id" :value="item.id">{{ item.name }}</option></select></label>
        <div class="detail-line"><span>{{ t('environments.targets.source') }}</span><span :title="sourceText">{{ sourceText }}</span></div>
        <div class="detail-line"><span>{{ t('environments.targets.capabilities') }}</span><span><span v-if="view.capabilities.git">{{ t('environments.targets.git') }} · </span><span v-if="view.capabilities.codex">{{ t('environments.targets.codex') }} · </span><span v-if="view.capabilities.skills">{{ t('environments.targets.skills') }}</span></span></div>
        <h3>{{ t('environments.targets.resources') }}</h3>
        <div v-for="setting in settings" :key="setting" class="resource-row" :title="setting">{{ setting }}</div>
        <div v-for="skill in skills" :key="skill.id" class="resource-row"><span :title="skill.name">{{ skill.name }}</span><code :title="skill.contentHash">{{ skill.contentHash.slice(0, 12) }}</code></div>
        <div v-if="!settings.length && !skills.length" class="muted">{{ t('environments.targets.noResources') }}</div>
        </template>
        <div v-if="readOnly" v-show="activeTab === 'configuration'" :id="`target-${view.target.id}-configuration`" class="configuration-panel" role="tabpanel" :aria-labelledby="`target-${view.target.id}-configuration-tab`" tabindex="0">
          <EnvironmentCurrentConfiguration :setting-fields="document.config.settingFields" :inspection="inspection" :loading="inspecting" :token-estimate="tokenEstimate" :token-loading="tokenLoading" :token-error="tokenError" :request-tokens="loadTokens" @skills-active="skillsActive = $event" />
          <p v-if="!view.capabilities.available" class="issue">{{ t('environments.targets.unavailable') }}</p>
        </div>
        <template v-if="!readOnly">
        <h3>{{ t('environments.targets.issues') }}</h3>
        <div v-if="!view.capabilities.available" class="issue">{{ t('environments.targets.unavailable') }}</div>
        <div v-for="(issue, index) in issues" :key="index" class="issue"><strong>{{ issue.code || issue.Code }}</strong> {{ issue.message || issue.Message }}</div>
        <div v-if="!issues.length && view.capabilities.available" class="muted">{{ t('environments.targets.noIssues') }}</div>
        </template>
        <div v-if="errorMessage || historyError" role="alert">{{ errorMessage || historyError }}</div>
        <div v-show="!readOnly || activeTab === 'history'" :id="`target-${view.target.id}-history`" :role="readOnly ? 'tabpanel' : undefined" :aria-labelledby="readOnly ? `target-${view.target.id}-history-tab` : undefined" :tabindex="readOnly ? 0 : undefined">
          <EnvironmentTargetHistory :target-id="view.target.id" :history="history" :rollback="rollback" />
        </div>
      </div>
      <footer><AppButton v-if="view.target.kind === 'directory'" icon-only size="sm" variant="danger" :disabled="busy" :title="t('environments.targets.remove')" :aria-label="t('environments.targets.remove')" @click="removing = true"><template #icon><AppIcon :icon="Trash2" :size="14" /></template></AppButton><AppButton v-if="!readOnly" size="sm" variant="primary" :disabled="busy" @click="save">{{ t('common.save') }}</AppButton></footer>
      <ConfirmDialog :show="removing" :title="t('environments.targets.remove')" :message="t('environments.targets.removeConfirm', { path: view.target.path })" :confirm-text="t('environments.targets.confirmRemoval')" danger @close="removing = false" @confirm="remove" />
    </aside>
  </div>
</template>
<style scoped>
.target-drawer-mask { position: fixed; inset: 0; z-index: var(--z-modal); background: var(--overlay); }
.target-drawer { box-sizing: border-box; position: absolute; inset: 0 0 0 auto; width: min(520px, 100%); min-width: 0; display: flex; flex-direction: column; background: var(--surface); border-left: 1px solid var(--border); box-shadow: var(--shadow-lg); }
.repository-drawer { width: min(860px, calc(100% - var(--space-10))); }
.drawer-context { flex-shrink: 0; min-width: 0; display: grid; gap: var(--space-3); padding: var(--space-7) var(--space-9); }
.drawer-context strong { font-size: var(--fs-md); overflow-wrap: anywhere; }
.drawer-context code { color: var(--text-muted); font-size: var(--fs-xs); }
.drawer-tabs { display: flex; flex-shrink: 0; gap: var(--space-8); padding-inline: var(--space-9); border-bottom: 1px solid var(--border); }
.repository-drawer .drawer-body { padding: var(--space-8) var(--space-9); }
.configuration-panel { min-width: 0; }
header, footer { display: flex; flex-shrink: 0; justify-content: space-between; align-items: center; gap: var(--space-4); padding: var(--space-5) var(--space-6); border-bottom: 1px solid var(--border); }
footer { border-top: 1px solid var(--border); border-bottom: 0; }
.drawer-body { flex: 1; min-height: 0; min-width: 0; padding: var(--space-6); overflow: auto; display: flex; flex-direction: column; gap: var(--space-5); }
.drawer-body > * { flex-shrink: 0; }
code, .detail-line > span:last-child, .resource-row > span { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
label { display: grid; gap: var(--space-3); color: var(--text-secondary); font-size: var(--fs-sm); }
input, select { box-sizing: border-box; width: 100%; min-width: 0; height: 30px; padding: 0 var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); }
.detail-line, .resource-row { min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr); gap: var(--space-4); font-size: var(--fs-xs); }
h3 { font-size: var(--fs-sm); margin: var(--space-3) 0 0; }
.muted { color: var(--text-muted); font-size: var(--fs-xs); }
.issue, [role='alert'] { color: var(--danger); overflow-wrap: anywhere; font-size: var(--fs-xs); }
@media (max-width: 680px) { .repository-drawer { width: 100%; } .drawer-context, .repository-drawer .drawer-body { padding: var(--space-7); } .drawer-tabs { padding-inline: var(--space-7); } }
</style>
