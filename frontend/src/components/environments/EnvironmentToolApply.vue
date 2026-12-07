<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { PlanEnvironmentTool, ApplyEnvironmentToolPlan, GetEnvironmentToolHistory, RollbackEnvironmentTool } from '../../../wailsjs/go/main/App'
import AppButton from '../ui/AppButton.vue'
import { environmentTools, toolNames, redactToolContent, toolEnvironmentText } from '../../toolPresetUi.js'
import { ruleTargetViews } from '../../projectEnvironmentUi.js'
import { ClipboardSetText } from '../../../wailsjs/runtime/runtime'

const props = defineProps({ document: { type: Object, required: true }, ruleId: { type: String, default: '' }, fixedTool: { type: String, default: '' }, disabled: Boolean })
const { t } = useI18n()
const selectedTool = ref('claude')
const tool = computed({ get: () => props.fixedTool || selectedTool.value, set: (name) => { selectedTool.value = name } })
const targetId = ref('target_user')
const presetId = ref('')
const plan = ref(null)
const confirmed = ref(false)
const busy = ref(false)
const result = ref(null)
const error = ref('')
const history = ref([])
const rollbackID = ref('')
const operation = ref('apply')
const showSecrets = ref(false)
const environmentMessage = ref('')
async function copyEnvironment() {
  try { await ClipboardSetText(toolEnvironmentText(plan.value?.environment || {})); environmentMessage.value = t('environmentTools.environmentCopied') }
  catch (cause) { error.value = String(cause) }
}
const previewContent = (content) => showSecrets.value ? content : redactToolContent(content, t('environmentTools.maskedNativeContent'), (props.document.config.settingFields || []).filter(field => field.adapter === tool.value && field.sensitive).map(field => field.key))
let generation = 0
let historyGeneration = 0
const targets = computed(() => {
  const all = props.document.config.targets || []
  return props.ruleId ? ruleTargetViews(props.document, all.map((target) => ({ target })), props.ruleId).map((view) => view.target) : all.filter((target) => target.kind !== 'system')
})
const presets = computed(() => (props.document.config.presets || []).filter((preset) => preset.tools?.[tool.value]))
const ruleConfigured = computed(() => {
  if (!props.ruleId) return false
  const config = props.document.config
  const source = props.ruleId === 'defaults' ? config.defaults : config.targets?.find((target) => target.id === props.ruleId) || config.rules?.find((rule) => rule.id === props.ruleId)
  return Boolean(source?.tools?.[tool.value] || source?.mcpSources?.[tool.value] || config.presets?.find((preset) => preset.id === source?.presetId)?.tools?.[tool.value])
})
const canPreview = computed(() => !props.disabled && targets.value.some((target) => target.id === targetId.value && target.kind !== 'system') && (props.ruleId ? ruleConfigured.value : presets.value.some((preset) => preset.id === presetId.value)))
const canApply = computed(() => !props.disabled && plan.value && !plan.value.blockers?.length && plan.value.files?.length && confirmed.value && !result.value && !busy.value)
const statusText = (status) => t(`environmentTools.status.${status || 'failed'}`)
const resultStatus = computed(() => operation.value === 'rollback' && result.value?.status === 'success' ? 'rolled_back' : result.value?.status)

function invalidate() { generation++; plan.value = null; confirmed.value = false; result.value = null; rollbackID.value = ''; showSecrets.value = false; environmentMessage.value = '' }
async function loadHistory() {
  const request = ++historyGeneration
  try {
    const next = await GetEnvironmentToolHistory(targetId.value, tool.value) || []
    if (request === historyGeneration) history.value = next
  } catch (cause) { if (request === historyGeneration) error.value = String(cause) }
}
watch([tool, targetId, presetId, () => props.ruleId, () => props.disabled, () => props.document.revision], () => { invalidate(); history.value = []; error.value = ''; loadHistory() })
watch(presets, (values) => { if (!values.some((preset) => preset.id === presetId.value)) presetId.value = values[0]?.id || '' }, { immediate: true })
watch(targets, (values) => { if (!values.some((target) => target.id === targetId.value)) targetId.value = values[0]?.id || '' }, { immediate: true })

async function preview() {
  if (!canPreview.value || busy.value) return
  invalidate()
  const request = generation
  busy.value = true; error.value = ''
  try {
    const next = await PlanEnvironmentTool({ targetId: targetId.value, ...(props.ruleId ? { ruleId: props.ruleId } : { presetId: presetId.value }), tool: tool.value })
    if (request === generation) plan.value = next
  } catch (cause) { if (request === generation) error.value = String(cause) }
  finally { busy.value = false }
}
async function apply() {
  if (!canApply.value) return
  busy.value = true; error.value = ''; operation.value = 'apply'
  try { result.value = await ApplyEnvironmentToolPlan(plan.value); await loadHistory() }
  catch (cause) { invalidate(); await loadHistory(); error.value = String(cause) }
  finally { busy.value = false }
}
async function rollback(entry) {
  if (busy.value || entry.rolledBack) return
  if (rollbackID.value !== entry.id) { rollbackID.value = entry.id; return }
  busy.value = true; error.value = ''; operation.value = 'rollback'
  invalidate()
  try { result.value = await RollbackEnvironmentTool(entry.id); await loadHistory() }
  catch (cause) { error.value = String(cause) }
  finally { busy.value = false }
}
onMounted(loadHistory)
onUnmounted(() => { generation++; historyGeneration++ })
</script>

