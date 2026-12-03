<script lang="ts" setup>
import { useI18n } from "vue-i18n";
import { computed, nextTick, ref, watch, onMounted, onBeforeUnmount } from "vue";
import FileTreeNode from "./FileTreeNode.vue";
import ConfirmDialog from "./FileConfirmDialog.vue";
import InlineEditRow from "./InlineEditRow.vue";
import type { FileSystemBridge, TreeFileSystemBridge, FileTreeOperations } from "./fsBridge";
import { baseName, isDescendant, joinPath, parentDir, targetDirFor } from "./pathOps.js";
import { fileClipboard, containerFileClipboard, planDrop, planPaste } from "./fileClipboard.js";
import { placeMenu } from "./menuPlacement.js";
import {
  findRow,
  flattenVisible,
  moveFocus,
  rangePaths,
  toggleSelection,
  treeKeyAction,
} from "./treeKeyboard.js";

const { t } = useI18n();

interface DirEntry {
  name: string;
  isDir: boolean;
  size?: number;
  modTime?: number;
  disabled?: boolean;
}

interface TreeNode {
  path: string;
  name: string;
  isDir: boolean;
  disabled?: boolean;
  loading?: boolean;
  expanded: boolean;
  children: TreeNode[] | null;
}

const props = defineProps<{
  fs: TreeFileSystemBridge;
  root: string;
  showHidden: boolean;
  disabledTitle?: string;
  emptyText?: string;
  afterMutation?: () => void;
  beforeMutation?: (paths: string[], kind: "rename" | "remove" | "move") => Promise<boolean>;
}>();

const browseOnly = computed(() => props.fs.browseOnly === true);
const canMutate = computed(() => !browseOnly.value ||
  ["createFile", "mkdir", "rename", "remove", "copyFrom", "moveFrom"].every(key => typeof props.fs[key as keyof typeof props.fs] === "function"));
function operationsFS(): FileTreeOperations {
  if (!canMutate.value) throw new Error("File operations are unavailable");
  return props.fs as FileTreeOperations;
}
function projectFS(): FileSystemBridge {
  if (props.fs.browseOnly) throw new Error("Project operations are unavailable");
  return props.fs;
}
function sourceId() { return props.fs.browseOnly ? props.fs.identity : props.fs.projectId; }
const clipboard = computed(() => props.fs.browseOnly ? containerFileClipboard : fileClipboard);
function nodeTargetDir(node: TreeNode | null) { return targetDirFor(node) || props.root; }
async function allowMutation(paths: string[], kind: "rename" | "remove" | "move") {
  return !props.beforeMutation || await props.beforeMutation(paths, kind);
}

const emit = defineEmits<{
  (e: "file-clicked", path: string): void;
  (e: "file-double-clicked", path: string): void;
  (e: "dir-toggled", path: string, expanded: boolean): void;
  /** 路径被重命名或同项目内移动;编辑器标签要跟着改写。 */
  (e: "path-renamed", from: string, to: string): void;
  /** 路径被删除;编辑器要关掉它和它下面的标签。 */
  (e: "path-removed", path: string): void;
  (e: "error", message: TreeError): void;
}>();

type ContextMenuAnchor = {
  x: number;
  y: number;
  node: TreeNode | null; // null = 空白区/根
  level: number;
  shift: boolean;
};
const menu = ref<ContextMenuAnchor | null>(null);
const menuRef = ref<HTMLDivElement | null>(null);
// 菜单先以点击点为准渲染但不可见,量到真实尺寸后再定位 —— 高度取决于菜单项
// 多少(根菜单和节点菜单不一样长),只能实测,不能写死。
const menuStyle = ref<Record<string, string>>({ visibility: "hidden" });

watch(menu, async (anchor) => {
  if (!anchor) return;
  menuStyle.value = { left: `${anchor.x}px`, top: `${anchor.y}px`, visibility: "hidden" };
  await nextTick();
  const el = menuRef.value;
  if (!el || menu.value !== anchor) return;
  const rect = el.getBoundingClientRect();
  const placed = placeMenu(
    { x: anchor.x, y: anchor.y },
    { width: rect.width, height: rect.height },
    { width: window.innerWidth, height: window.innerHeight },
  );
  menuStyle.value = {
    left: `${placed.left}px`,
    top: `${placed.top}px`,
    maxHeight: `${placed.maxHeight}px`,
    visibility: "visible",
  };
});

type InlineIntent =
  | { kind: "newFile"; parentPath: string; parentLevel: number }
  | { kind: "newFolder"; parentPath: string; parentLevel: number }
  | { kind: "rename"; node: TreeNode; level: number };
const inlineIntent = ref<InlineIntent | null>(null);

type DeleteConfirmSpec = { nodes: TreeNode[]; mode: "trash" | "hard" };
const deleteConfirm = ref<DeleteConfirmSpec | null>(null);

const rootNodes = ref<TreeNode[]>([]);
const loading = ref(false);
const selectedPaths = ref<Set<string>>(new Set());
const focusedPath = ref<string>("");
const selectionAnchor = ref<string>("");
const cutPaths = ref<Set<string>>(new Set());
const dropTarget = ref<string>("");
const rootDropActive = ref(false);
type TreeError = string | { code: string; name?: string };
const treeError = ref<TreeError>("");
const treeErrorText = computed(() => typeof treeError.value === "string"
  ? treeError.value : t(`files.errors.${treeError.value.code}`, { name: treeError.value.name }));
