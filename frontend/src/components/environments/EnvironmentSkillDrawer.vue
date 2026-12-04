<script setup>
import { onBeforeUnmount, computed, ref, watch } from 'vue'
import { ChevronDown, ChevronRight, File, Folder, FolderOpen, X } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { activateDialogFocus, skillPackageDisplayName } from '../../projectEnvironmentUi.js'
import { skillFileTree, visibleSkillFiles, isBinarySkillPath, isBinarySkillContent, renderSkillMarkdown, skillMarkdownLink } from '../../skillFileBrowser.js'
import { BrowserOpenURL } from '../../../wailsjs/runtime/runtime'
import EnvironmentTokenEstimate from './EnvironmentTokenEstimate.vue'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'

const { t } = useI18n()
const props = defineProps({
  skill: { type: Object, required: true },
  tokenState: { type: Object, default: null },
  retryTokens: { type: Function, default: () => {} },
  skillPackage: { type: Object, default: null },
  usage: { type: Object, default: () => ({ presets: [], targets: [] }) },
  readSkillFile: { type: Function, required: true },
  openSkillArtifact: { type: Function, required: true },
})
const emit = defineEmits(['close'])
const detailTabs = ['files', 'details']
const activeTab = ref('files')
function tabKeydown(event) {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const index = detailTabs.indexOf(activeTab.value)
  activeTab.value = event.key === 'Home' ? detailTabs[0] : event.key === 'End' ? detailTabs.at(-1) : detailTabs[(index + (event.key === 'ArrowRight' ? 1 : -1) + detailTabs.length) % detailTabs.length]
  drawerRef.value?.querySelector(`[data-skill-tab="${activeTab.value}"]`)?.focus()
}
const selectedPath = ref('')
const viewMode = ref('preview')
const fileContent = ref('')
const unsupported = ref(false)
const expanded = ref(new Set())
const loading = ref(false)
const fileError = ref('')
const artifactError = ref('')
const drawerRef = ref(null)
const skillPackageName = computed(() => skillPackageDisplayName(props.skillPackage || {}, t))
let generation = 0
const tree = computed(() => skillFileTree(props.skill.files))
const fileRows = computed(() => visibleSkillFiles(tree.value, expanded.value))
const isMarkdown = computed(() => /\.(md|markdown)$/i.test(selectedPath.value))
const renderedMarkdown = computed(() => isMarkdown.value && !loading.value && !unsupported.value && !fileError.value ? renderSkillMarkdown(fileContent.value) : '')

async function selectFile(path) {
  if (!props.skill.files.includes(path)) return
  const current = ++generation
  const skillId = props.skill.id
  selectedPath.value = path
  viewMode.value = 'preview'
  fileContent.value = ''
  fileError.value = ''
  unsupported.value = isBinarySkillPath(path)
  loading.value = !unsupported.value
  if (unsupported.value) return
  try {
    const content = await props.readSkillFile({ skillId, path })
    if (current !== generation) return
    unsupported.value = isBinarySkillContent(content)
    if (!unsupported.value) fileContent.value = content
  } catch (cause) {
    if (current === generation) fileError.value = String(cause?.message || cause)
  } finally {
    if (current === generation) loading.value = false
  }
}

function toggleFolder(path) {
  const next = new Set(expanded.value)
  if (next.has(path)) next.delete(path)
  else next.add(path)
  expanded.value = next
}

function followMarkdownLink(event) {
  const link = event.target?.closest?.('a')
  if (!link) return
  event.preventDefault()
  const href = link.getAttribute('href') || ''
  if (/^(https?:|mailto:)/i.test(href)) { BrowserOpenURL(href); return }
  const path = skillMarkdownLink(selectedPath.value, href, props.skill.files)
  if (path) {
    const parts = path.split('/').slice(0, -1)
    expanded.value = new Set([...expanded.value, ...parts.map((_, index) => parts.slice(0, index + 1).join('/'))])
    selectFile(path)
  }
}

watch(() => props.skill.id, () => {
  activeTab.value = 'files'
  ++generation
  expanded.value = new Set()
  selectedPath.value = ''
  fileContent.value = ''
  fileError.value = ''
  artifactError.value = ''
  unsupported.value = false
  loading.value = false
  const path = props.skill.files.includes('SKILL.md') ? 'SKILL.md' : props.skill.files[0]
  if (path) {
    const parents = path.split('/')
    parents.pop()
    expanded.value = new Set(parents.map((_, index) => parents.slice(0, index + 1).join('/')))
    selectFile(path)
  }
}, { immediate: true })

async function openArtifact() {
  const current = props.skill.id
  artifactError.value = ''
  try { await props.openSkillArtifact({ skillId: current }) }
  catch (cause) { if (props.skill.id === current) artifactError.value = String(cause?.message || cause) }
}

