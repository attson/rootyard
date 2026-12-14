<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'

const props = defineProps({
  revision: { type: String, required: true },
  prepare: { type: Function, required: true },
  apply: { type: Function, required: true },
  loadHistory: { type: Function, required: true },
  recover: { type: Function, required: true },
  busy: Boolean,
})
const emit = defineEmits(['changed'])
const { t } = useI18n()
const pending = ref('')
const error = ref('')
const plan = ref(null)
const result = ref(null)
const history = ref([])
const confirmApply = ref(false)
const blockers = computed(() => plan.value?.blockers || plan.value?.Blockers || [])
const authorizationID = computed(() => plan.value?.authorizationId || plan.value?.AuthorizationID || '')
const fingerprint = computed(() => plan.value?.fingerprint || plan.value?.Fingerprint || '')
const phase = computed(() => result.value?.phase || result.value?.Phase || '')
const status = computed(() => result.value?.status || result.value?.Status || '')

watch(() => props.revision, () => {
  plan.value = null
  confirmApply.value = false
})

onMounted(refreshHistory)

async function refreshHistory() {
  try { history.value = await props.loadHistory() || [] } catch { history.value = [] }
}

async function prepareOperation() {
  pending.value = 'prepare'; error.value = ''; result.value = null; confirmApply.value = false
  try { plan.value = await props.prepare({ revision: props.revision }) }
  catch (cause) { error.value = String(cause?.message || cause) }
  finally { pending.value = '' }
}

async function executeOperation() {
  if (!confirmApply.value) { confirmApply.value = true; return }
  if (!authorizationID.value || !fingerprint.value) return
  pending.value = 'apply'; error.value = ''
  try {
    result.value = await props.apply({ authorizationId: authorizationID.value, fingerprint: fingerprint.value })
    plan.value = null; confirmApply.value = false
    await refreshHistory()
    emit('changed', result.value)
  } catch (cause) { error.value = String(cause?.message || cause) }
  finally { pending.value = '' }
}

async function recoverOperation(entry) {
  const id = entry.id || entry.ID
  if (!id) return
  pending.value = `recover:${id}`; error.value = ''
  try {
    result.value = await props.recover(id)
    await refreshHistory()
    emit('changed', result.value)
  } catch (cause) { error.value = String(cause?.message || cause) }
  finally { pending.value = '' }
}
</script>

<template>
  <section class="global-redistribution" :aria-label="t('environments.rules.globalRedistribution')">
    <div class="global-copy">
      <strong>{{ t('environments.rules.globalRedistribution') }}</strong>
      <span>{{ t('environments.rules.globalRedistributionHint') }}</span>
    </div>
    <div class="global-actions">
      <AppButton variant="secondary" size="sm" :disabled="busy || Boolean(pending)" @click="prepareOperation">
        {{ pending === 'prepare' ? t('environments.rules.preparing') : t('environments.rules.previewGlobalRedistribution') }}
      </AppButton>
      <AppButton v-if="authorizationID" variant="danger" size="sm" :disabled="busy || Boolean(pending)" @click="executeOperation">
        {{ t(confirmApply ? 'environments.rules.confirmGlobalRedistribution' : pending === 'apply' ? 'environments.rules.redistributing' : 'environments.rules.executeGlobalRedistribution') }}
      </AppButton>
    </div>
    <p v-if="error" class="global-error" role="alert">{{ error }}</p>
    <div v-if="plan" class="global-summary" role="status">
      <span>{{ t('environments.rules.globalRedistributionSummary', {
        rules: plan.ruleCount ?? plan.RuleCount ?? 0,
        targets: (plan.targetIds || plan.TargetIDs || []).length,
        reclaim: plan.reclaimChanges ?? plan.ReclaimChanges ?? 0,
        publish: plan.publishChanges ?? plan.PublishChanges ?? 0,
      }) }}</span>
      <span v-if="blockers.length">{{ t('environments.rules.lifecycleBlockers', { count: blockers.length }) }}</span>
      <small v-for="(blocker, index) in blockers" :key="index">{{ blocker.message || blocker.Message }}</small>
    </div>
    <div v-if="result" class="global-summary" role="status">
      <span>{{ t('environments.rules.globalRedistributionState', { phase, status }) }}</span>
    </div>
    <details v-if="history.length" class="global-history">
      <summary>{{ t('environments.rules.globalRedistributionHistory') }}</summary>
      <div v-for="entry in history" :key="entry.id || entry.ID" class="history-row">
        <span>{{ entry.createdAt || entry.CreatedAt }} · {{ entry.phase || entry.Phase }} · {{ entry.status || entry.Status }}</span>
        <AppButton v-if="['pending', 'success', 'recovery_required'].includes(entry.status || entry.Status)" variant="secondary" size="sm" :disabled="Boolean(pending)" @click="recoverOperation(entry)">{{ t('environments.rules.restoreConfiguration') }}</AppButton>
      </div>
    </details>
  </section>
</template>

<style scoped>
.global-redistribution { flex: 0 0 auto; display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--space-4) var(--space-6); align-items: center; margin: var(--space-5) var(--space-6) 0; padding: var(--space-5) var(--space-6); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); }
.global-copy { display: grid; gap: var(--space-2); min-width: 0; }
.global-copy strong { font-size: var(--fs-sm); }
.global-copy span, .global-summary, .global-history { color: var(--text-muted); font-size: var(--fs-xs); }
.global-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-3); }
.global-error, .global-summary, .global-history { grid-column: 1 / -1; margin: 0; }
.global-error { color: var(--danger); font-size: var(--fs-xs); overflow-wrap: anywhere; }
.global-summary { display: flex; flex-wrap: wrap; gap: var(--space-3); padding: var(--space-3) var(--space-4); background: var(--elevated); }
.global-summary small { flex-basis: 100%; color: var(--danger); }
.global-history summary { cursor: pointer; }
.history-row { display: flex; justify-content: space-between; align-items: center; gap: var(--space-4); padding-top: var(--space-3); }
@media (max-width: 760px) { .global-redistribution { grid-template-columns: 1fr; } .global-actions { justify-content: flex-start; } }
</style>