const clipboardEntry = ref(clipboard.value.read());
const canPaste = computed(() => !!clipboardEntry.value && (!browseOnly.value || clipboardEntry.value.projectId === sourceId()));
const wrapRef = ref<HTMLDivElement | null>(null);

let dragItems: Array<{ path: string; isDir: boolean }> = [];
let errorTimer: ReturnType<typeof setTimeout> | null = null;
let offClipboard: () => void = () => {};

function errorMessage(err: unknown): TreeError {
  return (typeof err === "string" ? err : (err as Error)?.message) || { code: "operationFailed" };
}

function showError(message: TreeError) {
  treeError.value = message;
  emit("error", message);
  if (errorTimer) clearTimeout(errorTimer);
  errorTimer = setTimeout(() => { treeError.value = ""; }, 6000);
}

// runFsOp 是所有文件操作的唯一出口:失败必须让用户看见,不能只 console.warn。
async function runFsOp<T>(action: () => Promise<T>): Promise<T | null> {
  try {
    return await action();
  } catch (err) {
    showError((typeof err === "string" ? err : (err as Error)?.message) || { code: "operationFailed" });
    return null;
  }
}

/* ---------------------------------------------------------------- 树数据 */

async function loadDir(fs: TreeFileSystemBridge, path: string, showHidden: boolean): Promise<TreeNode[]> {
  const entries = (await fs.listDir(path) ?? []) as DirEntry[];
  return entries
    .filter((e) => showHidden || !e.name.startsWith("."))
    .map((e) => ({
      path: joinPath(path, e.name),
      name: e.name,
      isDir: e.isDir,
      disabled: !!e.disabled,
      expanded: false,
      children: null,
    }))
    .sort((a, b) => (a.isDir === b.isDir ? a.name.localeCompare(b.name) : a.isDir ? -1 : 1));
}

// mergeNodes 用新列表刷新一层,但复用仍然存在的旧节点对象,以保住它们的
// expanded/children —— 否则根目录一有风吹草动整棵树就会全部收起来。
// 返回消失的路径,调用方据此释放对应的 watcher 与待办状态。
function mergeNodes(prev: TreeNode[], next: TreeNode[]): { nodes: TreeNode[]; removed: string[] } {
  const byPath = new Map(prev.map((n) => [n.path, n]));
  const nodes = next.map((n) => {
    const old = byPath.get(n.path);
    if (old && old.isDir === n.isDir && old.disabled === n.disabled) {
      byPath.delete(n.path);
      return old;
    }
    byPath.delete(n.path);
    return n;
  });
  return { nodes, removed: [...byPath.keys()] };
}

const watchHandles = new Map<string, { fs: TreeFileSystemBridge; id: number | string }>();
const pendingExpands = new Map<string, number>();
const watchGenerations = new Map<string, number>();
const refreshGenerations = new Map<string, number>();
let disposed = false;
let generation = 0;
let offDirChanged: () => void = () => {};

function isCurrent(fs: TreeFileSystemBridge, root: string, showHidden: boolean, request: number): boolean {
  return !disposed
    && generation === request
    && props.fs === fs
    && props.root === root
    && props.showHidden === showHidden;
}

async function unwatch(fs: TreeFileSystemBridge, id: number | string): Promise<void> {
  if (fs.browseOnly) return;
  try { await fs.unwatchDir(id as number); } catch { /* ignore */ }
}

function releaseWatches() {
  const handles = Array.from(watchHandles.values());
  watchHandles.clear();
  for (const { fs, id } of handles) void unwatch(fs, id);
}

// releaseSubtreeState 释放某个路径自身及其子孙的 watcher 与代际标记。
function releaseSubtreeState(path: string) {
  for (const [p, handle] of Array.from(watchHandles)) {
    if (p !== path && !isDescendant(p, path)) continue;
    watchHandles.delete(p);
    void unwatch(handle.fs, handle.id);
  }
  for (const p of Array.from(pendingExpands.keys())) {
    if (p === path || isDescendant(p, path)) pendingExpands.delete(p);
  }
  for (const p of Array.from(watchGenerations.keys())) {
    if (p === path || isDescendant(p, path)) advanceWatchGeneration(p);
  }
  for (const p of Array.from(refreshGenerations.keys())) {
    if (p === path || isDescendant(p, path)) advanceRefreshGeneration(p);
  }
}

function advanceWatchGeneration(path: string): number {
  const next = (watchGenerations.get(path) ?? 0) + 1;
  watchGenerations.set(path, next);
  return next;
}

function advanceRefreshGeneration(path: string): number {
  const next = (refreshGenerations.get(path) ?? 0) + 1;
  refreshGenerations.set(path, next);
  return next;
}

function collapseDescendants(node: TreeNode) {
  for (const child of node.children ?? []) {
    child.expanded = false;
    collapseDescendants(child);
  }
}

function stopCurrentGeneration() {
  generation++;
  offDirChanged();
  offDirChanged = () => {};
  pendingExpands.clear();
  watchGenerations.clear();
  refreshGenerations.clear();
  releaseWatches();
}

async function refreshRoot(fs: TreeFileSystemBridge, root: string, showHidden: boolean, request: number) {
  const refreshRequest = advanceRefreshGeneration(root);
  const nodes = await loadDir(fs, root, showHidden);
  if (!isCurrent(fs, root, showHidden, request) || refreshGenerations.get(root) !== refreshRequest) return;
  const merged = mergeNodes(rootNodes.value, nodes);
  for (const gone of merged.removed) releaseSubtreeState(gone);
  rootNodes.value = merged.nodes;
}

