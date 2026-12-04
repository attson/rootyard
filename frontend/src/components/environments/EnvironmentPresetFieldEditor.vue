<script setup>
import { poolDisplayValue } from '../../toolPoolUi.js'
import { Plus } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'

const { t } = useI18n()

const props = defineProps({
  settingFields: { type: Array, default: undefined },
  modelValue: { type: Object, default: () => ({}) },
  adapter: { type: String, required: true },
  keys: { type: Array, required: true },
  poolItems: { type: Array, default: () => [] },
  metadata: { type: Object, default: () => ({}) },
})
const emit = defineEmits(['update:modelValue', 'create-item'])

function intentFor(key) {
  return props.modelValue?.[key] || { mode: 'inherit' }
}

function optionsFor(key) {
  return props.poolItems.filter((item) => item.adapter === props.adapter && item.field === key)
}

function setMode(key, mode) {
  const next = { ...(props.modelValue || {}) }
  if (mode === 'set') {
    const current = intentFor(key)
    next[key] = { mode: 'set', poolItemId: current.mode === 'set' ? current.poolItemId || '' : '' }
  } else {
    next[key] = { mode }
  }
  emit('update:modelValue', next)
}

function selectPoolItem(key, poolItemId) {
  emit('update:modelValue', {
    ...(props.modelValue || {}),
    [key]: { mode: 'set', poolItemId },
  })
}

function createItem(key) {
  emit('create-item', { adapter: props.adapter, field: key })
}

function labelFor(key) {
  const labelKey = props.metadata?.[key]?.labelKey
  return labelKey ? t(labelKey) : key
}
</script>

<template>
  <div class="preset-field-editor">
    <div v-for="key in keys" :key="key" class="preset-field-row">
      <label class="preset-field-key" :title="metadata?.[key]?.descriptionKey ? t(metadata[key].descriptionKey) : key">
        <span>{{ labelFor(key) }}</span>
        <code v-if="metadata?.[key]?.labelKey">{{ key }}</code>
      </label>
      <select :aria-label="t('environments.fields.managementMode', { field: labelFor(key) })" :value="intentFor(key).mode || 'inherit'" @change="setMode(key, $event.target.value)">
        <option value="inherit">{{ t('environments.fields.notManaged') }}</option>
        <option value="set">{{ t('environments.fields.set') }}</option>
        <option value="clear">{{ t('environments.fields.clear') }}</option>
      </select>
      <div class="preset-pool-control">
        <select
          :disabled="intentFor(key).mode !== 'set'"
          :aria-label="t('environments.pool.references.select', { field: labelFor(key) })"
          :value="intentFor(key).poolItemId || ''"
          @change="selectPoolItem(key, $event.target.value)"
        >
          <option value="">{{ t('environments.pool.references.selectPlaceholder') }}</option>
          <option v-for="item in optionsFor(key)" :key="item.id" :value="item.id">{{ item.name || poolDisplayValue(item, false, settingFields) }}</option>
        </select>
        <AppButton
          size="sm"
          icon-only
          :title="t('environments.pool.references.createInline', { field: labelFor(key) })"
          :aria-label="t('environments.pool.references.createInline', { field: labelFor(key) })"
          @click="createItem(key)"
        >
          <template #icon><AppIcon :icon="Plus" :size="14" /></template>
        </AppButton>
      </div>
    </div>
  </div>
</template>

<style scoped>
.preset-field-editor { border-top: 1px solid var(--border); }
.preset-field-row { min-height: 52px; display: grid; grid-template-columns: minmax(170px, .8fr) 128px minmax(220px, 1.3fr); align-items: center; gap: var(--space-6); border-bottom: 1px solid var(--border); }
.preset-field-key { min-width: 0; display: grid; gap: 2px; color: var(--text-secondary); }
.preset-field-key span, .preset-field-key code { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.preset-field-key code { color: var(--text-muted); font-family: var(--font-mono); font-size: var(--fs-xs); }
select { width: 100%; min-width: 0; height: 30px; padding: 0 var(--space-4); border: 1px solid var(--border-strong); border-radius: var(--radius-sm); background: var(--input-bg, var(--elevated)); color: var(--text); font: inherit; box-sizing: border-box; }
select:disabled { opacity: .45; }
.preset-pool-control { min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr) 28px; gap: var(--space-3); }
@media (max-width: 800px) { .preset-field-row { grid-template-columns: minmax(0, 1fr) 112px; padding: var(--space-4) 0; } .preset-pool-control { grid-column: 1 / -1; } }
</style>
