<script setup>
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, Save, Trash2, X } from 'lucide-vue-next'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import { activateDialogFocus } from '../../dialogFocus.js'
import { effectiveSettingFields, isCustomSettingKeyValid, settingFieldTypes } from '../../settingFields.js'
import { poolAdapterNames, poolAdapterOptions } from '../../toolPoolUi.js'
const props = defineProps({ open: Boolean, document: { type: Object, required: true }, saveFields: { type: Function, required: true } })
const emit = defineEmits(['close'])
const { t } = useI18n()
const adapter = ref('git'), fields = ref([]), key = ref(''), type = ref('string'), sensitive = ref(false), saving = ref(false), error = ref(''), drawer = ref(null)
const rows = computed(() => fields.value.filter((field) => field.adapter === adapter.value))
const validKey = computed(() => isCustomSettingKeyValid(adapter.value, key.value.trim(), fields.value))
let restoreFocus = () => {}
function close() { if (!saving.value) emit('close') }
function add() { if (validKey.value) { fields.value.push({ adapter: adapter.value, key: key.value.trim(), type: type.value, enabled: true, sensitive: sensitive.value, custom: true }); key.value = ''; sensitive.value = false } }
async function save() { saving.value = true; error.value = ''; try { await props.saveFields({ revision: props.document.revision, fields: fields.value.map((field) => ({ ...field })) }); emit('close') } catch (cause) { error.value = String(cause?.message || cause) } finally { saving.value = false } }
watch(() => props.open, async (open) => {
  restoreFocus(); restoreFocus = () => {}
  if (!open) return
  fields.value = effectiveSettingFields(props.document.config.settingFields).map((field) => ({ ...field })); error.value = ''; key.value = ''
  await nextTick()
  if (props.open) restoreFocus = activateDialogFocus(drawer.value, close)
}, { immediate: true })
onUnmounted(() => restoreFocus())
</script>
<template>
  <div v-if="open" class="setting-fields-backdrop" @click.self="close">
    <aside ref="drawer" class="setting-fields-drawer" role="dialog" aria-modal="true" :aria-label="t('settingFields.title')" tabindex="-1">
      <header><h2>{{ t('settingFields.title') }}</h2><AppButton size="sm" icon-only :disabled="saving" :aria-label="t('common.close')" @click="close"><template #icon><AppIcon :icon="X" :size="15" /></template></AppButton></header>
      <p class="hint">{{ t('settingFields.hint') }}</p>
      <div class="app-tabs" role="tablist" :aria-label="t('environments.pool.fields.adapter')"><button v-for="name in poolAdapterOptions" :key="name" type="button" role="tab" :aria-selected="adapter === name" :class="{ active: adapter === name }" :disabled="saving" @click="adapter = name">{{ poolAdapterNames[name] }}</button></div>
      <div class="field-list">
        <div v-for="field in rows" :key="field.key" class="field-row">
          <label class="field-toggle"><input v-model="field.enabled" type="checkbox" :disabled="saving"><code :title="field.key">{{ field.key }}</code></label>
          <span class="field-type">{{ t(`settingFields.types.${field.type}`) }}</span>
          <span v-if="field.sensitive" class="field-type">{{ t('settingFields.sensitive') }}</span>
          <AppButton v-if="field.custom" size="sm" icon-only :disabled="saving" :aria-label="t('settingFields.remove', { field: field.key })" @click="fields = fields.filter((entry) => entry !== field)"><template #icon><AppIcon :icon="Trash2" :size="14" /></template></AppButton>
        </div>
      </div>
      <fieldset :disabled="saving"><legend>{{ t('settingFields.custom') }}</legend>
        <label>{{ t('settingFields.key') }}<input v-model="key" autocomplete="off" spellcheck="false" :placeholder="adapter === 'git' ? 'core.autocrlf' : 'features.example'" :aria-invalid="Boolean(key) && !validKey"></label>
        <label>{{ t('settingFields.type') }}<select v-model="type"><option v-for="value in settingFieldTypes" :key="value" :value="value">{{ t(`settingFields.types.${value}`) }}</option></select></label>
        <label class="sensitive-control"><input v-model="sensitive" type="checkbox">{{ t('settingFields.sensitive') }}</label>
        <p v-if="key && !validKey" class="error" role="alert">{{ t('settingFields.invalidKey') }}</p>
        <AppButton size="sm" :disabled="!validKey || saving" @click="add"><template #icon><AppIcon :icon="Plus" :size="14" /></template>{{ t('settingFields.add') }}</AppButton>
      </fieldset>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <footer><AppButton size="sm" :disabled="saving" @click="close">{{ t('common.cancel') }}</AppButton><AppButton variant="primary" size="sm" :disabled="saving" @click="save"><template #icon><AppIcon :icon="Save" :size="14" /></template>{{ t('common.save') }}</AppButton></footer>
    </aside>
  </div>
</template>
<style scoped>
.setting-fields-backdrop { position: absolute; inset: 0; z-index: 30; display: flex; justify-content: flex-end; background: rgba(0, 0, 0, .32); }
.setting-fields-drawer { box-sizing: border-box; width: min(620px, 100%); min-width: 0; height: 100%; overflow: auto; padding: var(--space-7); border-left: 1px solid var(--border-strong); background: var(--surface); box-shadow: var(--shadow-lg); outline: 0; }
header, footer { display: flex; align-items: center; justify-content: space-between; gap: var(--space-4); }
h2 { margin: 0; font-size: var(--fs-lg); }
.hint, .field-type { color: var(--text-muted); font-size: var(--fs-xs); }
.hint { line-height: 1.6; }
.field-list { border-top: 1px solid var(--border); margin-block: var(--space-5); }
.field-row { min-height: 40px; display: flex; align-items: center; gap: var(--space-4); border-bottom: 1px solid var(--border); }
.field-toggle { min-width: 0; flex: 1; display: flex; align-items: center; gap: var(--space-3); }
code { min-width: 0; overflow: hidden; text-overflow: ellipsis; font: var(--fs-xs) var(--font-mono); }
input[type=checkbox] { flex: 0 0 auto; width: 15px; height: 15px; accent-color: var(--accent); }
fieldset { margin: var(--space-7) 0; padding: var(--space-5) 0; border: 0; border-top: 1px solid var(--border); display: grid; gap: var(--space-4); }
legend { padding-right: var(--space-4); color: var(--text-secondary); font-size: var(--fs-sm); }
fieldset > label { display: grid; gap: var(--space-2); color: var(--text-muted); font-size: var(--fs-xs); }
fieldset > .sensitive-control { display: flex; align-items: center; gap: var(--space-3); }
input:not([type=checkbox]), select { box-sizing: border-box; width: 100%; height: 30px; padding: 0 var(--space-4); border: 1px solid var(--border-strong); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text); font: inherit; }
fieldset > button { justify-self: start; }
.error { color: var(--danger); font-size: var(--fs-xs); overflow-wrap: anywhere; }
footer { justify-content: flex-end; }
@media (max-width: 680px) { .setting-fields-drawer { padding: var(--space-5); } }
</style>