async function refreshChanged(
  fs: TreeFileSystemBridge,
  root: string,
  showHidden: boolean,
  request: number,
  dir: string,
) {
  if (!isCurrent(fs, root, showHidden, request)) return;
  if (dir === root) {
    await refreshRoot(fs, root, showHidden, request);
    return;
  }
  const node = findNode(rootNodes.value, dir);
  if (!node || !node.expanded) return;
  const refreshRequest = advanceRefreshGeneration(node.path);
  const children = await loadDir(fs, node.path, showHidden);
  if (
    !isCurrent(fs, root, showHidden, request)
    || !node.expanded
    || findNode(rootNodes.value, dir) !== node
    || refreshGenerations.get(node.path) !== refreshRequest
  ) return;
  const merged = mergeNodes(node.children ?? [], children);
  for (const gone of merged.removed) releaseSubtreeState(gone);
  node.children = merged.nodes;
}

// watchDirOnce 给某个目录挂 watcher(重复调用只保留一个句柄)。
async function watchDirOnce(fs: TreeFileSystemBridge, path: string, request: number) {
  if (fs.browseOnly || watchHandles.has(path)) return;
  try {
    const id = await fs.watchDir(path);
    if (disposed || generation !== request || props.fs !== fs) {
      await unwatch(fs, id);
      return;
    }
    if (watchHandles.has(path)) {
      await unwatch(fs, id);
      return;
    }
    watchHandles.set(path, { fs, id });
  } catch (err) {
    console.warn("plugin-fs: watcher unavailable or cap reached for", path, err);
  }
}

function startGeneration() {
  stopCurrentGeneration();
  offClipboard();
  clipboardEntry.value = clipboard.value.read();
  offClipboard = clipboard.value.subscribe((entry) => { clipboardEntry.value = entry; });
  const fs = props.fs;
  const root = props.root;
  const showHidden = props.showHidden;
  const request = generation;
  rootNodes.value = [];
  selectedPaths.value = new Set();
  focusedPath.value = "";
  selectionAnchor.value = "";
  dropTarget.value = "";
  loading.value = true;
  treeError.value = "";
  offDirChanged = fs.browseOnly ? () => {} : fs.onDirChanged((dir) => {
    void refreshChanged(fs, root, showHidden, request, dir).catch((err) => {
      if (isCurrent(fs, root, showHidden, request)) showError(errorMessage(err));
    });
  });
  void refreshRoot(fs, root, showHidden, request)
    // 根目录也要 watch,否则在最外层新建/粘贴出来的文件不会自动出现。
    .then(() => watchDirOnce(fs, root, request))
    .catch((err) => { if (isCurrent(fs, root, showHidden, request)) showError(errorMessage(err)); })
    .finally(() => { if (isCurrent(fs, root, showHidden, request)) loading.value = false; });
}

watch(() => [props.root, props.fs, props.showHidden], startGeneration);

onMounted(() => {
  startGeneration();

});

onBeforeUnmount(() => {
  disposed = true;
  stopCurrentGeneration();
  offClipboard();
  if (errorTimer) clearTimeout(errorTimer);
});

function findNode(nodes: TreeNode[], path: string): TreeNode | null {
  for (const n of nodes) {
    if (n.path === path) return n;
    if (n.children) {
      const sub = findNode(n.children, path);
      if (sub) return sub;
    }
  }
  return null;
}

function isCurrentNode(
  fs: TreeFileSystemBridge,
  root: string,
  showHidden: boolean,
  request: number,
  node: TreeNode,
): boolean {
  return isCurrent(fs, root, showHidden, request) && findNode(rootNodes.value, node.path) === node;
}

async function toggle(n: TreeNode) {
  if (!n.isDir || n.disabled) return;
  const fs = props.fs;
  const root = props.root;
  const showHidden = props.showHidden;
  const request = generation;
  if (!isCurrentNode(fs, root, showHidden, request, n)) return;
  if (!n.expanded) {
    if (pendingExpands.has(n.path)) {
      advanceWatchGeneration(n.path);
      advanceRefreshGeneration(n.path);
      pendingExpands.delete(n.path);
      n.loading = false;
      return;
    }
    n.loading = true;
    const watchRequest = advanceWatchGeneration(n.path);
    pendingExpands.set(n.path, watchRequest);
    try {
      if (n.children === null || fs.browseOnly) {
        const refreshRequest = advanceRefreshGeneration(n.path);
        const children = await loadDir(fs, n.path, showHidden);
        if (
          !isCurrentNode(fs, root, showHidden, request, n)
          || watchGenerations.get(n.path) !== watchRequest
          || refreshGenerations.get(n.path) !== refreshRequest
        ) return;
        n.children = children;
      }
      if (!isCurrentNode(fs, root, showHidden, request, n) || watchGenerations.get(n.path) !== watchRequest) return;
      n.expanded = true;
      emit("dir-toggled", n.path, true);
      if (fs.browseOnly) return;
      const id = await fs.watchDir(n.path);
      if (
        !isCurrentNode(fs, root, showHidden, request, n)
        || !n.expanded
        || watchGenerations.get(n.path) !== watchRequest
      ) {
        await unwatch(fs, id);
        return;
      }
      const previous = watchHandles.get(n.path);
      if (previous) {
        watchHandles.delete(n.path);
        await unwatch(previous.fs, previous.id);
        if (!isCurrentNode(fs, root, showHidden, request, n) || watchGenerations.get(n.path) !== watchRequest) {
          await unwatch(fs, id);
          return;
        }
      }
      watchHandles.set(n.path, { fs, id });
    } catch (err) {
      if (isCurrentNode(fs, root, showHidden, request, n)) {
        if (!n.expanded) showError(errorMessage(err));
        else console.warn("plugin-fs: watcher unavailable or cap reached for", n.path, err);
      }
    } finally {
      if (pendingExpands.get(n.path) === watchRequest) {
        pendingExpands.delete(n.path);
        n.loading = false;
      }
    }
  } else {
    advanceWatchGeneration(n.path);
    pendingExpands.delete(n.path);
    releaseSubtreeState(n.path);
    collapseDescendants(n);
    n.expanded = false;
  }
  if (isCurrentNode(fs, root, showHidden, request, n) && !n.expanded) emit("dir-toggled", n.path, false);
}

