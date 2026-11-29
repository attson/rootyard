<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { RefreshCw, X } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import { environmentCodexKeys, environmentGitKeys, poolIdentity } from '../../projectEnvironmentUi.js'

const { t } = useI18n()

const props = defineProps({
  open: { type: Boolean, default: false },
  source: { type: Object, default: null },
  usage: { type: Object, default: () => ({ presets: [], defaults: false, rules: [], total: 0 }) },
  saving: { type: Boolean, default: false },
})
const emit = defineEmits(['save', 'close'])

const draft = reactive({ adapter: 'git', field: 'user.name', value: '', name: '', description: '' })
const selectedPresetIDs = ref(new Set())
const deleteSource = ref(false)
const fieldOptions = computed(() => draft.adapter === 'codex' ? environmentCodexKeys : environmentGitKeys)
const allPresetIDs = computed(() => (props.usage?.presets || []).map((preset) => preset.id))
const canDeleteSource = computed(() => allPresetIDs.value.every((id) => selectedPresetIDs.value.has(id)))
const valid = computed(() => Boolean(
  props.source?.id && String(draft.value).trim() && fieldOptions.value.includes(draft.field) &&
  poolIdentity(draft) !== poolIdentity(props.source) && (!deleteSource.value || canDeleteSource.value),
))

function reset() {
  const source = props.source || {}
  draft.adapter = source.adapter || 'git'
  const options = draft.adapter === 'codex' ? environmentCodexKeys : environmentGitKeys
  draft.field = options.includes(source.field) ? source.field : options[0]
  draft.value = source.value || ''
  draft.name = source.name || ''
  draft.description = source.description || ''
  selectedPresetIDs.value = new Set()
  deleteSource.value = false
}

function togglePreset(id) {
  const next = new Set(selectedPresetIDs.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selectedPresetIDs.value = next
}

function submit() {
  if (!valid.value || props.saving) return
  emit('save', {
    id: props.source.id,
    adapter: draft.adapter,
    field: draft.field,
    value: draft.value,
    name: draft.name,
    description: draft.description,
    presetIds: [...selectedPresetIDs.value],
    deleteSource: deleteSource.value,
  })
}

watch(() => [props.open, props.source], reset, { immediate: true, deep: true })
watch(() => draft.adapter, () => {
  if (!fieldOptions.value.includes(draft.field)) draft.field = fieldOptions.value[0]
})
watch(canDeleteSource, (allowed) => {
  if (!allowed) deleteSource.value = false
})
watch(deleteSource, (enabled) => {
  if (enabled && !canDeleteSource.value) deleteSource.value = false
})
</script>

<template>
  <div v-if="open" class="replace-backdrop" @click.self="emit('close')">
    <section class="replace-dialog" role="dialog" aria-modal="true" :aria-label="t('environments.pool.replace.title')">
      <header>
        <div>
          <h2>{{ t('environments.pool.replace.title') }}</h2>
          <p>{{ t('environments.pool.replace.savedOnly') }}</p>
        </div>
        <AppButton size="sm" icon-only :title="t('environments.pool.actions.close')" :aria-label="t('environments.pool.actions.close')" @click="emit('close')">
          <template #icon><AppIcon :icon="X" :size="14" /></template>
        </AppButton>
      </header>
      <div class="replace-grid">
        <label>
          <span>{{ t('environments.pool.fields.adapter') }}</span>
          <select v-model="draft.adapter"><option value="git">{{ t('environments.fields.git') }}</option><option value="codex">{{ t('environments.fields.codex') }}</option></select>
        </label>
        <label>
          <span>{{ t('environments.pool.fields.field') }}</span>
          <select v-model="draft.field"><option v-for="field in fieldOptions" :key="field" :value="field">{{ field }}</option></select>
        </label>
      </div>
      <label><span>{{ t('environments.pool.fields.value') }}</span><input v-model="draft.value"></label>
      <label><span>{{ t('environments.pool.fields.name') }}</span><input v-model="draft.name"></label>
      <label><span>{{ t('environments.pool.fields.description') }}</span><textarea v-model="draft.description" rows="2"></textarea></label>
      <fieldset>
        <legend>{{ t('environments.pool.replace.presets') }}</legend>
        <label v-for="preset in usage.presets" :key="preset.id" class="preset-choice">
          <input type="checkbox" :checked="selectedPresetIDs.has(preset.id)" @change="togglePreset(preset.id)">
          <span>{{ preset.name }}</span>
        </label>
        <p v-if="!usage.presets.length">{{ t('environments.pool.replace.noPresets') }}</p>
      </fieldset>
      <label class="delete-source">
        <input v-model="deleteSource" type="checkbox" :disabled="!canDeleteSource">
        <span>{{ t('environments.pool.replace.deleteSource') }}</span>
      </label>
      <p v-if="!canDeleteSource && usage.presets.length" class="replace-hint">{{ t('environments.pool.replace.selectAllToDelete') }}</p>
      <footer>
        <AppButton size="sm" @click="emit('close')">{{ t('common.cancel') }}</AppButton>
        <AppButton variant="primary" size="sm" :disabled="!valid || saving" @click="submit">
          <template #icon><AppIcon :icon="RefreshCw" :size="14" /></template>
          {{ t('environments.pool.actions.replace') }}
        </AppButton>
      </footer>
    </section>
  </div>
</template>

<style scoped>
.replace-backdrop { position: fixed; inset: 0; z-index: 42; display: grid; place-items: center; padding: var(--space-8); background: rgba(0, 0, 0, .48); }
.replace-dialog { width: min(580px, 100%); max-height: calc(100vh - 64px); overflow: auto; display: grid; gap: var(--space-6); padding: var(--space-8); border: 1px solid var(--border-strong); border-radius: var(--radius-md); background: var(--surface); box-shadow: var(--shadow-lg); box-sizing: border-box; }
.replace-dialog header, .replace-dialog footer { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--space-5); }
.replace-dialog footer { justify-content: flex-end; }
.replace-dialog h2 { margin: 0; font-size: var(--fs-lg); letter-spacing: 0; }
.replace-dialog header p, .replace-hint, fieldset p { margin: var(--space-2) 0 0; color: var(--text-muted); font-size: var(--fs-xs); }
.replace-grid { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-5); }
.replace-dialog > label, .replace-grid label { display: grid; gap: var(--space-3); color: var(--text-muted); font-size: var(--fs-xs); }
.replace-dialog input, .replace-dialog select, .replace-dialog textarea { width: 100%; min-width: 0; padding: var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); font: inherit; box-sizing: border-box; }
.replace-dialog textarea { resize: vertical; }
.replace-dialog fieldset { display: grid; gap: var(--space-3); margin: 0; padding: var(--space-5); border: 1px solid var(--border); }
.replace-dialog legend { color: var(--text-secondary); font-size: var(--fs-sm); }
.preset-choice, .delete-source { display: flex !important; align-items: center; gap: var(--space-4); color: var(--text-secondary) !important; font-size: var(--fs-sm) !important; }
.preset-choice input, .delete-source input { width: 16px; height: 16px; padding: 0; }
@media (max-width: 560px) { .replace-grid { grid-template-columns: 1fr; } .replace-backdrop { padding: var(--space-5); } }
</style>
