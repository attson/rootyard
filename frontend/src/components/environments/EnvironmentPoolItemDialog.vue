<script setup>
import { computed, reactive, watch } from 'vue'
import { Save, X } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import { environmentCodexKeys, environmentGitKeys, poolIdentity } from '../../projectEnvironmentUi.js'

const { t } = useI18n()

const props = defineProps({
  open: { type: Boolean, default: false },
  item: { type: Object, default: null },
  mode: { type: String, default: 'create' },
  saving: { type: Boolean, default: false },
})
const emit = defineEmits(['save', 'close'])

const draft = reactive({ id: '', adapter: 'git', field: 'user.name', value: '', name: '', description: '' })
const sourceIdentity = computed(() => poolIdentity(props.item || {}))
const fieldOptions = computed(() => draft.adapter === 'codex' ? environmentCodexKeys : environmentGitKeys)
const valid = computed(() => {
  if (!fieldOptions.value.includes(draft.field) || !String(draft.value).trim()) return false
  if (props.mode === 'copy' && poolIdentity(draft) === sourceIdentity.value) return false
  return true
})
const titleKey = computed(() => `environments.pool.dialog.${props.mode}`)

function reset() {
  const item = props.item || {}
  draft.id = props.mode === 'edit' ? item.id || '' : ''
  draft.adapter = item.adapter || 'git'
  const options = draft.adapter === 'codex' ? environmentCodexKeys : environmentGitKeys
  draft.field = options.includes(item.field) ? item.field : options[0]
  draft.value = item.value || ''
  draft.name = item.name || ''
  draft.description = item.description || ''
}

function submit() {
  if (!valid.value || props.saving) return
  emit('save', {
    id: draft.id,
    adapter: draft.adapter,
    field: draft.field,
    value: draft.value,
    name: draft.name,
    description: draft.description,
  })
}

watch(() => [props.open, props.item, props.mode], reset, { immediate: true, deep: true })
watch(() => draft.adapter, () => {
  if (!fieldOptions.value.includes(draft.field)) draft.field = fieldOptions.value[0]
})
</script>

<template>
  <div v-if="open" class="pool-dialog-backdrop" @click.self="emit('close')">
    <section class="pool-dialog" role="dialog" aria-modal="true" :aria-label="t(titleKey)">
      <header>
        <h2>{{ t(titleKey) }}</h2>
        <AppButton icon-only size="sm" :title="t('environments.pool.actions.close')" :aria-label="t('environments.pool.actions.close')" @click="emit('close')">
          <template #icon><AppIcon :icon="X" :size="14" /></template>
        </AppButton>
      </header>
      <div class="pool-dialog-grid">
        <label>
          <span>{{ t('environments.pool.fields.adapter') }}</span>
          <select v-model="draft.adapter" :aria-label="t('environments.pool.fields.adapter')">
            <option value="git">{{ t('environments.fields.git') }}</option>
            <option value="codex">{{ t('environments.fields.codex') }}</option>
          </select>
        </label>
        <label>
          <span>{{ t('environments.pool.fields.field') }}</span>
          <select v-model="draft.field" :aria-label="t('environments.pool.fields.field')">
            <option v-for="field in fieldOptions" :key="field" :value="field">{{ field }}</option>
          </select>
        </label>
      </div>
      <label>
        <span>{{ t('environments.pool.fields.value') }}</span>
        <input v-model="draft.value" :aria-label="t('environments.pool.fields.value')">
      </label>
      <label>
        <span>{{ t('environments.pool.fields.name') }}</span>
        <input v-model="draft.name" :aria-label="t('environments.pool.fields.name')">
      </label>
      <label>
        <span>{{ t('environments.pool.fields.description') }}</span>
        <textarea v-model="draft.description" rows="3" :aria-label="t('environments.pool.fields.description')"></textarea>
      </label>
      <p v-if="mode === 'copy' && !valid" class="pool-dialog-hint">{{ t('environments.pool.dialog.copyIdentity') }}</p>
      <footer>
        <AppButton size="sm" @click="emit('close')">{{ t('common.cancel') }}</AppButton>
        <AppButton variant="primary" size="sm" :disabled="!valid || saving" @click="submit">
          <template #icon><AppIcon :icon="Save" :size="14" /></template>
          {{ t('common.save') }}
        </AppButton>
      </footer>
    </section>
  </div>
</template>

<style scoped>
.pool-dialog-backdrop { position: fixed; inset: 0; z-index: 40; display: grid; place-items: center; padding: var(--space-8); background: rgba(0, 0, 0, .48); }
.pool-dialog { width: min(520px, 100%); max-height: calc(100vh - 64px); overflow: auto; display: grid; gap: var(--space-6); padding: var(--space-8); border: 1px solid var(--border-strong); border-radius: var(--radius-md); background: var(--surface); box-shadow: var(--shadow-lg); box-sizing: border-box; }
.pool-dialog header, .pool-dialog footer { display: flex; align-items: center; justify-content: space-between; gap: var(--space-4); }
.pool-dialog h2 { margin: 0; font-size: var(--fs-lg); letter-spacing: 0; }
.pool-dialog footer { justify-content: flex-end; }
.pool-dialog-grid { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--space-5); }
.pool-dialog label { min-width: 0; display: grid; gap: var(--space-3); color: var(--text-muted); font-size: var(--fs-xs); }
.pool-dialog input, .pool-dialog select, .pool-dialog textarea { width: 100%; padding: var(--space-4) var(--space-5); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); font: inherit; font-size: var(--fs-sm); box-sizing: border-box; }
.pool-dialog textarea { resize: vertical; }
.pool-dialog-hint { margin: 0; color: var(--warning); font-size: var(--fs-xs); }
@media (max-width: 560px) { .pool-dialog-grid { grid-template-columns: minmax(0, 1fr); } .pool-dialog-backdrop { padding: var(--space-5); } }
</style>
