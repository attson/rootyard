<script setup>
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatTokenCount, tokenEstimateDiagnostics } from '../../tokenEstimateUi.js'
const props = defineProps({ skill: { type: Object, required: true }, showTokens: Boolean, tokenEstimate: {type:Object,default:null}, tokenLoading:Boolean })
const { t, n, locale } = useI18n()
const tokenHint = () => [t('tokenEstimates.entryHint'), t('tokenEstimates.nativeHint'), props.tokenEstimate && t('tokenEstimates.exact', {count:n(props.tokenEstimate.entryTokens)}), props.tokenEstimate && t('tokenEstimates.files',{text:props.tokenEstimate.textFiles,skipped:props.tokenEstimate.skippedFiles}), props.tokenEstimate && !props.tokenEstimate.complete && t('tokenEstimates.incomplete'), tokenEstimateDiagnostics(props.tokenEstimate).error, ...tokenEstimateDiagnostics(props.tokenEstimate).warnings].filter(Boolean).join('\n')
const expanded = ref(false)
</script>
<template>
  <article class="current-skill">
    <header class="observed-skill-heading"><strong>{{ skill.name }}</strong><span v-if="showTokens" class="skill-token-count" tabindex="0" :title="tokenHint()" :aria-label="tokenHint()">{{ t('tokenEstimates.shortTitle') }} {{ tokenLoading ? t('tokenEstimates.pending') : tokenEstimate ? `≈ ${formatTokenCount(tokenEstimate.entryTokens, locale)}${tokenEstimate.complete ? '' : ' *'}` : '—' }}</span></header>
    <p v-if="skill.description" class="skill-description" :class="{ expanded }" :title="skill.description">{{ skill.description }}</p>
    <button v-if="skill.description.length > 120" type="button" class="description-toggle" :aria-expanded="expanded" :aria-label="t(expanded ? 'environments.repositoryStatus.collapseDescriptionAction' : 'environments.repositoryStatus.expandDescriptionAction', { name: skill.name })" @click="expanded = !expanded">{{ t(expanded ? 'environments.repositoryStatus.collapseDescription' : 'environments.repositoryStatus.expandDescription') }}</button>
    <code :title="skill.path">{{ skill.path }}</code>
  </article>
</template>
<style scoped>
.observed-skill-heading { display: flex; align-items: baseline; justify-content: space-between; gap: var(--space-5); min-width: 0; }
.observed-skill-heading strong { min-width: 0; overflow-wrap: anywhere; }
.skill-token-count { flex-shrink: 0; color: var(--text-muted); font-size: var(--fs-xs); }
.skill-token-count:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.current-skill { min-width: 0; display: grid; gap: var(--space-3); padding: var(--space-5) 0 var(--space-7); border-bottom: 1px solid var(--border); font-size: var(--fs-sm); }
.current-skill > * { min-width: 0; overflow-wrap: anywhere; }
.current-skill p { margin: 0; color: var(--text-secondary); font-size: var(--fs-xs); line-height: 1.5; }
.skill-description { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden; }
.skill-description.expanded { display: block; }
.description-toggle { justify-self: start; padding: 0; border: 0; background: transparent; color: var(--accent-line); font: inherit; font-size: var(--fs-xs); cursor: pointer; }
.description-toggle:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: var(--radius-sm); }
.current-skill code { color: var(--text-muted); font-size: var(--fs-xs); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
