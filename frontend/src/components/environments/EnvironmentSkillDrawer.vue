<script setup>
import { onBeforeUnmount, computed, nextTick, ref, watch } from 'vue'
import { FolderOpen, X } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { activateDialogFocus } from '../../projectEnvironmentUi.js'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'

const { t } = useI18n()
const props = defineProps({
  skill: { type: Object, required: true },
  skillPackage: { type: Object, default: null },
  usage: { type: Object, default: () => ({ presets: [], targets: [] }) },
  readSkillFile: { type: Function, required: true },
  openSkillArtifact: { type: Function, required: true },
})
const emit = defineEmits(['close'])
const rawMarkdown = ref('')
const loading = ref(false)
const error = ref('')
const drawerRef = ref(null)
let generation = 0
const fileGroups = computed(() => {
  const groups = { markdown: [], scripts: [], references: [], assets: [], other: [] }
  for (const file of [...props.skill.files].sort()) {
    const kind = file === 'SKILL.md' ? 'markdown' : ['scripts', 'references', 'assets'].find((root) => file.startsWith(root + '/')) || 'other'
    groups[kind].push(file)
  }
  return Object.entries(groups).filter(([, files]) => files.length).map(([kind, files]) => ({ kind, files }))
})
watch(() => props.skill.id, async () => {
  const current = ++generation
  loading.value = true
  rawMarkdown.value = ''
  error.value = ''
  await nextTick()
  try {
    const content = await props.readSkillFile({ skillId: props.skill.id, path: 'SKILL.md' })
    if (current === generation) rawMarkdown.value = content
  } catch (cause) {
    if (current === generation) error.value = String(cause?.message || cause)
  } finally {
    if (current === generation) loading.value = false
  }
}, { immediate: true })

async function openArtifact() {
  error.value = ''
  try { await props.openSkillArtifact({ skillId: props.skill.id }) }
  catch (cause) { error.value = String(cause?.message || cause) }
}

let releaseFocus = () => {}
watch(drawerRef, (element) => { releaseFocus(); releaseFocus = activateDialogFocus(element, () => emit('close')) }, { flush: 'post' })
onBeforeUnmount(() => releaseFocus())
</script>

<template>
  <div class="skill-backdrop" @click.self="emit('close')">
    <section ref="drawerRef" class="skill-drawer" tabindex="-1" role="dialog" aria-modal="true" :aria-label="t('environments.resources.skillDetails')">
      <header>
        <h2>{{ skill.name }}</h2>
        <AppButton icon-only size="sm" :title="t('environments.resources.openArtifact')" :aria-label="t('environments.resources.openArtifact')" @click="openArtifact">
          <template #icon><AppIcon :icon="FolderOpen" :size="14" /></template>
        </AppButton>
        <AppButton icon-only size="sm" :title="t('environments.resources.closeDetails')" :aria-label="t('environments.resources.closeDetails')" @click="emit('close')">
          <template #icon><AppIcon :icon="X" :size="14" /></template>
        </AppButton>
      </header>
      <div class="skill-content">
        <p v-if="skill.description" class="skill-description">{{ skill.description }}</p>
        <dl class="skill-metadata">
          <dt>{{ t('environments.resources.hash') }}</dt><dd><code>{{ skill.contentHash }}</code></dd>
          <template v-if="skillPackage">
            <dt>{{ t('environments.resources.skillPackage') }}</dt><dd>{{ skillPackage.name }}</dd>
            <dt>{{ t('environments.resources.packageSource') }}</dt><dd><code>{{ skillPackage.source }}</code></dd>
            <dt v-if="skillPackage.version">{{ t('environments.resources.packageVersion') }}</dt><dd v-if="skillPackage.version"><code>{{ skillPackage.version }}</code></dd>
          </template>
        </dl>
        <h3>{{ t('environments.resources.inventory') }}</h3>
        <div v-for="group in fileGroups" :key="group.kind" class="skill-file-group">
          <h4>{{ t(`environments.resources.fileGroups.${group.kind}`) }}</h4>
          <ul><li v-for="file in group.files" :key="file"><code>{{ file }}</code></li></ul>
        </div>
        <h3>{{ t('environments.resources.markdown') }}</h3>
        <p v-if="loading" class="skill-muted">{{ t('environments.loading') }}</p>
        <pre v-else class="skill-markdown" tabindex="0">{{ rawMarkdown }}</pre>
        <h3>{{ t('environments.resources.presets') }}</h3>
        <ul v-if="usage.presets.length"><li v-for="preset in usage.presets" :key="preset.id">{{ preset.name || preset.id }}</li></ul>
        <p v-else class="skill-muted">{{ t('environments.resources.noPresets') }}</p>
        <h3>{{ t('environments.resources.targets') }}</h3>
        <ul v-if="usage.targets.length"><li v-for="target in usage.targets" :key="target.id"><span v-if="target.name">{{ target.name }} · </span><code>{{ target.path }}</code></li></ul>
        <p v-else class="skill-muted">{{ t('environments.resources.noTargets') }}</p>
        <p v-if="error" role="alert" class="skill-error">{{ error }}</p>
      </div>
    </section>
  </div>
</template>

<style scoped>
.skill-backdrop { position: fixed; inset: 0; z-index: 35; background: rgba(0, 0, 0, .35); display: flex; justify-content: flex-end; }
.skill-drawer { width: min(640px, 100%); height: 100%; min-width: 0; display: flex; flex-direction: column; background: var(--surface); border-left: 1px solid var(--border); outline: none; }
.skill-drawer header { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-6); border-bottom: 1px solid var(--border); }
.skill-drawer h2 { flex: 1; min-width: 0; margin: 0; font-size: var(--fs-md); overflow-wrap: anywhere; }
.skill-content { flex: 1; min-height: 0; overflow: auto; padding: var(--space-6); overflow-wrap: anywhere; font-size: var(--fs-sm); }
.skill-content h3 { margin: var(--space-7) 0 var(--space-3); font-size: var(--fs-sm); }
.skill-content h4 { margin: var(--space-4) 0 var(--space-2); color: var(--text-muted); font-size: var(--fs-xs); font-weight: 500; }
.skill-content ul { padding-left: var(--space-6); margin: 0; }
.skill-content li { padding-block: var(--space-2); }
.skill-description { margin: 0 0 var(--space-5); }
.skill-metadata { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--space-4); }
.skill-metadata dt, .skill-muted { color: var(--text-muted); }
.skill-metadata dd { margin: 0; }
.skill-markdown { white-space: pre-wrap; overflow-wrap: anywhere; margin: 0; padding: var(--space-5); background: var(--bg); border-block: 1px solid var(--border); font-size: var(--fs-xs); }
.skill-error { color: var(--danger); }
</style>
