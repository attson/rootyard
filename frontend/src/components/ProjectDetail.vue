<script setup>
import { useI18n } from 'vue-i18n'
import { computed, ref, watch } from 'vue'
import { Play, Square, RotateCcw, Pencil, FolderPlus, ChevronDown, ChevronUp, Trash2 } from 'lucide-vue-next'
import LogPanel from './LogPanel.vue'
import FileBrowser from './FileBrowser.vue'
import BranchSwitcher from './BranchSwitcher.vue'
import AppButton from './ui/AppButton.vue'
import AppPill from './ui/AppPill.vue'
import AppIcon from './ui/AppIcon.vue'
import DetectionSwitch from './DetectionSwitch.vue'
import { typeLabel } from '../typeLabel.js'
import { hasDetectionSwitch } from '../projectDetection.js'

const { t } = useI18n()

const props = defineProps({ project: Object, status: Object, selectedCommandId: String, missing: { type: Boolean, default: false } })
const emit = defineEmits(['start', 'stop', 'restart', 'edit', 'command-change', 'add-to-group', 'switch-type', 'remove', 'branch-changed'])
const commandMenuOpen = ref(false)
const detailTab = ref('logs') // 'logs' | 'files'
watch(() => props.project?.id, () => { detailTab.value = 'logs' })

const commands = computed(() => {
  if (!props.project) return []
  if (props.project.commands && props.project.commands.length) return props.project.commands
  return [{
    id: 'default',
    name: 'Default',
    command: props.project.command,
    args: props.project.args || [],
    cwd: props.project.cwd || '',
    isDefault: true,
  }]
})
const selectedCommand = computed(() =>
  commands.value.find((c) => c.id === props.selectedCommandId) ||
  commands.value.find((c) => c.isDefault) ||
  commands.value[0]
)
const selectedRunId = computed(() => props.project && selectedCommand.value
  ? `${props.project.id}:${selectedCommand.value.id || 'default'}`
  : ''
)
const commandLine = computed(() => selectedCommand.value
  ? [selectedCommand.value.command, ...(selectedCommand.value.args || [])].join(' ')
  : ''
)

const state = computed(() => (props.status || {}).State || 'stopped')
const stateText = computed(() => ['running', 'exited', 'error', 'stopped'].includes(state.value)
  ? t(`status.${state.value}`)
  : state.value
)
const pillVariant = computed(() => {
  if (state.value === 'running') return 'running'
  if (state.value === 'exited') return 'exited'
  if (state.value === 'error') return 'error'
  return 'stopped'
})

watch(() => props.selectedCommandId, () => {
  commandMenuOpen.value = false
})

function chooseCommand(command) {
  emit('command-change', command.id)
  commandMenuOpen.value = false
}

function onBranchChanged(data) {
  if (!data?.projectId) return
  emit('branch-changed', { projectId: data.projectId, branch: data.branch || '' })
}
</script>

