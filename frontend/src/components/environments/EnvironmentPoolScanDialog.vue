<script setup>
import { onBeforeUnmount, computed, nextTick, ref, watch } from 'vue'
import { CircleCheck, CircleDashed, CircleX, FolderPlus, LoaderCircle, Plus, Radar, SlidersHorizontal, Trash2, TriangleAlert, X } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { poolDisplayValue } from '../../toolPoolUi.js'
import { activateDialogFocus } from '../../projectEnvironmentUi.js'
import { validateSkillDiscoveryPaths } from '../../skillDiscoveryPathsUi.js'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'

const { t } = useI18n()

const props = defineProps({
  settingFields: { type: Array, default: undefined },
  open: { type: Boolean, default: false },
  scanning: { type: Boolean, default: false },
  resourceMode: { type: Boolean, default: false },
  runStarted: { type: Boolean, default: false },
  phases: { type: Object, default: () => ({ setting: 'idle', skill: 'idle' }) },
  progress: { type: Object, default: () => ({}) },
  settings: { type: Array, default: () => [] },
  settingsResult: { type: Object, default: null },
  skillResult: { type: Object, default: null },
  settingsError: { type: String, default: '' },
  skillError: { type: String, default: '' },
  targets: { type: Array, default: () => [] },
  loadRoots: { type: Function, required: true },
  saveRoots: { type: Function, required: true },
  loadSources: { type: Function, default: async () => [] },
  saveSources: { type: Function, default: async () => undefined },
  deleteRoot: { type: Function, required: true },
  pickDirectory: { type: Function, required: true },
  loadSkillDiscoveryPaths: { type: Function, default: async () => ({ builtInPaths: [], customPaths: [] }) },
  saveSkillDiscoveryPaths: { type: Function, default: async () => undefined },
})
const emit = defineEmits(['scan', 'close'])
const dialogRef = ref(null)
const phaseIcons = { pending: CircleDashed, running: LoaderCircle, complete: CircleCheck, failed: CircleX, canceled: CircleX, idle: CircleDashed }

const roots = ref([])
const maxDepth = ref(3)
const advancedOpen = ref(false)
const builtInSkillPaths = ref([])
const customSkillPaths = ref([])
const customPathInputs = ref([])
const skillPathValidation = computed(() => validateSkillDiscoveryPaths(customSkillPaths.value, builtInSkillPaths.value))
const directoryTargets = computed(() => props.targets.filter((target) => target.kind === 'directory'))
const selectedRoots = ref(new Set())
const selectedSources = ref(new Set())
const loading = ref(false)
const submitting = ref(false)
const loadFailed = ref(false)
const error = ref('')
const canScan = computed(() => !loading.value && !loadFailed.value && !submitting.value && !props.scanning && (
  props.resourceMode || roots.value.some((root) => root.available && selectedRoots.value.has(root.path))
) && (!props.resourceMode || skillPathValidation.value.valid))
const dialogTitle = computed(() => props.runStarted
  ? t(props.scanning ? 'environments.resources.scanRun.progressTitle' : 'environments.resources.scanRun.resultTitle')
  : t('environments.pool.scanDialog.title'))
