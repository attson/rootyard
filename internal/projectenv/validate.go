package projectenv

import (
	"encoding/hex"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"
)

func ValidateConfig(cfg Config) error {
	if err := validateSkillDiscoveryPaths(cfg.SkillDiscoveryPaths); err != nil {
		return err
	}
	if err := validateSettingFields(cfg); err != nil {
		return newError(ErrInvalidEnvironment, "invalid setting fields", err.Error())
	}
	if err := validateLaunchEnvPresets(cfg.LaunchEnvPresets); err != nil {
		return err
	}
	var launchPresets []LaunchEnvPreset
	for _, preset := range cfg.Presets {
		if preset.LaunchEnv != nil {
			launchPresets = append(launchPresets, LaunchEnvPreset{ID: preset.ID, Name: preset.Name, Env: preset.LaunchEnv})
		}
	}
	if err := validateLaunchEnvPresets(launchPresets); err != nil {
		return err
	}
	if cfg.Version != CurrentConfigVersion {
		return newError(ErrUnsupportedVersion, "unsupported project environment version", fmt.Sprintf("version %d", cfg.Version))
	}
	if err := validateToolResources(cfg); err != nil {
		return err
	}
	pool, err := validatePool(Pool{Items: cfg.Resources.Settings, Ignored: cfg.Resources.IgnoredSettings}, cfg)
	if err != nil {
		return err
	}

	skills, err := validateSkills(cfg.Resources.Skills)
	if err != nil {
		return err
	}
	if err := validateSkillPackages(cfg.Resources.SkillPackages, skills); err != nil {
		return err
	}
	presets := make(map[string]Preset, len(cfg.Presets))
	for _, preset := range cfg.Presets {
		if strings.TrimSpace(preset.ID) == "" || strings.TrimSpace(preset.Name) == "" {
			return newError(ErrInvalidEnvironment, "preset ID and name are required", preset.ID)
		}
		if _, exists := presets[preset.ID]; exists {
			return newError(ErrInvalidEnvironment, "duplicate preset ID", preset.ID)
		}
		if err := validatePresetFields(AdapterGit, preset.Git, pool, cfg); err != nil {
			return err
		}
		if err := validatePresetFields(AdapterCodex, preset.Codex, pool, cfg); err != nil {
			return err
		}
		if err := validatePresetSkills(preset.SkillIDs, skills); err != nil {
			return err
		}
		presets[preset.ID] = preset
	}

	if err := validatePresetReference(cfg.Defaults.PresetID, presets); err != nil {
		return err
	}
	if err := validateGitFieldsForConfig(cfg, cfg.Defaults.Git); err != nil {
		return err
	}
	if err := validateCodexFields(cfg.Defaults.Codex); err != nil {
		return err
	}

	ruleIDs := make(map[string]struct{}, len(cfg.Rules))
	rulePaths := make(map[string]string, len(cfg.Rules))
	for _, rule := range cfg.Rules {
		if strings.TrimSpace(rule.ID) == "" || strings.TrimSpace(rule.Path) == "" {
			return newError(ErrInvalidEnvironment, "rule ID and path are required", rule.ID)
		}
		if _, exists := ruleIDs[rule.ID]; exists {
			return newError(ErrInvalidEnvironment, "duplicate rule ID", rule.ID)
		}
		ruleIDs[rule.ID] = struct{}{}
		path, err := canonicalPathWithoutIO(rule.Path)
		if err != nil {
			return newError(ErrInvalidEnvironment, "invalid directory rule path", err.Error())
		}
		if existing, exists := rulePaths[path]; exists {
			return newError(ErrDuplicateRulePath, "duplicate directory rule path", existing+" and "+rule.ID)
		}
		rulePaths[path] = rule.ID
		if err := validatePresetReference(rule.PresetID, presets); err != nil {
			return err
		}
		if err := validateGitFieldsForConfig(cfg, rule.Git); err != nil {
			return err
		}
		if err := validateCodexFields(rule.Codex); err != nil {
			return err
		}
	}

	return validateTargets(cfg.Targets, presets, skills, cfg)
}

