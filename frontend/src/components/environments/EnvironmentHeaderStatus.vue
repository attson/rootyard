<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps({ summary: { type: Object, default: () => ({ phase: 'loading' }) } })
const { t } = useI18n()
const counts = computed(() => ['settings', 'skills', 'presets', 'targets'].map((kind) => ({
  kind, text: t(`environments.header.${kind}`, { count: props.summary[kind] || 0 }),
})))
const status = computed(() => props.summary.phase === 'ready' && props.summary.changes > 0
  ? t('environments.header.pending', { count: props.summary.changes })
  : t(`environments.header.${props.summary.phase || 'loading'}`))
const fullSummary = computed(() => [...counts.value.map((item) => item.text), status.value].join(' · '))
</script>

<template>
  <div class="environment-header-status" :title="fullSummary">
    <span v-for="item in counts" :key="item.kind" class="environment-header-count" :class="`count-${item.kind}`">{{ item.text }}</span>
    <span class="environment-header-phase" :class="{ busy: ['loading', 'scanning', 'planning', 'applying'].includes(summary.phase), attention: summary.phase === 'error' || summary.changes > 0 }" role="status">{{ status }}</span>
  </div>
</template>

<style scoped>
.environment-header-status { min-width: 0; display: flex; align-items: center; gap: var(--space-6); overflow: hidden; color: var(--text-muted); font-size: var(--fs-xs); }
.environment-header-count { white-space: nowrap; }
.environment-header-phase { min-width: 0; display: flex; align-items: center; gap: var(--space-3); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: var(--text-secondary); }
.environment-header-phase::before { content: ''; width: 6px; height: 6px; flex-shrink: 0; border-radius: var(--radius-full); background: var(--success); }
.environment-header-phase.busy::before { background: var(--accent); animation: environment-status-pulse 1.2s ease-in-out infinite; }
.environment-header-phase.attention::before { background: var(--warning); }
@keyframes environment-status-pulse { 50% { opacity: .35; } }
@media (prefers-reduced-motion: reduce) { .environment-header-phase.busy::before { animation: none; } }
@media (max-width: 1050px) { .count-targets { display: none; } }
@media (max-width: 860px) { .count-presets { display: none; } }
@media (max-width: 760px) { .environment-header-count { display: none; } }
</style>
