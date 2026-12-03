<script setup>
import { useI18n } from 'vue-i18n'
import { FilePlus2, FolderPlus, RefreshCw, Search, X } from 'lucide-vue-next'
defineProps({ query: { type: String, default: '' }, collapsed: Boolean, canCreate: { type: Boolean, default: true }, newFileTitle: String, newFolderTitle: String })
const emit = defineEmits(['update:query', 'new-file', 'new-folder', 'refresh', 'toggle-tree'])
const { t } = useI18n()
</script>
<template>
  <button v-if="collapsed" class="tree-expand-strip" data-test="tree-expand" :title="t('files.expandTree')" :aria-label="t('files.expandTree')" @click="emit('toggle-tree')">›</button>
<div v-else class="tree-head">
        <div class="tree-title-row">
          <span class="tree-title">{{ t('files.title') }}</span>
          <span class="tree-tools">
            <!-- 最外层新建的固定入口:不依赖右键选中了哪一行。 -->
            <button class="icon-btn" data-test="tree-new-file" :disabled="!canCreate" :title="newFileTitle || t('files.newFileAtRoot')" :aria-label="newFileTitle || t('files.newFileAtRoot')" @click="emit('new-file')">
              <FilePlus2 :size="14" :stroke-width="1.8" />
            </button>
            <button class="icon-btn" data-test="tree-new-folder" :disabled="!canCreate" :title="newFolderTitle || t('files.newFolderAtRoot')" :aria-label="newFolderTitle || t('files.newFolderAtRoot')" @click="emit('new-folder')">
              <FolderPlus :size="14" :stroke-width="1.8" />
            </button>
            <button class="icon-btn" data-test="tree-refresh" :title="t('files.refresh')" :aria-label="t('files.refresh')" @click="emit('refresh')">
              <RefreshCw :size="14" :stroke-width="1.8" />
            </button>
            <button class="icon-btn" data-test="tree-collapse" :title="t('files.collapseTree')" :aria-label="t('files.collapseTree')" @click="emit('toggle-tree')">‹</button>
          </span>
        </div>
        <label class="search-box">
          <Search :size="13" :stroke-width="1.8" />
          <input
            :value="query" @input="emit('update:query', $event.target.value)"
            data-test="file-search-input"
            type="search"
            :placeholder="t('files.searchHint')" :aria-label="t('files.searchHint')"
            autocomplete="off"
            spellcheck="false"
          >
          <button v-if="query" class="search-clear" data-test="file-search-clear" :title="t('files.clearSearch')" :aria-label="t('files.clearSearch')" type="button" @click="emit('update:query', '')">
            <X :size="13" :stroke-width="1.8" />
          </button>
        </label>
      </div>
</template>
<style scoped>
.tree-head { display: flex; flex-direction: column; gap: var(--space-2); padding: var(--space-1) var(--space-2) var(--space-2); border-bottom: 1px solid var(--border); }
.tree-title-row { display: flex; align-items: center; justify-content: space-between; min-height: 22px; gap: var(--space-2); }
.tree-title { font-size: var(--fs-sm); color: var(--text-muted); }
.tree-tools { display: inline-flex; align-items: center; gap: 2px; }
.icon-btn { display: inline-flex; align-items: center; justify-content: center; border: none; background: transparent; color: var(--text-muted); cursor: pointer; font-size: 16px; line-height: 1; padding: 2px 4px; border-radius: 3px; }
.icon-btn:hover { background: var(--surface-hover, rgba(127,127,127,.15)); color: var(--text); }
.search-box { display: flex; align-items: center; gap: var(--space-2); min-height: 26px; padding: 0 var(--space-2); border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text-muted); }
.search-box input { flex: 1; min-width: 0; border: 0; outline: 0; padding: 0; background: transparent; color: var(--text); font: inherit; font-size: var(--fs-sm); }
.search-box input::placeholder { color: var(--text-subtle); }
.search-clear { display: inline-flex; align-items: center; justify-content: center; width: 18px; height: 18px; padding: 0; border: 0; border-radius: 3px; background: transparent; color: var(--text-muted); cursor: pointer; }
.search-clear:hover { background: var(--surface-hover, rgba(127,127,127,.15)); color: var(--text); }
.tree-expand-strip { border: none; border-right: 1px solid var(--border); background: transparent; color: var(--text-muted); cursor: pointer; font-size: 16px; writing-mode: vertical-rl; padding: var(--space-2) 0; }
.tree-expand-strip:hover { background: var(--surface-hover, rgba(127,127,127,.15)); color: var(--text); }
.icon-btn:disabled { opacity: .45; cursor: default; }
.tree-expand-strip { width: 100%; flex: 1; }
</style>
