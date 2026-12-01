<script setup>
import { computed, ref, watch } from 'vue'
import { Save, X } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import { applyPoolItemsToPreset } from '../../projectEnvironmentUi.js'

const { t } = useI18n()

const props = defineProps({
  open: { type: Boolean, default: false },
  items: { type: Array, default: () => [] },
  presets: { type: Array, default: () => [] },
  saving: { type: Boolean, default: false },
})
const emit = defineEmits(['save', 'close'])

const targetMode = ref('existing')
const selectedPresetID = ref('')
const newName = ref('')
const confirmReplacements = ref(false)
const basePreset = computed(() => targetMode.value === 'new'
  ? { id: '', name: newName.value, description: '', git: {}, codex: {} }
  : props.presets.find((preset) => preset.id === selectedPresetID.value) || null)
const pending = computed(() => basePreset.value
  ? applyPoolItemsToPreset(basePreset.value, props.items, confirmReplacements.value)
  : { preset: null, conflicts: [] })
const conflicts = computed(() => pending.value.conflicts.filter((conflict) => conflict.currentPoolItemId))
const valid = computed(() => Boolean(
  pending.value.preset && props.items.length &&
  (targetMode.value === 'existing' ? selectedPresetID.value : String(newName.value).trim()) &&
  (!conflicts.value.length || confirmReplacements.value),
))

function reset() {
  targetMode.value = props.presets.length ? 'existing' : 'new'
  selectedPresetID.value = props.presets[0]?.id || ''
  newName.value = ''
  confirmReplacements.value = false
}

function submit() {
  if (!valid.value || props.saving) return
  emit('save', { ...pending.value.preset, name: targetMode.value === 'new' ? newName.value : pending.value.preset.name })
}

watch(() => [props.open, props.items, props.presets], reset, { immediate: true, deep: true })
watch(() => [targetMode.value, selectedPresetID.value], () => { confirmReplacements.value = false })
</script>

<template>
  <div v-if="open" class="add-preset-backdrop" @click.self="emit('close')">
    <section class="add-preset-dialog" role="dialog" aria-modal="true" :aria-label="t('environments.pool.addToPreset.title')">
      <header>
        <div>
          <h2>{{ t('environments.pool.addToPreset.title') }}</h2>
          <p>{{ t('environments.pool.addToPreset.savedOnly') }}</p>
        </div>
        <AppButton size="sm" icon-only :title="t('environments.pool.actions.close')" :aria-label="t('environments.pool.actions.close')" @click="emit('close')">
          <template #icon><AppIcon :icon="X" :size="14" /></template>
        </AppButton>
      </header>
      <div class="target-tabs" role="tablist" :aria-label="t('environments.pool.addToPreset.target')">
        <button type="button" role="tab" :aria-selected="targetMode === 'existing'" :class="{ active: targetMode === 'existing' }" :disabled="!presets.length" @click="targetMode = 'existing'">{{ t('environments.pool.addToPreset.existing') }}</button>
        <button type="button" role="tab" :aria-selected="targetMode === 'new'" :class="{ active: targetMode === 'new' }" @click="targetMode = 'new'">{{ t('environments.pool.addToPreset.new') }}</button>
      </div>
      <label v-if="targetMode === 'existing'">
        <span>{{ t('environments.pool.addToPreset.target') }}</span>
        <select v-model="selectedPresetID"><option v-for="preset in presets" :key="preset.id" :value="preset.id">{{ preset.name }}</option></select>
      </label>
      <label v-else>
        <span>{{ t('environments.presets.name') }}</span>
        <input v-model="newName">
      </label>
      <div class="selected-items">
        <strong>{{ t('environments.pool.addToPreset.selected', { count: items.length }) }}</strong>
        <span v-for="item in items" :key="item.id">{{ item.adapter }} · {{ item.field }} · {{ item.value }}</span>
      </div>
      <div v-if="conflicts.length" class="preset-conflicts">
        <strong>{{ t('environments.pool.addToPreset.conflicts') }}</strong>
        <span v-for="conflict in conflicts" :key="`${conflict.adapter}-${conflict.field}`">{{ conflict.adapter }} · {{ conflict.field }}</span>
        <label>
          <input v-model="confirmReplacements" type="checkbox">
          <span>{{ t('environments.pool.addToPreset.confirmReplace') }}</span>
        </label>
      </div>
      <footer>
        <AppButton size="sm" @click="emit('close')">{{ t('common.cancel') }}</AppButton>
        <AppButton variant="primary" size="sm" :disabled="!valid || saving" @click="submit">
          <template #icon><AppIcon :icon="Save" :size="14" /></template>
          {{ t('environments.pool.addToPreset.save') }}
        </AppButton>
      </footer>
    </section>
  </div>
</template>

<style scoped>
.add-preset-backdrop { position: fixed; inset: 0; z-index: 42; display: grid; place-items: center; padding: var(--space-8); background: rgba(0, 0, 0, .48); }
.add-preset-dialog { width: min(560px, 100%); max-height: calc(100vh - 64px); overflow: auto; display: grid; gap: var(--space-6); padding: var(--space-8); border: 1px solid var(--border-strong); border-radius: var(--radius-md); background: var(--surface); box-shadow: var(--shadow-lg); box-sizing: border-box; }
.add-preset-dialog header, .add-preset-dialog footer { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--space-5); }
.add-preset-dialog footer { justify-content: flex-end; }
.add-preset-dialog h2 { margin: 0; font-size: var(--fs-lg); letter-spacing: 0; }
.add-preset-dialog header p { margin: var(--space-2) 0 0; color: var(--text-muted); font-size: var(--fs-xs); }
.target-tabs { display: grid; grid-template-columns: 1fr 1fr; }
.target-tabs button { height: 30px; border: 1px solid var(--border); background: transparent; color: var(--text-muted); font: inherit; cursor: pointer; }
.target-tabs button + button { border-left: 0; }
.target-tabs button.active { background: var(--selection-bg); color: var(--selection-fg); box-shadow: inset 0 -2px var(--selection-border); font-weight: var(--fw-semibold); }
.add-preset-dialog > label { display: grid; gap: var(--space-3); color: var(--text-muted); font-size: var(--fs-xs); }
.add-preset-dialog input, .add-preset-dialog select { width: 100%; min-width: 0; padding: var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); font: inherit; box-sizing: border-box; }
.selected-items, .preset-conflicts { display: grid; gap: var(--space-3); padding: var(--space-5); border: 1px solid var(--border); color: var(--text-secondary); font-size: var(--fs-sm); }
.selected-items span, .preset-conflicts > span { overflow-wrap: anywhere; font-family: var(--font-mono); font-size: var(--fs-xs); }
.preset-conflicts { border-left: 2px solid var(--warning); }
.preset-conflicts label { display: flex; align-items: center; gap: var(--space-4); }
.preset-conflicts input { width: 16px; height: 16px; padding: 0; }
@media (max-width: 560px) { .add-preset-backdrop { padding: var(--space-5); } }
</style>
