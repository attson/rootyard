<script setup>
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
defineProps({ skill: { type: Object, required: true } })
const { t } = useI18n()
const expanded = ref(false)
</script>
<template>
  <article class="current-skill">
    <strong>{{ skill.name }}</strong>
    <p v-if="skill.description" class="skill-description" :class="{ expanded }" :title="skill.description">{{ skill.description }}</p>
    <button v-if="skill.description.length > 120" type="button" class="description-toggle" :aria-expanded="expanded" :aria-label="t(expanded ? 'environments.repositoryStatus.collapseDescriptionAction' : 'environments.repositoryStatus.expandDescriptionAction', { name: skill.name })" @click="expanded = !expanded">{{ t(expanded ? 'environments.repositoryStatus.collapseDescription' : 'environments.repositoryStatus.expandDescription') }}</button>
    <code :title="skill.path">{{ skill.path }}</code>
  </article>
</template>
<style scoped>
.current-skill { min-width: 0; display: grid; gap: var(--space-3); padding: var(--space-5) 0 var(--space-7); border-bottom: 1px solid var(--border); font-size: var(--fs-sm); }
.current-skill > * { min-width: 0; overflow-wrap: anywhere; }
.current-skill p { margin: 0; color: var(--text-secondary); font-size: var(--fs-xs); line-height: 1.5; }
.skill-description { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden; }
.skill-description.expanded { display: block; }
.description-toggle { justify-self: start; padding: 0; border: 0; background: transparent; color: var(--accent-line); font: inherit; font-size: var(--fs-xs); cursor: pointer; }
.description-toggle:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: var(--radius-sm); }
.current-skill code { color: var(--text-muted); font-size: var(--fs-xs); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
