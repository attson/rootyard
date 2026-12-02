<script setup>
import { useI18n } from 'vue-i18n'
import { computed, getCurrentInstance } from 'vue'
import { TriangleAlert } from 'lucide-vue-next'
import AppIcon from '../ui/AppIcon.vue'
import EnvironmentFieldObservation from './EnvironmentFieldObservation.vue'
import {
  codexFieldRows,
  dangerousCodexCombination,
  editFieldMode,
  editFieldValue,
} from '../../projectEnvironmentUi.js'

const { t } = useI18n()

const props = defineProps({
  modelValue: { type: Object, default: () => ({}) },
  modelSuggestions: { type: Array, default: () => [] },
  effectiveFields: { type: Object, default: null },
  inheritedFields: { type: Object, default: () => ({}) },
  currentFields: { type: Object, default: null },
})
const emit = defineEmits(['update:modelValue'])
const rows = computed(() => codexFieldRows(props.modelValue))
const dangerous = computed(() => dangerousCodexCombination(props.effectiveFields || props.modelValue))
const instanceID = getCurrentInstance()?.uid || 0

function suggestions(row) {
  return row.key === 'model'
    ? props.modelSuggestions
    : row.suggestions
}

function setMode(key, mode) {
  const next = editFieldMode(props.modelValue, key, mode)
  if (mode === 'set' && !props.modelValue[key]?.value && props.inheritedFields[key]?.intent.mode === 'set') next[key].value = props.inheritedFields[key].intent.value
  else if (mode === 'set' && !props.modelValue[key]?.value && props.currentFields?.[key]?.status === 'set') next[key].value = props.currentFields[key].value
  emit('update:modelValue', next)
}

function setValue(key, value) {
  emit('update:modelValue', editFieldValue(props.modelValue, key, value))
}
</script>

<template>
  <div class="codex-field-editor">
    <div v-if="dangerous" class="dangerous-warning" role="alert">
      <AppIcon :icon="TriangleAlert" :size="15" />
      <span>{{ t('environments.fields.dangerous') }}</span>
    </div>
    <div v-for="row in rows" :key="row.key" class="codex-field-row" :class="{ 'with-current': currentFields }">
      <label :for="`codex-mode-${instanceID}-${row.key}`" class="codex-field-key" :title="t(row.descriptionKey)">
        <span>{{ t(row.labelKey) }}</span>
        <code>{{ row.key }}</code>
      </label>
      <select
        :id="`codex-mode-${instanceID}-${row.key}`"
        :aria-label="t('environments.fields.managementMode', { field: t(row.labelKey) })"
        :value="row.intent.mode"
        @change="setMode(row.key, $event.target.value)"
      >
        <option value="inherit">{{ t(inheritedFields[row.key] ? 'environments.fields.inherit' : 'environments.fields.notManaged') }}</option>
        <option value="set">{{ t('environments.fields.set') }}</option>
        <option value="clear">{{ t('environments.fields.clear') }}</option>
      </select>
      <div v-if="row.intent.mode === 'inherit' && inheritedFields[row.key]" class="inherited-value">
        <code>{{ inheritedFields[row.key].intent.mode === 'clear' ? t('environments.fields.clear') : inheritedFields[row.key].intent.value }}</code>
        <small>{{ inheritedFields[row.key].source.kind === 'preset' ? t('environments.fields.inheritedFromPreset', { name: inheritedFields[row.key].source.name }) : t('environments.fields.inheritedFromDefaults') }}</small>
      </div>
      <input v-else-if="row.intent.mode === 'inherit' && currentFields" :readonly="true" :aria-label="t('environments.fields.valueLabel', { field: t(row.labelKey) })" :value="currentFields[row.key]?.status === 'set' ? currentFields[row.key].value : ''" :placeholder="t(currentFields[row.key]?.status === 'unset' ? 'environments.rules.nativeUnset' : 'environments.rules.nativeUnknown')">
      <select
        v-else-if="row.control === 'select'"
        :aria-label="t('environments.fields.valueLabel', { field: t(row.labelKey) })"
        :disabled="row.intent.mode !== 'set'"
        :value="row.intent.value"
        @change="setValue(row.key, $event.target.value)"
      >
        <option value="">{{ t('environments.fields.selectValue') }}</option>
        <option v-for="option in row.options" :key="option.value" :value="option.value">{{ t(option.labelKey) }}</option>
      </select>
      <div v-else class="codex-value-control">
        <input
          :aria-label="t('environments.fields.valueLabel', { field: t(row.labelKey) })"
          :disabled="row.intent.mode !== 'set'"
          :value="row.intent.value"
          :list="`codex-suggestions-${instanceID}-${row.key}`"
          @input="setValue(row.key, $event.target.value)"
        >
        <datalist :id="`codex-suggestions-${instanceID}-${row.key}`">
          <option v-for="value in suggestions(row)" :key="value" :value="value" />
        </datalist>
      </div>
      <EnvironmentFieldObservation v-if="currentFields?.[row.key]" :observation="currentFields[row.key]" :show-value="row.intent.mode !== 'inherit' || Boolean(inheritedFields[row.key])" />
    </div>
  </div>
</template>

<style scoped>
.codex-field-editor { border-top: 1px solid var(--border); }
.dangerous-warning { min-height: 38px; display: flex; align-items: center; gap: var(--space-4); padding: 0 var(--space-5); border-bottom: 1px solid var(--border); border-left: 2px solid var(--warning); color: var(--text-secondary); }
.codex-field-row { min-height: 52px; display: grid; grid-template-columns: minmax(180px, .9fr) 128px minmax(180px, 1.3fr); align-items: center; gap: var(--space-6); border-bottom: 1px solid var(--border); }
.codex-field-key { min-width: 0; display: grid; gap: 2px; color: var(--text-secondary); }
.codex-field-key span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.codex-field-key code { overflow: hidden; color: var(--text-muted); font-family: var(--font-mono); font-size: var(--fs-xs); text-overflow: ellipsis; white-space: nowrap; }
select, input { width: 100%; min-width: 0; height: 30px; box-sizing: border-box; border: 1px solid var(--border-strong); border-radius: var(--radius-sm); background: var(--input-bg, var(--elevated)); color: var(--text); font: inherit; padding: 0 var(--space-4); }
select:disabled, input:disabled { opacity: .45; }
.codex-value-control { min-width: 0; }
.codex-field-row.with-current { padding-top: var(--space-4); row-gap: var(--space-3); }
.field-observation { grid-column: 1 / -1; }
.inherited-value { min-width: 0; display: grid; gap: var(--space-1); padding-block: var(--space-3); }
.inherited-value code { color: var(--text-secondary); font-size: var(--fs-xs); overflow-wrap: anywhere; }
.inherited-value small { color: var(--text-muted); font-size: var(--fs-xs); overflow-wrap: anywhere; }
@media (max-width: 800px) {
  .codex-field-row { grid-template-columns: minmax(0, 1fr) 112px; padding: var(--space-4) 0; }
  .codex-field-row > :nth-child(n+3) { grid-column: 1 / -1; }
}
</style>