const phaseRows = computed(() => ['setting', 'skill', 'mcpServer'].map((kind) => {
  const status = props.phases[kind === 'mcpServer' ? 'skill' : kind] || 'pending'
  const phase = t(`environments.resources.kinds.${kind}`)
  return { kind, status, icon: phaseIcons[status] || CircleDashed, text: t(`environments.resources.scanRun.phaseStatus.${status}`, { phase }) }
}))
const progressPath = computed(() => props.progress.path ?? props.progress.Path ?? '')
const progressCount = computed(() => props.progress.repositories ?? props.progress.Repositories ?? 0)
const progressWarnings = computed(() => props.progress.warnings ?? props.progress.Warnings ?? 0)
const poolImport = computed(() => props.settingsResult?.poolImport || props.settingsResult?.PoolImport || {})
const addedSettingIDs = computed(() => poolImport.value.addedItemIds || poolImport.value.AddedItemIds || poolImport.value.AddedItemIDs || [])
const addedSettings = computed(() => {
  const ids = new Set(addedSettingIDs.value)
  return props.settings.filter((item) => ids.has(item.id ?? item.ID))
})
const settingsWarnings = computed(() => props.settingsResult?.warnings || props.settingsResult?.Warnings || [])
const importedSkills = computed(() => props.skillResult?.imported || props.skillResult?.Imported || [])
const existingSkills = computed(() => props.skillResult?.existing || props.skillResult?.Existing || [])
const importedMCP = computed(() => props.skillResult?.mcpImported || props.skillResult?.MCPImported || [])
const existingMCP = computed(() => props.skillResult?.mcpExisting || props.skillResult?.MCPExisting || [])
const mcpWarnings = computed(() => props.skillResult?.mcpWarnings || props.skillResult?.MCPWarnings || [])
const skillWarnings = computed(() => props.skillResult?.warnings || props.skillResult?.Warnings || [])
const candidateGroups = computed(() => (props.skillResult?.candidates || props.skillResult?.Candidates || []).map((candidate) => ({
  path: candidate.path ?? candidate.Path,
  skills: candidate.skills || candidate.Skills || [],
})))

function resultValue(source, key) {
  if (!source) return ''
  return source[key] ?? source[key[0].toUpperCase() + key.slice(1)] ?? ''
}

function settingDisplayValue(item) {
  return poolDisplayValue({ adapter: resultValue(item, 'adapter'), field: resultValue(item, 'field'), value: resultValue(item, 'value') }, false, props.settingFields)
}

function warningText(warning) {
  const message = resultValue(warning, 'message')
  const path = resultValue(warning, 'path')
  return path ? `${message} · ${path}` : message
}

function normalizedRootPath(value) {
  const path = String(value ?? '')
  return path.trim() ? path : ''
}

function normalizedRoots(values) {
  const result = []
  const seen = new Set()
  for (const value of values || []) {
    const source = typeof value === 'string' ? { path: value } : (value || {})
    const path = normalizedRootPath(source.path ?? source.Path)
    if (!path || seen.has(path)) continue
    seen.add(path)
    const selected = source.selected ?? source.Selected
    const workspace = source.workspace ?? source.Workspace
    const available = source.available ?? source.Available
    result.push({
      path,
      selected: selected === undefined ? true : Boolean(selected),
      workspace: workspace === undefined ? false : Boolean(workspace),
      available: available === undefined ? true : Boolean(available),
    })
  }
  return result
}

async function load() {
  if (!props.open) return
  loading.value = true
  loadFailed.value = false
  error.value = ''
  maxDepth.value = 3
  advancedOpen.value = false
  try {
    const [loadedRoots, loadedSources, discoveryPaths] = await Promise.all([
      props.loadRoots(),
      props.loadSources(),
      props.resourceMode ? props.loadSkillDiscoveryPaths() : Promise.resolve(null),
    ])
    const loaded = normalizedRoots(loadedRoots)
    roots.value = loaded
    selectedRoots.value = new Set(loaded.filter((root) => root.selected).map((root) => root.path))
    selectedSources.value = new Set((loadedSources || []).filter((source) => source === 'process-env' || source === 'cc-switch'))
    builtInSkillPaths.value = discoveryPaths?.builtInPaths ?? discoveryPaths?.BuiltInPaths ?? []
    customSkillPaths.value = [...(discoveryPaths?.customPaths ?? discoveryPaths?.CustomPaths ?? [])]
  } catch (cause) {
    roots.value = []
    selectedRoots.value = new Set()
    selectedSources.value = new Set()
    builtInSkillPaths.value = []
    customSkillPaths.value = []
    loadFailed.value = true
    error.value = String(cause?.message || cause || '')
  } finally {
    loading.value = false
  }
}

