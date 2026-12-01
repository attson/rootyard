<script setup>
import { computed, ref, watch } from 'vue'
import { ChevronDown, ChevronRight, Radar, Search } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import EnvironmentPoolManager from './EnvironmentPoolManager.vue'
import EnvironmentPoolScanDialog from './EnvironmentPoolScanDialog.vue'
import EnvironmentSkillDrawer from './EnvironmentSkillDrawer.vue'
import { filterResources, groupSkillVersions, isEnvironmentStaleError, skillPackageForSkill, skillPackageGroups, skillResourceUsage } from '../../projectEnvironmentUi.js'

const { t } = useI18n()
const props = defineProps({
  document: { type: Object, required: true },
  loadScanRoots: { type: Function, required: true },
  saveScanRoots: { type: Function, required: true },
  deleteScanRoot: { type: Function, required: true },
  pickScanRoot: { type: Function, required: true },
  scanning: { type: Boolean, default: false },
  startScan: { type: Function, required: true },
  acceptCandidate: { type: Function, required: true },
  readSkillFile: { type: Function, required: true },
  openSkillArtifact: { type: Function, required: true },
  resourceScanResult: { type: Object, default: null },
  settingsScanResult: { type: Object, default: null },
  scanProgress: { type: Object, default: () => ({}) },
  scanPhases: { type: Object, default: () => ({ setting: 'idle', skill: 'idle' }) },
  scanError: { type: String, default: '' },
  settingsScanError: { type: String, default: '' },
  skillScanError: { type: String, default: '' },
})
const emit = defineEmits(['dismiss-candidate'])
const kind = ref('setting')
const search = ref('')
const selectedID = ref('')
const scanOpen = ref(false)
const scanStarted = ref(false)
const candidates = ref([])
const selections = ref({})
const registering = ref('')
const error = ref('')
const stale = ref(false)
const collapsedPackages = ref(new Set())
const errorMessage = computed(() => stale.value ? t('environments.pool.errors.stale') : error.value)
const rows = computed(() => groupSkillVersions(filterResources(props.document, { kind: 'skill', search: search.value }))
  .flatMap((group) => group.versions.map((skill) => ({ ...skill, usage: skillResourceUsage(props.document, skill.id) }))))
const groupedSkills = computed(() => skillPackageGroups(props.document, search.value, t))
const packageRows = computed(() => groupedSkills.value.packages.map((skillPackage) => ({
  ...skillPackage,
  members: skillPackage.members.map((member) => member.skill
    ? { ...member, usage: skillResourceUsage(props.document, member.skill.id) }
    : member),
})))
const ungroupedRows = computed(() => groupedSkills.value.ungrouped.map((skill) => ({
  ...skill,
  usage: skillResourceUsage(props.document, skill.id),
})))
const selected = computed(() => rows.value.find((row) => row.id === selectedID.value))
const selectedPackage = computed(() => selected.value ? skillPackageForSkill(props.document, selected.value.id) : null)
const scanCounts = computed(() => ({
  imported: (props.resourceScanResult?.imported || props.resourceScanResult?.Imported || []).length,
  existing: (props.resourceScanResult?.existing || props.resourceScanResult?.Existing || []).length,
}))
const warnings = computed(() => props.resourceScanResult?.warnings || props.resourceScanResult?.Warnings || [])

watch(() => props.resourceScanResult, (result) => {
  candidates.value = (result?.candidates || result?.Candidates || []).map((candidate) => ({
    id: candidate.id ?? candidate.ID,
    path: candidate.path ?? candidate.Path,
    skills: (candidate.skills || candidate.Skills || []).map((skill) => ({
      path: skill.path ?? skill.Path,
      name: skill.name ?? skill.Name,
      valid: Boolean((skill.path ?? skill.Path) && (skill.contentHash ?? skill.ContentHash) && (skill.files || skill.Files || []).includes('SKILL.md')),
    })),
  }))
  selections.value = Object.fromEntries(candidates.value.map((candidate) => [candidate.id, selections.value[candidate.id] ?? candidate.skills.filter((skill) => skill.valid).map((skill) => skill.path)]))
}, { immediate: true })

