<script setup>
import { useI18n } from 'vue-i18n'
import { File, Folder } from 'lucide-vue-next'
defineProps({ results: { type: Array, default: () => [] }, loading: Boolean, error: { type: String, default: '' }, truncated: Boolean, activePath: String, directoriesDisabled: { type: Boolean, default: true } })
const emit = defineEmits(['select'])
const { t } = useI18n()
</script>
<template>
      <div class="search-results" data-test="file-search-results">
        <div v-if="loading" class="search-state">{{ t('files.searching') }}</div>
        <div v-else-if="error" class="search-state search-error">{{ error }}</div>
        <div v-else-if="!results.length" class="search-state">
          {{ t(truncated ? 'files.searchLimit' : 'files.noMatches') }}
        </div>
        <template v-else>
          <button
            v-for="result in results"
            :key="result.path"
            class="search-result"
            :class="{ selected: activePath === result.path, disabled: result.disabled || (directoriesDisabled && result.isDir) }"
            type="button"
            :title="result.path"
            :disabled="result.disabled || (directoriesDisabled && result.isDir)"
            @click="emit('select', result)"
          >
            <Folder v-if="result.isDir" :size="14" :stroke-width="1.6" />
            <File v-else :size="14" :stroke-width="1.6" />
            <span class="result-name">{{ result.name }}</span>
            <span class="result-path">{{ result.path }}</span>
          </button>
          <div v-if="truncated" class="search-state">{{ t('files.searchTruncated', { count: 100 }) }}</div>
        </template>
      </div>
</template>
<style scoped>
.search-results { flex: 1; min-height: 0; overflow: auto; padding: var(--space-1); }
.search-state { padding: var(--space-2); color: var(--text-muted); font-size: var(--fs-sm); }
.search-error { color: var(--danger); }
.search-result { display: grid; grid-template-columns: 18px minmax(0, 1fr); grid-template-areas: "icon name" "icon path"; align-items: center; column-gap: var(--space-2); width: 100%; min-height: 34px; padding: var(--space-1) var(--space-2); border: 0; border-radius: var(--radius-sm); background: transparent; color: var(--text); cursor: pointer; text-align: left; }
.search-result svg { grid-area: icon; color: var(--text-muted); }
.search-result:hover { background: var(--surface-hover, rgba(127,127,127,.15)); }
.search-result.selected { background: var(--success-soft); }
.search-result.disabled { cursor: default; }
.search-result.disabled:hover { background: transparent; }
.result-name { grid-area: name; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--fs-sm); }
.result-path { grid-area: path; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-muted); font-size: var(--fs-xs); }
.search-result { box-sizing: border-box; }
</style>
