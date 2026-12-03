<script setup>
import { ref, reactive, computed, onMounted, onBeforeUnmount, watch, nextTick, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUp, Download, Upload, RefreshCw, Folder, Save, X } from 'lucide-vue-next'
import AppButton from './ui/AppButton.vue'
import AppIcon from './ui/AppIcon.vue'
import FileConfirmDialog from './fileExplorer/FileConfirmDialog.vue'
import FileTree from './fileExplorer/FileTree.vue'
import FileTreeHeader from './fileExplorer/FileTreeHeader.vue'
import FileSearchResults from './fileExplorer/FileSearchResults.vue'
import { rewritePrefix, isDescendant } from './fileExplorer/pathOps.js'
import { useTheme } from '../composables/useTheme'
import { createDirectoryNavigator, createContainerEditorBridge, createContainerTreeBridge, createContainerFileSearch, containerParentPath, nativeFileError } from '../containerFiles.js'
import { ListContainerFiles, ReadContainerFile, WriteContainerFile, UploadContainerFile, DownloadContainerFile, CreateContainerFile, MkdirContainer, SearchContainerFiles, RenameContainerPath, RemoveContainerPath, CopyContainerPath, MoveContainerPath } from '../../wailsjs/go/main/App'
import './fileExplorer/theme-bridge.css'

const CodeEditor = defineAsyncComponent(() => import('./fileExplorer/CodeEditor.vue'))

const props = defineProps({ containerId: { type: String, required: true }, containerState: { type: String, default: '' } })
const { t } = useI18n()
const { resolvedTheme } = useTheme()
const theme = computed(() => resolvedTheme.value === 'dark' ? 'dimmed' : 'light')
const directory = reactive({ path: '/', entries: [], loading: false, error: '' })
const nav = createDirectoryNavigator((path) => ListContainerFiles(props.containerId, path), directory)
const fs = createContainerEditorBridge({ ReadContainerFile, WriteContainerFile }, props.containerId)
const treeFs = createContainerTreeBridge({ ListContainerFiles, CreateContainerFile, MkdirContainer, RenameContainerPath, RemoveContainerPath, CopyContainerPath, MoveContainerPath }, props.containerId)
const treeRef = ref(null)
const treeReady = ref(false)
const treeRoot = ref('/')
const activeDirectory = ref('/')
const pathInput = ref('/')
const treeCollapsed = ref(false)
const search = reactive({ query: '', matches: [], error: '', loading: false, truncated: false })
const fileSearch = createContainerFileSearch({ SearchContainerFiles }, props.containerId, search)
const searching = computed(() => !!search.query.trim())
const searchErrorText = computed(() => search.error === 'file_operation_failed' ? t('files.errors.searchFailed') : search.error)
let searchTimer = null
const editorPath = ref('')
const editorRef = ref(null)
const dirty = ref(false)
const saving = ref(false)
const mutationLocked = ref(false)
let mutationPending = false
const transfer = ref('')
const operationError = ref('')
const notice = ref('')
const guardOpen = ref(false)
const guardBusy = ref(false)
const prefs = { lineNumbers: true, wrap: false, tabSize: 4, fontSize: 13 }
let guardResolve = null
let disposed = false

const busy = computed(() => saving.value || transfer.value !== '' || mutationLocked.value)
const errorText = computed(() => {
  const message = operationError.value || directory.error
  if (message === 'invalid_container_path') return t('containers.invalidFilePath')
  return message === 'file_operation_failed' ? t('containers.fileOperationFailed') : message
})

async function navigate(path) {
  if (mutationLocked.value) return false
  const previousRoot = treeRoot.value
  const success = await nav.load(path)
  if (disposed) return false
  if (success) {
    clearSearch()
    activeDirectory.value = directory.path
    // Publish the root only after its validated snapshot is ready for FileTree.
    treeFs.prime(directory.path, directory.entries)
    treeRoot.value = directory.path
    if (treeReady.value && previousRoot === directory.path) await treeRef.value?.refreshDirectory(directory.path)
    treeReady.value = true
  }
  pathInput.value = activeDirectory.value
  return success
}

