<script setup>
import { computed, getCurrentInstance, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, Package } from 'lucide-vue-next'
import AppIcon from '../ui/AppIcon.vue'
import EnvironmentTokenEstimate from './EnvironmentTokenEstimate.vue'
import { formatTokenCount } from '../../tokenEstimateUi.js'
import EnvironmentObservedSkill from './EnvironmentObservedSkill.vue'
import { currentTargetConfiguration, currentTargetSkillGroups, environmentIssueMessage, skillPackageDisplayName } from '../../projectEnvironmentUi.js'
const props = defineProps({ settingFields: { type: Array, default: undefined }, inspection: { type: Object, default: null }, loading: Boolean, skillsOnly: Boolean, nativeScope: Boolean, tokenEstimate: { type: Object, default: null }, tokenLoading: Boolean, tokenError: { default: '' }, requestTokens: { type: Function, default: null } })
const emit = defineEmits(['skills-active'])
const { t, n, locale } = useI18n()
const settings = computed(() => currentTargetConfiguration(props.inspection || {}, props.settingFields))
const skillGroups = computed(() => currentTargetSkillGroups(props.inspection || {}))
const skillCount = computed(() => skillGroups.value.reduce((sum, group) => sum + group.skills.length, 0))
const instanceID = getCurrentInstance().uid
const typeTabs = computed(() => [...settings.value.map((setting) => ({ id: setting.adapter, count: setting.fields.length })), { id: 'skills', count: skillCount.value }])
const requestedType = ref('')
const showValues = ref(false)
watch(() => [props.inspection, props.settingFields], () => { showValues.value = false }, { deep: true })
const fieldValue = (setting, field) => !showValues.value && props.settingFields?.some(definition => definition.adapter === setting.adapter && definition.key === field.key && definition.sensitive) ? '••••' : field.value
const selectedType = computed(() => props.skillsOnly ? 'skills' : (typeTabs.value.some((tab) => tab.id === requestedType.value) ? requestedType.value : typeTabs.value[0]?.id))
watch(selectedType, () => { showValues.value = false })
watch([selectedType, () => props.loading, () => props.inspection], () => { emit('skills-active', selectedType.value === 'skills' && !props.loading && Boolean(props.inspection)) }, { immediate: true })
const hasSensitiveFields = (setting) => setting.fields.some(field => props.settingFields?.some(definition => definition.adapter === setting.adapter && definition.key === field.key && definition.sensitive))
const codexConfigTokens = computed(() => props.tokenEstimate?.clients?.find(client => client.tool === 'codex')?.configTokens)
const typeNavigation = ref(null)
watch(() => props.inspection?.targetId || props.inspection?.TargetID, () => { requestedType.value = '' })
function typeKeydown(event) {
  if (!['ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const ids = typeTabs.value.map((tab) => tab.id)
  const index = ids.indexOf(selectedType.value)
  requestedType.value = event.key === 'Home' ? ids[0] : event.key === 'End' ? ids.at(-1) : ids[(index + (event.key === 'ArrowDown' ? 1 : -1) + ids.length) % ids.length]
  typeNavigation.value?.querySelector(`[data-config-type="${requestedType.value}"]`)?.focus()
}
const issues = computed(() => props.inspection?.issues || props.inspection?.Issues || [])
</script>
<template>
  <section class="current-configuration" :aria-label="t('environments.repositoryStatus.current')">
    <p v-if="loading" role="status">{{ t('environments.repositoryStatus.inspecting') }}</p>
    <p v-else-if="!inspection">{{ t('environments.status.uninspected') }}</p>
    <template v-else>
      <div class="configuration-layout" :class="{ 'fixed-type': skillsOnly }">
      <nav v-if="!skillsOnly" ref="typeNavigation" class="configuration-types" role="tablist" aria-orientation="vertical" :aria-label="t('environments.repositoryStatus.configurationTypes')" @keydown="typeKeydown">
        <button v-for="tab in typeTabs" :id="`configuration-${instanceID}-${tab.id}-tab`" :key="tab.id" type="button" role="tab" :data-config-type="tab.id" :aria-label="t(`environments.targets.${tab.id}`)" :aria-selected="selectedType === tab.id" :aria-controls="`configuration-${instanceID}-${tab.id}`" :tabindex="selectedType === tab.id ? 0 : -1" @click="requestedType = tab.id"><span>{{ t(`environments.targets.${tab.id}`) }}</span><small>{{ tab.count }}</small></button>
      </nav>
      <div class="configuration-content">
      <section v-for="setting in skillsOnly ? [] : settings" v-show="selectedType === setting.adapter" :id="`configuration-${instanceID}-${setting.adapter}`" :key="setting.adapter" class="current-provider" role="tabpanel" :aria-labelledby="`configuration-${instanceID}-${setting.adapter}-tab`" tabindex="0">
        <header class="provider-heading">
          <h4>{{ t(`environments.targets.${setting.adapter}`) }}</h4>
          <span v-if="setting.adapter === 'codex' && Number.isSafeInteger(codexConfigTokens)" class="native-config-tokens" :title="t('tokenEstimates.nativeConfigHint') + '\n' + t('tokenEstimates.exact', { count: n(codexConfigTokens) })">{{ t('tokenEstimates.shortTitle') }} ≈ {{ formatTokenCount(codexConfigTokens, locale) }}</span>
          <button v-if="selectedType === setting.adapter && hasSensitiveFields(setting)" type="button" class="native-reveal" @click="showValues = !showValues">{{ t(showValues ? 'environments.pool.actions.hideValue' : 'environments.pool.actions.revealValue') }}</button>
        </header>
        <p class="native-note">{{ t(setting.adapter === 'git' ? 'environments.repositoryStatus.gitCurrentNote' : 'environments.repositoryStatus.codexCurrentNote') }}</p>
        <code class="native-path" :title="setting.path">{{ setting.path }}</code>
        <div v-for="field in setting.fields" :key="field.key" class="current-field">
          <code>{{ field.key }}</code><strong>{{ fieldValue(setting, field) }}</strong>
          <small :title="field.origin">{{ t('environments.repositoryStatus.origin') }} {{ field.origin }}</small>
        </div>
        <p v-if="!setting.fields.length">{{ t('environments.repositoryStatus.noSettings') }}</p>
      </section>
      <section v-show="selectedType === 'skills'" :id="`configuration-${instanceID}-skills`" class="available-skills" :role="skillsOnly ? undefined : 'tabpanel'" :aria-labelledby="skillsOnly ? undefined : `configuration-${instanceID}-skills-tab`" tabindex="0">
        <header class="available-skills-heading"><h4 class="skills-heading">{{ t(nativeScope ? 'environments.rules.installedSkills' : 'environments.repositoryStatus.availableSkills') }} <span>{{ skillCount }}</span></h4><EnvironmentTokenEstimate v-if="requestTokens" compact :estimate="tokenEstimate" :loading="tokenLoading" :error="tokenError" @retry="requestTokens" /></header>
        <p class="native-note">{{ t(nativeScope ? 'environments.rules.installedSkillsHint' : 'environments.repositoryStatus.skillsNote') }}</p>
        <section v-for="group in skillGroups" :key="group.scope" class="skill-scope">
          <h5>{{ t(`environments.repositoryStatus.skillScopes.${group.scope}`) }} <span>{{ group.skills.length }}</span></h5>
          <details v-for="pkg in group.packages" :key="pkg.id" class="observed-package" :data-skill-package="pkg.id">
            <summary><AppIcon class="package-chevron" :icon="ChevronRight" :size="14" /><AppIcon :icon="Package" :size="16" /><strong>{{ skillPackageDisplayName(pkg, t) }}</strong><small v-if="pkg.version">{{ pkg.version }}</small><span class="package-count">{{ t('environments.repositoryStatus.packageSkillCount', { count: pkg.skills.length }) }}</span></summary>
            <div class="package-members"><EnvironmentObservedSkill v-for="skill in pkg.skills" :key="skill.path" :skill="skill" :show-tokens="Boolean(requestTokens)" :token-estimate="tokenEstimate?.availableSkills?.[skill.path]" :token-loading="tokenLoading" /></div>
          </details>
          <div v-if="group.ungrouped.length" class="standalone-skills">
            <h6 v-if="group.packages.length">{{ t('environments.repositoryStatus.standaloneSkills') }}</h6>
            <EnvironmentObservedSkill v-for="skill in group.ungrouped" :key="skill.path" :skill="skill" :show-tokens="Boolean(requestTokens)" :token-estimate="tokenEstimate?.availableSkills?.[skill.path]" :token-loading="tokenLoading" />
          </div>
        </section>
        <p v-if="!skillGroups.length">{{ t(nativeScope ? 'environments.rules.noInstalledSkills' : 'environments.repositoryStatus.noSkills') }}</p>
      </section>
      </div>
      </div>
      <div v-for="(issue, index) in nativeScope ? [] : issues" :key="index" class="current-issue" role="alert">{{ environmentIssueMessage(issue, t) }}<pre v-if="issue.detail || issue.Detail">{{ issue.detail || issue.Detail }}</pre></div>
    </template>
  </section>
</template>
<style scoped>
.current-configuration { min-width: 0; display: grid; gap: var(--space-8); }
.native-reveal { border: 0; background: transparent; color: var(--text-secondary); font: inherit; font-size: var(--fs-xs); cursor: pointer; padding: 0; margin-left: auto; white-space: nowrap; }
.provider-heading, .available-skills-heading { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-4) var(--space-7); min-width: 0; }
.available-skills-heading .token-estimate { margin-left: auto; }
.native-config-tokens { color: var(--text-muted); font-size: var(--fs-xs); }
.configuration-layout { min-width: 0; display: grid; grid-template-columns: 104px minmax(0, 1fr); gap: var(--space-8); align-items: start; }
.configuration-layout.fixed-type { grid-template-columns: minmax(0, 1fr); }
.configuration-content { min-width: 0; }
.configuration-types { position: sticky; top: 0; min-width: 0; display: grid; gap: var(--space-3); }
.configuration-types button { min-width: 0; display: flex; justify-content: space-between; align-items: center; gap: var(--space-3); padding: var(--space-5); border: 1px solid transparent; border-radius: var(--radius-sm); background: transparent; color: var(--text-secondary); font: inherit; font-size: var(--fs-sm); cursor: pointer; }
.configuration-types button[aria-selected='true'] { background: var(--selection-bg); color: var(--selection-fg); border-color: var(--selection-border); font-weight: var(--fw-semibold); }
.configuration-types small { font-size: var(--fs-xs); font-weight: var(--fw-regular); }
.configuration-types button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
h3, h4, p { margin: 0; }
h3, h4 { font-size: var(--fs-sm); }
p, small, .native-path { color: var(--text-muted); font-size: var(--fs-xs); }
.native-path { display: block; overflow-wrap: anywhere; }
.current-provider { min-width: 0; display: grid; gap: var(--space-4); padding: var(--space-7); border: 1px solid var(--border); border-radius: var(--radius-md); }
.current-provider h4, .skills-heading { font-size: var(--fs-base); }
.skills-heading { display: flex; align-items: center; gap: var(--space-4); }
.skills-heading span { color: var(--text-muted); font-size: var(--fs-xs); font-weight: var(--fw-regular); }
.native-note { line-height: 1.6; }
.current-field { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr); gap: var(--space-3); padding: var(--space-4) 0; border-bottom: 1px solid var(--border); font-size: var(--fs-xs); }
.current-field > *, .current-skill > * { min-width: 0; overflow-wrap: anywhere; }
.current-field small { grid-column: 1 / -1; }
.current-field:last-child { border-bottom: 0; padding-bottom: 0; }
.available-skills, .skill-scope { min-width: 0; display: grid; gap: var(--space-4); }
.skill-scope h5 { display: flex; align-items: center; gap: var(--space-3); margin: 0; padding-block: var(--space-3); font-size: var(--fs-sm); color: var(--text-secondary); }
.skill-scope h5 span { padding: var(--space-1) var(--space-3); border-radius: var(--radius-sm); background: var(--elevated); color: var(--text-muted); font-weight: normal; }
.observed-package { min-width: 0; border: 1px solid var(--border); border-radius: var(--radius-md); }
.observed-package summary { min-width: 0; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-4); padding: var(--space-6); cursor: pointer; list-style: none; color: var(--text-secondary); font-size: var(--fs-sm); }
.observed-package summary::-webkit-details-marker { display: none; }
.observed-package summary strong { min-width: 0; overflow-wrap: anywhere; color: var(--text); }
.observed-package summary small, .package-count { color: var(--text-muted); font-size: var(--fs-xs); }
.package-count { margin-left: auto; }
.package-chevron { transition: transform var(--dur-fast); }
.observed-package[open] .package-chevron { transform: rotate(90deg); }
.package-members { min-width: 0; padding: 0 var(--space-7); border-top: 1px solid var(--border); }
.package-members :deep(.current-skill:last-child) { border-bottom: 0; }
.standalone-skills { min-width: 0; }
.standalone-skills h6 { margin: var(--space-4) 0 0; color: var(--text-muted); font-size: var(--fs-xs); font-weight: var(--fw-regular); }
.current-issue { color: var(--danger); font-size: var(--fs-xs); overflow-wrap: anywhere; }
pre { white-space: pre-wrap; font: inherit; }
@media (max-width: 680px) { .configuration-layout { grid-template-columns: 82px minmax(0, 1fr); gap: var(--space-6); } .configuration-types button { padding-inline: var(--space-3); } .current-provider { padding: var(--space-6); } }
</style>