// expandDir 确保目录处于展开态(键盘 → 与拖拽悬停都用)。
async function expandDir(n: TreeNode) {
  if (n.isDir && !n.expanded) await toggle(n);
}

/* ------------------------------------------------------------ 选择与焦点 */

const visibleRows = computed(() => flattenVisible(rootNodes.value));

function nodesFor(paths: Iterable<string>): TreeNode[] {
  const out: TreeNode[] = [];
  for (const p of paths) {
    const node = findNode(rootNodes.value, p);
    if (node) out.push(node);
  }
  return out;
}

// selectionItems 返回当前选中项的 { path, isDir },没有选中就退回焦点行。
function selectionItems(): Array<{ path: string; isDir: boolean }> {
  const paths = selectedPaths.value.size ? selectedPaths.value : new Set(focusedPath.value ? [focusedPath.value] : []);
  return nodesFor(paths).filter(n => !n.disabled).map((n) => ({ path: n.path, isDir: n.isDir }));
}

function selectOnly(path: string) {
  selectedPaths.value = new Set(path ? [path] : []);
  selectionAnchor.value = path;
  focusedPath.value = path;
}

function focusTree() {
  wrapRef.value?.focus();
}

function onRowClick(ev: MouseEvent, node: TreeNode) {
  if (node.disabled) return;
  focusTree();
  if (ev.shiftKey && selectionAnchor.value) {
    selectedPaths.value = new Set(rangePaths(visibleRows.value, selectionAnchor.value, node.path));
    focusedPath.value = node.path;
    return;
  }
  if (ev.ctrlKey || ev.metaKey) {
    selectedPaths.value = toggleSelection(selectedPaths.value, node.path);
    selectionAnchor.value = node.path;
    focusedPath.value = node.path;
    return;
  }
  selectOnly(node.path);
  if (node.isDir) void toggle(node);
  else emit("file-clicked", node.path);
}

function onRowDblClick(_ev: MouseEvent, node: TreeNode) {
  if (!node.isDir && !node.disabled) emit("file-double-clicked", node.path);
}

// 内联新建/重命名的输入框就在树里,它的按键会冒泡上来。不挡住的话,
// 在输入框里按 Delete 会弹删除确认,按 Escape 会被当成清空选择。
function isTextEntry(target: EventTarget | null): boolean {
  const el = target as HTMLElement | null;
  if (!el) return false;
  const tag = el.tagName;
  return tag === "INPUT" || tag === "TEXTAREA" || el.isContentEditable;
}

function onTreeKeydown(ev: KeyboardEvent) {
  if (isTextEntry(ev.target)) return;
  const flat = visibleRows.value;
  const row = findRow(flat, focusedPath.value);
  const action = treeKeyAction(ev, row);
  if (!action) return;
  if (!canMutate.value && ["rename", "delete", "copy", "cut", "paste", "duplicate"].includes(action.type)) return;
  const node = findNode(rootNodes.value, focusedPath.value);
  if (node?.disabled && ["open", "expand", "toggle", "rename"].includes(action.type)) return;
  ev.preventDefault();
  switch (action.type) {
    case "move": {
      const next = moveFocus(flat, focusedPath.value, action.delta);
      if (!next) return;
      if (action.extend && selectionAnchor.value) {
        selectedPaths.value = new Set(rangePaths(flat, selectionAnchor.value, next));
        focusedPath.value = next;
      } else {
        selectOnly(next);
      }
      scrollFocusIntoView();
      return;
    }
    case "focus":
      if (!findRow(flat, action.path)) return;
      selectOnly(action.path);
      scrollFocusIntoView();
      return;
    case "expand": {
      const node = findNode(rootNodes.value, focusedPath.value);
      if (node) void expandDir(node);
      return;
    }
    case "collapse":
    case "toggle": {
      const node = findNode(rootNodes.value, focusedPath.value);
      if (node) void toggle(node);
      return;
    }
    case "open":
      if (focusedPath.value) emit("file-clicked", focusedPath.value);
      return;
    case "rename": {
      const node = findNode(rootNodes.value, focusedPath.value);
      if (node) inlineIntent.value = { kind: "rename", node, level: row?.level ?? 0 };
      return;
    }
    case "delete":
      requestDelete(nodesFor(selectedPaths.value.size ? selectedPaths.value : [focusedPath.value]), ev.shiftKey);
      return;
    case "selectAll":
      selectedPaths.value = new Set(flat.map((r) => r.path));
      return;
    case "clearSelection":
      selectedPaths.value = new Set();
      inlineIntent.value = null;
      menu.value = null;
      return;
    case "copy":
      doCopy();
      return;
    case "cut":
      doCut();
      return;
    case "paste":
      void doPaste(nodeTargetDir(findNode(rootNodes.value, focusedPath.value)));
      return;
    case "duplicate":
      void doDuplicate();
      return;
  }
}

