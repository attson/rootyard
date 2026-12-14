<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import { normalizeRuleOperationPreview, normalizeRuleScope, ruleOperationPreviewSummary } from '../../projectEnvironmentUi.js'

const props = defineProps({
  scope: { type: Object, default: null },
  revision: { type: String, required: true },
  inspect: { type: Function, required: true },
  preview: { type: Function, required: true },
  prepareReclaim: { type: Function, default: null },
  applyReclaim: { type: Function, default: null },
  preparePublish: { type: Function, default: null },
  applyPublish: { type: Function, default: null },
  loadHistory: { type: Function, default: null },
  restoreReclaim: { type: Function, default: null },
  dirty: Boolean,
  busy: Boolean,
})
const emit = defineEmits(['changed'])
const { t } = useI18n()
const pending = ref('')
const error = ref('')
const inspection = ref(null)
const previewPlan = ref(null)
const reclaimPlan = ref(null)
const publishPlan = ref(null)
const operationResult = ref(null)
const history = ref([])
const confirmApply = ref(false)
const selectedTargetIds = ref([])
const normalizedScope = computed(() => normalizeRuleScope(props.scope || {}))
const summary = computed(() => previewPlan.value ? ruleOperationPreviewSummary(previewPlan.value) : null)
const inspectionSummary = computed(() => {
  const targets = inspection.value?.targets || inspection.value?.Targets || []
  return {
    targets: targets.length,
    settings: targets.reduce((sum, item) => sum + (item.settings || item.Settings || []).length, 0),
    skills: targets.reduce((sum, item) => sum + Number(item.skillCount ?? item.SkillCount ?? (item.skills || item.Skills || []).length), 0),
  }
})

watch(() => [normalizedScope.value.id, props.revision], () => {
  inspection.value = null
  previewPlan.value = null
  error.value = ''
  reclaimPlan.value = null
  publishPlan.value = null
  operationResult.value = null
  confirmApply.value = false
  selectedTargetIds.value = normalizedScope.value.targets.map((target) => target.id)
  void refreshHistory()
}, { immediate: true })

watch(selectedTargetIds, () => {
  previewPlan.value = null
  reclaimPlan.value = null
  publishPlan.value = null
  confirmApply.value = false
}, { deep: true })

watch(() => props.dirty, (dirty) => {
  if (!dirty) return
  previewPlan.value = null
  reclaimPlan.value = null
  publishPlan.value = null
  confirmApply.value = false
})

async function refreshHistory() {
  if (!props.loadHistory || !normalizedScope.value.id) { history.value = []; return }
  try { history.value = await props.loadHistory(normalizedScope.value.id) || [] } catch { history.value = [] }
}

async function inspectCurrent() {
  pending.value = 'inspect'; error.value = ''; previewPlan.value = null
  try {
    inspection.value = await props.inspect(operationRequest('inspect'))
  } catch (cause) { error.value = String(cause?.message || cause) }
  finally { pending.value = '' }
}

async function previewOperation(operation) {
  pending.value = operation; error.value = ''; inspection.value = null; confirmApply.value = false
  if (operation === 'reclaim') publishPlan.value = null
  else reclaimPlan.value = null
  try {
    if (operation === 'reclaim' && props.prepareReclaim) {
      reclaimPlan.value = await props.prepareReclaim(operationRequest(operation))
      previewPlan.value = normalizeRuleOperationPreview(reclaimPlan.value?.preview || reclaimPlan.value?.Preview || {})
    } else if (operation === 'publish' && props.preparePublish) {
      publishPlan.value = await props.preparePublish(operationRequest(operation))
      previewPlan.value = normalizeRuleOperationPreview(publishPlan.value?.preview || publishPlan.value?.Preview || {})
    } else previewPlan.value = normalizeRuleOperationPreview(await props.preview(operationRequest(operation)))
  } catch (cause) { error.value = String(cause?.message || cause) }
  finally { pending.value = '' }
}

function operationRequest(operation) {
  const request = { ruleId: normalizedScope.value.id, revision: props.revision }
  if (operation !== 'inspect') request.operation = operation
  if (normalizedScope.value.targets.length) request.targetIds = [...selectedTargetIds.value]
  return request
}

