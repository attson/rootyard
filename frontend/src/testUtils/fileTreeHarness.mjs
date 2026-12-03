import { readFileSync } from 'node:fs'
import * as vue from 'vue'
import { useI18n } from 'vue-i18n'
import * as icons from 'lucide-vue-next'
import * as paths from '../components/fileExplorer/pathOps.js'
import * as clipboard from '../components/fileExplorer/fileClipboard.js'
import * as keyboard from '../components/fileExplorer/treeKeyboard.js'
import * as placement from '../components/fileExplorer/menuPlacement.js'
import { compileComponent } from './vueComponentHarness.mjs'

export function compileFileTree() {
  const read = (name) => readFileSync(new URL(`../components/fileExplorer/${name}.vue`, import.meta.url), 'utf8')
  const dependencies = { vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons,
    './pathOps.js': paths, './fileClipboard.js': clipboard, './treeKeyboard.js': keyboard, './menuPlacement.js': placement }
  for (const name of ['InlineEditRow', 'FileConfirmDialog', 'FileTreeNode']) {
    dependencies[`./${name}.vue`] = compileComponent(read(name), dependencies)
  }
  return compileComponent(read('FileTree'), dependencies)
}

function compilePart(name) {
  const source = readFileSync(new URL(`../components/fileExplorer/${name}.vue`, import.meta.url), 'utf8')
  return compileComponent(source, { vue, 'vue-i18n': { useI18n }, 'lucide-vue-next': icons })
}
export const compileFileTreeHeader = () => compilePart('FileTreeHeader')
export const compileFileSearchResults = () => compilePart('FileSearchResults')