function scrollFocusIntoView() {
  requestAnimationFrame(() => {
    const el = wrapRef.value?.querySelector(`[data-path="${CSS.escape(focusedPath.value)}"]`);
    (el as HTMLElement | null)?.scrollIntoView({ block: "nearest" });
  });
}

/* ------------------------------------------------------------ 右键菜单 */

function openMenuFromNode(ev: MouseEvent, node: TreeNode, level: number) {
  if (!canMutate.value) { ev.preventDefault(); return; }
  ev.preventDefault();
  ev.stopPropagation();
  if (node.disabled) return;
  if (!selectedPaths.value.has(node.path)) selectOnly(node.path);
  menu.value = { x: ev.clientX, y: ev.clientY, node, level, shift: ev.shiftKey };
}

// 空白区右键 = 以项目根为目标。最外层新建文件的主入口就是这里
// (以及树头部的两个按钮)。
function openMenuFromBlank(ev: MouseEvent) {
  if (!canMutate.value) { ev.preventDefault(); return; }
  ev.preventDefault();
  selectedPaths.value = new Set();
  focusedPath.value = "";
  menu.value = { x: ev.clientX, y: ev.clientY, node: null, level: -1, shift: ev.shiftKey };
}

function closeMenu() { menu.value = null; }

type MenuItem = { id: string; label: string; test: string; danger?: boolean; disabled?: boolean };

const menuItems = computed<Array<MenuItem | "sep">>(() => {
  const node = menu.value?.node ?? null;
  const items: Array<MenuItem | "sep"> = [
    { id: "newFile", label: t("files.actions.newFile"), test: "menu-new-file" },
    { id: "newFolder", label: t("files.actions.newFolder"), test: "menu-new-folder" },
    "sep",
  ];
  if (node) {
    items.push(
      { id: "copy", label: t("files.actions.copy"), test: "menu-copy" },
      { id: "cut", label: t("files.actions.cut"), test: "menu-cut" },
    );
  }
  items.push({ id: "paste", label: t("files.actions.paste"), test: "menu-paste", disabled: !canPaste.value });
  if (node) {
    items.push(
      { id: "duplicate", label: t("files.actions.duplicate"), test: "menu-duplicate" },
      "sep",
      { id: "rename", label: t("files.actions.rename"), test: "menu-rename" },
      ...(!browseOnly.value ? [{ id: "copyRelPath", label: t("files.actions.copyRelPath"), test: "menu-copy-rel-path" }] : []),
      { id: "copyAbsPath", label: t("files.actions.copyAbsPath"), test: "menu-copy-abs-path" },
      ...(!browseOnly.value ? [{ id: "reveal", label: t("files.actions.reveal"), test: "menu-reveal" }] : []),
      "sep",
      { id: "delete", label: t("files.actions.delete"), test: "menu-delete", danger: true },
    );
  } else if (!browseOnly.value) {
    items.push("sep", { id: "reveal", label: t("files.actions.reveal"), test: "menu-reveal" });
  }
  return items;
});

async function onMenuAction(id: string) {
  if (!canMutate.value) return;
  const anchor = menu.value;
  menu.value = null;
  if (!anchor) return;
  const node = anchor.node;
  const dir = nodeTargetDir(node);

  switch (id) {
    case "newFile":
    case "newFolder":
      inlineIntent.value = {
        kind: id as "newFile" | "newFolder",
        parentPath: dir,
        parentLevel: node?.isDir ? anchor.level + 1 : Math.max(anchor.level, 0),
      };
      if (node?.isDir) await expandDir(node);
      return;
    case "rename":
      if (node) inlineIntent.value = { kind: "rename", node, level: anchor.level };
      return;
    case "copy":
      doCopy();
      return;
    case "cut":
      doCut();
      return;
    case "paste":
      await doPaste(dir);
      return;
    case "duplicate":
      await doDuplicate();
      return;
    case "copyRelPath":
      await copyText(node ? node.path : props.root);
      return;
    case "copyAbsPath": {
      const abs = browseOnly.value ? (node ? node.path : props.root)
        : await runFsOp(() => projectFS().absPath(node ? node.path : props.root));
      if (abs !== null) await copyText(abs);
      return;
    }
    case "reveal":
      if (browseOnly.value) return;
      await runFsOp(() => projectFS().reveal(node ? node.path : props.root));
      return;
    case "delete":
      requestDelete(nodesFor(selectedPaths.value.size ? selectedPaths.value : node ? [node.path] : []), anchor.shift);
      return;
  }
}

async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text);
  } catch (err) {
    showError((typeof err === "string" ? err : (err as Error)?.message) || { code: "clipboardFailed" });
  }
}

/* --------------------------------------------------------- 文件操作动作 */

function doCopy() {
  if (!canMutate.value) return;
  const items = selectionItems();
  if (!items.length) return;
  clipboard.value.copy(sourceId(), items);
  cutPaths.value = new Set();
}

