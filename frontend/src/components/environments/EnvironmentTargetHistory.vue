<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RotateCcw } from 'lucide-vue-next'
import AppIcon from '../ui/AppIcon.vue'
import AppButton from '../ui/AppButton.vue'
import ConfirmDialog from '../ConfirmDialog.vue'
import { mergeTargetHistory, canRollbackTarget, environmentIssueMessage, isEnvironmentStaleError } from '../../projectEnvironmentUi.js'
const props = defineProps({ targetId: { type: String, required: true }, history: { type: Array, default: () => [] }, rollback: { type: Function, required: true } })
const { t } = useI18n()
const pending = ref(null)
const busy = ref(false)
const error = ref('')
const errorMessage = computed(() => isEnvironmentStaleError(error.value) ? t('environments.pool.errors.stale') : String(error.value?.message || error.value || ''))
const localResults = ref([])
const get = (value, lower, upper) => value?.[lower] ?? value?.[upper]
const rows = computed(() => mergeTargetHistory(props.history, localResults.value).map((row) => ({
  applyId: get(row, 'applyId', 'ApplyID'), status: get(row, 'status', 'Status'),
  archive: get(row, 'archive', 'Archive'), rollbackOf: get(row, 'rollbackOf', 'RollbackOf'),
  createdAt: get(row, 'createdAt', 'CreatedAt'), rolledBack: get(row, 'rolledBack', 'RolledBack'),
  providerResults: get(row, 'providerResults', 'ProviderResults') || [],
  issues: (get(row, 'issues', 'Issues') || []).map((issue) => ({ code: get(issue, 'code', 'Code'), message: issue.message ?? issue.Message, detail: get(issue, 'detail', 'Detail') })),
})))
const statuses = { success: 'environments.status.success', unchanged: 'environments.status.unchanged', stale: 'environments.status.stale', blocked: 'environments.status.blocked', failed: 'environments.status.failed', rolled_back: 'environments.status.rolled_back' }
const statusLabel = (value) => Object.hasOwn(statuses, value) ? t(statuses[value]) : value
watch(() => props.targetId, () => { pending.value = null; localResults.value = []; error.value = '' })
async function confirmRollback() {
  if (!pending.value || busy.value) return
  const request = { targetId: props.targetId, applyId: get(pending.value, 'applyId', 'ApplyID') }
  pending.value = null
  busy.value = true; error.value = ''
  try { localResults.value = mergeTargetHistory(localResults.value, await props.rollback(request)) }
  catch (cause) { error.value = cause }
  finally { busy.value = false }
}
</script>
<template>
  <section class="target-history" :aria-label="t('environments.targets.history')">
    <h3>{{ t('environments.targets.history') }}</h3>
    <div v-if="errorMessage" role="alert">{{ errorMessage }}</div>
    <div v-if="!rows.length" class="history-empty">{{ t('environments.targets.noHistory') }}</div>
    <div v-for="row in rows" :key="row.applyId" class="history-row">
      <code :title="row.applyId">{{ row.applyId }}</code>
      <span>{{ statusLabel(row.status) }}</span>
      <AppButton v-if="canRollbackTarget(row, rows)" icon-only size="sm" :disabled="busy" :title="t('environments.targets.rollbackAction', { id: row.applyId })" :aria-label="t('environments.targets.rollbackAction', { id: row.applyId })" @click="pending = row">
        <template #icon><AppIcon :icon="RotateCcw" :size="14" /></template>
      </AppButton>
      <span v-if="row.rolledBack" class="history-detail">{{ t('environments.status.rolled_back') }}</span>
      <time>{{ row.createdAt }}</time>
      <code v-if="row.rollbackOf" :title="row.rollbackOf">{{ t('environments.targets.rollbackOf', { id: row.rollbackOf }) }}</code>
      <div v-for="(issue, index) in row.issues || []" :key="index" class="history-issue"><strong>{{ issue.code }}</strong> {{ environmentIssueMessage(issue, t) }}<pre v-if="issue.detail">{{ issue.detail }}</pre></div>
    </div>
    <ConfirmDialog :show="Boolean(pending)" :title="t('environments.targets.rollback')" :message="t('environments.targets.rollbackConfirm', { id: get(pending, 'applyId', 'ApplyID') })" :confirm-text="t('environments.targets.confirmRollback')" danger @close="pending = null" @confirm="confirmRollback" />
  </section>
</template>
<style scoped>
.target-history { min-width: 0; }
h3 { margin: 0 0 var(--space-4); font-size: var(--fs-sm); }
.history-row { min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr) auto 28px; gap: var(--space-3); padding: var(--space-4) 0; border-bottom: 1px solid var(--border); font-size: var(--fs-xs); }
code { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
time, .history-detail, .history-issue { grid-column: 1 / -1; color: var(--text-muted); overflow-wrap: anywhere; }
.history-empty { color: var(--text-muted); font-size: var(--fs-xs); }
.history-issue, [role='alert'] { color: var(--danger); }
.history-issue pre { margin: var(--space-2) 0 0; white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; }
</style>