<template>
  <section class="tool-apply">
    <div class="selectors">
      <label v-if="!fixedTool">{{ t('environmentTools.tool') }}<select v-model="tool" :disabled="busy"><option v-for="name in environmentTools" :key="name" :value="name">{{ toolNames[name] }}</option></select></label>
      <label>{{ t('environmentTools.scope') }}<select v-model="targetId" :disabled="busy"><option v-for="target in targets" :key="target.id" :value="target.id">{{ target.kind === 'user' ? t('environmentTools.userScope') : target.name || target.path }}</option></select></label>
      <label v-if="!ruleId">{{ t('environmentTools.preset') }}<select v-model="presetId" :disabled="busy"><option value="" disabled>{{ t('environmentTools.choosePreset') }}</option><option v-for="preset in presets" :key="preset.id" :value="preset.id">{{ preset.name }}</option></select></label>
      <AppButton variant="secondary" :disabled="busy || !canPreview" @click="preview">{{ t('environmentTools.preview') }}</AppButton>
    </div>
    <p v-if="ruleId && disabled" class="muted">{{ t('environments.rules.saveFirst') }}</p>
    <p v-else-if="ruleId === 'target_system'" class="muted">{{ t('environmentTools.systemUnsupported') }}</p>
    <p v-else-if="ruleId && !targets.length" class="muted">{{ t('environmentTools.scanRuleFirst') }}</p>
    <div v-else-if="ruleId ? !ruleConfigured : !presets.length" class="muted">{{ t(ruleId ? 'environmentTools.configureRule' : 'environmentTools.noToolPresets') }}</div>
    <div v-if="error" class="error" role="alert">{{ error }}</div>
    <div v-if="plan" class="preview">
      <button type="button" class="secrets-toggle" @click="showSecrets = !showSecrets">{{ t(showSecrets ? 'environmentTools.hideCredentials' : 'environmentTools.showCredentials') }}</button>
      <div v-for="issue in plan.blockers" :key="`${issue.code}:${issue.message}`" class="error" role="alert">{{ issue.message }} {{ issue.detail }}</div>
      <section v-if="plan.mcpSource?.mode" class="mcp-source-preview" :aria-label="t('environmentTools.mcpSource')">
        <h3>{{ t('environmentTools.mcpSource') }}</h3>
        <div><strong>{{ t(`environmentTools.mcpSourceModes.${plan.mcpSource.mode}`) }}</strong><span>{{ t('environmentTools.mcpSourceCount', { count: plan.mcpSource.resourceIds?.length || 0 }) }}</span></div>
        <p v-if="plan.mcpSource.exact" class="danger-evidence">{{ t('environmentTools.mcpSourceExact') }}</p>
        <p v-else-if="!plan.mcpSource.managed" class="muted">{{ t('environmentTools.mcpSourceUnmanaged') }}</p>
        <p v-else class="muted">{{ t('environmentTools.mcpSourceIncremental') }}</p>
      </section>
      <section v-if="Object.keys(plan.environment || {}).length" class="environment-preview">
        <h3>{{ t('environmentTools.launchEnvironment') }}</h3><p class="muted">{{ t('environmentTools.connectionHint') }}</p>
        <label v-for="(value, key) in plan.environment" :key="key"><code>{{ key }}</code><input readonly :type="showSecrets ? 'text' : 'password'" :value="value" :aria-label="key" autocomplete="off" /></label>
        <AppButton variant="secondary" size="sm" @click="copyEnvironment">{{ t('environmentTools.copyEnvironment') }}</AppButton><p v-if="environmentMessage" role="status">{{ environmentMessage }}</p>
      </section>
      <div v-if="!plan.files?.length && !plan.blockers?.length" class="muted">{{ t('environmentTools.unchanged') }}</div>
      <article v-for="file in plan.files" :key="file.path" class="file-preview">
        <div class="file-path" :title="file.path">{{ file.path }}</div>
        <div class="file-columns">
          <details><summary>{{ t('environmentTools.before') }}</summary><pre>{{ previewContent(file.beforeContent) || t('environmentTools.emptyFile') }}</pre></details>
          <details open><summary>{{ t('environmentTools.after') }}</summary><pre>{{ previewContent(file.afterContent) }}</pre></details>
        </div>
      </article>
      <div v-if="plan.files?.length && !plan.blockers?.length && !result" class="apply-actions">
        <label class="check-row"><input v-model="confirmed" type="checkbox" :disabled="busy" />{{ t('environmentTools.confirmChanges') }}</label>
        <AppButton variant="primary" :disabled="!canApply" @click="apply">{{ t('environmentTools.apply') }}</AppButton>
      </div>
    </div>
    <div v-if="result" class="result" role="status">
      <strong>{{ statusText(resultStatus) }}</strong>
      <div v-for="file in result.files" :key="file.path" class="file-result"><span :title="file.path">{{ file.path }}</span><span>{{ statusText(file.status) }}</span><span v-if="file.error" class="error">{{ file.error }}</span></div>
    </div>
    <div class="history-heading"><h3>{{ t('environmentTools.history') }}</h3><AppButton variant="secondary" size="sm" :disabled="busy" @click="loadHistory">{{ t('common.refresh') }}</AppButton></div>
    <div v-if="!history.length" class="muted">{{ t('environmentTools.noHistory') }}</div>
    <article v-for="entry in history" :key="entry.id" class="history-entry">
      <div><time>{{ entry.createdAt }}</time><span>{{ statusText(entry.status) }}</span><span v-if="entry.rolledBack">{{ t('environmentTools.status.rolled_back') }}</span></div>
      <span v-for="file in entry.files" :key="file.path" class="history-path" :title="file.path">{{ file.path }}</span>
      <AppButton v-if="!entry.rolledBack" variant="secondary" size="sm" :disabled="busy" @click="rollback(entry)">{{ t(rollbackID === entry.id ? 'environmentTools.confirmRollback' : 'environmentTools.rollback') }}</AppButton>
    </article>
  </section>