function doCut() {
  if (!canMutate.value) return;
  const items = selectionItems();
  if (!items.length) return;
  clipboard.value.cut(sourceId(), items);
  cutPaths.value = new Set(items.map((it) => it.path));
}

// applyOps 顺序执行一批拷贝/移动。后端返回实际写入的目标路径(同名会自动改名),
// 同项目内的移动要把编辑器标签一起改过去。
async function applyOps(ops: ReturnType<typeof planPaste>["ops"]): Promise<boolean> {
  if (!canMutate.value) return false;
  const bridge = operationsFS(), request = generation;
  const remote = browseOnly.value, identity = sourceId();
  const after = props.afterMutation;
  const moving = ops.filter(op => op.mode === "cut").map(op => op.srcPath);
  if (moving.length && !await allowMutation(moving, "move")) return false;
  try {
    let ok = true;
    for (const op of ops) {
      if (request !== generation || props.fs !== bridge) return false;
      const written = await runFsOp(() =>
        op.mode === "cut"
          ? bridge.moveFrom(op.srcProjectId, op.srcPath, op.dstPath)
          : bridge.copyFrom(op.srcProjectId, op.srcPath, op.dstPath),
      );
      if (written === null) { ok = false; continue; }
      if (request !== generation || props.fs !== bridge) return false;
      if (remote) {
        await refreshDirectory(parentDir(written));
        if (op.mode === "cut") await refreshDirectory(parentDir(op.srcPath));
      }
      if (request !== generation || props.fs !== bridge) return false;
      if (op.mode === "cut" && op.srcProjectId === identity) emit("path-renamed", op.srcPath, written);
    }
    return ok;
  } finally { if (moving.length) after?.(); }
}

async function doPaste(targetDir: string) {
  if (!canMutate.value) return;
  const entry = clipboard.value.read();
  if (!entry || !canPaste.value) return;
  const { ops, error } = planPaste(entry, sourceId(), targetDir);
  if (error) { showError(error); return; }
  if (!ops.length) return;
  const applied = await applyOps(ops);
  if (applied && entry.mode === "cut") {
    clipboard.value.clear();
    cutPaths.value = new Set();
  }
}

// doDuplicate 是「复制到原目录」,后端 UniqueName 负责生成「x copy」。
async function doDuplicate() {
  if (!canMutate.value) return;
  const items = selectionItems();
  if (!items.length) return;
  await applyOps(items.map((it) => ({
    mode: "copy" as const,
    srcProjectId: sourceId(),
    srcPath: it.path,
    dstProjectId: sourceId(),
    dstPath: it.path,
  })));
}

/* ------------------------------------------------------------ 内联新建 */

async function submitInline(name: string) {
  if (!canMutate.value) return;
  const intent = inlineIntent.value;
  inlineIntent.value = null;
  if (!intent) return;
  const bridge = operationsFS(), request = generation, remote = browseOnly.value;
  const current = () => request === generation && props.fs === bridge;
  if (intent.kind === "newFile") {
    const path = joinPath(intent.parentPath, name);
    const created = await runFsOp(() => bridge.createFile(path));
    if (created !== null && current()) {
      if (remote) await refreshDirectory(intent.parentPath);
      if (current()) emit("file-clicked", path);
    }
    return;
  }
  if (intent.kind === "newFolder") {
    const created = await runFsOp(() => bridge.mkdir(joinPath(intent.parentPath, name)));
    if (created !== null && current() && remote) await refreshDirectory(intent.parentPath);
    return;
  }
  const from = intent.node.path;
  const to = joinPath(parentDir(from), name);
  const after = props.afterMutation;
  if (from === to || !await allowMutation([from], "rename")) return;
  try {
    if (!current()) return;
    const renamed = await runFsOp(() => bridge.rename(from, to));
    if (renamed !== null && current()) {
      if (remote) await refreshDirectory(parentDir(from));
      if (!current()) return;
      emit("path-renamed", from, to);
      selectOnly(to);
    }
  } finally { after?.(); }
}

function cancelInline() { inlineIntent.value = null; }

/* ---------------------------------------------------------------- 删除 */

function requestDelete(nodes: TreeNode[], hard: boolean) {
  if (!canMutate.value) return;
  nodes = nodes.filter(node => !node.disabled);
  if (!nodes.length) return;
  deleteConfirm.value = { nodes, mode: hard || browseOnly.value ? "hard" : "trash" };
}

async function resolveDeleteConfirm(id: string) {
  if (!canMutate.value) return;
  const conf = deleteConfirm.value;
  deleteConfirm.value = null;
  const bridge = operationsFS(), request = generation, remote = browseOnly.value;
  const after = props.afterMutation;
  if (!conf || id === "cancel" || !await allowMutation(conf.nodes.map(n => n.path), "remove")) return;
  const current = () => request === generation && props.fs === bridge;
  try {
    const failedToTrash: TreeNode[] = [];
    for (const node of conf.nodes) {
      if (!current()) return;
      if (id === "hard") {
        const done = await runFsOp(() => bridge.remove(node.path, node.isDir));
        if (done !== null && current()) {
          if (remote) await refreshDirectory(parentDir(node.path));
          if (current()) emit("path-removed", node.path);
        }
        continue;
      }
      try {
        await (bridge as FileSystemBridge).trash(node.path);
        if (current()) emit("path-removed", node.path);
      } catch (err) {
        if (!current()) return;
        const msg = (typeof err === "string" ? err : (err as Error)?.message) ?? "";
        if (msg.includes("no platform trash command available") || msg.includes("trash unavailable")) {
          failedToTrash.push(node);
        } else {
          showError(msg || { code: "deleteFailed" });
        }
      }
    }
    if (failedToTrash.length && current()) deleteConfirm.value = { nodes: failedToTrash, mode: "hard" };
  } finally { after?.(); }
}

