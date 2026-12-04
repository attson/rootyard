<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import { toolNames } from '../../toolPresetUi.js'
import { tokenEstimateRows, tokenEstimateErrorKey, tokenEstimateDiagnostics, formatTokenCount } from '../../tokenEstimateUi.js'
const props = defineProps({ estimate: { type: Object, default: null }, loading: Boolean, error: { default: '' }, target: Boolean, compact: Boolean })
const emit = defineEmits(['retry'])
const { t, n, locale } = useI18n()
const rows = computed(() => tokenEstimateRows(props.estimate, props.target))
const summaryHint = computed(() => [t(props.estimate?.source === 'available' ? 'tokenEstimates.nativeHint' : 'tokenEstimates.compactHint'), props.estimate && Number.isSafeInteger(props.estimate.textFiles) && t('tokenEstimates.files', { text: props.estimate.textFiles, skipped: props.estimate.skippedFiles }), props.estimate && !props.estimate.complete && t('tokenEstimates.incomplete'), diagnostics.value.error, ...diagnostics.value.warnings].filter(Boolean).join('\n'))
const diagnostics = computed(() => tokenEstimateDiagnostics(props.estimate, props.target))
const errorMessage = computed(() => tokenEstimateErrorKey(props.error) ? t(tokenEstimateErrorKey(props.error)) : String(props.error?.message || props.error || ''))
</script>
<template>
  <section class="token-estimate" :class="{ 'is-compact': compact }" :aria-label="t('tokenEstimates.title')" :aria-busy="loading">
    <template v-if="compact">
      <span v-if="loading" class="token-muted" role="status" :title="t('tokenEstimates.loading')">{{ t('tokenEstimates.shortTitle') }} {{ t('tokenEstimates.pending') }}</span>
      <template v-else-if="errorMessage || !estimate">
        <span class="token-muted" role="status" :title="errorMessage || t('tokenEstimates.unavailable')">{{ t('tokenEstimates.shortTitle') }} · {{ t('tokenEstimates.unavailableShort') }}</span>
        <AppButton v-if="errorMessage" size="sm" @click="emit('retry')">{{ t('common.retry') }}</AppButton>
      </template>
      <template v-else>
        <dl class="token-inline" :title="summaryHint">
          <div v-for="row in rows" :key="row.key" tabindex="0" role="group" :aria-label="`${t(`tokenEstimates.compact.${row.key}`)} · ${row.count === null ? t('tokenEstimates.unavailableShort') : t('tokenEstimates.exact', { count: n(row.count) })}. ${summaryHint}`" :title="`${t(`tokenEstimates.${row.key}`)} · ${row.count === null ? t('tokenEstimates.unavailableShort') : t('tokenEstimates.exact', { count: n(row.count) })}\n${summaryHint}`">
            <dt>{{ t(`tokenEstimates.compact.${row.key}`) }}</dt><dd :aria-label="row.count === null ? undefined : t('tokenEstimates.exact', { count: n(row.count) })">{{ row.count === null ? '—' : `≈ ${formatTokenCount(row.count, locale)}` }}{{ estimate.complete ? '' : ' *' }}</dd>
          </div>
        </dl>
        <AppButton v-if="!estimate.complete" size="sm" :title="t('tokenEstimates.incomplete')" @click="emit('retry')">{{ t('common.retry') }}</AppButton>
      </template>
    </template>
    <template v-else>
    <p v-if="loading" class="token-muted" role="status">{{ t('tokenEstimates.loading') }}</p>
    <template v-else-if="errorMessage"><p class="token-error" role="alert">{{ errorMessage }}</p><AppButton size="sm" @click="emit('retry')">{{ t('common.retry') }}</AppButton></template>
    <template v-else-if="estimate">
      <p v-if="target" class="token-muted">{{ t('tokenEstimates.managedScope') }}</p>
      <p v-if="target && !estimate.managed" class="token-muted">{{ t('tokenEstimates.unmanaged') }}</p>
      <template v-else>
        <p v-if="target" class="token-muted">{{ t('tokenEstimates.skillCount', { count: estimate.skillCount }) }}</p>
        <dl class="token-rows"><template v-for="row in rows" :key="row.key"><dt>{{ t(`tokenEstimates.${row.key}`) }}</dt><dd :title="row.count === null ? undefined : t('tokenEstimates.exact', { count: n(row.count) })" :aria-label="row.count === null ? undefined : t('tokenEstimates.exact', { count: n(row.count) })">{{ row.count === null ? '—' : `≈ ${formatTokenCount(row.count, locale)}` }}</dd></template></dl>
        <p class="token-muted">{{ t('tokenEstimates.scenarios') }}</p>
        <p v-if="!estimate.complete" class="token-warning" role="status">{{ t('tokenEstimates.incomplete') }}</p>
        <p v-if="diagnostics.error" class="token-warning">{{ diagnostics.error }}</p>
        <template v-if="target && estimate.clients?.length">
          <h3>{{ t('tokenEstimates.clientConfig') }}</h3>
          <dl class="token-rows"><template v-for="client in estimate.clients" :key="client.tool"><dt>{{ toolNames[client.tool] || client.tool }}</dt><dd :title="t('tokenEstimates.exact', { count: n(client.configTokens) })" :aria-label="t('tokenEstimates.exact', { count: n(client.configTokens) })">≈ {{ formatTokenCount(client.configTokens, locale) }}</dd></template></dl>
          <p class="token-muted">{{ t('tokenEstimates.clientsHint') }}</p>
        </template>
        <p v-if="!target" class="token-muted">{{ t('tokenEstimates.files', { text: estimate.textFiles, skipped: estimate.skippedFiles }) }}</p>
      </template>
      <p v-for="(warning, index) in diagnostics.warnings" :key="index" class="token-warning">{{ warning }}</p>
      <p class="token-muted">{{ t('tokenEstimates.method', { method: estimate.method }) }}</p>
      <p v-if="target" class="token-muted">{{ t('tokenEstimates.configScope') }}</p>
      <AppButton v-if="!estimate.complete" size="sm" @click="emit('retry')">{{ t('common.retry') }}</AppButton>
    </template>
    <p v-else class="token-muted">{{ t('tokenEstimates.unavailable') }}</p>
    </template>
  </section>
</template>
<style scoped>
.is-compact { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-4); }
.token-inline { display: flex; flex-wrap: wrap; gap: var(--space-3) var(--space-6); margin: 0; }
.token-inline > div { display: flex; align-items: baseline; gap: var(--space-2); min-width: 0; }
.token-inline > div:focus-visible { outline: 2px solid var(--focus-ring); outline-offset: 2px; }
.token-inline dt, .token-inline dd { white-space: nowrap; }
.token-inline dt { color: var(--text-muted); }
.token-inline dd { color: var(--text-secondary); }
.token-estimate { min-width: 0; font-size: var(--fs-xs); }
p { margin: 0 0 var(--space-4); overflow-wrap: anywhere; line-height: 1.6; }
.token-rows { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--space-4) var(--space-6); margin: 0 0 var(--space-5); }
dt { min-width: 0; overflow-wrap: anywhere; color: var(--text-secondary); }
dd { margin: 0; font-variant-numeric: tabular-nums; }
h3 { margin: var(--space-6) 0 var(--space-4); font-size: var(--fs-xs); }
.token-muted { color: var(--text-muted); }
.token-error { color: var(--danger); }
.token-warning { color: var(--warning); }
</style>