<template>
  <section class="detail" v-if="project">
    <div class="project-header">
      <div class="info">
        <div class="title-line">
          <h1>{{ project.name }}</h1>
          <AppPill :variant="pillVariant" :dot="state === 'running'">{{ stateText }}</AppPill>
          <DetectionSwitch v-if="hasDetectionSwitch(project)" :project="project" @switch="emit('switch-type', $event)" />
          <AppPill v-else variant="neutral">{{ typeLabel(project.detectedType) || t('status.unknown') }}</AppPill>
          <BranchSwitcher :project="project" :running="state === 'running'" @changed="onBranchChanged" />
          <AppPill v-if="missing" variant="error" :title="t('projects.missingPath')">{{ t('status.missing') }}</AppPill>
        </div>
        <div class="path" :title="project.path">{{ project.path }}</div>
        <div v-if="missing" class="missing-notice">
          <span>{{ t('projects.missingNotice') }}</span>
          <AppButton variant="danger" size="sm" @click="emit('remove')">
            <template #icon><AppIcon :icon="Trash2" :size="13" /></template>
            {{ t('projects.remove') }}
          </AppButton>
        </div>
        <div class="command-box">
          <span class="cmd-label">{{ t('commands.shortLabel') }}</span>
          <div class="command-picker">
            <button class="command-trigger" @click="commandMenuOpen = !commandMenuOpen">
              <span>{{ selectedCommand && selectedCommand.name }}</span>
              <AppIcon :icon="commandMenuOpen ? ChevronUp : ChevronDown" :size="12" />
            </button>
            <div v-if="commandMenuOpen" class="command-menu">
              <button
                v-for="cmd in commands"
                :key="cmd.id"
                :class="{ active: selectedCommand && selectedCommand.id === cmd.id }"
                @click="chooseCommand(cmd)"
              >
                {{ cmd.name }}
              </button>
            </div>
          </div>
          <code>{{ commandLine }}</code>
          <AppButton class="command-edit" variant="secondary" size="sm" @click="emit('edit')">
            <template #icon><AppIcon :icon="Pencil" :size="13" /></template>
            {{ t('common.edit') }}
          </AppButton>
        </div>
      </div>
      <div class="btns">
        <AppButton variant="secondary" size="sm" @click="emit('add-to-group')">
          <template #icon><AppIcon :icon="FolderPlus" :size="13" /></template>
          {{ t('groups.addTo') }}
        </AppButton>
        <div class="run-controls">
          <AppButton
            variant="danger"
            size="sm"
            iconOnly
            :title="t('common.stop')"
            :disabled="(status || {}).State !== 'running'"
            @click="emit('stop', selectedCommand.id)"
          >
            <template #icon><AppIcon :icon="Square" :size="14" /></template>
          </AppButton>
          <AppButton
            variant="secondary"
            size="sm"
            iconOnly
            :title="t('common.restart')"
            :disabled="(status || {}).State !== 'running'"
            @click="emit('restart', selectedCommand.id)"
          >
            <template #icon><AppIcon :icon="RotateCcw" :size="14" /></template>
          </AppButton>
          <AppButton
            variant="success"
            size="sm"
            iconOnly
            :title="t('common.start')"
            :disabled="(status || {}).State === 'running'"
            @click="emit('start', selectedCommand.id)"
          >
            <template #icon><AppIcon :icon="Play" :size="14" /></template>
          </AppButton>
        </div>
      </div>
    </div>
    <div class="detail-tabs app-tabs">
      <button class="tab" :class="{ active: detailTab === 'logs' }" @click="detailTab = 'logs'">{{ t('projects.logs') }}</button>
      <button class="tab" :class="{ active: detailTab === 'files' }" @click="detailTab = 'files'">{{ t('projects.files') }}</button>
    </div>
    <div class="detail-tab-body">
      <LogPanel v-show="detailTab === 'logs'" :projectId="selectedRunId" :status="status" :active="detailTab === 'logs'" />
      <FileBrowser v-if="detailTab === 'files'" :projectId="project.id" />
    </div>
  </section>
  <section class="detail empty" v-else>
    <div>
      <h2>{{ t('projects.selectTitle') }}</h2>
      <p>{{ t('projects.selectDescription') }}</p>
    </div>
  </section>
</template>

<style scoped>
.detail {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  background: transparent;
}

.detail.empty {
  align-items: center;
  justify-content: center;
  color: var(--text-muted);
  text-align: center;
}

.detail.empty h2 {
  margin: 0 0 var(--space-4);
  color: var(--text);
  font-size: var(--fs-lg);
  font-weight: var(--fw-semibold);
  letter-spacing: -0.015em;
}

.detail.empty p {
  margin: 0;
  font-size: var(--fs-base);
}

.project-header {
  display: grid;
  grid-template-columns: minmax(280px, 1fr) auto;
  align-items: start;
  column-gap: var(--space-8);
  row-gap: var(--space-3);
  padding: var(--space-6) var(--space-8);
  border-bottom: 1px solid var(--border);
  background: transparent;
}

.info {
  min-width: 0;
  max-width: 100%;
  display: contents;
}

.title-line {
  grid-column: 1;
  grid-row: 1;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-4);
  min-width: 0;
}