func ValidateEnvironmentFields(fields EnvironmentFields) error {
	if err := validateFields(fields.Git); err != nil {
		return err
	}
	return validateCodexFields(fields.Codex)
}

func validatePresetReference(id string, presets map[string]Preset) error {
	if id == "" {
		return nil
	}
	if _, ok := presets[id]; !ok {
		return newError(ErrPresetNotFound, "environment preset not found", id)
	}
	return nil
}

func validateFields(fields FieldMap) error {
	supported := make(map[string]struct{}, len(SupportedGitKeys))
	for _, key := range SupportedGitKeys {
		supported[key] = struct{}{}
	}
	for key, intent := range fields {
		if _, ok := supported[key]; !ok {
			if err := ValidateGitSettingKey(key); err != nil {
				return err
			}
		}
		switch intent.Mode {
		case ModeSet:
			if intent.PoolItemID != "" {
				return newError(ErrInvalidEnvironment, "concrete field cannot reference a pool item", key)
			}
			if strings.TrimSpace(intent.Value) == "" {
				if _, builtin := supported[key]; builtin {
					return newError(ErrInvalidEnvironment, "set field requires a value", key)
				}
			}
		case ModeInherit, ModeClear:
			if intent.Value != "" || intent.PoolItemID != "" {
				return newError(ErrInvalidEnvironment, "inherit and clear fields cannot contain a value or pool reference", key)
			}
		default:
			return newError(ErrInvalidEnvironment, "invalid field mode", key)
		}
		if intent.Mode != ModeSet {
			continue
		}
		switch key {
		case "commit.gpgSign", "tag.gpgSign":
			if intent.Value != "true" && intent.Value != "false" {
				return newError(ErrInvalidEnvironment, "Git signing flag must be true or false", key)
			}
		case "gpg.format":
			if intent.Value != "openpgp" && intent.Value != "ssh" && intent.Value != "x509" {
				return newError(ErrInvalidEnvironment, "unsupported Git signing format", intent.Value)
			}
		}
	}
	return nil
}

func validateCodexFields(fields FieldMap) error {
	supported := make(map[string]struct{}, len(SupportedCodexKeys))
	for _, key := range SupportedCodexKeys {
		supported[key] = struct{}{}
	}
	for key, intent := range fields {
		if _, ok := supported[key]; !ok {
			return newError(ErrInvalidEnvironment, "unsupported Codex environment field", key)
		}
		switch intent.Mode {
		case ModeSet:
			if intent.PoolItemID != "" {
				return newError(ErrInvalidEnvironment, "concrete field cannot reference a pool item", key)
			}
			if strings.TrimSpace(intent.Value) == "" {
				return newError(ErrInvalidEnvironment, "set field requires a value", key)
			}
		case ModeInherit, ModeClear:
			if intent.Value != "" || intent.PoolItemID != "" {
				return newError(ErrInvalidEnvironment, "inherit and clear fields cannot contain a value or pool reference", key)
			}
		default:
			return newError(ErrInvalidEnvironment, "invalid field mode", key)
		}
		if intent.Mode != ModeSet {
			continue
		}
		switch key {
		case "sandbox_mode":
			if !oneOf(intent.Value, "read-only", "workspace-write", "danger-full-access") {
				return newError(ErrInvalidEnvironment, "unsupported Codex sandbox mode", intent.Value)
			}
		case "approval_policy":
			if !oneOf(intent.Value, "untrusted", "on-failure", "on-request", "granular", "never") {
				return newError(ErrInvalidEnvironment, "unsupported Codex approval policy", intent.Value)
			}
		case "web_search":
			if !oneOf(intent.Value, "disabled", "cached", "indexed", "live") {
				return newError(ErrInvalidEnvironment, "unsupported Codex web search mode", intent.Value)
			}
		}
	}
	return nil
}

