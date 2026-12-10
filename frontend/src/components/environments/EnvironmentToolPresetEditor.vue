<script setup>
import { computed, getCurrentInstance, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import { environmentTools, toolNames, toolDraft, toolConfigurationFromDraft, commonToolSettings, canonicalConnectionField, connectionFieldRole, isToolConnectionField, toolConnectionEnvironment, toolConnectionRoles, visibleSettingFields, parseTypedSettingValue } from '../../toolPresetUi.js'

const props = defineProps({ settingFields: { type: Array, default: undefined }, modelValue: { type: Object, default: () => ({}) }, servers: { type: Array, default: () => [] }, poolItems: { type: Array, default: () => [] }, fixedTool: { type: String, default: '' }, launchEnvEnabled: Boolean, connectionActionLabel: { type: String, default: 'useLaunchEnv' }, showMcp: { type: Boolean, default: true } })
const emit = defineEmits(['update:modelValue', 'validity', 'connection-env'])
const { t } = useI18n()
const instanceID = getCurrentInstance().uid
const settingValues = new Map()
const selectedTool = ref('claude')
const tool = computed({ get: () => props.fixedTool || selectedTool.value, set: (name) => { selectedTool.value = name } })
const drafts = ref({})
const connectionModes = ref({})
const lastConfigurations = new Map()
const draft = computed(() => drafts.value[tool.value])
const invalidFields = ref({})
const error = computed(() => !configuration() || Object.keys(invalidFields.value).some((key) => key.startsWith(`${tool.value}:`)))
const errorCode = computed(() => { if (error.value && Object.keys(invalidFields.value).some((key) => key.startsWith(`${tool.value}:`))) return 'settings'; try { toolConfigurationFromDraft(draft.value); return '' } catch (cause) { return cause.message } })
const settings = computed(() => { try { const value = JSON.parse(draft.value.settingsText); return value && typeof value === 'object' && !Array.isArray(value) ? value : null } catch { return null } })
const editableFields = computed(() => visibleSettingFields(props.settingFields, tool.value, { ...settings.value, ...draft.value?.poolItemIds }).filter((field) => !isToolConnectionField(tool.value, field.key) && (tool.value !== 'codex' || field.custom)).map((field) => ({ ...field, ...(commonToolSettings[tool.value]?.find((entry) => entry.key === field.key) || {}), boolean: field.type === 'boolean' })))
const visibleConnectionFields = computed(() => toolConnectionRoles(tool.value))
function fieldLabel(field) { return field.custom || !commonToolSettings[tool.value]?.some((entry) => entry.key === field.key) ? field.key : t(`environmentTools.fields.${field.key}`) }
function setTypedSetting(field, text) {
  const key = `${tool.value}:${field.key}`
  try { const value = parseTypedSettingValue(field, text)
    delete invalidFields.value[key]; setSetting(field.key, value)
  } catch { invalidFields.value[key] = text; reportValidity() }
}
function settingText(field) { const invalid = invalidFields.value[`${tool.value}:${field.key}`]; if (invalid != null) return invalid; return field.type === 'json' ? JSON.stringify(settings.value?.[field.key], null, 2) : settings.value?.[field.key] }
function poolOptions(field) { return props.poolItems.filter((item) => item.adapter === tool.value && item.field === field.key) }
function selectPoolItem(field, id) { if (!configuration()) return; const item = poolOptions(field).find((item) => item.id === id); if (!item) return; const next = toolDraft({ ...configuration(), poolItemIds: { ...draft.value.poolItemIds, [field.key]: id } }, props.poolItems, props.settingFields, tool.value); drafts.value[tool.value] = next; delete invalidFields.value[`${tool.value}:${field.key}`]; update() }
function connectionPoolOptions(role) { return props.poolItems.filter((item) => item.adapter === tool.value && connectionFieldRole(tool.value, item.field) === role) }
function connectionPoolID(name, role) { const current = drafts.value[name]; const field = current?.connectionFieldNames?.[role]; return field ? current.poolItemIds[field] || '' : '' }
function selectedConnectionPoolID(role) { return connectionPoolID(tool.value, role) }
function connectionMode(role) {
  const explicit = connectionModes.value[`${tool.value}:${role}`]
  if (explicit) return explicit
  if (selectedConnectionPoolID(role)) return 'reference'
  return draft.value.connection[role] ? 'set' : 'inherit'
}
function resetConflictingAuthMode(role) {
  if (role === 'apiKey') delete connectionModes.value[`${tool.value}:token`]
  if (role === 'token') delete connectionModes.value[`${tool.value}:apiKey`]
}
function setConnectionMode(role, mode) {
  const key = `${tool.value}:${role}`
  connectionModes.value[key] = mode
  if (mode === 'reference') { reportValidity(); return }
  for (const field of Object.keys(draft.value.poolItemIds)) if (connectionFieldRole(tool.value, field) === role) delete draft.value.poolItemIds[field]
  if (mode === 'inherit') delete draft.value.connection[role]
  draft.value.connectionFieldNames[role] = canonicalConnectionField(tool.value, role)
  update()
}
function selectConnectionPoolItem(role, id) {
  const item = connectionPoolOptions(role).find((entry) => entry.id === id)
  if (!item) return
  for (const field of Object.keys(draft.value.poolItemIds)) if (connectionFieldRole(tool.value, field) === role || (role === 'apiKey' && connectionFieldRole(tool.value, field) === 'token') || (role === 'token' && connectionFieldRole(tool.value, field) === 'apiKey')) delete draft.value.poolItemIds[field]
  if (role === 'apiKey') delete draft.value.connection.token
  if (role === 'token') delete draft.value.connection.apiKey
  resetConflictingAuthMode(role)
  draft.value.connection[role] = item.value
  draft.value.connectionFieldNames[role] = item.field
  draft.value.poolItemIds[item.field] = item.id
  connectionModes.value[`${tool.value}:${role}`] = 'reference'
  update()
}
function connectionFieldName(role) { return draft.value.connectionFieldNames?.[role] || canonicalConnectionField(tool.value, role) }
const showCredentials = ref(false)
const sensitiveNativeSettings = computed(() => editableFields.value.some((field) => field.sensitive && (!settings.value || Object.hasOwn(settings.value, field.key) || draft.value?.poolItemIds[field.key])))
const connectionResult = computed(() => {
  try { return { environment: toolConnectionEnvironment(tool.value, draft.value.connection, settings.value), error: '' } }
  catch (cause) { return { environment: {}, error: cause.message } }
})
const connectionEnv = computed(() => connectionResult.value.environment)
const connectionError = computed(() => connectionResult.value.error)
const missingIDs = computed(() => draft.value.mcpServerIds.filter((id) => !props.servers.some((server) => server.id === id)))

function reportValidity() {
  const pendingConnection = Object.entries(connectionModes.value).some(([key, mode]) => {
    const separator = key.indexOf(':')
    const name = key.slice(0, separator)
    const role = key.slice(separator + 1)
    return mode === 'reference' ? !connectionPoolID(name, role) : mode === 'set' && !drafts.value[name]?.connection?.[role]
  })
  emit('validity', !pendingConnection && !Object.keys(invalidFields.value).length && environmentTools.every((name) => configuration(name)))
}
watch(tool, () => { showCredentials.value = false; reportValidity() })
function configurationKey(configuration) {
  return JSON.stringify([configuration, Object.values(configuration?.poolItemIds || {}).map((id) => { const item = props.poolItems.find((item) => item.id === id); return item ? [item.id, item.field, item.value] : [id] })])
}
watch(() => [props.modelValue, props.poolItems], ([next]) => {
  for (const name of environmentTools) {
    const serialized = configurationKey(next[name])
    if (!drafts.value[name] || serialized !== lastConfigurations.get(name)) {
      if (name === tool.value) showCredentials.value = false
      for (const key of Object.keys(connectionModes.value)) if (key.startsWith(`${name}:`)) delete connectionModes.value[key]
      drafts.value[name] = toolDraft(next[name], props.poolItems, props.settingFields, name)
      for (const key of Object.keys(invalidFields.value)) if (key.startsWith(`${name}:`)) delete invalidFields.value[key]
      for (const key of settingValues.keys()) if (key.startsWith(`${name}:`)) settingValues.delete(key)
    }
    lastConfigurations.set(name, serialized)
  }
  reportValidity()
}, { immediate: true })
function configuration(name = tool.value) {
  if (Object.keys(invalidFields.value).some((key) => key.startsWith(`${name}:`))) return null
  try { return toolConfigurationFromDraft(drafts.value[name]) } catch { return null }
}
function update() {
  const value = configuration()
  reportValidity()
  if (value) {
    lastConfigurations.set(tool.value, configurationKey(value))
    emit('update:modelValue', { ...props.modelValue, [tool.value]: value })
  }
}
function setSetting(key, value) {
  if (!settings.value) return
  const next = { ...settings.value }
  next[key] = value
  delete draft.value.poolItemIds[key]
  draft.value.settingsText = JSON.stringify(next, null, 2)
  update()
}
function settingManaged(key) {
  return settings.value != null && Object.hasOwn(settings.value, key)
}
function setSettingMode(field, mode) {
  if (!settings.value) return
  const next = { ...settings.value }
  delete draft.value.poolItemIds[field.key]
  const cacheKey = `${tool.value}:${field.key}`
  delete invalidFields.value[cacheKey]
  if (mode === 'inherit') {
    settingValues.set(cacheKey, next[field.key])
    delete next[field.key]
  } else if (!Object.hasOwn(next, field.key)) {
    next[field.key] = settingValues.get(cacheKey) ?? (field.boolean ? false : field.type === 'json' ? {} : field.type === 'number' ? 0 : field.options?.[0] ?? '')
  }
  draft.value.settingsText = JSON.stringify(next, null, 2)
  update()
}
function updateAdvancedSettings() {
  try { parseTypedSettingValue({ type: 'json' }, draft.value.settingsText) } catch { invalidFields.value[`${tool.value}:$advanced`] = draft.value.settingsText; reportValidity(); return }
  for (const key of Object.keys(invalidFields.value)) if (key.startsWith(`${tool.value}:`)) delete invalidFields.value[key]
  if (settings.value) for (const [field, original] of Object.entries(draft.value.referenceValues)) {
		if (!isToolConnectionField(tool.value, field) && JSON.stringify(settings.value[field]) !== original) delete draft.value.poolItemIds[field]
  }
  update()
}
function updateConnection(field) {
	for (const key of Object.keys(draft.value.poolItemIds)) if (connectionFieldRole(tool.value, key) === field) delete draft.value.poolItemIds[key]
	connectionModes.value[`${tool.value}:${field}`] = 'set'
	draft.value.connectionFieldNames[field] = canonicalConnectionField(tool.value, field)
	if (field === 'apiKey' && draft.value.connection.apiKey) { delete draft.value.connection.token; resetConflictingAuthMode(field); for (const key of Object.keys(draft.value.poolItemIds)) if (connectionFieldRole(tool.value, key) === 'token') delete draft.value.poolItemIds[key] }
	if (field === 'token' && draft.value.connection.token) { delete draft.value.connection.apiKey; resetConflictingAuthMode(field); for (const key of Object.keys(draft.value.poolItemIds)) if (connectionFieldRole(tool.value, key) === 'apiKey') delete draft.value.poolItemIds[key] }
  if (tool.value === 'antigravity' && draft.value.connection.apiKey && settings.value) {
    if (settings.value.modelProvider !== 'gemini') delete draft.value.poolItemIds.modelProvider
    draft.value.settingsText = JSON.stringify({ ...settings.value, modelProvider: 'gemini' }, null, 2)
  }
  update()
}
function exportConnection() {
  if (!error.value && Object.keys(connectionEnv.value).length) emit('connection-env', { ...connectionEnv.value })
}
</script>

<template>
  <section class="tool-editor">
    <div v-if="!fixedTool" class="tool-tabs app-tabs" role="group" :aria-label="t('environmentTools.tool')">
      <button v-for="name in environmentTools" :key="name" type="button" :aria-pressed="tool === name" :class="{ active: tool === name }" @click="tool = name">{{ toolNames[name] }}</button>
    </div>
    <template v-if="editableFields.length">
      <div class="connection-heading"><h4>{{ t(tool === 'antigravity' ? 'environmentTools.agySettings' : 'environmentTools.commonSettings') }}</h4><AppButton v-if="editableFields.some((field) => field.sensitive)" size="sm" @click="showCredentials = !showCredentials">{{ t(showCredentials ? 'settingFields.hideValues' : 'settingFields.showValues') }}</AppButton></div>
      <p class="muted">{{ t('environmentTools.managementHint') }}</p>
      <div class="common-fields">
        <div v-for="field in editableFields" :key="field.key" class="environment-field-row">
          <label :for="`tool-mode-${instanceID}-${tool}-${field.key}`" class="environment-field-key" :title="field.key"><span>{{ fieldLabel(field) }}</span><code v-if="fieldLabel(field) !== field.key">{{ field.key }}</code></label>
          <select :id="`tool-mode-${instanceID}-${tool}-${field.key}`" :aria-label="t('environments.fields.managementMode', { field: fieldLabel(field) })" :value="settingManaged(field.key) ? 'set' : 'inherit'" :disabled="!settings" @change="setSettingMode(field, $event.target.value)"><option value="inherit">{{ t('environments.fields.notManaged') }}</option><option value="set">{{ t('environments.fields.set') }}</option></select>
          <div class="setting-value-control">
            <input v-if="!settingManaged(field.key)" :readonly="true" :aria-label="t('environments.fields.valueLabel', { field: fieldLabel(field) })" :placeholder="t('environmentTools.nativeNotRead')" value="" />
            <input v-else-if="field.sensitive && !showCredentials" type="password" autocomplete="new-password" :value="settingText(field)" :aria-label="t('environments.fields.valueLabel', { field: fieldLabel(field) })" @input="setTypedSetting(field, $event.target.value)" />
            <select v-else-if="field.options || field.boolean" :value="settings[field.key]" :aria-label="t('environments.fields.valueLabel', { field: fieldLabel(field) })" @change="setSetting(field.key, field.boolean ? $event.target.value === 'true' : $event.target.value)"><template v-if="field.boolean"><option value="true">{{ t('environmentTools.enabled') }}</option><option value="false">{{ t('environmentTools.disabled') }}</option></template><option v-for="value in field.options || []" :key="value" :value="value">{{ value }}</option></select>
            <textarea v-else-if="field.type === 'json'" :value="settingText(field)" rows="3" spellcheck="false" :aria-label="t('environments.fields.valueLabel', { field: fieldLabel(field) })" :aria-invalid="Object.hasOwn(invalidFields, `${tool}:${field.key}`)" @input="setTypedSetting(field, $event.target.value)" />
            <input v-else :type="field.type === 'number' ? 'number' : 'text'" :value="settingText(field)" :aria-label="t('environments.fields.valueLabel', { field: fieldLabel(field) })" :aria-invalid="Object.hasOwn(invalidFields, `${tool}:${field.key}`)" @input="setTypedSetting(field, $event.target.value)" />
            <select v-if="poolOptions(field).length" :disabled="error" :value="draft.poolItemIds[field.key] || ''" :aria-label="t('environments.pool.references.select', { field: fieldLabel(field) })" @change="selectPoolItem(field, $event.target.value)"><option value="">{{ t('environments.pool.references.selectPlaceholder') }}</option><option v-for="item in poolOptions(field)" :key="item.id" :value="item.id">{{ item.name || (field.sensitive ? '••••' : item.value) }}</option></select>
          </div>
        </div>
      </div>
      <details class="advanced-settings" :open="errorCode === 'settings'"><summary>{{ t('environmentTools.advancedSettings') }}</summary><AppButton v-if="sensitiveNativeSettings && !showCredentials" size="sm" @click="showCredentials = true">{{ t('settingFields.showValues') }}</AppButton><label v-else class="field">{{ t(tool === 'antigravity' ? 'environmentTools.agySettings' : 'environmentTools.settings') }}<textarea v-model="draft.settingsText" spellcheck="false" :aria-invalid="errorCode === 'settings'" @input="updateAdvancedSettings" /></label></details>
    </template>
    <section class="connection-fields" :aria-label="t('environmentTools.connection')">
      <div class="connection-heading"><h4>{{ t('environmentTools.connection') }}</h4><AppButton size="sm" @click="showCredentials = !showCredentials">{{ t(showCredentials ? 'environmentTools.hideCredentials' : 'environmentTools.showCredentials') }}</AppButton></div>
      <div class="connection-rows">
        <div v-for="field in visibleConnectionFields" :key="field" class="environment-field-row">
		  <label :for="`tool-connection-${instanceID}-${tool}-${field}`" class="environment-field-key"><span>{{ t(`environmentTools.${field}`) }}</span><code>{{ connectionFieldName(field) }}</code></label>
		  <select :aria-label="t('environments.fields.managementMode', { field: t(`environmentTools.${field}`) })" :value="connectionMode(field)" @change="setConnectionMode(field, $event.target.value)"><option value="inherit">{{ t('environments.fields.notManaged') }}</option><option value="set">{{ t('environments.fields.set') }}</option><option value="reference" :disabled="!connectionPoolOptions(field).length && !selectedConnectionPoolID(field)">{{ t('environments.fields.reference') }}</option></select>
		  <div class="setting-value-control">
            <select v-if="connectionMode(field) === 'reference'" :value="selectedConnectionPoolID(field)" :aria-invalid="!selectedConnectionPoolID(field)" :aria-label="t('environments.pool.references.select', { field: t(`environmentTools.${field}`) })" @change="selectConnectionPoolItem(field, $event.target.value)"><option value="">{{ t('environments.pool.references.selectPlaceholder') }}</option><option v-for="item in connectionPoolOptions(field)" :key="item.id" :value="item.id">{{ item.field }} · {{ item.source?.label || item.name || '••••' }}</option></select>
            <input v-else :id="`tool-connection-${instanceID}-${tool}-${field}`" v-model="draft.connection[field]" class="environment-field-value" :disabled="connectionMode(field) === 'inherit'" :aria-invalid="connectionMode(field) === 'set' && !draft.connection[field]" :type="showCredentials ? field === 'baseUrl' ? 'url' : 'text' : 'password'" :autocomplete="field === 'baseUrl' ? 'off' : 'new-password'" spellcheck="false" :aria-label="t(`environmentTools.${field}`)" @input="updateConnection(field)" />
          </div>
        </div>
      </div>
      <p class="muted">{{ t('environmentTools.connectionHint') }}</p>
      <p v-if="tool === 'antigravity'" class="muted">{{ t('environmentTools.agyConnectionHint') }}</p>
      <p v-if="connectionError && !error" role="alert" class="error">{{ t(`environmentTools.errors.${connectionError}`) }}</p>
      <AppButton v-if="launchEnvEnabled" size="sm" class="connection-export" :disabled="error || !Object.keys(connectionEnv).length" @click="exportConnection">{{ t(`environmentTools.${connectionActionLabel}`) }}</AppButton>
    </section>
    <div v-if="error" role="alert" class="error">{{ t(`environmentTools.errors.${errorCode || 'settings'}`) }}</div>
    <template v-if="showMcp">
    <span class="field-label">{{ t('environmentTools.mcpSelection') }}</span>
    <div v-if="!servers.length" class="muted">{{ t('environmentTools.noServers') }}</div>
    <label v-for="server in servers" :key="server.id" class="server-option">
      <input v-model="draft.mcpServerIds" type="checkbox" :value="server.id" @change="update" />
      <span><strong>{{ server.name }}</strong><small :title="server.description || server.command || server.url">{{ server.description || server.command || server.url }}</small></span>
      <small>{{ server.transport }}</small>
    </label>
    <div v-if="missingIDs.length" role="alert" class="error">{{ t('environmentTools.missingServers', { ids: missingIDs.join(', ') }) }}</div>
    </template>
  </section>
</template>

<style scoped>
.tool-editor { display: flex; flex-direction: column; gap: var(--space-5); min-width: 0; }
.tool-tabs { display: flex; flex-wrap: wrap; gap: var(--space-2); }
.field { display: flex; flex-direction: column; gap: var(--space-3); font-size: var(--fs-sm); }
.setting-value-control { min-width: 0; display: grid; gap: var(--space-2); padding-block: var(--space-3); }
.setting-value-control textarea { min-height: 72px; }
.common-fields, .connection-rows { border-top: 1px solid var(--border); }
.connection-fields { display: flex; flex-direction: column; gap: var(--space-5); min-width: 0; padding-block: var(--space-5); border-block: 1px solid var(--border); }
.connection-heading { display: flex; align-items: center; justify-content: space-between; gap: var(--space-5); }
h4 { margin: 0; font-size: var(--fs-sm); font-weight: var(--fw-medium); color: var(--text-secondary); }
.connection-export { align-self: flex-start; }
.advanced-settings { min-width: 0; font-size: var(--fs-sm); }
.advanced-settings summary { color: var(--text-muted); cursor: pointer; margin-bottom: var(--space-4); }
.connection-fields p { margin: 0; }
.field-label { font-size: var(--fs-sm); color: var(--text-secondary); }
textarea { box-sizing: border-box; width: 100%; min-height: 120px; resize: vertical; border: 1px solid var(--border-strong); border-radius: var(--radius-md); padding: var(--space-4); background: var(--bg); color: var(--text); font: var(--fs-xs)/1.5 var(--font-mono); }
.server-option { display: flex; align-items: center; gap: var(--space-4); padding: var(--space-4); border: 1px solid var(--border); border-radius: var(--radius-md); font-size: var(--fs-sm); }
.server-option > span { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: var(--space-1); }
.server-option strong { font-weight: var(--fw-medium); overflow-wrap: anywhere; }
.server-option small { color: var(--text-muted); font-size: var(--fs-xs); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.error { color: var(--danger); font-size: var(--fs-sm); overflow-wrap: anywhere; }
.muted { color: var(--text-muted); font-size: var(--fs-sm); }
</style>

<style scoped src="./environmentFieldRows.css"></style>
