<script setup>
import { computed, getCurrentInstance, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { CircleAlert, Search, X } from 'lucide-vue-next'
import AppButton from '../ui/AppButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import { groupSkillVersions, selectSkillVersion, skillPackageDisplayName, skillPackageSelection, skillPackageSelectionState } from '../../projectEnvironmentUi.js'

const props = defineProps({
  modelValue: { type: Array, default: () => [] },
  skills: { type: Array, default: () => [] },
  skillPackages: { type: Array, default: () => [] },
})
const emit = defineEmits(['update:modelValue'])
const { t } = useI18n()
const instanceID = getCurrentInstance().uid
const search = ref('')
const allGroups = computed(() => groupSkillVersions(props.skills))
const packageMemberNames = computed(() => new Set(props.skillPackages.flatMap((skillPackage) => skillPackage.members.map((member) => member.name))))
const packages = computed(() => {
  const query = search.value.trim().toLowerCase()
  return props.skillPackages.map((skillPackage) => ({
    ...skillPackage,
    displayName: skillPackageDisplayName(skillPackage, t),
    members: skillPackage.members.map((member) => ({
      ...member,
      installed: Boolean(member.skillId && props.skills.some((skill) => skill.id === member.skillId)),
      versions: allGroups.value.find((group) => group.name === member.name)?.versions || [],
    })),
  })).filter((skillPackage) => !query || [skillPackage.name, skillPackage.displayName, skillPackage.source, ...skillPackage.members.flatMap((member) => [member.name, ...member.versions.map((version) => version.description)])]
    .some((value) => String(value || '').toLowerCase().includes(query)))
})
const groups = computed(() => {
  const query = search.value.trim().toLowerCase()
  return allGroups.value.filter((group) => !packageMemberNames.value.has(group.name) && group.name.toLowerCase().includes(query))
})
const missingIDs = computed(() => props.modelValue.filter((id) => !props.skills.some((skill) => skill.id === id)))

function included(group) {
  return group.versions.some((version) => props.modelValue.includes(version.id))
}

function displayedVersion(versions) {
  return versions.find((version) => props.modelValue.includes(version.id)) || versions[0]
}

function versionWarning(name, versions) {
  return t('environments.presets.skillVersionsWarning', { name, count: versions.length })
}

function choose(id) {
  emit('update:modelValue', selectSkillVersion(props.modelValue, id, props.skills))
}

function include(group, checked) {
  if (checked) choose(group.versions[0].id)
  else {
    const ids = new Set(group.versions.map((version) => version.id))
    emit('update:modelValue', props.modelValue.filter((id) => !ids.has(id)).sort())
  }
}

function packageState(skillPackage) {
  return skillPackageSelectionState(props.modelValue, skillPackage)
}

function includePackage(skillPackage, checked) {
  emit('update:modelValue', skillPackageSelection(props.modelValue, skillPackage, checked, props.skills))
}

function includedPackageMember(member) {
  return member.versions.some((version) => props.modelValue.includes(version.id))
}

function includePackageMember(member, checked) {
  if (checked) choose(member.skillId)
  else include({ versions: member.versions }, false)
}

function removeMissing(id) {
  emit('update:modelValue', props.modelValue.filter((selected) => selected !== id))
}

function versionLabel(version) {
  return t('environments.presets.skillVersion', { name: version.name, version: version.contentHash.slice(0, 12) })
}
</script>

<template>
  <div class="preset-skills">
    <label class="skill-search">
      <AppIcon :icon="Search" :size="14" />
      <input v-model="search" :aria-label="t('environments.resources.search')" :placeholder="t('environments.resources.search')">
    </label>
    <div v-for="id in missingIDs" :key="id" class="missing-skill" role="alert">
      <span>{{ t('environments.presets.unavailableSkill', { id }) }}</span>
      <AppButton icon-only size="sm" :title="t('environments.presets.removeUnavailableSkill', { id })" :aria-label="t('environments.presets.removeUnavailableSkill', { id })" @click="removeMissing(id)">
        <template #icon><AppIcon :icon="X" :size="14" /></template>
      </AppButton>
    </div>
    <fieldset v-for="skillPackage in packages" :key="skillPackage.id" class="skill-group skill-package-group" :aria-label="skillPackage.displayName">
      <legend class="skill-package-legend">
        <label class="skill-inclusion">
          <input type="checkbox" :checked="packageState(skillPackage) === 'checked'" :indeterminate="packageState(skillPackage) === 'partial'" :disabled="!skillPackage.members.some((member) => member.installed)" :aria-label="t('environments.presets.includeSkillPackage', { name: skillPackage.displayName })" @change="includePackage(skillPackage, $event.target.checked)">
          <span :title="skillPackage.displayName">{{ skillPackage.displayName }}</span>
        </label>
        <span class="skill-package-count">{{ t('environments.resources.installedPackageMembers', { installed: skillPackage.members.filter((member) => member.installed).length, total: skillPackage.members.length }) }}</span>
      </legend>
      <div v-for="member in skillPackage.members" :key="member.name" class="skill-package-member" :class="{ missing: !member.installed }">
        <label class="skill-inclusion skill-member-inclusion">
          <input type="checkbox" :checked="member.installed && includedPackageMember(member)" :disabled="!member.installed" :aria-label="t('environments.presets.includeSkill', { name: member.name })" @change="includePackageMember(member, $event.target.checked)">
          <span :title="member.name">{{ member.name }}</span>
          <span v-if="member.versions.length > 1" class="skill-conflict" tabindex="0" role="img" :title="versionWarning(member.name, member.versions)" :aria-label="versionWarning(member.name, member.versions)"><AppIcon :icon="CircleAlert" :size="14" /></span>
          <small v-if="!member.installed">{{ t('environments.resources.missingPackageMember') }}</small>
          <span v-if="member.installed" class="skill-description" :title="displayedVersion(member.versions)?.description">{{ displayedVersion(member.versions)?.description }}</span>
          <span v-if="member.installed" class="skill-file-count">{{ t('environments.presets.skillFileCount', { count: displayedVersion(member.versions)?.files.length || 0 }) }}</span>
        </label>
        <label v-for="(version, index) in (member.installed && member.versions.length > 1 ? member.versions : [])" :key="version.id" class="skill-version">
          <input
            type="radio"
            :name="`preset-skills-${instanceID}-${skillPackage.id}-${member.name}`"
            :value="version.id"
            :checked="modelValue.includes(version.id)"
            :disabled="!includedPackageMember(member)"
            :aria-label="versionLabel(version)"
            @change="choose(version.id)"
          >
          <span :title="version.contentHash">{{ t('environments.presets.versionNumber', { number: index + 1 }) }}</span>
          <span class="skill-description" :title="version.description">{{ version.description }}</span>
          <span class="skill-file-count">{{ t('environments.presets.skillFileCount', { count: version.files.length }) }}</span>
        </label>
      </div>
    </fieldset>
    <fieldset v-for="group in groups" :key="group.name" class="skill-group" :aria-label="group.name">
      <legend>
        <label class="skill-inclusion">
          <input type="checkbox" :checked="included(group)" :aria-label="t('environments.presets.includeSkill', { name: group.name })" @change="include(group, $event.target.checked)">
          <span :title="group.name">{{ group.name }}</span>
          <span v-if="group.versions.length > 1" class="skill-conflict" tabindex="0" role="img" :title="versionWarning(group.name, group.versions)" :aria-label="versionWarning(group.name, group.versions)"><AppIcon :icon="CircleAlert" :size="14" /></span>
          <span class="skill-description" :title="displayedVersion(group.versions)?.description">{{ displayedVersion(group.versions)?.description }}</span>
          <span class="skill-file-count">{{ t('environments.presets.skillFileCount', { count: displayedVersion(group.versions)?.files.length || 0 }) }}</span>
        </label>
      </legend>
      <label v-for="(version, index) in (group.versions.length > 1 ? group.versions : [])" :key="version.id" class="skill-version">
        <input
          type="radio"
          :name="`preset-skills-${instanceID}-${group.name}`"
          :value="version.id"
          :checked="modelValue.includes(version.id)"
          :disabled="!included(group)"
          :aria-label="versionLabel(version)"
          @change="choose(version.id)"
        >
        <span :title="version.contentHash">{{ t('environments.presets.versionNumber', { number: index + 1 }) }}</span>
        <span class="skill-description" :title="version.description">{{ version.description }}</span>
        <span class="skill-file-count">{{ t('environments.presets.skillFileCount', { count: version.files.length }) }}</span>
      </label>
    </fieldset>
    <p v-if="!packages.length && !groups.length" class="skills-empty">{{ t('environments.resources.empty') }}</p>
  </div>
</template>

<style scoped>
.preset-skills { min-width: 0; padding-top: var(--space-5); }
.skill-search { display: flex; align-items: center; gap: var(--space-3); height: 30px; padding: 0 var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-sm); color: var(--text-muted); }
.skill-search input { flex: 1; width: 100%; min-width: 0; border: 0; outline: 0; background: transparent; color: var(--text); font: inherit; }
.skill-group { min-width: 0; margin: var(--space-4) 0 0; padding: 0 0 var(--space-4); border: 0; border-bottom: 1px solid var(--border); }
legend { width: 100%; max-width: 100%; padding: 0; }
.skill-inclusion { min-width: 0; display: flex; align-items: center; gap: var(--space-5); min-height: 38px; color: var(--text); font-weight: var(--fw-medium); cursor: pointer; }
.skill-inclusion > input, .skill-inclusion > span:not(.skill-description) { flex-shrink: 0; }
.skill-inclusion > span:first-of-type { flex-basis: 150px; max-width: 34%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.skill-inclusion .skill-description { flex: 1; font-weight: var(--fw-normal); color: var(--text-muted); }
.skill-package-legend { width: 100%; display: flex; align-items: center; justify-content: space-between; gap: var(--space-4); }
.skill-package-legend > .skill-inclusion { flex: 1; }
.skill-package-legend .skill-inclusion > span:first-of-type { flex-basis: auto; max-width: 100%; }
.skill-package-count { flex: 0 0 auto; color: var(--text-muted); font-size: var(--fs-xs); font-weight: var(--fw-normal); }
.skill-package-member { border-top: 1px solid var(--border); }
.skill-member-inclusion { padding-left: var(--space-6); font-size: var(--fs-sm); font-weight: var(--fw-normal); }
.skill-member-inclusion small { color: var(--text-muted); font-size: var(--fs-xs); }
.skill-package-member.missing { color: var(--text-muted); }
.skill-version { display: grid; grid-template-columns: 16px auto minmax(0, 1fr) auto; align-items: center; gap: var(--space-4); min-height: 32px; padding-left: var(--space-8); color: var(--text-secondary); font-size: var(--fs-sm); }
.skill-conflict { position: relative; display: inline-flex; color: var(--warning); outline-offset: 2px; }
.skill-conflict:hover::after, .skill-conflict:focus::after { content: attr(title); position: absolute; top: 100%; right: 0; z-index: var(--z-menu); width: 240px; max-width: 55vw; padding: var(--space-4); border: 1px solid var(--warning-line); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); box-shadow: var(--shadow-md); font-size: var(--fs-xs); font-weight: var(--fw-normal); line-height: 1.5; }
input[type='checkbox'], input[type='radio'] { margin: 0; accent-color: var(--accent); }
.skill-version code { font-family: var(--font-mono); font-size: var(--fs-xs); }
.skill-description { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.skill-file-count, .skills-empty { color: var(--text-muted); font-size: var(--fs-xs); }
.missing-skill { display: flex; align-items: center; gap: var(--space-4); margin-top: var(--space-4); color: var(--warning); font-size: var(--fs-sm); }
.missing-skill span { flex: 1; min-width: 0; overflow-wrap: anywhere; }
@media (max-width: 800px) { .skill-version { grid-template-columns: 16px auto minmax(0, 1fr); padding-block: var(--space-3); } .skill-version .skill-description { grid-column: 2 / -1; grid-row: 2; } .skill-file-count { justify-self: end; } .skill-inclusion { flex-wrap: wrap; gap: var(--space-3) var(--space-4); padding-block: var(--space-3); } .skill-inclusion > span:first-of-type { max-width: 65%; } .skill-inclusion .skill-description { flex-basis: 100%; order: 1; padding-left: 24px; } .skill-file-count { margin-left: auto; } }
</style>
