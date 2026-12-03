<script setup>
import { useI18n } from 'vue-i18n'
import { ref, reactive, computed, onMounted, onBeforeUnmount, watch, nextTick } from 'vue'
import { useTheme } from '../composables/useTheme'
import FileTree from './fileExplorer/FileTree.vue'
import FileTreeHeader from './fileExplorer/FileTreeHeader.vue'
import FileSearchResults from './fileExplorer/FileSearchResults.vue'
import FileEditor from './fileExplorer/FileEditor.vue'
import EditorTabs from './fileExplorer/EditorTabs.vue'
import EditorToolbar from './fileExplorer/EditorToolbar.vue'
import EditorStatusBar from './fileExplorer/EditorStatusBar.vue'
import EditorPrefsPanel from './fileExplorer/EditorPrefsPanel.vue'
import FileConfirmDialog from './fileExplorer/FileConfirmDialog.vue'
import { createProjectFSBridge } from './fileExplorer/fsBridge'
import { readPrefs, writePrefs } from './fileExplorer/editorPrefs.js'
import {
  activateTab,
  closeTab,
  createTabsState,
  findTab,
  neighborTab,
  openTab,
  removePath,
  renamePath,
  setTabDirty,
  setTabViewMode,
} from './fileExplorer/editorTabs.js'
import { baseName, rewritePrefix } from './fileExplorer/pathOps.js'
import './fileExplorer/theme-bridge.css'

const { t } = useI18n()

const props = defineProps({ projectId: { type: String, required: true } })

const { resolvedTheme } = useTheme()
const activeTheme = ref(resolvedTheme.value)
let themeObserver = null

// 懒加载文件树:每个项目一个 fsBridge(相对项目根的 relPath)。
const fs = computed(() => createProjectFSBridge(props.projectId))

// FileEditor 主题:App 的 dark → CodeMirror 的 dimmed。
const editorTheme = computed(() => (activeTheme.value === 'dark' ? 'dimmed' : 'light'))

const storage = typeof localStorage === 'undefined' ? null : localStorage
const prefs = reactive(readPrefs(storage))
const prefsOpen = ref(false)
// CodeEditor 只认这四项;showHidden 是文件树的事,不传下去。
const editorPrefs = computed(() => ({
  lineNumbers: prefs.lineNumbers,
  wrap: prefs.wrap,
  tabSize: prefs.tabSize,
  fontSize: prefs.fontSize,
}))

function updatePrefs(patch) {
  const next = writePrefs(storage, { ...prefs, ...patch })
  Object.assign(prefs, next)
}

// 标签页:切走的标签留在内存里(每个标签一个常驻 FileEditor,用 v-show 隐藏),
// 只有关闭标签时才拦截未保存改动。
const tabs = ref(createTabsState())
const activePath = computed(() => tabs.value.activePath)
const activeTab = computed(() => findTab(tabs.value, activePath.value))
// 每个标签自己的光标位置与预览类型,切回来时状态栏/工具栏不闪。
const cursors = reactive({})
const kinds = reactive({})

const treeRef = ref(null)
const statusBarRef = ref(null)
const editorRefs = new Map()
const closeGuard = ref(null)

const searchQuery = ref('')
const searchResults = ref([])
const searchLoading = ref(false)
const searchError = ref('')
const searchTruncated = ref(false)
let searchTimer = null
let searchGeneration = 0

const trimmedSearchQuery = computed(() => searchQuery.value.trim())
const searching = computed(() => trimmedSearchQuery.value.length > 0)

// 左侧文件树面板收起(腾空间给预览);偏好持久化。
const treeCollapsed = ref(storage?.getItem('fileBrowser.treeCollapsed') === '1')
function toggleTree() {
  treeCollapsed.value = !treeCollapsed.value
  storage?.setItem('fileBrowser.treeCollapsed', treeCollapsed.value ? '1' : '0')
}

/* ------------------------------------------------------------ 标签页操作 */

function setEditorRef(path, el) {
  if (el) editorRefs.set(path, el)
  else editorRefs.delete(path)
}