async function addSkillDiscoveryPath() {
  customSkillPaths.value = [...customSkillPaths.value, '']
  await nextTick()
  customPathInputs.value.at(-1)?.focus()
}

function removeSkillDiscoveryPath(index) {
  customSkillPaths.value = customSkillPaths.value.filter((_, candidate) => candidate !== index)
}

function toggleRoot(root) {
  const next = new Set(selectedRoots.value)
  if (next.has(root)) next.delete(root)
  else next.add(root)
  selectedRoots.value = next
}

function toggleSource(source) {
  const next = new Set(selectedSources.value)
  if (next.has(source)) next.delete(source)
  else next.add(source)
  selectedSources.value = next
}

async function addOneTimeFolder() {
  await addFolder(true)
}

async function addFolder(oneTime = false) {
  error.value = ''
  try {
    const root = normalizedRootPath(await props.pickDirectory())
    if (!root) return
    const existing = roots.value.find((entry) => entry.path === root)
    if (existing) roots.value = roots.value.map((entry) => entry.path === root ? { ...entry, selected: true, available: true } : entry)
    else roots.value = [...roots.value, { path: root, selected: true, workspace: false, available: true, oneTime }]
    selectedRoots.value = new Set([...selectedRoots.value, root])
  } catch (cause) {
    error.value = String(cause?.message || cause || '')
  }
}

async function removeRoot(root) {
  if (!root || root.workspace || props.scanning || submitting.value) return
  error.value = ''
  roots.value = roots.value.filter((entry) => entry.path !== root.path)
  const next = new Set(selectedRoots.value)
  next.delete(root.path)
  selectedRoots.value = next
}

async function submit() {
  if (!canScan.value) return
  submitting.value = true
  error.value = ''
  try {
    const sources = [...selectedSources.value].sort()
    await props.saveSources(sources)
    await props.saveRoots(roots.value.filter((root) => !root.oneTime).map((root) => ({ path: root.path, selected: selectedRoots.value.has(root.path) })))
    if (props.resourceMode) await props.saveSkillDiscoveryPaths(skillPathValidation.value.paths)
    const selectedPaths = roots.value.filter((root) => root.available && selectedRoots.value.has(root.path)).map((root) => root.path)
    if (props.resourceMode) {
      const depth = Number(maxDepth.value)
      emit('scan', {
        includeUser: true,
        includeSystem: false,
        targetIds: directoryTargets.value.map((target) => target.id),
        roots: selectedPaths,
        sources,
        maxDepth: Number.isFinite(depth) ? Math.max(1, Math.min(6, Math.trunc(depth))) : 3,
      })
    } else emit('scan', { roots: selectedPaths, sources })
  } catch (cause) {
    error.value = String(cause?.message || cause || '')
  } finally {
    submitting.value = false
  }
}

watch(() => props.open, load, { immediate: true })

let releaseFocus = () => {}
watch(dialogRef, (element) => { releaseFocus(); releaseFocus = activateDialogFocus(element, () => { if (!props.scanning && !submitting.value) emit('close') }) }, { flush: 'post' })
onBeforeUnmount(() => releaseFocus())
</script>