func validatePool(pool Pool, configs ...Config) (map[string]PoolItem, error) {
	byID := make(map[string]PoolItem, len(pool.Items))
	active := make(map[string]string, len(pool.Items))
	for _, item := range pool.Items {
		if strings.TrimSpace(item.ID) == "" {
			return nil, newError(ErrInvalidEnvironment, "pool item ID is required", "")
		}
		if _, exists := byID[item.ID]; exists {
			return nil, newError(ErrInvalidEnvironment, "duplicate pool item ID", item.ID)
		}
		if !validResourceSource(item.Source) {
			return nil, newError(ErrInvalidEnvironment, "invalid pool item source", item.ID)
		}
		if err := validatePoolValue(item.Adapter, item.Field, item.Value, configs...); err != nil {
			return nil, err
		}
		if err := validateUTCTimestamp(item.CreatedAt, "pool item createdAt"); err != nil {
			return nil, err
		}
		if err := validateUTCTimestamp(item.UpdatedAt, "pool item updatedAt"); err != nil {
			return nil, err
		}
		identity := poolItemIdentity(item, configs...)
		if existing, exists := active[identity]; exists {
			return nil, newError(ErrDuplicatePoolItem, "duplicate pool item", existing+" and "+item.ID)
		}
		active[identity] = item.ID
		byID[item.ID] = item
	}

	ignored := make(map[string]struct{}, len(pool.Ignored))
	for _, item := range pool.Ignored {
		if !validResourceSource(item.Source) {
			return nil, newError(ErrInvalidEnvironment, "invalid ignored pool item source", item.Field)
		}
		if err := validatePoolValue(item.Adapter, item.Field, item.Value, configs...); err != nil {
			return nil, err
		}
		if err := validateUTCTimestamp(item.IgnoredAt, "ignored pool item ignoredAt"); err != nil {
			return nil, err
		}
		identity := ignoredPoolItemIdentity(item, configs...)
		if _, exists := active[identity]; exists {
			return nil, newError(ErrDuplicatePoolItem, "pool item cannot be active and ignored", item.Field)
		}
		if _, exists := ignored[identity]; exists {
			return nil, newError(ErrDuplicatePoolItem, "duplicate ignored pool item", item.Field)
		}
		ignored[identity] = struct{}{}
	}
	return byID, nil
}

func validatePresetFields(adapter AdapterName, fields FieldMap, pool map[string]PoolItem, configs ...Config) error {
	supported := supportedKeys(adapter)
	if supported == nil {
		return newError(ErrInvalidEnvironment, "unsupported environment adapter", string(adapter))
	}
	for key, intent := range fields {
		if _, ok := supported[key]; !ok {
			if len(configs) == 0 {
				return newError(ErrInvalidEnvironment, "unsupported environment field", key)
			}
			field, registered := SettingFieldFor(configs[0], adapter, key)
			if !registered || !field.Custom || adapter != AdapterGit {
				return newError(ErrInvalidEnvironment, "unregistered environment field", key)
			}
		}
		switch intent.Mode {
		case ModeSet:
			if intent.Value != "" || strings.TrimSpace(intent.PoolItemID) == "" {
				return newError(ErrInvalidEnvironment, "preset set field requires only a pool item reference", key)
			}
			item, ok := pool[intent.PoolItemID]
			if !ok {
				return newError(ErrPoolItemNotFound, "configuration pool item not found", intent.PoolItemID)
			}
			if item.Adapter != adapter || item.Field != key {
				return newError(ErrPoolReferenceMismatch, "configuration pool reference does not match preset field", intent.PoolItemID)
			}
		case ModeInherit, ModeClear:
			if intent.Value != "" || intent.PoolItemID != "" {
				return newError(ErrInvalidEnvironment, "inherit and clear fields cannot contain a value or pool reference", key)
			}
		default:
			return newError(ErrInvalidEnvironment, "invalid field mode", key)
		}
	}
	return nil
}