function openPath(path) {
  if (!path) return
  tabs.value = openTab(tabs.value, path)
}

function activate(path) {
  tabs.value = activateTab(tabs.value, path)
  void nextTick(() => editorRefs.get(path)?.focus?.())
}

// requestClose 是关闭标签的唯一入口:脏标签先弹「保存 / 不保存 / 取消」。
function requestClose(path) {
  const tab = findTab(tabs.value, path)
  if (!tab) return
  if (tab.dirty) {
    closeGuard.value = path
    return
  }
  forceClose(path)
}

function forceClose(path) {
  tabs.value = closeTab(tabs.value, path)
  delete cursors[path]
  delete kinds[path]
  editorRefs.delete(path)
}

async function resolveCloseGuard(id) {
  const path = closeGuard.value
  closeGuard.value = null
  if (!path || id === 'cancel') return
  if (id === 'save') {
    const saved = await editorRefs.get(path)?.save?.()
    if (!saved) return // 保存失败(冲突/权限)就把标签留着,别把改动吞了
  }
  forceClose(path)
}

function onDirtyChange(path, dirty) {
  tabs.value = setTabDirty(tabs.value, path, dirty)
}

function onCursorChange(path, pos) {
  cursors[path] = pos
}

function onKindChange(path, kind) {
  kinds[path] = kind
}

const activeKind = computed(() => kinds[activePath.value] ?? null)
const canRender = computed(() => activeKind.value === 'markdown' || activeKind.value === 'svg')
const isCodeView = computed(() => {
  if (activeKind.value === 'code') return true
  return canRender.value && activeTab.value?.viewMode === 'code'
})
const activeCursor = computed(() => cursors[activePath.value] ?? { line: 1, column: 1, selected: 0, lines: 1 })

const kindLabel = computed(() => activeKind.value ? t(`files.previewKind.${activeKind.value}`) : '')

function toggleViewMode() {
  const tab = activeTab.value
  if (!tab) return
  tabs.value = setTabViewMode(tabs.value, tab.path, tab.viewMode === 'code' ? 'render' : 'code')
}

function saveActive() {
  void editorRefs.get(activePath.value)?.save?.()
}

function revertActive() {
  editorRefs.get(activePath.value)?.revert?.()
}

function gotoLine(line) {
  editorRefs.get(activePath.value)?.gotoLine?.(line)
}

async function revealActive() {
  if (!activePath.value) return
  try {
    await fs.value.reveal(activePath.value)
  } catch (err) {
    treeError.value = (typeof err === 'string' ? err : err?.message) || { code: 'revealFailed' }
  }
}

/* ---------------------------------------------------- 文件树回调与错误 */

const treeError = ref('')
const treeErrorText = computed(() => typeof treeError.value === 'string'
  ? treeError.value : t(`files.errors.${treeError.value.code}`, { name: treeError.value.name }))
const searchErrorText = computed(() => typeof searchError.value === 'string'
  ? searchError.value : t(`files.errors.${searchError.value.code}`))

function onTreeError(message) {
  treeError.value = message
}

// 重命名/移动之后标签要跟着走,光标与类型缓存也一起搬。
function onPathRenamed(from, to) {
  tabs.value = renamePath(tabs.value, from, to)
  for (const map of [cursors, kinds]) {
    for (const key of Object.keys(map)) {
      const next = rewritePrefix(key, from, to)
      if (next === key) continue
      map[next] = map[key]
      delete map[key]
    }
  }
}

function onPathRemoved(path) {
  tabs.value = removePath(tabs.value, path)
  for (const map of [cursors, kinds]) {
    for (const key of Object.keys(map)) {
      if (key === path || key.startsWith(path + '/')) delete map[key]
    }
  }
}

/* ---------------------------------------------------------------- 搜索 */

function clearSearch() {
  searchQuery.value = ''
  searchResults.value = []
  searchError.value = ''
  searchTruncated.value = false
  searchLoading.value = false
}