async function save() {
  if (!editorRef.value || saving.value) return false
  saving.value = true
  try {
    const saved = await editorRef.value.save()
    if (saved && !disposed) { dirty.value = false; notice.value = 'fileSaved' }
    return saved
  } finally { if (!disposed) saving.value = false }
}

function beforeLeave() {
  if (busy.value) return Promise.resolve(false)
  if (!dirty.value) return Promise.resolve(true)
  if (guardResolve) return Promise.resolve(false)
  guardOpen.value = true
  return new Promise((resolve) => { guardResolve = resolve })
}

async function resolveGuard(action) {
  if (guardBusy.value) return
  guardBusy.value = true
  let allowed = false
  try {
    allowed = action === 'discard' || (action === 'save' && await save())
  } finally {
    guardOpen.value = false
    guardBusy.value = false
    const resolve = guardResolve
    guardResolve = null
    resolve?.(allowed)
  }
}

async function openEntry(entry) {
  if (entry.isDir) { selectDirectory(entry.path); return }
  if (entry.isSymlink || entry.isSpecial || entry.path === editorPath.value) return
  if (!await beforeLeave() || disposed) { treeRef.value?.selectPath(editorPath.value); return }
  selectDirectory(containerParentPath(entry.path))
  dirty.value = false
  editorPath.value = entry.path
  notice.value = ''
}

function selectDirectory(path) {
  activeDirectory.value = path
  pathInput.value = path
}

function directoryToggled(path) { selectDirectory(path) }

async function refresh() {
  operationError.value = ''
  directory.error = ''
  if (!treeReady.value) return navigate(activeDirectory.value)
  await treeRef.value?.refresh()
  if (searching.value) await fileSearch.load(treeRoot.value, search.query.trim())
}

function clearSearch() {
  if (searchTimer) clearTimeout(searchTimer)
  search.query = ''
  fileSearch.clear()
}

function scheduleSearch() {
  if (searchTimer) clearTimeout(searchTimer)
  fileSearch.clear()
  if (!search.query.trim()) return
  search.loading = true
  searchTimer = setTimeout(() => { void fileSearch.load(treeRoot.value, search.query.trim()) }, 160)
}

async function createEntry(kind) {
  clearSearch()
  treeCollapsed.value = false
  await nextTick()
  treeRef.value?.[kind === 'file' ? 'newFile' : 'newFolder']()
}

async function beforeFileMutation(paths) {
  if (mutationPending || busy.value || disposed) return false
  mutationPending = true
  const affectsEditor = paths.some(path => editorPath.value === path || isDescendant(editorPath.value, path))
  const allowed = !affectsEditor || await beforeLeave()
  if (!allowed || disposed) { mutationPending = false; return false }
  mutationLocked.value = true
  return true
}

function afterFileMutation() {
  mutationLocked.value = false
  mutationPending = false
}

function onPathRenamed(from, to) {
  if (editorPath.value === from || isDescendant(editorPath.value, from)) {
    dirty.value = false
    editorPath.value = rewritePrefix(editorPath.value, from, to)
  }
  if (activeDirectory.value === from || isDescendant(activeDirectory.value, from)) selectDirectory(rewritePrefix(activeDirectory.value, from, to))
}

function onPathRemoved(path) {
  if (editorPath.value === path || isDescendant(editorPath.value, path)) { editorPath.value = ''; dirty.value = false }
  if (activeDirectory.value === path || isDescendant(activeDirectory.value, path)) selectDirectory(containerParentPath(path))
}

async function closeEditor() {
  if (!await beforeLeave() || disposed) return
  editorPath.value = ''
  dirty.value = false
}

async function upload() {
  if (busy.value) return
  transfer.value = 'upload'
  operationError.value = ''
  notice.value = ''
  const dir = activeDirectory.value
  try {
    const result = await UploadContainerFile(props.containerId, dir)
    if (disposed || result.cancelled) return
    notice.value = 'fileUploaded'
    await treeRef.value?.refreshDirectory(dir)
  } catch (error) {
    if (!disposed) operationError.value = nativeFileError(error) || 'file_operation_failed'
  } finally { if (!disposed) transfer.value = '' }
}