func validatePoolValue(adapter AdapterName, field, value string, configs ...Config) error {
	if len(configs) > 0 {
		definition, ok := SettingFieldFor(configs[0], adapter, field)
		if !ok {
			return newError(ErrInvalidEnvironment, "unregistered setting field", field)
		}
		if definition.Custom {
			_, err := ValidateSettingFieldValue(definition, value)
			return err
		}
	}
	if _, connection := toolConnectionFieldRole(adapter, field); connection || adapter == AdapterClaude || adapter == AdapterAntigravity {
		_, err := toolPoolValue(string(adapter), field, value)
		return err
	}
	intent := FieldIntent{Mode: ModeSet, Value: value}
	switch adapter {
	case AdapterGit:
		return validateFields(FieldMap{field: intent})
	case AdapterCodex:
		return validateCodexFields(FieldMap{field: intent})
	default:
		return newError(ErrInvalidEnvironment, "unsupported environment adapter", string(adapter))
	}
}

func supportedKeys(adapter AdapterName) map[string]struct{} {
	var keys []string
	switch adapter {
	case AdapterGit:
		keys = SupportedGitKeys
	case AdapterCodex:
		keys = SupportedCodexKeys
	default:
		return nil
	}
	result := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		result[key] = struct{}{}
	}
	return result
}

func poolIdentity(adapter AdapterName, field, value string, configs ...Config) string {
	if len(configs) > 0 {
		if canonical, err := canonicalToolPoolValue(adapter, field, value, configs[0]); err == nil {
			value = canonical
		}
	}
	if (adapter == AdapterClaude || adapter == AdapterAntigravity) && oneOf(field, "env", "permissions", "hooks") {
		if canonical, err := canonicalToolPoolValue(adapter, field, value); err == nil {
			value = canonical
		}
	}
	return string(adapter) + "\x00" + field + "\x00" + value
}

func validateUTCTimestamp(value, field string) error {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return newError(ErrInvalidEnvironment, field+" must be an RFC3339 timestamp", value)
	}
	_, offset := parsed.Zone()
	if offset != 0 {
		return newError(ErrInvalidEnvironment, field+" must be UTC", value)
	}
	return nil
}

func oneOf(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}

// Resource-relative paths use portable slash semantics on every host OS.
func safeResourceRelativePath(name string) bool {
	return name != "" && name != "." && !strings.ContainsAny(name, "\\:\x00") && !path.IsAbs(name) && path.Clean(name) == name && name != ".." && !strings.HasPrefix(name, "../")
}

func validateSkills(skills []SkillResource) (map[string]SkillResource, error) {
	byID := make(map[string]SkillResource, len(skills))
	identities := make(map[string]struct{}, len(skills))
	for _, skill := range skills {
		if strings.TrimSpace(skill.ID) == "" || strings.TrimSpace(skill.Name) == "" {
			return nil, newError(ErrInvalidEnvironment, "Skill ID and name are required", skill.ID)
		}
		if _, ok := byID[skill.ID]; ok {
			return nil, newError(ErrInvalidEnvironment, "duplicate Skill ID", skill.ID)
		}
		hash, err := hex.DecodeString(skill.ContentHash)
		if err != nil || len(hash) != 32 {
			return nil, newError(ErrInvalidEnvironment, "Skill content hash must be SHA256", skill.ID)
		}
		identity := skill.Name + "\x00" + strings.ToLower(skill.ContentHash)
		if _, ok := identities[identity]; ok {
			return nil, newError(ErrInvalidEnvironment, "duplicate Skill version", skill.ID)
		}
		identities[identity] = struct{}{}
		if !safeResourceRelativePath(skill.Artifact) {
			return nil, newError(ErrInvalidEnvironment, "unsafe Skill artifact path", skill.Artifact)
		}
		if err := validateUTCTimestamp(skill.CreatedAt, "Skill createdAt"); err != nil {
			return nil, err
		}
		files := make(map[string]struct{}, len(skill.Files))
		for _, file := range skill.Files {
			if !safeResourceRelativePath(file) {
				return nil, newError(ErrInvalidEnvironment, "unsafe Skill file path", file)
			}
			if _, ok := files[file]; ok {
				return nil, newError(ErrInvalidEnvironment, "duplicate Skill file", file)
			}
			files[file] = struct{}{}
		}
		if _, ok := files["SKILL.md"]; !ok {
			return nil, newError(ErrInvalidEnvironment, "Skill requires SKILL.md", skill.ID)
		}
		byID[skill.ID] = skill
	}
	return byID, nil
}