async function executeReclaim() {
  if (!confirmApply.value) { confirmApply.value = true; return }
  const authorizationId = reclaimPlan.value?.authorizationId || reclaimPlan.value?.AuthorizationID || ''
  const fingerprint = reclaimPlan.value?.fingerprint || reclaimPlan.value?.Fingerprint || ''
  if (!authorizationId || !fingerprint || !props.applyReclaim) return
  pending.value = 'apply'; error.value = ''
  try {
    operationResult.value = await props.applyReclaim({ authorizationId, fingerprint })
    reclaimPlan.value = null; confirmApply.value = false
    await refreshHistory()
    emit('changed', operationResult.value)
  } catch (cause) { error.value = String(cause?.message || cause) }
  finally { pending.value = '' }
}

async function executePublish() {
  if (!confirmApply.value) { confirmApply.value = true; return }
  const authorizationId = publishPlan.value?.authorizationId || publishPlan.value?.AuthorizationID || ''
  const fingerprint = publishPlan.value?.fingerprint || publishPlan.value?.Fingerprint || ''
  if (!authorizationId || !fingerprint || !props.applyPublish) return
  pending.value = 'apply'; error.value = ''
  try {
    operationResult.value = await props.applyPublish({ authorizationId, fingerprint })
    publishPlan.value = null; confirmApply.value = false
    await refreshHistory()
    emit('changed', operationResult.value)
  } catch (cause) { error.value = String(cause?.message || cause) }
  finally { pending.value = '' }
}

async function restore(entry) {
  const id = entry.id || entry.ID
  if (!id || !props.restoreReclaim) return
  pending.value = `restore:${id}`; error.value = ''
  try { operationResult.value = await props.restoreReclaim(id); await refreshHistory(); emit('changed', operationResult.value) }
  catch (cause) { error.value = String(cause?.message || cause) }
  finally { pending.value = '' }
}
</script>

<template>
  <section v-if="scope" class="rule-lifecycle" :aria-label="t('environments.rules.lifecycle')">
    <div class="lifecycle-heading">
      <div>
        <h3>{{ t('environments.rules.lifecycle') }}</h3>
        <p>{{ t('environments.rules.lifecycleHint') }}</p>
      </div>
      <span v-if="normalizedScope.authorizationRequired" class="authorization">{{ t('environments.rules.authorizationRequired') }}</span>
    </div>
    <div class="capability-grid">
      <div v-for="capability in normalizedScope.capabilities" :key="capability.resourceKind" class="capability">
        <strong>{{ t(`environments.rules.resources.${capability.resourceKind}`) }}</strong>
        <span>{{ capability.inspect ? t('environments.rules.inspectAvailable') : t('environments.rules.unsupported') }}</span>
        <span>{{ capability.reclaim ? t('environments.rules.reclaimAvailable') : t('environments.rules.unsupported') }}</span>
        <span>{{ capability.publish ? t('environments.rules.publishAvailable') : t('environments.rules.unsupported') }}</span>
        <small v-if="capability.reason">{{ capability.reason }}</small>
      </div>
    </div>
    <fieldset v-if="normalizedScope.targets.length > 1" class="target-selection"><legend>{{ t('environments.rules.selectTargets') }}</legend><label v-for="target in normalizedScope.targets" :key="target.id"><input v-model="selectedTargetIds" type="checkbox" :value="target.id"> <code>{{ target.path }}</code></label></fieldset>
    <div class="lifecycle-actions">
      <AppButton variant="secondary" size="sm" :disabled="busy || Boolean(pending)" @click="inspectCurrent">{{ pending === 'inspect' ? t('environments.rules.preparing') : t('environments.rules.inspectCurrent') }}</AppButton>
      <AppButton variant="secondary" size="sm" :disabled="dirty || busy || Boolean(pending)" @click="previewOperation('reclaim')">{{ pending === 'reclaim' ? t('environments.rules.preparing') : t('environments.rules.previewReclaim') }}</AppButton>
      <AppButton variant="secondary" size="sm" :disabled="dirty || busy || Boolean(pending)" @click="previewOperation('publish')">{{ pending === 'publish' ? t('environments.rules.preparing') : t('environments.rules.previewPublish') }}</AppButton>
    </div>
    <p v-if="dirty" class="lifecycle-note">{{ t('environments.rules.saveBeforeLifecycle') }}</p>
    <p v-if="error" class="lifecycle-error" role="alert">{{ error }}</p>
    <div v-if="inspection" class="lifecycle-result" role="status">
      <strong>{{ t('environments.rules.inspectResult') }}</strong>
      <span>{{ t('environments.rules.lifecycleSummary', { targets: inspectionSummary.targets, resources: inspectionSummary.settings + inspectionSummary.skills, changes: 0 }) }}</span>
    </div>
    <div v-else-if="previewPlan" class="lifecycle-result" role="status">
      <strong>{{ t(previewPlan.operation === 'reclaim' ? 'environments.rules.reclaimPreviewResult' : 'environments.rules.publishPreviewResult') }}</strong>
      <span>{{ t('environments.rules.lifecycleSummary', summary) }}</span>
      <span v-if="summary.blockers">{{ t('environments.rules.lifecycleBlockers', { count: summary.blockers }) }}</span>
      <span v-if="summary.authorizationRequired">{{ t('environments.rules.authorizationRequired') }}</span>
      <small v-if="previewPlan.operation === 'reclaim' && !(reclaimPlan?.authorizationId || reclaimPlan?.AuthorizationID) || previewPlan.operation === 'publish' && !(publishPlan?.authorizationId || publishPlan?.AuthorizationID)">{{ t('environments.rules.previewOnly') }}</small>
      <AppButton v-if="previewPlan.operation === 'reclaim' && (reclaimPlan?.authorizationId || reclaimPlan?.AuthorizationID)" variant="danger" size="sm" :disabled="dirty || busy || Boolean(pending)" @click="executeReclaim">{{ t(confirmApply ? 'environments.rules.confirmReclaim' : pending === 'apply' ? 'environments.rules.reclaiming' : 'environments.rules.executeReclaim') }}</AppButton>
      <AppButton v-if="previewPlan.operation === 'publish' && (publishPlan?.authorizationId || publishPlan?.AuthorizationID)" variant="primary" size="sm" :disabled="dirty || busy || Boolean(pending)" @click="executePublish">{{ t(confirmApply ? 'environments.rules.confirmPublish' : pending === 'apply' ? 'environments.rules.publishing' : 'environments.rules.executePublish') }}</AppButton>
    </div>
    <p v-if="operationResult" class="lifecycle-result" role="status">{{ t('environments.rules.operationStatus', { status: operationResult.status || operationResult.Status }) }}</p>
    <details v-if="history.length" class="lifecycle-history"><summary>{{ t('environments.rules.operationHistory') }}</summary><div v-for="entry in history" :key="entry.id || entry.ID" class="history-row"><span>{{ entry.createdAt || entry.CreatedAt }} · {{ entry.status || entry.Status }}</span><AppButton v-if="['success', 'recovery_required'].includes(entry.status || entry.Status)" variant="secondary" size="sm" :disabled="Boolean(pending)" @click="restore(entry)">{{ t('environments.rules.restoreConfiguration') }}</AppButton></div></details>
  </section>