async function download() {
  if (busy.value || !editorPath.value) return
  transfer.value = 'download'
  operationError.value = ''
  notice.value = ''
  try {
    const result = await DownloadContainerFile(props.containerId, editorPath.value)
    if (!disposed && !result.cancelled) notice.value = 'fileDownloaded'
  } catch (error) {
    if (!disposed) operationError.value = nativeFileError(error) || 'file_operation_failed'
  } finally { if (!disposed) transfer.value = '' }
}

function beforeUnload(event) {
  if (dirty.value) { event.preventDefault(); event.returnValue = '' }
}

function onDirtyChange(value) {
  dirty.value = value
  if (value) notice.value = ''
}

onMounted(() => { void navigate('/'); window.addEventListener('beforeunload', beforeUnload) })
watch(() => [search.query.trim(), treeRoot.value], scheduleSearch)
watch(() => props.containerState, (state) => { if (state === 'running') void refresh() })
onBeforeUnmount(() => {
  disposed = true
  nav.dispose()
  fileSearch.dispose()
  if (searchTimer) clearTimeout(searchTimer)
  guardResolve?.(false)
  guardResolve = null
  window.removeEventListener('beforeunload', beforeUnload)
})
defineExpose({ beforeLeave, hasUnsavedChanges: () => dirty.value })
</script>

<template>
  <section class="container-files fe-scope">
    <form class="file-toolbar" @submit.prevent="navigate(pathInput)">
      <AppButton variant="secondary" size="sm" iconOnly :disabled="activeDirectory === '/' || directory.loading" :title="t('containers.parentDirectory')" :aria-label="t('containers.parentDirectory')" @click="navigate(containerParentPath(activeDirectory))"><template #icon><AppIcon :icon="ArrowUp" :size="14" /></template></AppButton>
      <input v-model="pathInput" class="file-path" :aria-label="t('containers.containerPath')" spellcheck="false" />
      <AppButton type="submit" variant="secondary" size="sm" :disabled="directory.loading">{{ t('containers.openDirectory') }}</AppButton>
      <AppButton variant="secondary" size="sm" iconOnly :disabled="directory.loading" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="refresh"><template #icon><AppIcon :icon="RefreshCw" :size="14" /></template></AppButton>
      <AppButton variant="secondary" size="sm" :disabled="busy || directory.loading || containerState !== 'running'" @click="upload"><template #icon><AppIcon :icon="Upload" :size="14" /></template>{{ t(transfer === 'upload' ? 'containers.uploading' : 'containers.uploadFile') }}</AppButton>
    </form>
    <div v-if="containerState !== 'running'" class="file-notice">{{ t('containers.filesRequireRunning') }}</div>
    <div v-if="errorText" class="file-error" role="alert">{{ errorText }}</div>
    <div v-if="notice" class="file-notice" role="status">{{ t(`containers.${notice}`) }}</div>
    <div class="file-layout" :class="{ 'tree-collapsed': treeCollapsed }">
      <aside class="file-list" :aria-label="t('containers.files')" :aria-busy="directory.loading">
        <FileTreeHeader v-model:query="search.query" :collapsed="treeCollapsed" :can-create="containerState === 'running' && treeReady && !busy" :new-file-title="t('files.actions.newFile')" :new-folder-title="t('files.actions.newFolder')" @toggle-tree="treeCollapsed = !treeCollapsed" @new-file="createEntry('file')" @new-folder="createEntry('folder')" @refresh="refresh" />
        <FileSearchResults v-if="searching && !treeCollapsed" :results="search.matches" :loading="search.loading" :error="searchErrorText" :truncated="search.truncated" :active-path="editorPath" :directories-disabled="false" @select="entry => entry.isDir ? navigate(entry.path) : openEntry(entry)" />
        <div v-if="directory.loading && !treeCollapsed" class="file-hint">{{ t('files.loading') }}</div>
        <FileTree v-if="treeReady" v-show="!searching && !treeCollapsed" class="tree-mount" ref="treeRef" :fs="treeFs" :root="treeRoot" :show-hidden="true" :disabled-title="t('containers.regularFilesOnly')" :empty-text="t('containers.emptyDirectory')" @file-clicked="openEntry({ path: $event })" @dir-toggled="directoryToggled" :before-mutation="beforeFileMutation" :after-mutation="afterFileMutation" @path-renamed="onPathRenamed" @path-removed="onPathRemoved" />
      </aside>
      <main class="file-content">
        <template v-if="editorPath">
          <div class="editor-header">
            <span class="editor-path" :title="editorPath">{{ editorPath }}<span v-if="dirty" class="dirty-marker"> ●</span></span>
            <AppButton variant="secondary" size="sm" :disabled="busy" @click="download"><template #icon><AppIcon :icon="Download" :size="14" /></template>{{ t(transfer === 'download' ? 'containers.downloading' : 'containers.downloadFile') }}</AppButton>
            <AppButton variant="primary" size="sm" :disabled="!dirty || busy" @click="save"><template #icon><AppIcon :icon="Save" :size="14" /></template>{{ t(saving ? 'common.saving' : 'common.save') }}</AppButton>
            <AppButton variant="secondary" size="sm" iconOnly :disabled="busy" :title="t('common.close')" :aria-label="t('common.close')" @click="closeEditor"><template #icon><AppIcon :icon="X" :size="14" /></template></AppButton>
          </div>
          <div class="editor-body" :inert="mutationLocked || undefined"><CodeEditor :key="editorPath" ref="editorRef" :fs="fs" :path="editorPath" :prefs="prefs" :theme="theme" @dirty-change="onDirtyChange" /></div>
        </template>
        <div v-else class="file-empty"><AppIcon :icon="Folder" :size="24" /><span>{{ t('files.selectFile') }}</span><span class="file-hint">{{ t('containers.regularFilesOnly') }}</span></div>
      </main>
    </div>
    <FileConfirmDialog v-if="guardOpen" :title="t('files.unsavedTitle', { name: editorPath.split('/').pop() })" :message="t('containers.unsavedFileMessage')" :buttons="[{ id: 'cancel' }, { id: 'discard', kind: 'danger' }, { id: 'save', kind: 'primary' }]" @resolve="resolveGuard" />
  </section>
