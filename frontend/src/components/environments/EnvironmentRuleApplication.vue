<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileDiff } from 'lucide-vue-next'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import EnvironmentTargetHistory from './EnvironmentTargetHistory.vue'
import { ruleTargetViews, ruleApplicationHistory, isEnvironmentStaleError } from '../../projectEnvironmentUi.js'

const props = defineProps({
  ruleId: { type: String, required: true }, document: { type: Object, required: true }, state: { type: Object, required: true },
  targets: { type: Array, default: () => [] }, dirty: Boolean, busy: Boolean,
  preview: { type: Function, required: true }, rollback: { type: Function, required: true },
})
const { t } = useI18n()
const emit = defineEmits(['selection-change'])
const tab = ref('destinations'), selected = ref(new Set()), error = ref('')
const rows = computed(() => ruleTargetViews(props.document, props.targets, props.ruleId))
const native = computed(() => ['target_user', 'target_system'].includes(props.ruleId))
const scopeLabel = computed(() => t(props.ruleId === 'target_system' ? 'environments.rules.allUsers' : 'environments.rules.currentUser'))
const previewTargetIds = computed(() => native.value ? rows.value.map(row => row.target.id) : [...selected.value])
const previewDisabled = computed(() => props.dirty || props.busy || (native.value || rows.value.length > 0) && !previewTargetIds.value.length)
const batches = computed(() => ruleApplicationHistory(props.state, props.ruleId))
const history = computed(() => props.state.targetHistory || props.state.TargetHistory || {})
let known = new Set()
watch(() => rows.value.map((row) => row.target.id).join(','), () => {
  const next = new Set(rows.value.filter((row) => !known.has(row.target.id) || selected.value.has(row.target.id)).map((row) => row.target.id))
  known = new Set(rows.value.map((row) => row.target.id)); selected.value = next
}, { immediate: true })
const errorMessage = computed(() => isEnvironmentStaleError(error.value) ? t('environments.pool.errors.stale') : String(error.value?.message || error.value || ''))
function toggle(id, checked) { const next = new Set(selected.value); if (checked) next.add(id); else next.delete(id); selected.value = next; emit('selection-change') }
async function preview() {
  if (previewDisabled.value) return
  error.value = ''
  try { await props.preview({ ruleId: props.ruleId, ...(rows.value.length ? { targetIds: previewTargetIds.value } : {}) }) }
  catch (cause) { error.value = cause }
}
</script>
<template>
  <section class="rule-application" :aria-label="t('environments.rules.application')">
    <div class="application-heading">
      <div class="application-tabs" role="tablist" :aria-label="t('environments.rules.application')">
        <button type="button" role="tab" :aria-selected="tab === 'destinations'" @click="tab = 'destinations'">{{ native ? t('environments.rules.applicationScope') : t('environments.rules.destinations', { count: rows.length }) }}</button>
        <button type="button" role="tab" :aria-selected="tab === 'history'" @click="tab = 'history'">{{ t('environments.rules.applicationHistory') }}</button>
      </div>
      <span :title="dirty ? t('environments.rules.saveFirst') : t(native ? 'environments.rules.nativePreviewHint' : 'environments.rules.previewHint')">
        <AppButton size="sm" variant="primary" :disabled="previewDisabled" :aria-label="t('environments.rules.previewApply')" @click="preview">
          <template #icon><AppIcon :icon="FileDiff" :size="14" /></template>{{ t(busy ? 'environments.rules.preparing' : 'environments.rules.previewApply') }}
        </AppButton>
      </span>
    </div>
    <p v-if="dirty" class="application-muted">{{ t('environments.rules.saveFirst') }}</p>
    <p v-if="errorMessage" role="alert">{{ errorMessage }}</p>
    <template v-if="tab === 'destinations'">
      <p v-if="!rows.length" class="application-muted">{{ t(native ? 'environments.rules.scopeUnavailable' : 'environments.rules.discoverOnPreview') }}</p>
      <template v-if="native">
        <div v-for="row in rows" :key="row.target.id" class="application-native">
            <span class="native-scope">{{ scopeLabel }}<span class="application-muted">{{ t('environments.fields.git') }} / {{ t('environments.fields.codex') }} / {{ t('environments.targets.skills') }}</span></span>
            <span class="native-preset">{{ document.config.presets.find((preset) => preset.id === row.effectivePresetId)?.name || t('environments.rules.noPreset') }}</span>
        </div>
      </template>
      <label v-for="row in native ? [] : rows" :key="row.target.id" class="application-target">
        <input type="checkbox" :checked="selected.has(row.target.id)" :disabled="busy" :aria-label="t('environments.rules.selectDirectory', { path: row.target.path })" @change="toggle(row.target.id, $event.target.checked)">
        <code :title="row.target.path">{{ row.target.path }}</code>
        <span>{{ document.config.presets.find((preset) => preset.id === row.effectivePresetId)?.name || t('environments.targets.unbound') }}</span>
      </label>
    </template>
    <template v-else>
      <p v-if="!batches.length" class="application-muted">{{ t('environments.rules.noBatches') }}</p>
      <details v-for="batch in batches" :key="batch.id" class="application-batch">
        <summary><time>{{ batch.createdAt }}</time> · {{ batch.source.name || (batch.source.kind === 'default' ? t('environments.globalDefaults') : t(batch.source.id === 'target_system' ? 'environments.targets.system' : 'environments.targets.user')) }} · {{ native ? scopeLabel : t('environments.rules.destinations', { count: batch.targets.length }) }}</summary>
        <div class="batch-statuses"><span v-for="status in [...new Set(batch.targets.map((target) => target.status))]" :key="status">{{ t(`environments.status.${status}`) }} {{ batch.targets.filter((target) => target.status === status).length }}</span></div>
        <div v-for="target in batch.targets" :key="target.targetId" class="batch-target">
          <span v-if="native">{{ scopeLabel }}</span><code v-else :title="target.path">{{ target.path }}</code><span>{{ target.presetName }}</span>
          <span>{{ t(`environments.status.${target.status}`) }}</span>
          <EnvironmentTargetHistory v-if="target.history.length" :target-id="target.targetId" :history="target.history" :rollback="rollback" />
          <span v-else class="application-muted">{{ t('environments.rules.resultPending') }}</span>
        </div>
      </details>
      <details v-if="rows.some((row) => history[row.target.id]?.length)" class="application-batch">
        <summary>{{ t(native ? 'environments.rules.nativeHistory' : 'environments.rules.directoryHistory') }}</summary>
        <div v-for="row in rows.filter((row) => history[row.target.id]?.length)" :key="row.target.id" class="batch-target">
          <span v-if="native">{{ scopeLabel }}</span><code v-else>{{ row.target.path }}</code>
          <EnvironmentTargetHistory :target-id="row.target.id" :history="history[row.target.id]" :rollback="rollback" />
        </div>
      </details>
    </template>
  </section>