func validateSkillPackages(packages []SkillPackage, skills map[string]SkillResource) error {
	ids := make(map[string]struct{}, len(packages))
	sources := make(map[string]struct{}, len(packages))
	claimedSkills := make(map[string]string)
	for _, skillPackage := range packages {
		id := strings.TrimSpace(skillPackage.ID)
		name := strings.TrimSpace(skillPackage.Name)
		source := strings.TrimSpace(skillPackage.Source)
		if id == "" || name == "" || source == "" {
			return newError(ErrInvalidEnvironment, "Skill Package ID, name, and source are required", skillPackage.ID)
		}
		if _, exists := ids[id]; exists {
			return newError(ErrInvalidEnvironment, "duplicate Skill Package ID", skillPackage.ID)
		}
		ids[id] = struct{}{}
		if _, exists := sources[source]; exists {
			return newError(ErrInvalidEnvironment, "duplicate Skill Package source", skillPackage.Source)
		}
		sources[source] = struct{}{}

		memberNames := make(map[string]struct{}, len(skillPackage.Members))
		for _, member := range skillPackage.Members {
			memberName := strings.TrimSpace(member.Name)
			if memberName == "" {
				return newError(ErrInvalidEnvironment, "Skill Package member name is required", skillPackage.ID)
			}
			if _, exists := memberNames[memberName]; exists {
				return newError(ErrInvalidEnvironment, "duplicate Skill Package member name", member.Name)
			}
			memberNames[memberName] = struct{}{}
			if member.SkillID == "" {
				continue
			}
			skill, exists := skills[member.SkillID]
			if !exists {
				return newError(ErrInvalidEnvironment, "Skill Package member references missing Skill", member.SkillID)
			}
			if strings.TrimSpace(skill.Name) != memberName {
				return newError(ErrInvalidEnvironment, "Skill Package member name does not match Skill", member.SkillID)
			}
			if owner, exists := claimedSkills[member.SkillID]; exists {
				return newError(ErrInvalidEnvironment, "Skill is claimed by multiple Skill Packages", owner+" and "+skillPackage.ID)
			}
			claimedSkills[member.SkillID] = skillPackage.ID
		}
	}
	return nil
}

func validatePresetSkills(ids []string, skills map[string]SkillResource) error {
	seen := make(map[string]struct{}, len(ids))
	names := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			return newError(ErrDuplicateSkill, "duplicate preset Skill ID", id)
		}
		seen[id] = struct{}{}
		skill, ok := skills[id]
		if !ok {
			return newError(ErrSkillNotFound, "preset Skill not found", id)
		}
		if _, ok := names[skill.Name]; ok {
			return newError(ErrSkillNameConflict, "conflicting preset Skill versions", skill.Name)
		}
		names[skill.Name] = struct{}{}
	}
	return nil
}