</template>

<style scoped>
.container-files { display: flex; flex: 1; flex-direction: column; min-height: 0; min-width: 0; }
.file-toolbar { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-4) var(--space-5); border-bottom: 1px solid var(--border); }
.file-path { min-width: 60px; flex: 1; height: 30px; border: 1px solid var(--border-strong); border-radius: var(--radius-md); background: var(--surface); color: var(--text); padding: 0 var(--space-4); font: inherit; font-family: var(--font-mono); font-size: var(--fs-sm); }
.file-path:focus { outline: 1px solid var(--accent); }
.file-layout { display: grid; grid-template-columns: minmax(180px, 30%) minmax(0, 1fr); flex: 1; min-height: 0; }
.file-list { min-width: 0; min-height: 0; overflow: hidden; border-right: 1px solid var(--border); display: flex; flex-direction: column; }
.tree-mount { flex: 1; min-height: 0; overflow: auto; }
.file-layout.tree-collapsed { grid-template-columns: 24px minmax(0, 1fr); }
.file-content { min-width: 0; min-height: 0; display: flex; flex-direction: column; }
.editor-header { display: flex; align-items: center; gap: var(--space-3); min-height: 42px; padding: var(--space-3) var(--space-4); border-bottom: 1px solid var(--border); }
.editor-path { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-family: var(--font-mono); font-size: var(--fs-sm); color: var(--text-secondary); }
.dirty-marker { color: var(--accent); }
.editor-body { flex: 1; min-height: 0; overflow: hidden; }
.file-empty { display: flex; flex: 1; align-items: center; justify-content: center; flex-direction: column; gap: var(--space-5); padding: var(--space-6); color: var(--text-subtle); font-size: var(--fs-sm); text-align: center; }
.file-hint, .file-notice, .file-error { padding: var(--space-3) var(--space-4); font-size: var(--fs-sm); overflow-wrap: anywhere; }
.file-hint, .file-notice { color: var(--text-subtle); }
.file-error { color: var(--danger); border-bottom: 1px solid var(--border); white-space: pre-wrap; }
@media (max-width: 1000px) { .file-toolbar { flex-wrap: wrap; } .file-layout { grid-template-columns: minmax(140px, 32%) minmax(0, 1fr); } }
</style>