</template>
<style scoped>
.rule-application { min-width: 0; margin-top: var(--space-8); padding-top: var(--space-6); border-top: 1px solid var(--border); font-size: var(--fs-sm); }
.application-heading { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: var(--space-5); }
.application-tabs { display: flex; gap: var(--space-4); }
.application-tabs button { border: 0; border-bottom: 2px solid transparent; padding: var(--space-4) 0; background: transparent; color: var(--text-muted); font: inherit; cursor: pointer; }
.application-tabs button[aria-selected='true'] { border-color: var(--selection-border); color: var(--accent-strong); font-weight: var(--fw-semibold); }
.application-target { display: grid; grid-template-columns: 16px minmax(0, 1fr) auto; align-items: center; gap: var(--space-4); padding: var(--space-5) 0; border-bottom: 1px solid var(--border); }
.application-target code, .batch-target > code { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.application-muted { color: var(--text-muted); }
.application-native { padding: var(--space-5) 0; border-bottom: 1px solid var(--border); }
.native-scope { display: inline-flex; flex-wrap: wrap; gap: var(--space-4); max-width: 100%; vertical-align: middle; font-weight: var(--fw-medium); }
.native-scope .application-muted { font-weight: var(--fw-regular); }
.native-preset { display: block; margin-top: var(--space-3); color: var(--text-secondary); overflow-wrap: anywhere; }
.application-batch { margin-top: var(--space-5); padding: var(--space-4) 0; border-bottom: 1px solid var(--border); }
.application-batch summary { cursor: pointer; overflow-wrap: anywhere; }
.batch-target { min-width: 0; display: grid; gap: var(--space-4); padding: var(--space-5); }
.batch-statuses { display: flex; gap: var(--space-5); padding: var(--space-4); color: var(--text-muted); }
[role='alert'] { color: var(--danger); overflow-wrap: anywhere; }
</style>