h1 {
  max-width: min(560px, 100%);
  margin: 0;
  color: var(--text);
  font-size: var(--fs-lg);
  font-weight: var(--fw-semibold);
  letter-spacing: -0.022em;
  line-height: 1.15;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.path {
  grid-column: 1 / -1;
  max-width: 100%;
  color: var(--text-muted);
  font-family: var(--font-mono);
  font-size: var(--fs-xs);
  line-height: 1.25;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.missing-notice {
  grid-column: 1 / -1;
  display: flex;
  align-items: center;
  gap: var(--space-4);
  padding: var(--space-3) var(--space-5);
  border: 1px solid var(--danger-line, rgba(239, 68, 68, .35));
  border-radius: var(--radius-md);
  background: var(--danger-soft, rgba(239, 68, 68, .08));
  color: var(--danger-fg, var(--danger, #ef4444));
  font-size: var(--fs-sm);
}
.missing-notice > span { flex: 1; min-width: 0; }

.command-box {
  grid-column: 1 / -1;
  display: flex;
  align-items: center;
  gap: var(--space-4);
  width: min(100%, 760px);
  box-sizing: border-box;
  min-width: 0;
  padding: var(--space-3) var(--space-5);
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--elevated-gradient);
  box-shadow: var(--surface-highlight);
}

.cmd-label {
  color: var(--text-subtle);
  font-size: var(--fs-xs);
  font-weight: var(--fw-semibold);
  letter-spacing: 0.03em;
}

.command-picker {
  position: relative;
  flex-shrink: 0;
}

.command-trigger {
  height: 24px;
  display: inline-flex;
  align-items: center;
  gap: var(--space-3);
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-sm);
  background: var(--elevated-gradient);
  color: var(--text);
  padding: 0 var(--space-3);
  font: inherit;
  font-size: var(--fs-xs);
  font-weight: var(--fw-medium);
  cursor: pointer;
  box-shadow: var(--surface-highlight);
  transition: background var(--dur-fast) var(--ease), filter var(--dur-fast) var(--ease);
}

.command-trigger:hover { filter: brightness(1.08); }

.command-menu {
  position: absolute;
  z-index: var(--z-menu);
  top: 28px;
  left: 0;
  min-width: 150px;
  padding: var(--space-2);
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-md);
  background: var(--surface);
  box-shadow: var(--shadow-md);
}

.command-menu button {
  width: 100%;
  height: 28px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-secondary);
  padding: 0 var(--space-3);
  font: inherit;
  font-size: var(--fs-xs);
  font-weight: var(--fw-medium);
  text-align: left;
  cursor: pointer;
  transition: background var(--dur-fast) var(--ease);
}

.command-menu button:hover,
.command-menu button.active {
  color: var(--text);
  background: var(--elevated);
}

.command-box code {
  flex: 1;
  min-width: 0;
  color: var(--text);
  font-family: var(--font-mono);
  font-size: var(--fs-mono);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.command-edit {
  margin-left: auto;
  flex-shrink: 0;
}

.btns {
  grid-column: 2;
  grid-row: 1;
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: var(--space-3);
  flex-wrap: wrap;
  row-gap: var(--space-3);
}

/* Stop / Restart / Start 作为一组运行控制,紧凑相邻,与左侧 Add Group/Edit 分隔。 */
.run-controls {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  margin-left: var(--space-3);
  padding-left: var(--space-4);
  border-left: 1px solid var(--border);
}

@media (max-width: 980px) {
  .project-header {
    grid-template-columns: 1fr;
    column-gap: var(--space-6);
    row-gap: var(--space-3);
  }

  .btns {
    grid-column: 1;
    grid-row: auto;
    justify-content: flex-start;
    flex-wrap: wrap;
  }

  .title-line,
  .path,
  .missing-notice,
  .command-box {
    grid-column: 1;
  }
}

@media (max-width: 760px) {
  .project-header {
    padding: var(--space-5) var(--space-7);
  }

  .command-box {
    flex-wrap: wrap;
  }

  .command-box code {
    flex-basis: calc(100% - 72px);
  }
}

.detail-tabs { padding: 0 var(--space-8); border-bottom: 1px solid var(--border); }
.detail-tab-body {
  flex: 1;
  min-height: 0;
  display: flex;
}
.detail-tab-body > * {
  flex: 1;
  min-height: 0;
}
</style>
