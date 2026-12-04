<script setup>
import { useI18n } from 'vue-i18n'
import { ref, watch } from 'vue'
import { FolderOpen } from 'lucide-vue-next'
import { PickDirectory } from '../../wailsjs/go/main/App'
import AppButton from './ui/AppButton.vue'
import AppIcon from './ui/AppIcon.vue'

const { t } = useI18n()

const props = defineProps({ show: Boolean, saving: Boolean, error: { type: String, default: '' } })
const emit = defineEmits(['close', 'save'])

const path = ref('')

watch(() => props.show, (show) => {
  if (show) path.value = ''
})

async function pickDir() {
  if (props.saving) return
  const dir = await PickDirectory()
  if (dir) path.value = dir
}

function save() {
  const value = path.value.trim()
  if (!value || props.saving) return
  emit('save', value)
}
</script>

<template>
  <Transition name="dlg-fade">
    <div class="mask" v-if="show" @click.self="!saving && emit('close')">
      <Transition name="dlg-pop" appear>
        <div class="dialog">
          <h3>{{ t('projects.addTitle') }}</h3>
          <label>{{ t('projects.directory') }}<input v-model="path" :disabled="saving" placeholder="/home/attson/GolandProjects/rootyard" /></label>
          <div v-if="error" class="error" role="alert">{{ error }}</div>
          <div class="inline-actions">
            <AppButton variant="secondary" :disabled="saving" @click="pickDir">
              <template #icon><AppIcon :icon="FolderOpen" :size="14" /></template>
              {{ t('common.chooseFolder') }}
            </AppButton>
          </div>
          <div class="btns">
            <AppButton variant="secondary" :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</AppButton>
            <AppButton variant="primary" :disabled="!path.trim() || saving" @click="save">{{ saving ? t('projects.adding') : t('common.add') }}</AppButton>
          </div>
        </div>
      </Transition>
    </div>
  </Transition>
</template>

<style scoped>
.mask {
  position: fixed;
  inset: 0;
  z-index: var(--z-modal);
  background: var(--overlay);
  backdrop-filter: blur(4px);
  display: flex;
  align-items: center;
  justify-content: center;
}

.dialog {
  width: min(520px, calc(100vw - 36px));
  display: flex;
  flex-direction: column;
  gap: var(--space-6);
  padding: var(--space-9);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: var(--surface);
  box-shadow: var(--shadow-lg);
}

h3 {
  margin: 0 0 var(--space-2);
  color: var(--text);
  font-size: var(--fs-md);
  font-weight: var(--fw-semibold);
  letter-spacing: -0.005em;
}

label {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  color: var(--text-secondary);
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
}

input {
  height: 32px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-md);
  color: var(--text);
  background: var(--bg);
  padding: 0 var(--space-5);
  font: inherit;
  outline: none;
  transition: border-color var(--dur-fast) var(--ease), box-shadow var(--dur-fast) var(--ease);
}

input:focus {
  border-color: var(--text-subtle);
  box-shadow: 0 0 0 3px var(--focus-ring);
}

.inline-actions,
.btns {
  display: flex;
  justify-content: flex-end;
  gap: var(--space-3);
}

.error {
  color: var(--danger);
  font-size: var(--fs-sm);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