const deleteTitle = computed(() => {
  const conf = deleteConfirm.value;
  if (!conf) return "";
  if (conf.nodes.length === 1) {
    const name = baseName(conf.nodes[0].path);
    return conf.mode === "hard" ? t("files.confirmHardDelete", { name }) : t("files.confirmTrash", { name });
  }
  return conf.mode === "hard"
    ? t("files.confirmHardDeleteMany", { count: conf.nodes.length })
    : t("files.confirmTrashMany", { count: conf.nodes.length });
});

function deleteButtons(mode: "trash" | "hard") {
  const primary = mode === "hard"
    ? { id: "hard", label: t("files.actions.delete"), kind: "danger" as const }
    : { id: "trash", label: t("files.actions.moveToTrash"), kind: "primary" as const };
  return [primary, { id: "cancel", label: t("files.actions.cancel"), kind: "secondary" as const }];
}

/* ---------------------------------------------------------------- 拖拽 */

function onDragStart(ev: DragEvent, node: TreeNode) {
  if (!canMutate.value || node.disabled) { ev.preventDefault(); return; }
  if (!selectedPaths.value.has(node.path)) selectOnly(node.path);
  dragItems = selectionItems();
  ev.dataTransfer?.setData("text/plain", node.path);
  if (ev.dataTransfer) ev.dataTransfer.effectAllowed = "move";
}

// 落点始终是一个目录:目录行落到自身,文件行落到它的父目录。
// 父目录是根时不高亮具体某一行,改用根的虚线框。
function onDragOverNode(ev: DragEvent, node: TreeNode) {
  if (!canMutate.value) return;
  if (!dragItems.length) return;
  ev.preventDefault();
  ev.stopPropagation();
  if (ev.dataTransfer) ev.dataTransfer.dropEffect = "move";
  const dir = nodeTargetDir(node);
  dropTarget.value = dir;
  rootDropActive.value = dir === props.root;
}

function onDragLeaveNode(_ev: DragEvent, node: TreeNode) {
  if (dropTarget.value === nodeTargetDir(node)) dropTarget.value = "";
}

function onDragOverRoot(ev: DragEvent) {
  if (!canMutate.value) return;
  if (!dragItems.length) return;
  ev.preventDefault();
  if (ev.dataTransfer) ev.dataTransfer.dropEffect = "move";
  dropTarget.value = "";
  rootDropActive.value = true;
}

function onDragLeaveRoot() { rootDropActive.value = false; }

async function onDropOnNode(ev: DragEvent, node: TreeNode) {
  ev.preventDefault();
  ev.stopPropagation();
  await performDrop(nodeTargetDir(node));
}

async function onDropOnRoot(ev: DragEvent) {
  ev.preventDefault();
  await performDrop(props.root);
}

async function performDrop(targetDir: string) {
  if (!canMutate.value) return;
  const items = dragItems;
  dragItems = [];
  dropTarget.value = "";
  rootDropActive.value = false;
  if (!items.length) return;
  const { ops, error } = planDrop(items, sourceId(), targetDir);
  if (error) { showError(error); return; }
  if (!ops.length) return;
  await applyOps(ops);
}

function onDragEnd() {
  dragItems = [];
  dropTarget.value = "";
  rootDropActive.value = false;
}

/* ---------------------------------------------------------------- 对外 */

// 树头部的「新建」按钮走这里:目标固定是项目根,不依赖右键选中了什么。
function startNewAtRoot(kind: "newFile" | "newFolder") {
  if (!canMutate.value) return;
  inlineIntent.value = { kind, parentPath: props.root, parentLevel: 0 };
}

const rootInlineIntent = computed(() => {
  const intent = inlineIntent.value;
  if (!intent) return null;
  if (intent.kind !== "newFile" && intent.kind !== "newFolder") return null;
  return intent.parentPath === props.root ? intent : null;
});

async function refreshDirectory(path: string) {
  const fs = props.fs, root = props.root, showHidden = props.showHidden, request = generation;
  try {
    await refreshChanged(fs, root, showHidden, request, path);
  } catch (err) {
    if (isCurrent(fs, root, showHidden, request)) showError(errorMessage(err));
  }
}

async function refresh() {
  const fs = props.fs, root = props.root, showHidden = props.showHidden, request = generation;
  loading.value = true;
  treeError.value = "";
  try {
    await refreshRoot(fs, root, showHidden, request);
    // Parents refresh first so removed subtrees never start new reads.
    async function refreshExpanded(nodes: TreeNode[]) {
      for (const node of nodes) {
        if (!isCurrent(fs, root, showHidden, request)) return;
        if (!node.expanded) continue;
        await refreshChanged(fs, root, showHidden, request, node.path);
        await refreshExpanded(node.children ?? []);
      }
    }
    if (isCurrent(fs, root, showHidden, request)) await refreshExpanded(rootNodes.value);
  } catch (err) {
    if (isCurrent(fs, root, showHidden, request)) showError(errorMessage(err));
  } finally {
    if (isCurrent(fs, root, showHidden, request)) loading.value = false;
  }
}