</template>

<style scoped>
.tool-apply { display: flex; flex-direction: column; gap: var(--space-7); min-width: 0; min-height: 0; overflow: auto; padding: var(--space-6); }
.tool-apply > * { flex-shrink: 0; }
.secrets-toggle { align-self: flex-end; border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--elevated); color: var(--text-secondary); padding: var(--space-3) var(--space-5); font: inherit; font-size: var(--fs-xs); cursor: pointer; }
.environment-preview { display: flex; flex-direction: column; gap: var(--space-4); min-width: 0; }
.environment-preview label { min-width: 0; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-4); font-size: var(--fs-xs); }
.environment-preview input { flex: 1; box-sizing: border-box; min-width: 100px; padding: var(--space-3); border: 1px solid var(--border); border-radius: var(--radius-md); color: var(--text); background: var(--bg); font: inherit; }
.selectors { display: flex; flex-wrap: wrap; gap: var(--space-5); align-items: flex-end; }
.selectors label { flex: 1; min-width: 140px; display: flex; flex-direction: column; gap: var(--space-3); color: var(--text-secondary); font-size: var(--fs-sm); }
select { box-sizing: border-box; width: 100%; min-width: 0; max-width: 100%; height: 32px; border: 1px solid var(--border-strong); border-radius: var(--radius-md); padding: 0 var(--space-4); background: var(--bg); color: var(--text); font: inherit; }
.preview, .result { display: flex; flex-direction: column; gap: var(--space-5); }
.mcp-source-preview { display: grid; gap: var(--space-3); padding: var(--space-5); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); }
.mcp-source-preview > div { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-4); color: var(--text-secondary); font-size: var(--fs-sm); }
.mcp-source-preview p { margin: 0; }
.danger-evidence { color: var(--danger); font-size: var(--fs-sm); }
.file-preview { min-width: 0; border: 1px solid var(--border); border-radius: var(--radius-md); overflow: hidden; }
.file-path { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding: var(--space-5); background: var(--elevated); font: var(--fs-xs) var(--font-mono); }
.file-columns { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
details { min-width: 0; }
summary { padding: var(--space-5); cursor: pointer; color: var(--text-secondary); font-size: var(--fs-sm); }
pre { margin: 0; padding: var(--space-5); max-height: 320px; overflow: auto; font: var(--fs-xs)/1.5 var(--font-mono); color: var(--text); background: var(--bg); }
.apply-actions { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-5); }
.check-row { display: flex; align-items: center; gap: var(--space-3); font-size: var(--fs-sm); }
.history-heading { display: flex; align-items: center; justify-content: space-between; }
h3 { margin: 0; font-size: var(--fs-base); font-weight: var(--fw-semibold); }
.history-entry { display: flex; flex-direction: column; align-items: flex-start; gap: var(--space-4); padding: var(--space-6); border: 1px solid var(--border); border-radius: var(--radius-md); min-width: 0; }
.history-entry > div { display: flex; flex-wrap: wrap; gap: var(--space-5); color: var(--text-secondary); font-size: var(--fs-sm); }
.history-path, .file-result > span:first-child { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: var(--fs-xs) var(--font-mono); }
.file-result { display: flex; flex-wrap: wrap; gap: var(--space-4); font-size: var(--fs-sm); }
.error { color: var(--danger); overflow-wrap: anywhere; font-size: var(--fs-sm); }
.muted { color: var(--text-muted); font-size: var(--fs-sm); }
@media (max-width: 680px) { .file-columns { grid-template-columns: minmax(0, 1fr); } .selectors label { min-width: 100%; } }
</style>