function onSearchResultClick(result) {
  if (!result || result.isDir) return
  openPath(result.path)
}

function resetSearchResults() {
  searchResults.value = []
  searchError.value = ''
  searchTruncated.value = false
  searchLoading.value = false
}

function scheduleSearch() {
  if (searchTimer) {
    clearTimeout(searchTimer)
    searchTimer = null
  }
  const query = trimmedSearchQuery.value
  const bridge = fs.value
  const request = ++searchGeneration
  if (!query) {
    resetSearchResults()
    return
  }
  searchLoading.value = true
  searchError.value = ''
  searchTimer = setTimeout(() => {
    void runSearch(bridge, query, request)
  }, 160)
}

async function runSearch(bridge, query, request) {
  try {
    const result = await bridge.searchPaths(query, 100)
    if (request !== searchGeneration || fs.value !== bridge || trimmedSearchQuery.value !== query) return
    searchResults.value = result.matches || []
    searchTruncated.value = !!result.truncated
    searchError.value = ''
  } catch (err) {
    if (request !== searchGeneration || fs.value !== bridge || trimmedSearchQuery.value !== query) return
    searchResults.value = []
    searchTruncated.value = false
    searchError.value = (typeof err === 'string' ? err : err?.message) || { code: 'searchFailed' }
  } finally {
    if (request === searchGeneration && fs.value === bridge && trimmedSearchQuery.value === query) {
      searchLoading.value = false
    }
  }
}

/* ------------------------------------------------------------ 快捷键 */

function onKeydown(e) {
  const mod = e.ctrlKey || e.metaKey
  if (!mod) return
  const key = e.key.toLowerCase()
  if (key === 's') {
    if (!activePath.value) return
    e.preventDefault()
    saveActive()
    return
  }
  if (key === 'w') {
    if (!activePath.value) return
    e.preventDefault()
    requestClose(activePath.value)
    return
  }
  if (key === 'g') {
    if (!activePath.value || !isCodeView.value) return
    e.preventDefault()
    statusBarRef.value?.openGoto?.()
    return
  }
  // Ctrl/Cmd + PageUp/PageDown 在标签间走。
  if (e.key === 'PageDown' || e.key === 'PageUp') {
    const next = neighborTab(tabs.value, e.key === 'PageDown' ? 1 : -1)
    if (!next) return
    e.preventDefault()
    activate(next)
  }
}

function documentTheme() {
  if (typeof document === 'undefined') return resolvedTheme.value
  const value = document.documentElement.getAttribute('data-theme')
  return value === 'dark' || value === 'light' ? value : resolvedTheme.value
}

function syncActiveTheme() {
  activeTheme.value = documentTheme()
}

watch(resolvedTheme, syncActiveTheme)
watch(() => [trimmedSearchQuery.value, fs.value], scheduleSearch)
// 换项目 = 换一套标签。内容都在各自的 CodeEditor 里,跟着卸载。
watch(() => props.projectId, () => {
  tabs.value = createTabsState()
  editorRefs.clear()
  for (const key of Object.keys(cursors)) delete cursors[key]
  for (const key of Object.keys(kinds)) delete kinds[key]
  treeError.value = ''
  clearSearch()
})