</template>

<style scoped>
.rule-lifecycle { display: grid; gap: var(--space-5); margin: var(--space-7) 0; padding: var(--space-6); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); }
.lifecycle-heading { display: flex; justify-content: space-between; gap: var(--space-5); align-items: flex-start; }
.lifecycle-heading h3 { margin: 0; font-size: var(--fs-md); }
.lifecycle-heading p, .lifecycle-note { margin: var(--space-2) 0 0; color: var(--text-muted); font-size: var(--fs-xs); }
.authorization { color: var(--warning); font-size: var(--fs-xs); }
.capability-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-4); }
.capability { display: grid; gap: var(--space-2); min-width: 0; padding: var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-sm); font-size: var(--fs-xs); color: var(--text-muted); }
.capability strong { color: var(--text-secondary); }
.capability small { overflow-wrap: anywhere; color: var(--warning); }
.lifecycle-actions { display: flex; flex-wrap: wrap; gap: var(--space-4); }
.target-selection { display: grid; gap: var(--space-2); margin: 0; border: 0; padding: 0; color: var(--text-muted); font-size: var(--fs-xs); }
.target-selection label { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lifecycle-error { margin: 0; color: var(--danger); font-size: var(--fs-xs); overflow-wrap: anywhere; }
.lifecycle-result { display: flex; flex-wrap: wrap; gap: var(--space-4); padding: var(--space-4); background: var(--elevated); color: var(--text-secondary); font-size: var(--fs-xs); }
.lifecycle-result small { flex-basis: 100%; color: var(--text-muted); }
.lifecycle-history summary { cursor: pointer; color: var(--text-secondary); font-size: var(--fs-xs); }
.history-row { display: flex; justify-content: space-between; align-items: center; gap: var(--space-4); padding: var(--space-3) 0; color: var(--text-muted); font-size: var(--fs-xs); }
@media (max-width: 760px) { .capability-grid { grid-template-columns: 1fr; } }
</style>