<template>
  <div v-if="open" class="pool-scan-backdrop" @click.self="emit('close')">
    <section ref="dialogRef" tabindex="-1" class="pool-scan-dialog" :class="{ 'pool-scan-run-dialog': runStarted }" role="dialog" aria-modal="true" :aria-label="dialogTitle">
      <header>
        <h2>{{ dialogTitle }}</h2>
        <AppButton icon-only size="sm" :disabled="scanning" :title="t('environments.pool.scanDialog.close')" :aria-label="t('environments.pool.scanDialog.close')" @click="emit('close')">
          <template #icon><AppIcon :icon="X" :size="14" /></template>
        </AppButton>
      </header>

      <template v-if="!runStarted">
      <section class="pool-scan-sources" :aria-label="t('environments.pool.scanDialog.sources')">
        <h3>{{ t('environments.pool.scanDialog.sources') }}</h3>
        <label class="pool-scan-source-option">
          <input type="checkbox" :checked="selectedSources.has('process-env')" :disabled="loading || scanning || submitting" :aria-label="t('environments.pool.scanDialog.processEnv')" @change="toggleSource('process-env')">
          <span>{{ t('environments.pool.scanDialog.processEnv') }}</span>
        </label>
        <label class="pool-scan-source-option">
          <input type="checkbox" :checked="selectedSources.has('cc-switch')" :disabled="loading || scanning || submitting" :aria-label="t('environments.pool.scanDialog.ccSwitch')" @change="toggleSource('cc-switch')">
          <span>{{ t('environments.pool.scanDialog.ccSwitch') }}</span>
        </label>
      </section>
      <div v-if="resourceMode" class="pool-scan-advanced">
        <AppButton size="sm" :aria-expanded="advancedOpen" :aria-label="t('environments.pool.scanDialog.advanced')" :disabled="scanning || submitting" @click="advancedOpen = !advancedOpen">
          <template #icon><AppIcon :icon="SlidersHorizontal" :size="14" /></template>
          {{ t('environments.pool.scanDialog.advanced') }}
        </AppButton>
        <template v-if="advancedOpen">
          <label class="pool-scan-depth">{{ t('environments.pool.scanDialog.depth') }}<input v-model.number="maxDepth" type="number" min="1" max="6" :disabled="scanning || submitting" :aria-label="t('environments.pool.scanDialog.depth')"></label>
          <section class="skill-discovery-paths" :aria-label="t('environments.pool.scanDialog.skillPaths')">
            <header>
              <h3>{{ t('environments.pool.scanDialog.skillPaths') }}</h3>
              <AppButton size="sm" :disabled="scanning || submitting" @click="addSkillDiscoveryPath">
                <template #icon><AppIcon :icon="Plus" :size="14" /></template>
                {{ t('environments.pool.scanDialog.addSkillPath') }}
              </AppButton>
            </header>
            <div v-for="path in builtInSkillPaths" :key="`built-in-${path}`" class="skill-discovery-row built-in">
              <code :title="path">{{ path }}</code>
              <span>{{ t('environments.pool.scanDialog.builtIn') }}</span>
            </div>
            <div v-for="(path, index) in customSkillPaths" :key="index" class="skill-discovery-row">
              <input ref="customPathInputs" v-model="customSkillPaths[index]" type="text" :disabled="scanning || submitting" :placeholder="t('environments.pool.scanDialog.skillPathPlaceholder')" :aria-label="t('environments.pool.scanDialog.customSkillPath', { number: index + 1 })">
              <AppButton icon-only size="sm" :disabled="scanning || submitting" :title="t('environments.pool.scanDialog.removeSkillPath', { path })" :aria-label="t('environments.pool.scanDialog.removeSkillPath', { path })" @click="removeSkillDiscoveryPath(index)">
                <template #icon><AppIcon :icon="Trash2" :size="14" /></template>
              </AppButton>
            </div>
            <p v-if="skillPathValidation.error" class="pool-scan-error" role="alert">{{ t(`environments.pool.scanDialog.skillPathErrors.${skillPathValidation.error.code}`) }}</p>
          </section>
        </template>
      </div>

      <div class="pool-scan-roots" role="group" :aria-label="t('environments.pool.scanDialog.folders')">
        <p v-if="loading" class="pool-scan-empty">{{ t('environments.pool.scanDialog.loading') }}</p>
        <p v-else-if="!roots.length" class="pool-scan-empty">{{ t('environments.pool.scanDialog.empty') }}</p>
        <div v-for="root in roots" :key="root.path" class="pool-scan-root-record" :class="{ unavailable: !root.available }">
          <label class="pool-scan-root">
            <input type="checkbox" :checked="selectedRoots.has(root.path)" :disabled="scanning || submitting || !root.available" :aria-label="t('environments.pool.scanDialog.selectFolder', { path: root.path })" @change="toggleRoot(root.path)">
            <code :title="root.path">{{ root.path }}</code>
            <span class="pool-scan-source">{{ t(root.oneTime ? 'environments.pool.scanDialog.oneTime' : root.workspace ? 'environments.pool.scanDialog.workspace' : 'environments.pool.scanDialog.saved') }}</span>
            <span v-if="!root.available" class="pool-scan-unavailable"><AppIcon :icon="TriangleAlert" :size="13" />{{ t('environments.pool.scanDialog.unavailable') }}</span>
          </label>
          <AppButton v-if="!root.workspace" icon-only size="sm" :disabled="scanning || submitting" :title="t('environments.pool.scanDialog.removeFolder', { path: root.path })" :aria-label="t('environments.pool.scanDialog.removeFolder', { path: root.path })" @click="removeRoot(root)">
            <template #icon><AppIcon :icon="Trash2" :size="14" /></template>
          </AppButton>
        </div>
      </div>

      <p v-if="error" class="pool-scan-error" role="alert">{{ error }}</p>

      <footer>
        <AppButton size="sm" :disabled="scanning || submitting" @click="addFolder()">
          <template #icon><AppIcon :icon="FolderPlus" :size="14" /></template>
          {{ t('environments.pool.scanDialog.addFolder') }}
        </AppButton>
        <AppButton v-if="resourceMode" size="sm" :disabled="scanning || submitting" @click="addOneTimeFolder">{{ t('environments.pool.scanDialog.addOneTime') }}</AppButton>
        <span class="pool-scan-spacer"></span>
        <AppButton size="sm" :disabled="scanning || submitting" @click="emit('close')">{{ t('common.cancel') }}</AppButton>
        <AppButton variant="primary" size="sm" :disabled="!canScan" :aria-label="t('environments.pool.scanDialog.start')" @click="submit">
          <template #icon><AppIcon :icon="Radar" :size="14" /></template>
          {{ t('environments.pool.scanDialog.start') }}
        </AppButton>
      </footer>
      </template>

      <div v-else class="resource-scan-run">
        <div class="resource-scan-phases" aria-live="polite">
          <div v-for="phase in phaseRows" :key="phase.kind" class="resource-scan-phase" :class="phase.status">
            <AppIcon :icon="phase.icon" :size="16" />
            <span>{{ phase.text }}</span>
          </div>
        </div>

        <div v-if="scanning" class="resource-scan-live" role="status">
          <div class="resource-scan-track" role="progressbar" :aria-label="t('environments.resources.scanRun.progressTitle')"><span></span></div>
          <code :title="progressPath">{{ progressPath || t('environments.resources.scanRun.preparing') }}</code>
          <div class="resource-scan-counts">
            <span>{{ t('environments.resources.scanRun.processed', { count: progressCount }) }}</span>
            <span>{{ t('environments.overview.warningCount', { count: progressWarnings }) }}</span>
          </div>
        </div>

        <div v-else class="resource-scan-results" role="status">
          <section class="resource-result-section">
            <h3>{{ t('environments.resources.kinds.setting') }}</h3>
            <div class="resource-result-counts">
              <span>{{ t('environments.pool.scan.added', { count: addedSettingIDs.length }) }}</span>
              <span>{{ t('environments.pool.scan.existing', { count: poolImport.existing || poolImport.Existing || 0 }) }}</span>
              <span>{{ t('environments.pool.scan.ignored', { count: poolImport.ignored || poolImport.Ignored || 0 }) }}</span>
              <span>{{ t('environments.pool.scan.invalid', { count: poolImport.invalid || poolImport.Invalid || 0 }) }}</span>
            </div>
            <div v-if="addedSettings.length" class="resource-result-list">
              <div v-for="item in addedSettings" :key="resultValue(item, 'id')" class="resource-result-row">
                <code>{{ resultValue(item, 'adapter') }} · {{ resultValue(item, 'field') }}</code>
                <span :title="settingDisplayValue(item)">{{ settingDisplayValue(item) }}</span>
              </div>
            </div>
            <p v-for="(warning, index) in settingsWarnings" :key="`setting-warning-${index}`" class="resource-result-warning">{{ warningText(warning) }}</p>
          </section>

          <section class="resource-result-section">
            <h3>{{ t('environments.resources.kinds.skill') }}</h3>
            <div class="resource-result-counts">
              <span>{{ t('environments.resources.imported', { count: importedSkills.length }) }}</span>
              <span>{{ t('environments.pool.scan.existing', { count: existingSkills.length }) }}</span>
              <span>{{ t('environments.resources.scanRun.pendingTargets', { count: candidateGroups.length }) }}</span>
              <span>{{ t('environments.overview.warningCount', { count: skillWarnings.length }) }}</span>
            </div>
            <div v-if="importedSkills.length || existingSkills.length" class="resource-result-list">
              <div v-for="skill in importedSkills" :key="`imported-${resultValue(skill, 'id')}`" class="resource-result-row resource-result-skill">
                <strong>{{ resultValue(skill, 'name') }}</strong>
                <span :title="resultValue(skill, 'description')">{{ resultValue(skill, 'description') || '—' }}</span>
                <small>{{ t('environments.resources.scanRun.importedStatus') }}</small>
              </div>
              <div v-for="skill in existingSkills" :key="`existing-${resultValue(skill, 'id')}`" class="resource-result-row resource-result-skill">
                <strong>{{ resultValue(skill, 'name') }}</strong>
                <span :title="resultValue(skill, 'description')">{{ resultValue(skill, 'description') || '—' }}</span>
                <small>{{ t('environments.resources.scanRun.existingStatus') }}</small>
              </div>
            </div>
            <div v-for="candidate in candidateGroups" :key="candidate.path" class="resource-result-candidate">
              <code :title="candidate.path">{{ candidate.path }}</code>
              <div v-for="skill in candidate.skills" :key="resultValue(skill, 'path')" class="resource-result-row resource-result-skill">
                <strong>{{ resultValue(skill, 'name') }}</strong>
                <span :title="resultValue(skill, 'description')">{{ resultValue(skill, 'description') || '—' }}</span>
                <small>{{ t('environments.resources.scanRun.pendingStatus') }}</small>
              </div>
            </div>
            <p v-for="(warning, index) in skillWarnings" :key="`skill-warning-${index}`" class="resource-result-warning">{{ warningText(warning) }}</p>
          </section>

          <section class="resource-result-section">
            <h3>{{ t('environments.resources.kinds.mcpServer') }}</h3>
            <div class="resource-result-counts">
              <span>{{ t('environments.pool.scan.added', { count: importedMCP.length }) }}</span>
              <span>{{ t('environments.pool.scan.existing', { count: existingMCP.length }) }}</span>
              <span>{{ t('environments.overview.warningCount', { count: mcpWarnings.length }) }}</span>
            </div>
            <div class="resource-result-list">
              <div v-for="server in importedMCP" :key="`mcp-imported-${resultValue(server, 'id')}`" class="resource-result-row resource-result-skill">
                <strong>{{ resultValue(server, 'name') }}</strong><span>{{ resultValue(server, 'transport') }}</span><small>{{ t('environments.resources.scanRun.importedStatus') }}</small>
              </div>
              <div v-for="server in existingMCP" :key="`mcp-existing-${resultValue(server, 'id')}`" class="resource-result-row resource-result-skill">
                <strong>{{ resultValue(server, 'name') }}</strong><span>{{ resultValue(server, 'transport') }}</span><small>{{ t('environments.resources.scanRun.existingStatus') }}</small>
              </div>
            </div>
            <p v-for="(warning, index) in mcpWarnings" :key="`mcp-warning-${index}`" class="resource-result-warning">{{ warningText(warning) }}</p>
          </section>
        </div>

        <p v-if="settingsError" class="pool-scan-error" role="alert">{{ settingsError }}</p>
        <p v-if="skillError" class="pool-scan-error" role="alert">{{ skillError }}</p>
        <footer v-if="!scanning"><span class="pool-scan-spacer"></span><AppButton size="sm" @click="emit('close')">{{ t('common.close') }}</AppButton></footer>
      </div>
    </section>
  </div>
