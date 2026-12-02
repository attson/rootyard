<script setup>
import { useI18n } from 'vue-i18n'
defineProps({ observation: { type: Object, required: true }, showValue: { type: Boolean, default: true } })
const { t } = useI18n()
</script>
<template>
  <div v-if="showValue || observation.status === 'set' && observation.scope !== 'local'" class="field-observation">
    <span v-if="showValue">{{ t('environments.diff.currentValue') }}</span>
    <template v-if="observation.status === 'set'">
      <code v-if="showValue" class="observed-value">{{ observation.value }}</code>
      <small v-if="observation.scope !== 'local'" :title="observation.origin" tabindex="0">{{ t('environments.rules.fromSystem') }}</small>
    </template>
    <span v-else>{{ t(observation.status === 'unset' ? 'environments.rules.nativeUnset' : 'environments.rules.nativeUnknown') }}</span>
  </div>
</template>
<style scoped>
.field-observation { min-width: 0; display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-3) var(--space-5); padding-bottom: var(--space-4); color: var(--text-muted); font-size: var(--fs-xs); }
.observed-value { min-width: 0; color: var(--text-secondary); overflow-wrap: anywhere; }
small { font-size: inherit; cursor: help; }
small:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: var(--radius-sm); }
</style>
