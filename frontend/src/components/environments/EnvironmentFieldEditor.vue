<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { editFieldMode, editFieldValue, fieldRows } from '../../projectEnvironmentUi.js'
import EnvironmentFieldObservation from './EnvironmentFieldObservation.vue'

const { t } = useI18n()

const props = defineProps({
  modelValue: { type: Object, default: () => ({}) },
  inheritedFields: { type: Object, default: () => ({}) },
  currentFields: { type: Object, default: null },
})
const emit = defineEmits(['update:modelValue'])
const rows = computed(() => fieldRows(props.modelValue))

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
  <div class="field-editor">
    <div v-for="row in rows" :key="row.key" class="field-row" :class="{ 'with-current': currentFields }">
      <label :for="`mode-${row.key}`" class="field-key">{{ row.key }}</label>
      <select :id="`mode-${row.key}`" :aria-label="t('environments.fields.managementMode', { field: row.key })" :value="row.intent.mode" @change="setMode(row.key, $event.target.value)">
        <option value="inherit">{{ t(props.inheritedFields[row.key] ? 'environments.fields.inherit' : 'environments.fields.notManaged') }}</option>
        <option value="set">{{ t('environments.fields.set') }}</option>
        <option value="clear">{{ t('environments.fields.clear') }}</option>
      </select>

      <div v-if="row.intent.mode === 'inherit' && inheritedFields[row.key]" class="inherited-value">
        <code>{{ inheritedFields[row.key].intent.mode === 'clear' ? t('environments.fields.clear') : inheritedFields[row.key].intent.value }}</code>
        <small>{{ inheritedFields[row.key].source.kind === 'preset' ? t('environments.fields.inheritedFromPreset', { name: inheritedFields[row.key].source.name }) : t('environments.fields.inheritedFromDefaults') }}</small>
      </div>
      <input v-else-if="row.intent.mode === 'inherit' && currentFields" class="field-value" :readonly="true" :aria-label="t('environments.fields.valueLabel', { field: row.key })" :value="currentFields[row.key]?.status === 'set' ? currentFields[row.key].value : ''" :placeholder="t(currentFields[row.key]?.status === 'unset' ? 'environments.rules.nativeUnset' : 'environments.rules.nativeUnknown')">
      <label v-else-if="row.intent.mode === 'set' && (row.key === 'commit.gpgSign' || row.key === 'tag.gpgSign')" class="boolean-control">
        <input type="checkbox" :aria-label="t('environments.fields.valueLabel', { field: row.key })" :checked="row.intent.value === 'true'" @change="setValue(row.key, $event.target.checked ? 'true' : 'false')">
        <span>{{ row.intent.value === 'true' ? t('environments.fields.enabled') : t('environments.fields.disabled') }}</span>
      </label>
      <select v-else-if="row.intent.mode === 'set' && row.key === 'gpg.format'" :aria-label="t('environments.fields.valueLabel', { field: row.key })" :value="row.intent.value" @change="setValue(row.key, $event.target.value)">
        <option value="">{{ t('environments.fields.selectFormat') }}</option>
        <option value="openpgp">{{ t('environments.fields.formats.openpgp') }}</option>
        <option value="ssh">{{ t('environments.fields.formats.ssh') }}</option>
        <option value="x509">{{ t('environments.fields.formats.x509') }}</option>
      </select>
      <input
        v-else
        class="field-value"
        :aria-label="t('environments.fields.valueLabel', { field: row.key })"
        :disabled="row.intent.mode !== 'set'"
        :value="row.intent.value"
        :placeholder="row.intent.mode === 'set' ? t('environments.fields.value') : ''"
        @input="setValue(row.key, $event.target.value)"
      >
      <EnvironmentFieldObservation v-if="currentFields?.[row.key]" :observation="currentFields[row.key]" :show-value="row.intent.mode !== 'inherit' || Boolean(inheritedFields[row.key])" />
    </div>
  </div>
</template>

<style scoped>
.field-editor { border-top: 1px solid var(--border); }
.field-row { min-height: 44px; display: grid; grid-template-columns: minmax(150px, .8fr) 128px minmax(180px, 1.3fr); align-items: center; gap: var(--space-6); border-bottom: 1px solid var(--border); }
.field-key { min-width: 0; overflow: hidden; text-overflow: ellipsis; font-family: var(--font-mono); font-size: var(--fs-mono); color: var(--text-secondary); }
.field-row.with-current { padding-top: var(--space-4); row-gap: var(--space-3); }
.field-observation { grid-column: 1 / -1; }
select, input { width: 100%; min-width: 0; height: 30px; box-sizing: border-box; border: 1px solid var(--border-strong); border-radius: var(--radius-sm); background: var(--input-bg, var(--elevated)); color: var(--text); font: inherit; padding: 0 var(--space-4); }
input:disabled { opacity: .45; }
.boolean-control { width: fit-content; display: flex; align-items: center; gap: var(--space-4); color: var(--text-secondary); }
.boolean-control input { width: 16px; height: 16px; }
.inherited-value { min-width: 0; display: grid; gap: var(--space-1); padding-block: var(--space-3); }
.inherited-value code { overflow-wrap: anywhere; color: var(--text-secondary); font-size: var(--fs-xs); }
.inherited-value small { color: var(--text-muted); font-size: var(--fs-xs); overflow-wrap: anywhere; }
@media (max-width: 800px) { .field-row { grid-template-columns: minmax(0, 1fr) 112px; padding: var(--space-4) 0; } .field-row > :nth-child(n+3) { grid-column: 1 / -1; } }
</style>