let releaseFocus = () => {}
watch(drawerRef, (element) => { releaseFocus(); releaseFocus = activateDialogFocus(element, () => emit('close')) }, { flush: 'post' })
onBeforeUnmount(() => { ++generation; releaseFocus() })
</script>

<template>
  <div class="skill-backdrop" @click.self="emit('close')">
    <section ref="drawerRef" class="skill-drawer" tabindex="-1" role="dialog" aria-modal="true" :aria-label="t('environments.resources.skillDetails')">
      <header>
        <div class="skill-heading">
          <h2 :title="skill.name">{{ skill.name }}</h2>
          <EnvironmentTokenEstimate compact :estimate="tokenState?.estimate" :loading="Boolean(tokenState?.loading)" :error="tokenState?.error" @retry="retryTokens" />
        </div>
        <AppButton icon-only size="sm" :title="t('environments.resources.openArtifact')" :aria-label="t('environments.resources.openArtifact')" @click="openArtifact">
          <template #icon><AppIcon :icon="FolderOpen" :size="14" /></template>
        </AppButton>
        <AppButton icon-only size="sm" :title="t('environments.resources.closeDetails')" :aria-label="t('environments.resources.closeDetails')" @click="emit('close')">
          <template #icon><AppIcon :icon="X" :size="14" /></template>
        </AppButton>
      </header>
      <nav class="skill-tabs app-tabs" role="tablist" :aria-label="t('skillDetails.tabs')" @keydown="tabKeydown">
        <button v-for="tab in detailTabs" :id="`skill-${skill.id}-${tab}-tab`" :key="tab" type="button" role="tab" :data-skill-tab="tab" :aria-selected="activeTab === tab" :aria-controls="`skill-${skill.id}-${tab}`" :tabindex="activeTab === tab ? 0 : -1" @click="activeTab = tab">{{ t(`skillDetails.${tab}`) }}</button>
      </nav>
      <p v-if="artifactError" role="alert" class="skill-artifact-error skill-error">{{ artifactError }}</p>
      <section v-show="activeTab === 'details'" :id="`skill-${skill.id}-details`" class="skill-info-panel" role="tabpanel" :aria-labelledby="`skill-${skill.id}-details-tab`" tabindex="0">
        <h3 v-if="skill.description">{{ t('skillDetails.description') }}</h3>
        <p v-if="skill.description" class="skill-description">{{ skill.description }}</p>
        <dl class="skill-metadata">
          <dt>{{ t('environments.resources.hash') }}</dt><dd><code>{{ skill.contentHash }}</code></dd>
          <template v-if="skillPackage">
            <dt>{{ t('environments.resources.skillPackage') }}</dt><dd>{{ skillPackageName }}</dd>
            <dt>{{ t('environments.resources.packageSource') }}</dt><dd><code>{{ skillPackage.source }}</code></dd>
            <dt v-if="skillPackage.version">{{ t('environments.resources.packageVersion') }}</dt><dd v-if="skillPackage.version"><code>{{ skillPackage.version }}</code></dd>
          </template>
        </dl>
        <h3>{{ t('skillDetails.references') }}</h3>
        <div class="skill-usage-content">
        <h3>{{ t('environments.resources.presets') }}</h3>
        <ul v-if="usage.presets.length"><li v-for="preset in usage.presets" :key="preset.id">{{ preset.name || preset.id }}</li></ul>
        <p v-else class="skill-muted">{{ t('environments.resources.noPresets') }}</p>
        <h3>{{ t('environments.resources.targets') }}</h3>
        <ul v-if="usage.targets.length"><li v-for="target in usage.targets" :key="target.id"><span v-if="target.name">{{ target.name }} · </span><code>{{ target.path }}</code></li></ul>
        <p v-else class="skill-muted">{{ t('environments.resources.noTargets') }}</p>
        </div>
      </section>
      <div v-show="activeTab === 'files'" :id="`skill-${skill.id}-files`" class="skill-browser" role="tabpanel" :aria-labelledby="`skill-${skill.id}-files-tab`">
        <nav class="skill-files" :aria-label="t('environments.resources.fileBrowser')">
          <h3>{{ t('environments.resources.fileBrowser') }} <span class="skill-muted">{{ skill.files.length }}</span></h3>
          <div class="skill-file-list">
            <button v-for="entry in fileRows" :key="entry.path" type="button" class="skill-file-row"
              :class="{ selected: !entry.directory && selectedPath === entry.path }"
              :style="{ '--depth': Math.min(entry.depth, 8) }" :title="entry.path"
              :aria-label="entry.directory ? t(expanded.has(entry.path) ? 'environments.resources.collapseFolder' : 'environments.resources.expandFolder', { path: entry.path }) : t('environments.resources.openFile', { path: entry.path })"
              :aria-expanded="entry.directory ? expanded.has(entry.path) : undefined"
              :aria-pressed="entry.directory ? undefined : selectedPath === entry.path"
              @click="entry.directory ? toggleFolder(entry.path) : selectFile(entry.path)">
              <AppIcon v-if="entry.directory" :icon="expanded.has(entry.path) ? ChevronDown : ChevronRight" :size="12" />
              <span v-else class="skill-file-indent" />
              <AppIcon :icon="entry.directory ? (expanded.has(entry.path) ? FolderOpen : Folder) : File" :size="14" />
              <span class="skill-file-name">{{ entry.name }}</span>
            </button>
            <p v-if="!fileRows.length" class="skill-message skill-muted">{{ t('environments.resources.noFiles') }}</p>
          </div>
        </nav>
        <section class="skill-preview" :aria-label="t('environments.resources.filePreview')" :aria-busy="loading">
          <div class="skill-preview-header">
            <code :title="selectedPath">{{ selectedPath || t('environments.resources.files') }}</code>
            <div v-if="isMarkdown" class="skill-view-modes app-tabs" :aria-label="t('environments.resources.filePreview')">
              <button type="button" :aria-pressed="viewMode === 'preview'" :aria-label="t('files.previewRendered')" @click="viewMode = 'preview'">{{ t('environments.resources.previewMode') }}</button>
              <button type="button" :aria-pressed="viewMode === 'source'" :aria-label="t('files.viewSource')" @click="viewMode = 'source'">{{ t('environments.resources.sourceMode') }}</button>
            </div>
            <span>{{ t('environments.resources.readOnly') }}</span>
          </div>
          <div v-if="loading" class="skill-message skill-muted" role="status">{{ t('environments.loading') }}</div>
          <div v-else-if="fileError" class="skill-message">
            <p role="alert" class="skill-error">{{ fileError }}</p>
            <AppButton size="sm" :aria-label="t('common.retry')" @click="selectFile(selectedPath)">{{ t('common.retry') }}</AppButton>
          </div>
          <div v-else-if="unsupported" class="skill-message">
            <p>{{ t('environments.resources.unsupportedPreview') }}</p>
            <p class="skill-muted">{{ t('environments.resources.unsupportedPreviewHint') }}</p>
            <AppButton size="sm" @click="openArtifact">{{ t('environments.resources.openArtifact') }}</AppButton>
          </div>
          <div v-else-if="selectedPath && isMarkdown && viewMode === 'preview'" :key="`preview-${selectedPath}`" class="skill-markdown" tabindex="0" v-html="renderedMarkdown" @click="followMarkdownLink" />
          <pre v-else-if="selectedPath" :key="selectedPath" class="skill-source" tabindex="0">{{ fileContent }}</pre>
          <p v-else class="skill-message skill-muted">{{ t('environments.resources.noFiles') }}</p>
        </section>
      </div>

    </section>
  </div>