onMounted(() => {
  syncActiveTheme()
  themeObserver = new MutationObserver(syncActiveTheme)
  themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
  window.addEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => {
  searchGeneration++
  if (searchTimer) clearTimeout(searchTimer)
  if (themeObserver) themeObserver.disconnect()
  window.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div class="file-browser fe-scope" :class="{ 'tree-collapsed': treeCollapsed }">
    <div class="tree-col">
      <FileTreeHeader v-model:query="searchQuery" :collapsed="treeCollapsed" @toggle-tree="toggleTree" @new-file="clearSearch(); treeRef?.newFile()" @new-folder="clearSearch(); treeRef?.newFolder()" @refresh="treeRef?.refresh(); scheduleSearch()" />
      <FileSearchResults v-if="searching && !treeCollapsed" :results="searchResults" :loading="searchLoading" :error="searchErrorText" :truncated="searchTruncated" :active-path="activePath" @select="onSearchResultClick" />
      <FileTree
        v-show="!treeCollapsed && !searching"
        ref="treeRef"
        class="tree-mount"
        :fs="fs"
        root=""
        :show-hidden="prefs.showHidden"
        @file-clicked="openPath"
        @path-renamed="onPathRenamed"
        @path-removed="onPathRemoved"
        @error="onTreeError"
      />
    </div>
    <div class="preview-col">
      <EditorTabs
        v-if="tabs.tabs.length"
        :tabs="tabs.tabs"
        :active-path="activePath"
        @activate="activate"
        @close="requestClose"
      />
      <div v-if="!activePath" class="msg">{{ t('files.selectFile') }}</div>
      <template v-else>
        <EditorToolbar
          :path="activePath"
          :dirty="!!activeTab?.dirty"
          :can-render="canRender"
          :view-mode="activeTab?.viewMode ?? 'code'"
          :editable="isCodeView"
          @save="saveActive"
          @revert="revertActive"
          @toggle-view="toggleViewMode"
          @reveal="revealActive"
          @open-prefs="prefsOpen = true"
        />
        <div class="editor-stack">
          <!-- 每个标签一个常驻实例:切标签不重载,未保存的改动留在内存里。 -->
          <FileEditor
            v-for="tab in tabs.tabs"
            :key="tab.path"
            v-show="tab.path === activePath"
            :ref="(el) => setEditorRef(tab.path, el)"
            class="editor-host"
            :fs="fs"
            :path="tab.path"
            :prefs="editorPrefs"
            :theme="editorTheme"
            :view-mode="tab.viewMode"
            @dirty-change="(v) => onDirtyChange(tab.path, v)"
            @cursor-change="(p) => onCursorChange(tab.path, p)"
            @kind-change="(k) => onKindChange(tab.path, k)"
          />
        </div>
        <EditorStatusBar
          ref="statusBarRef"
          :line="activeCursor.line"
          :column="activeCursor.column"
          :selected="activeCursor.selected"
          :lines="activeCursor.lines"
          :show-cursor="isCodeView"
          :kind-label="kindLabel"
          @goto="gotoLine"
        />
      </template>
      <div v-if="treeError" class="browser-error" data-test="file-browser-error">{{ treeErrorText }}</div>
    </div>

    <EditorPrefsPanel
      v-if="prefsOpen"
      :prefs="prefs"
      @update="updatePrefs"
      @close="prefsOpen = false"
    />

    <FileConfirmDialog
      v-if="closeGuard"
      :title="t('files.unsavedTitle', { name: baseName(closeGuard) })"
      :message="t('files.unsavedMessage')"
      :buttons="[
        { id: 'save', kind: 'primary' },
        { id: 'discard', kind: 'danger' },
        { id: 'cancel', kind: 'secondary' },
      ]"
      @resolve="resolveCloseGuard"
    />
  </div>
</template>

<style scoped>
.file-browser { display: grid; grid-template-columns: minmax(200px, 300px) 1fr; gap: var(--space-2); height: 100%; min-height: 0; }
.file-browser.tree-collapsed { grid-template-columns: 24px 1fr; }
.tree-col { overflow: hidden; border-right: 1px solid var(--border); display: flex; flex-direction: column; min-height: 0; }
.tree-mount { flex: 1; min-height: 0; overflow: auto; }
.preview-col { display: flex; flex-direction: column; overflow: hidden; min-width: 0; min-height: 0; }
.editor-stack { position: relative; flex: 1; min-width: 0; min-height: 0; overflow: hidden; }
.editor-host { position: absolute; inset: 0; min-width: 0; min-height: 0; overflow: hidden; }
.msg { padding: var(--space-2); color: var(--text-muted); font-size: var(--fs-sm); }
.browser-error { padding: var(--space-1) var(--space-2); border-top: 1px solid var(--border); color: var(--danger); font-size: var(--fs-xs); }
</style>