function toggleSkill(candidateID, path) {
  const current = selections.value[candidateID] || []
  selections.value = { ...selections.value, [candidateID]: current.includes(path) ? current.filter((value) => value !== path) : [...current, path] }
}
function dismissCandidate(id) {
  candidates.value = candidates.value.filter((candidate) => candidate.id !== id)
  emit('dismiss-candidate', id)
}
async function registerCandidate(candidate) {
  if (registering.value) return
  registering.value = candidate.id
  error.value = ''; stale.value = false
  try {
    await props.acceptCandidate({ candidateId: candidate.id, skillPaths: selections.value[candidate.id] || [] })
    dismissCandidate(candidate.id)
  } catch (cause) {
    stale.value = isEnvironmentStaleError(cause)
    if (!stale.value) error.value = String(cause?.message || cause)
  } finally { registering.value = '' }
}
async function scan(request) {
  error.value = ''; stale.value = false
  scanStarted.value = true
  try {
    await props.startScan(request)
  } catch (cause) {
    scanStarted.value = false
    stale.value = isEnvironmentStaleError(cause)
    if (!stale.value) error.value = String(cause?.message || cause)
  }
}
function openScan() {
  scanStarted.value = false
  scanOpen.value = true
}
function closeScan() {
  if (props.scanning) return
  scanOpen.value = false
  scanStarted.value = false
}
function packageExpanded(id) {
  return !collapsedPackages.value.has(id)
}
function togglePackage(id) {
  const next = new Set(collapsedPackages.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  collapsedPackages.value = next
}
</script>

<template>
  <section class="resource-pool">
    <div class="resource-segments" role="group" :aria-label="t('environments.resources.kind')">
      <button v-for="option in ['setting', 'skill']" :key="option" type="button" :aria-label="t(`environments.resources.kinds.${option}`)" :aria-pressed="kind === option" :class="{ active: kind === option }" @click="kind = option">{{ t(`environments.resources.kinds.${option}`) }}</button>
    </div>
    <p v-if="scanError" class="resource-error" role="alert">{{ scanError }}</p>
    <p v-if="settingsScanError" class="resource-error" role="alert">{{ t('environments.resources.scanErrors.setting', { message: settingsScanError }) }}</p>
    <p v-if="skillScanError" class="resource-error" role="alert">{{ t('environments.resources.scanErrors.skill', { message: skillScanError }) }}</p>
    <EnvironmentPoolManager v-show="kind === 'setting'" v-bind="$attrs" :document="document" :scanning="scanning" :start-scan="startScan" :open-scan="openScan" :load-scan-roots="loadScanRoots" :save-scan-roots="saveScanRoots" :delete-scan-root="deleteScanRoot" :pick-scan-root="pickScanRoot" />
    <div v-if="kind === 'skill'" class="resource-skills">
      <div class="resource-toolbar">
        <label class="resource-search"><AppIcon :icon="Search" :size="14" /><input v-model="search" :placeholder="t('environments.resources.search')" :aria-label="t('environments.resources.search')"></label>
        <AppButton size="sm" :disabled="scanning" :title="t('environments.resources.scan')" :aria-label="t('environments.resources.scan')" @click="openScan"><template #icon><AppIcon :icon="Radar" :size="14" /></template>{{ t('environments.resources.scan') }}</AppButton>
      </div>
      <div class="resource-scroll">
        <div class="skill-table" role="table" :aria-label="t('environments.resources.kinds.skill')">
          <div class="skill-row skill-head" role="row"><span role="columnheader">{{ t('environments.resources.name') }}</span><span role="columnheader">{{ t('environments.resources.description') }}</span><span role="columnheader">{{ t('environments.resources.hash') }}</span><span role="columnheader">{{ t('environments.resources.files') }}</span><span role="columnheader">{{ t('environments.resources.presets') }}</span><span role="columnheader">{{ t('environments.resources.targets') }}</span></div>
          <template v-for="skillPackage in packageRows" :key="skillPackage.id">
            <div class="skill-row skill-package-row" role="row">
              <span role="cell" class="skill-package-title">
                <button class="skill-package-toggle" type="button" :title="t(packageExpanded(skillPackage.id) ? 'environments.resources.collapsePackage' : 'environments.resources.expandPackage', { name: skillPackage.displayName })" :aria-label="t(packageExpanded(skillPackage.id) ? 'environments.resources.collapsePackage' : 'environments.resources.expandPackage', { name: skillPackage.displayName })" :aria-expanded="packageExpanded(skillPackage.id)" @click="togglePackage(skillPackage.id)">
                  <AppIcon :icon="packageExpanded(skillPackage.id) ? ChevronDown : ChevronRight" :size="14" />
                </button>
                <strong :title="skillPackage.displayName">{{ skillPackage.displayName }}</strong>
              </span>
              <code role="cell" :title="skillPackage.source">{{ skillPackage.source }}</code>
              <code role="cell" :title="skillPackage.version">{{ skillPackage.version || '—' }}</code>
              <span role="cell">{{ t('environments.resources.installedPackageMembers', { installed: skillPackage.installedCount, total: skillPackage.expectedCount }) }}</span>
              <span role="cell">—</span><span role="cell">—</span>
            </div>
            <div v-for="member in (packageExpanded(skillPackage.id) ? skillPackage.members : [])" :key="`${skillPackage.id}:${member.name}`" class="skill-row skill-package-member" :class="{ missing: !member.installed }" role="row">
              <span role="cell">
                <button v-if="member.skill" class="skill-name" type="button" :title="member.skill.name" @click="selectedID = member.skill.id">{{ member.skill.name }}</button>
                <span v-else class="skill-member-name" :title="member.name">{{ member.name }}</span>
              </span>
              <span role="cell" :title="member.skill?.description || t('environments.resources.missingPackageMember')">{{ member.skill?.description || t('environments.resources.missingPackageMember') }}</span>
              <code role="cell" :title="member.skill?.contentHash || ''">{{ member.skill?.contentHash?.slice(0, 12) || '—' }}</code>
              <span role="cell">{{ member.skill?.files?.length ?? '—' }}</span><span role="cell">{{ member.usage?.presets?.length ?? '—' }}</span><span role="cell">{{ member.usage?.targets?.length ?? '—' }}</span>
            </div>
          </template>
          <div v-for="row in ungroupedRows" :key="row.id" class="skill-row" role="row">
            <span role="cell"><button class="skill-name" type="button" :title="row.name" @click="selectedID = row.id">{{ row.name }}</button></span>
            <span role="cell" :title="row.description">{{ row.description || '—' }}</span>
            <code role="cell" :title="row.contentHash">{{ row.contentHash.slice(0, 12) }}</code>
            <span role="cell">{{ row.files.length }}</span><span role="cell">{{ row.usage.presets.length }}</span><span role="cell">{{ row.usage.targets.length }}</span>
          </div>
        </div>
        <p v-if="!packageRows.length && !ungroupedRows.length" class="resource-empty">{{ t('environments.resources.empty') }}</p>
        <div v-if="resourceScanResult" class="resource-scan-summary" role="status"><span>{{ t('environments.resources.imported', { count: scanCounts.imported }) }}</span><span>{{ t('environments.pool.scan.existing', { count: scanCounts.existing }) }}</span></div>
        <p v-for="(warning, index) in warnings" :key="index" class="resource-warning">{{ warning.message || warning.Message }} <code>{{ warning.path || warning.Path }}</code></p>
        <section v-if="candidates.length" class="resource-candidates" :aria-label="t('environments.resources.candidates')">
          <h3>{{ t('environments.resources.candidates') }}</h3>
          <div v-for="candidate in candidates" :key="candidate.id" class="resource-candidate">
            <header><code :title="candidate.path">{{ candidate.path }}</code><AppButton size="sm" :disabled="Boolean(registering)" @click="registerCandidate(candidate)">{{ t('environments.resources.register') }}</AppButton><AppButton size="sm" :disabled="Boolean(registering)" @click="dismissCandidate(candidate.id)">{{ t('environments.resources.ignore') }}</AppButton></header>
            <label v-for="skill in candidate.skills" :key="skill.path" class="candidate-skill"><input type="checkbox" :checked="selections[candidate.id]?.includes(skill.path)" :disabled="!skill.valid || Boolean(registering)" :aria-label="t('environments.resources.importSkill', { name: skill.name })" @change="toggleSkill(candidate.id, skill.path)"><span>{{ skill.name }}</span><code :title="skill.path">{{ skill.path }}</code></label>
          </div>
        </section>
        <p v-if="errorMessage" class="resource-error" role="alert">{{ errorMessage }}</p>
      </div>
    </div>
    <EnvironmentPoolScanDialog :open="scanOpen" resource-mode :run-started="scanStarted" :targets="document.config.targets" :settings="document.config.resources.settings" :scanning="scanning" :phases="scanPhases" :progress="scanProgress" :settings-result="settingsScanResult" :skill-result="resourceScanResult" :settings-error="settingsScanError" :skill-error="skillScanError" :load-roots="loadScanRoots" :save-roots="saveScanRoots" :delete-root="deleteScanRoot" :pick-directory="pickScanRoot" @scan="scan" @close="closeScan" />
    <EnvironmentSkillDrawer v-if="kind === 'skill' && selected" :skill="selected" :skill-package="selectedPackage" :usage="selected.usage" :read-skill-file="readSkillFile" :open-skill-artifact="openSkillArtifact" @close="selectedID = ''" />
  </section>
</template>

<style scoped>
.resource-pool > .pool-manager { flex: 1; }
.resource-pool { width: 100%; min-width: 0; min-height: 0; display: flex; flex-direction: column; overflow: hidden; }
.resource-segments { display: flex; gap: var(--space-2); flex: 0 0 auto; padding: var(--space-5) var(--space-6); border-bottom: 1px solid var(--border); }
.resource-segments button { min-width: 0; border: 1px solid transparent; border-radius: var(--radius-sm); padding: var(--space-3) var(--space-5); background: transparent; color: var(--text-muted); font: inherit; font-size: var(--fs-sm); cursor: pointer; }
.resource-segments button.active { color: var(--selection-fg); background: var(--selection-bg); border-color: var(--selection-border); font-weight: var(--fw-semibold); }
.resource-skills { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; }
.resource-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-4); padding: var(--space-5) var(--space-6); }
.resource-search { flex: 1; min-width: 100px; display: flex; align-items: center; gap: var(--space-3); }
.resource-search input { width: 100%; min-width: 0; background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius-sm); padding: var(--space-3); color: var(--text); font: inherit; font-size: var(--fs-sm); box-sizing: border-box; }
.resource-scroll { flex: 1; min-height: 0; min-width: 0; overflow: auto; }
.skill-table { width: 100%; min-width: 760px; }
.skill-row { display: grid; grid-template-columns: minmax(0, 1.1fr) minmax(0, 1.6fr) minmax(0, 1fr) repeat(3, minmax(0, .55fr)); gap: var(--space-3); align-items: center; padding: var(--space-4) var(--space-6); border-bottom: 1px solid var(--border); font-size: var(--fs-sm); }
.skill-row > * { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.skill-head { color: var(--text-muted); font-size: var(--fs-xs); }
.skill-head > * { white-space: normal; overflow-wrap: anywhere; }
.skill-name { display: block; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding: 0; border: 0; background: transparent; color: var(--text); font: inherit; cursor: pointer; }
.skill-package-row { background: var(--elevated); font-weight: 500; }
.skill-package-title { display: flex; align-items: center; gap: var(--space-2); }
.skill-package-title strong { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.skill-package-toggle { width: 28px; height: 28px; flex: 0 0 28px; display: inline-flex; align-items: center; justify-content: center; padding: 0; border: 0; background: transparent; color: var(--text-muted); cursor: pointer; }
.skill-package-toggle:hover, .skill-package-toggle:focus-visible { color: var(--text); }
.skill-package-member.missing { color: var(--text-muted); }
.skill-member-name { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.resource-empty { padding: var(--space-8); color: var(--text-muted); text-align: center; font-size: var(--fs-sm); }
.resource-scan-summary { display: flex; flex-wrap: wrap; gap: var(--space-5); padding: var(--space-5) var(--space-6); color: var(--text-muted); font-size: var(--fs-xs); }
.resource-candidates { padding: var(--space-5) var(--space-6); }
.resource-candidates h3 { margin: 0 0 var(--space-4); font-size: var(--fs-sm); }
.resource-candidate { padding-block: var(--space-4); border-top: 1px solid var(--border); }
.resource-candidate header { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); }
.resource-candidate header code { flex: 1; min-width: 100px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--fs-xs); }
.candidate-skill { display: grid; grid-template-columns: 18px minmax(0, .7fr) minmax(0, 1fr); align-items: center; gap: var(--space-3); padding-block: var(--space-3); font-size: var(--fs-sm); }
.candidate-skill > * { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.resource-error, .resource-warning { margin: var(--space-5) var(--space-6); overflow-wrap: anywhere; font-size: var(--fs-sm); }
.resource-error { color: var(--danger); }
.resource-warning { color: var(--warning); }
</style>