defineExpose({
  refresh,
  refreshDirectory,
  selectPath: selectOnly,
  newFile: () => startNewAtRoot("newFile"),
  newFolder: () => startNewAtRoot("newFolder"),
  paste: () => doPaste(props.root),
  hasClipboard: () => canMutate.value && canPaste.value,
});
</script>

<template>
  <div
    ref="wrapRef"
    class="tree-wrap"
    tabindex="0"
    data-test="file-tree"
    :aria-busy="loading"
    @click="closeMenu"
    @keydown="onTreeKeydown"
    @contextmenu.self="openMenuFromBlank"
    @dragover="onDragOverRoot"
    @dragleave="onDragLeaveRoot"
    @drop="onDropOnRoot"
    @dragend="onDragEnd"
  >
    <div v-if="loading" class="tree-status" role="status">{{ t("files.loading") }}</div>
    <div v-if="!loading && !treeError && !rootNodes.length && emptyText" class="tree-status">{{ emptyText }}</div>
    <ul class="tree-root" :class="{ 'root-drop': rootDropActive }">
      <!-- 根级内联新建行。少了它,「在最外层新建文件」点了没有任何反应。 -->
      <li v-if="rootInlineIntent">
        <InlineEditRow
          :level="0"
          :icon="rootInlineIntent.kind === 'newFolder' ? 'folder' : 'file'"
          @submit="submitInline"
          @cancel="cancelInline"
        />
      </li>
      <li v-for="n in rootNodes" :key="n.path">
        <FileTreeNode
          :node="n"
          :can-drag="canMutate"
          :disabled-title="disabledTitle"
          :level="0"
          :selected-paths="selectedPaths"
          :focused-path="focusedPath"
          :cut-paths="cutPaths"
          :drop-target="dropTarget"
          :inline-intent="inlineIntent"
          @row-click="onRowClick"
          @row-dblclick="onRowDblClick"
          @context="openMenuFromNode"
          @drag-start="onDragStart"
          @drag-over="onDragOverNode"
          @drag-leave="onDragLeaveNode"
          @drop-on="onDropOnNode"
          @inline-submit="submitInline"
          @inline-cancel="cancelInline"
        />
      </li>
    </ul>
    <!-- 空白填充区:让「树下方的空处」也能右键/放置到根。 -->
    <div class="tree-blank" @contextmenu="openMenuFromBlank" />

    <div v-if="treeError" class="tree-error" data-test="file-tree-error">{{ treeErrorText }}</div>

    <div
      v-if="menu"
      ref="menuRef"
      class="ctx-menu"
      data-test="file-tree-menu"
      :style="menuStyle"
      @click.stop
      @contextmenu.prevent.stop
    >
      <template v-for="(item, i) in menuItems">
        <div v-if="item === 'sep'" :key="`sep-${i}`" class="ctx-sep" />
        <button
          v-else
          :key="item.id"
          :data-test="item.test"
          :class="{ danger: item.danger }"
          :disabled="item.disabled"
          @click="onMenuAction(item.id)"
        >
          {{ item.label }}
        </button>
      </template>
    </div>

    <ConfirmDialog
      v-if="deleteConfirm"
      :title="deleteTitle"
      :buttons="deleteButtons(deleteConfirm.mode)"
      @resolve="resolveDeleteConfirm"
    />
  </div>
</template>

<style scoped>
.tree-status { padding: 4px 10px; color: var(--ed-row-fg); font-size: var(--fs-sm); }
.tree-wrap { position: relative; height: 100%; display: flex; flex-direction: column; outline: none; }
.tree-root {
  list-style: none;
  margin: 0;
  padding: 0;
}
.tree-root.root-drop { outline: 1px dashed var(--ed-tab-active-bar, #539bf5); outline-offset: -1px; }
.tree-root > li { display: block; }
.tree-blank { flex: 1 1 auto; min-height: 24px; }
.tree-error {
  position: sticky;
  bottom: 0;
  padding: 4px 10px;
  font-size: 11px;
  color: var(--ed-error, #f47067);
  background: var(--ed-shell-bg, #22272e);
  border-top: 1px solid var(--ed-border, #444c56);
}
.ctx-menu {
  position: fixed;
  z-index: 60;
  background: var(--ed-shell-bg, #22272e);
  border: 1px solid var(--ed-border, #444c56);
  border-radius: 4px;
  padding: 4px 0;
  min-width: 160px;
  box-shadow: 0 4px 12px rgba(0,0,0,0.3);
  display: flex;
  flex-direction: column;
  /* 菜单比视口还高时(小窗口 + 完整节点菜单)内部滚动,而不是伸到视口外。 */
  overflow-y: auto;
}
.ctx-menu button { flex: 0 0 auto; }
.ctx-menu button {
  background: none;
  border: none;
  color: var(--ed-row-fg, #adbac7);
  font: inherit;
  font-size: 12px;
  padding: 6px 14px;
  text-align: left;
  cursor: pointer;
}
.ctx-menu button:hover:not(:disabled) { background: var(--ed-row-hover, rgba(255,255,255,0.06)); }
.ctx-menu button:disabled { opacity: 0.4; cursor: default; }
.ctx-menu button.danger { color: var(--ed-error, #f47067); }
.ctx-sep { height: 1px; margin: 4px 0; background: var(--ed-border, #444c56); }
</style>