func validateTargets(targets []ManagedTarget, presets map[string]Preset, skills map[string]SkillResource, configs ...Config) error {
	ids := make(map[string]struct{}, len(targets))
	paths := make(map[string]string, len(targets))
	for _, target := range targets {
		if strings.TrimSpace(target.ID) == "" {
			return newError(ErrInvalidEnvironment, "target ID is required", "")
		}
		if _, ok := ids[target.ID]; ok {
			return newError(ErrInvalidEnvironment, "duplicate target ID", target.ID)
		}
		ids[target.ID] = struct{}{}
		switch target.Kind {
		case TargetUser:
			if target.ID != UserTargetID {
				return newError(ErrInvalidEnvironment, "invalid built-in user target ID", target.ID)
			}
		case TargetSystem:
			if target.ID != SystemTargetID {
				return newError(ErrInvalidEnvironment, "invalid built-in system target ID", target.ID)
			}
		case TargetDirectory:
			if target.ID == UserTargetID || target.ID == SystemTargetID {
				return newError(ErrInvalidEnvironment, "reserved target ID", target.ID)
			}
			if !strings.HasPrefix(target.ID, "target_") || strings.TrimSpace(strings.TrimPrefix(target.ID, "target_")) == "" {
				return newError(ErrInvalidEnvironment, "directory target ID must have target_ prefix and non-empty suffix", target.ID)
			}
		default:
			return newError(ErrInvalidEnvironment, "invalid target kind", string(target.Kind))
		}
		if !filepath.IsAbs(target.Path) {
			return newError(ErrInvalidEnvironment, "target path must be absolute", target.Path)
		}
		path, err := canonicalPathWithoutIO(target.Path)
		if err != nil {
			return newError(ErrInvalidEnvironment, "invalid target path", target.Path)
		}
		if target.Path != path {
			return newError(ErrInvalidEnvironment, "target path must be canonical", target.Path)
		}
		if existing, ok := paths[path]; ok {
			return newError(ErrInvalidEnvironment, "duplicate target path", existing+" and "+target.ID)
		}
		paths[path] = target.ID
		if err := validateUTCTimestamp(target.CreatedAt, "target createdAt"); err != nil {
			return err
		}
		cfg := Config{}
		if len(configs) > 0 {
			cfg = configs[0]
		}
		if err := ValidateEnvironmentFieldsForConfig(cfg, EnvironmentFields{Git: target.Git, Codex: target.Codex}); err != nil {
			return err
		}
		if err := validatePresetReference(target.PresetID, presets); err != nil {
			return err
		}
		if target.SkillSource != nil {
			if target.Kind != TargetUser || target.ID != UserTargetID {
				return newError(ErrInvalidEnvironment, "Skill source is supported only for the user target", target.ID)
			}
			switch target.SkillSource.Mode {
			case ResourceSelectionCustom:
				if err := validatePresetSkills(target.SkillSource.ResourceIDs, skills); err != nil {
					return err
				}
			case ResourceSelectionUnmanaged:
				if len(target.SkillSource.ResourceIDs) != 0 {
					return newError(ErrInvalidEnvironment, "unmanaged Skill source cannot select resources", target.ID)
				}
			default:
				return newError(ErrInvalidEnvironment, "persisted Skill source must be custom or unmanaged", string(target.SkillSource.Mode))
			}
		}
		if len(target.MCPSources) > 0 {
			if target.Kind != TargetUser || target.ID != UserTargetID {
				return newError(ErrInvalidEnvironment, "MCP sources are supported only for the user target", target.ID)
			}
			mcpResources := map[string]struct{}{}
			for _, server := range cfg.Resources.MCPServers {
				mcpResources[server.ID] = struct{}{}
			}
			for tool, selection := range target.MCPSources {
				if !oneOf(tool, "codex", "claude", "antigravity") {
					return newError(ErrInvalidEnvironment, "invalid MCP source client", tool)
				}
				switch selection.Mode {
				case ResourceSelectionInherit, ResourceSelectionUnmanaged:
					if len(selection.ResourceIDs) != 0 {
						return newError(ErrInvalidEnvironment, "only a custom MCP source can select resources", tool)
					}
				case ResourceSelectionCustom:
					seen := map[string]struct{}{}
					for _, id := range selection.ResourceIDs {
						if _, exists := seen[id]; exists {
							return newError(ErrInvalidEnvironment, "duplicate MCP source resource", id)
						}
						seen[id] = struct{}{}
						if _, exists := mcpResources[id]; !exists {
							return newError(ErrResourceNotFound, "MCP source resource not found", id)
						}
					}
				default:
					return newError(ErrInvalidEnvironment, "invalid MCP source mode", string(selection.Mode))
				}
			}
		}
	}
	return nil
}