</template>

<style scoped>
.pool-scan-sources { min-width: 0; display: grid; gap: var(--space-3); }
.pool-scan-sources h3 { margin: 0; font-size: var(--fs-sm); letter-spacing: 0; }
.pool-scan-source-option { min-width: 0; display: flex; align-items: center; gap: var(--space-3); color: var(--text-secondary); font-size: var(--fs-sm); cursor: pointer; }
.pool-scan-source-option input { width: 16px; height: 16px; margin: 0; accent-color: var(--accent); }
.pool-scan-advanced { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-4); font-size: var(--fs-sm); }
.pool-scan-depth { min-width: 0; display: flex; align-items: center; gap: var(--space-3); }
.pool-scan-depth input { width: 60px; min-width: 0; padding: var(--space-2); color: var(--text); background: var(--bg); border: 1px solid var(--border); }
.skill-discovery-paths { width: 100%; min-width: 0; display: grid; gap: var(--space-3); padding-top: var(--space-4); border-top: 1px solid var(--border); }
.skill-discovery-paths header { min-width: 0; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-3); }
.skill-discovery-paths h3 { margin: 0; font-size: var(--fs-sm); letter-spacing: 0; }
.skill-discovery-row { min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr) 32px; align-items: center; gap: var(--space-3); }
.skill-discovery-row.built-in { grid-template-columns: minmax(0, 1fr) auto; min-height: 32px; padding-inline: var(--space-3); background: var(--elevated); }
.skill-discovery-row code { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.skill-discovery-row span { color: var(--text-muted); font-size: var(--fs-xs); }
.skill-discovery-row input { width: 100%; min-width: 0; height: 32px; padding: 0 var(--space-3); color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius-sm); box-sizing: border-box; font: inherit; font-size: var(--fs-sm); }
.pool-scan-backdrop { position: fixed; inset: 0; z-index: 40; display: grid; place-items: center; padding: var(--space-8); background: rgba(0, 0, 0, .48); }
.pool-scan-dialog { width: min(620px, 100%); max-height: calc(100vh - 64px); overflow: auto; display: grid; gap: var(--space-6); padding: var(--space-8); border: 1px solid var(--border-strong); border-radius: var(--radius-md); background: var(--surface); box-shadow: var(--shadow-lg); box-sizing: border-box; }
.pool-scan-run-dialog { width: min(840px, 100%); }
.pool-scan-dialog header, .pool-scan-dialog footer { display: flex; align-items: center; gap: var(--space-4); }
.pool-scan-dialog header { justify-content: space-between; }
.pool-scan-dialog h2 { margin: 0; font-size: var(--fs-lg); letter-spacing: 0; }
.pool-scan-roots { min-height: 112px; max-height: min(360px, 45vh); overflow: auto; border-block: 1px solid var(--border); }
.pool-scan-root-record { min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr) 32px; align-items: center; gap: var(--space-3); padding: var(--space-3); border-bottom: 1px solid var(--border); }
.pool-scan-root-record:last-child { border-bottom: 0; }
.pool-scan-root-record:hover { background: var(--elevated); }
.pool-scan-root-record.unavailable { color: var(--text-muted); }
.pool-scan-root { min-width: 0; display: grid; grid-template-columns: 18px minmax(0, 1fr) auto; align-items: center; gap: var(--space-3); color: inherit; cursor: pointer; }
.pool-scan-root input { width: 16px; height: 16px; margin: 0; accent-color: var(--accent); }
.pool-scan-root code { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--fs-sm); }
.pool-scan-source { color: var(--text-muted); font-size: var(--fs-xs); }
.pool-scan-unavailable { grid-column: 2 / -1; display: flex; align-items: center; gap: var(--space-2); color: var(--warning); font-size: var(--fs-xs); }
.pool-scan-empty { margin: 0; padding: var(--space-8); color: var(--text-muted); text-align: center; font-size: var(--fs-sm); }
.pool-scan-error { margin: 0; color: var(--danger); font-size: var(--fs-sm); overflow-wrap: anywhere; }
.resource-scan-run { min-width: 0; display: grid; gap: var(--space-6); }
.resource-scan-phases { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-4); }
.resource-scan-phase { min-width: 0; display: flex; align-items: center; gap: var(--space-3); padding: var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-sm); color: var(--text-muted); font-size: var(--fs-sm); }
.resource-scan-phase.running { border-color: var(--accent); color: var(--text); }
.resource-scan-phase.running :deep(svg) { animation: resource-scan-spin 1s linear infinite; }
.resource-scan-phase.complete { color: var(--success); }
.resource-scan-phase.failed, .resource-scan-phase.canceled { color: var(--danger); }
.resource-scan-live { min-width: 0; display: grid; gap: var(--space-4); }
.resource-scan-track { height: 4px; overflow: hidden; background: var(--elevated); }
.resource-scan-track span { display: block; width: 35%; height: 100%; background: var(--accent); animation: resource-scan-track 1.25s ease-in-out infinite; }
.resource-scan-live code { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-secondary); font-size: var(--fs-sm); }
.resource-scan-counts, .resource-result-counts { display: flex; flex-wrap: wrap; gap: var(--space-5); color: var(--text-muted); font-size: var(--fs-xs); }
.resource-scan-results { display: grid; gap: var(--space-7); }
.resource-result-section { min-width: 0; display: grid; gap: var(--space-4); padding-top: var(--space-5); border-top: 1px solid var(--border); }
.resource-result-section h3 { margin: 0; font-size: var(--fs-sm); letter-spacing: 0; }
.resource-result-list, .resource-result-candidate { min-width: 0; display: grid; }
.resource-result-candidate { gap: var(--space-3); padding-top: var(--space-3); }
.resource-result-candidate > code { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-muted); font-size: var(--fs-xs); }
.resource-result-row { min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.5fr); gap: var(--space-4); padding: var(--space-3) 0; border-bottom: 1px solid var(--border); font-size: var(--fs-sm); }
.resource-result-row > * { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.resource-result-skill { grid-template-columns: minmax(0, 1fr) minmax(0, 1.5fr) auto; }
.resource-result-skill span, .resource-result-skill small { color: var(--text-muted); }
.resource-result-warning { margin: 0; color: var(--warning); font-size: var(--fs-xs); overflow-wrap: anywhere; }
@keyframes resource-scan-spin { to { transform: rotate(360deg); } }
@keyframes resource-scan-track { from { transform: translateX(-110%); } to { transform: translateX(310%); } }
@media (prefers-reduced-motion: reduce) { .resource-scan-phase.running :deep(svg), .resource-scan-track span { animation: none; } }
.pool-scan-dialog footer { flex-wrap: wrap; }
.pool-scan-spacer { flex: 1; }
@media (max-width: 560px) { .pool-scan-backdrop { padding: var(--space-5); } .pool-scan-dialog { padding: var(--space-6); } .pool-scan-spacer { display: none; } .pool-scan-dialog footer > * { flex: 1; } .resource-scan-phases { grid-template-columns: 1fr; } .resource-result-row, .resource-result-skill { grid-template-columns: 1fr; gap: var(--space-2); } }
</style>
