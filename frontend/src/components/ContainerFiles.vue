<script setup>
import { ref, reactive, computed, onMounted, onBeforeUnmount, watch, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUp, Download, Upload, RefreshCw, Folder, File, Link, Save, X } from 'lucide-vue-next'
import AppButton from './ui/AppButton.vue'
import AppIcon from './ui/AppIcon.vue'
import FileConfirmDialog from './fileExplorer/FileConfirmDialog.vue'
import { useTheme } from '../composables/useTheme'
import { createDirectoryNavigator, createContainerEditorBridge, containerParentPath, nativeFileError } from '../containerFiles.js'
import { ListContainerFiles, ReadContainerFile, WriteContainerFile, UploadContainerFile, DownloadContainerFile } from '../../wailsjs/go/main/App'
import './fileExplorer/theme-bridge.css'

const CodeEditor = defineAsyncComponent(() => import('./fileExplorer/CodeEditor.vue'))

const props = defineProps({ containerId: { type: String, required: true }, containerState: { type: String, default: '' } })
const { t } = useI18n()
const { resolvedTheme } = useTheme()
const theme = computed(() => resolvedTheme.value === 'dark' ? 'dimmed' : 'light')
const directory = reactive({ path: '/', entries: [], loading: false, error: '' })
const nav = createDirectoryNavigator((path) => ListContainerFiles(props.containerId, path), directory)
const fs = createContainerEditorBridge({ ReadContainerFile, WriteContainerFile }, props.containerId)
const pathInput = ref('/')
const editorPath = ref('')
const editorRef = ref(null)
const dirty = ref(false)
const saving = ref(false)
const transfer = ref('')
const operationError = ref('')
const notice = ref('')
const guardOpen = ref(false)
const guardBusy = ref(false)
const prefs = { lineNumbers: true, wrap: false, tabSize: 4, fontSize: 13 }
let guardResolve = null
let disposed = false

const busy = computed(() => saving.value || transfer.value !== '')
const errorText = computed(() => {
  const message = operationError.value || directory.error
  if (message === 'invalid_container_path') return t('containers.invalidFilePath')
  return message === 'file_operation_failed' ? t('containers.fileOperationFailed') : message
})