</template>

<style scoped>
.skill-backdrop { position: fixed; inset: 0; z-index: 35; background: var(--overlay); display: flex; justify-content: flex-end; }
.skill-drawer { box-sizing: border-box; width: min(1040px, 100%); height: 100%; min-width: 0; display: flex; flex-direction: column; background: var(--surface); border-left: 1px solid var(--border); outline: none; font-size: var(--fs-sm); }
.skill-drawer header { display: flex; flex-shrink: 0; align-items: center; gap: var(--space-3); padding: var(--space-6); border-bottom: 1px solid var(--border); }
.skill-heading { flex: 1; min-width: 0; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3) var(--space-8); }
.skill-drawer h2 { flex: 0 1 auto; max-width: 100%; min-width: 0; margin: 0; font-size: var(--fs-md); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.skill-tabs { flex-shrink: 0; padding-inline: var(--space-6); border-bottom: 1px solid var(--border); }
.skill-info-panel { min-width: 0; flex: 1; min-height: 0; overflow: auto; padding: var(--space-7) var(--space-8); overflow-wrap: anywhere; }
.skill-info-panel > h3 { margin: 0 0 var(--space-5); font-size: var(--fs-sm); }
.skill-info-panel > h3:not(:first-child) { margin-top: var(--space-9); }
.skill-description { margin: 0 0 var(--space-7); line-height: 1.65; }
.skill-artifact-error { margin: 0; padding: var(--space-4) var(--space-6); }
.skill-metadata { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--space-3) var(--space-5); margin: 0; }
.skill-metadata dt, .skill-muted { color: var(--text-muted); }
.skill-metadata dd { min-width: 0; margin: 0; overflow-wrap: anywhere; }
.skill-browser { flex: 1; min-height: 0; display: grid; grid-template-columns: minmax(180px, 26%) minmax(0, 1fr); }
.skill-files, .skill-preview { min-width: 0; min-height: 0; display: flex; flex-direction: column; }
.skill-files { border-right: 1px solid var(--border); }
.skill-files h3, .skill-preview-header { flex-shrink: 0; min-height: 36px; box-sizing: border-box; padding: var(--space-5) var(--space-6); margin: 0; font-size: var(--fs-xs); border-bottom: 1px solid var(--border); }
.skill-files h3 { display: flex; justify-content: space-between; gap: var(--space-4); }
.skill-file-list { flex: 1; min-height: 0; overflow: auto; padding-block: var(--space-2); }
.skill-file-row { box-sizing: border-box; width: 100%; min-width: 0; display: flex; align-items: center; gap: var(--space-2); padding: var(--space-3) var(--space-4); padding-left: calc(var(--space-4) + var(--depth) * 12px); border: 0; color: var(--text-secondary); background: transparent; text-align: left; font: inherit; font-size: var(--fs-xs); cursor: pointer; }
.skill-file-row:hover { background: var(--elevated); }
.skill-file-row.selected { background: var(--success-soft); color: var(--accent-strong); }
.skill-file-row:focus-visible { outline: 2px solid var(--focus-ring); outline-offset: -2px; }
.skill-file-row :deep(svg), .skill-file-indent { flex-shrink: 0; }
.skill-file-indent { width: 12px; }
.skill-file-name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.skill-preview { background: var(--bg); }
.skill-preview-header { display: flex; align-items: center; gap: var(--space-5); }
.skill-preview-header code { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.skill-preview-header span { flex-shrink: 0; color: var(--text-muted); }
.skill-view-modes { flex-shrink: 0; gap: var(--space-4); }
.skill-view-modes > button { padding-block: var(--space-2); font-size: var(--fs-xs); }
.skill-markdown { flex: 1; min-height: 0; min-width: 0; overflow: auto; padding: var(--space-6) var(--space-8); line-height: 1.65; overflow-wrap: anywhere; }
.skill-markdown :deep(h1), .skill-markdown :deep(h2), .skill-markdown :deep(h3), .skill-markdown :deep(h4) { margin: 1.2em 0 .6em; font-size: 1.15em; }
.skill-markdown :deep(h1) { font-size: 1.65em; }
.skill-markdown :deep(h2) { font-size: 1.35em; padding-bottom: .3em; border-bottom: 1px solid var(--border); }
.skill-markdown :deep(p) { margin: .6em 0; }
.skill-markdown :deep(a) { color: var(--accent-line); text-decoration: underline; }
.skill-markdown :deep(code) { font-family: var(--font-mono); font-size: .9em; background: var(--elevated); border-radius: var(--radius-sm); padding: .1em .25em; }
.skill-markdown :deep(pre) { max-width: 100%; overflow: auto; background: var(--elevated); padding: var(--space-6); border-radius: var(--radius-sm); }
.skill-markdown :deep(pre code) { padding: 0; }
.skill-markdown :deep(blockquote) { margin-inline: 0; padding-left: var(--space-6); border-left: 3px solid var(--border-strong); color: var(--text-muted); }
.skill-markdown :deep(table) { display: block; max-width: 100%; overflow: auto; border-collapse: collapse; }
.skill-markdown :deep(th), .skill-markdown :deep(td) { border: 1px solid var(--border-strong); padding: var(--space-3) var(--space-4); }
.skill-markdown :deep(hr) { border: 0; border-top: 1px solid var(--border); }
.skill-source { flex: 1; min-height: 0; min-width: 0; overflow: auto; white-space: pre; margin: 0; padding: var(--space-6); font-size: var(--fs-xs); line-height: 1.65; tab-size: 4; }
.skill-message { margin: 0; padding: var(--space-6); overflow: auto; overflow-wrap: anywhere; }
.skill-message p { margin: 0 0 var(--space-5); }
.skill-error { color: var(--danger); overflow-wrap: anywhere; }
.skill-usage-content { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--space-4) var(--space-6); padding-top: var(--space-5); }
.skill-usage-content h3, .skill-usage-content p { margin: 0; font-size: var(--fs-xs); }
.skill-usage-content ul { margin: 0; padding-left: var(--space-7); }
@media (max-width: 680px) {
  .skill-browser { grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(90px, 32%) minmax(0, 1fr); }
  .skill-files { border-right: 0; border-bottom: 1px solid var(--border); }
  .skill-info-panel { padding: var(--space-6); }
  .skill-usage-content { grid-template-columns: minmax(0, 1fr); }
}
</style>