async function navigate(path) {
  const success = await nav.load(path)
  if (!disposed) pathInput.value = directory.path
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
  if (entry.isDir) return navigate(entry.path)
  if (entry.isSymlink || entry.isSpecial || entry.path === editorPath.value) return
  if (!await beforeLeave() || disposed) return
  dirty.value = false
  editorPath.value = entry.path
  notice.value = ''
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
  const dir = directory.path
  try {
    const result = await UploadContainerFile(props.containerId, dir)
    if (disposed || result.cancelled) return
    notice.value = 'fileUploaded'
    if (dir === directory.path) await navigate(dir)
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
watch(() => props.containerState, (state) => { if (state === 'running') void navigate(directory.path) })
onBeforeUnmount(() => {
  disposed = true
  nav.dispose()
  guardResolve?.(false)
  guardResolve = null
  window.removeEventListener('beforeunload', beforeUnload)
})
defineExpose({ beforeLeave, hasUnsavedChanges: () => dirty.value })
</script>

<template>
  <section class="container-files">
    <form class="file-toolbar" @submit.prevent="navigate(pathInput)">
      <AppButton variant="secondary" size="sm" iconOnly :disabled="directory.path === '/' || directory.loading" :title="t('containers.parentDirectory')" :aria-label="t('containers.parentDirectory')" @click="navigate(containerParentPath(directory.path))"><template #icon><AppIcon :icon="ArrowUp" :size="14" /></template></AppButton>
      <input v-model="pathInput" class="file-path" :aria-label="t('containers.containerPath')" spellcheck="false" />
      <AppButton type="submit" variant="secondary" size="sm" :disabled="directory.loading">{{ t('containers.openDirectory') }}</AppButton>
      <AppButton variant="secondary" size="sm" iconOnly :disabled="directory.loading" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="navigate(directory.path)"><template #icon><AppIcon :icon="RefreshCw" :size="14" /></template></AppButton>
      <AppButton variant="secondary" size="sm" :disabled="busy || directory.loading || containerState !== 'running'" @click="upload"><template #icon><AppIcon :icon="Upload" :size="14" /></template>{{ t(transfer === 'upload' ? 'containers.uploading' : 'containers.uploadFile') }}</AppButton>
    </form>
    <div v-if="containerState !== 'running'" class="file-notice">{{ t('containers.filesRequireRunning') }}</div>
    <div v-if="errorText" class="file-error" role="alert">{{ errorText }}</div>
    <div v-if="notice" class="file-notice" role="status">{{ t(`containers.${notice}`) }}</div>
    <div class="file-layout">
      <aside class="file-list" :aria-label="t('containers.files')" :aria-busy="directory.loading">
        <div v-if="directory.loading" class="file-hint">{{ t('files.loading') }}</div>
        <button v-for="entry in directory.entries" :key="entry.path" type="button" class="file-row" :class="{ active: editorPath === entry.path }" :disabled="entry.isSymlink || entry.isSpecial" :title="entry.isSymlink || entry.isSpecial ? t('containers.regularFilesOnly') : entry.name" @click="openEntry(entry)">
          <AppIcon :icon="entry.isSymlink ? Link : entry.isDir ? Folder : File" :size="14" />
          <span class="file-name">{{ entry.name }}</span>
          <span v-if="!entry.isDir" class="file-size">{{ entry.size == null ? '' : t('containers.fileBytes', { size: entry.size.toLocaleString() }) }}</span>
        </button>
        <div v-if="!directory.loading && !directory.error && !directory.entries.length" class="file-hint">{{ t('containers.emptyDirectory') }}</div>
      </aside>
      <main class="file-content">
        <template v-if="editorPath">
          <div class="editor-header">
            <span class="editor-path" :title="editorPath">{{ editorPath }}<span v-if="dirty" class="dirty-marker"> ●</span></span>
            <AppButton variant="secondary" size="sm" :disabled="busy" @click="download"><template #icon><AppIcon :icon="Download" :size="14" /></template>{{ t(transfer === 'download' ? 'containers.downloading' : 'containers.downloadFile') }}</AppButton>
            <AppButton variant="primary" size="sm" :disabled="!dirty || busy" @click="save"><template #icon><AppIcon :icon="Save" :size="14" /></template>{{ t(saving ? 'common.saving' : 'common.save') }}</AppButton>
            <AppButton variant="secondary" size="sm" iconOnly :disabled="busy" :title="t('common.close')" :aria-label="t('common.close')" @click="closeEditor"><template #icon><AppIcon :icon="X" :size="14" /></template></AppButton>
          </div>
          <div class="editor-body"><CodeEditor :key="editorPath" ref="editorRef" :fs="fs" :path="editorPath" :prefs="prefs" :theme="theme" @dirty-change="onDirtyChange" /></div>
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
.file-list { min-width: 0; overflow: auto; border-right: 1px solid var(--border); padding: var(--space-3); }
.file-row { width: 100%; display: flex; align-items: center; gap: var(--space-3); min-height: 30px; padding: var(--space-2) var(--space-3); background: transparent; color: var(--text-secondary); border: 0; border-radius: var(--radius-sm); cursor: pointer; text-align: left; font: inherit; font-size: var(--fs-sm); }
.file-row:hover { background: var(--elevated); }
.file-row.active { background: var(--selection-bg); color: var(--selection-fg); }
.file-row:disabled { opacity: .55; cursor: default; }
.file-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; flex: 1; }
.file-size { flex-shrink: 0; font-size: var(--fs-xs); color: var(--text-subtle); }
.file-content { min-width: 0; min-height: 0; display: flex; flex-direction: column; }
.editor-header { display: flex; align-items: center; gap: var(--space-3); min-height: 42px; padding: var(--space-3) var(--space-4); border-bottom: 1px solid var(--border); }
.editor-path { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-family: var(--font-mono); font-size: var(--fs-sm); color: var(--text-secondary); }
.dirty-marker { color: var(--accent); }
.editor-body { flex: 1; min-height: 0; overflow: hidden; }
.file-empty { display: flex; flex: 1; align-items: center; justify-content: center; flex-direction: column; gap: var(--space-5); padding: var(--space-6); color: var(--text-subtle); font-size: var(--fs-sm); text-align: center; }
.file-hint, .file-notice, .file-error { padding: var(--space-3) var(--space-4); font-size: var(--fs-sm); overflow-wrap: anywhere; }
.file-hint, .file-notice { color: var(--text-subtle); }
.file-error { color: var(--danger); border-bottom: 1px solid var(--border); white-space: pre-wrap; }
@media (max-width: 1000px) { .file-toolbar { flex-wrap: wrap; } .file-layout { grid-template-columns: minmax(140px, 32%) minmax(0, 1fr); } .file-size { display: none; } }
</style>
