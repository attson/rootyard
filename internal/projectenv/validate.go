package projectenv

import (
	"fmt"
	"strings"
	"time"
)

func ValidateConfig(cfg Config) error {
	if cfg.Version != 2 {
		return newError(ErrUnsupportedVersion, "unsupported project environment version", fmt.Sprintf("version %d", cfg.Version))
	}
	pool, err := validatePool(cfg.Pool)
	if err != nil {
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
		if err := validatePresetFields(AdapterGit, preset.Git, pool); err != nil {
			return err
		}
		if err := validatePresetFields(AdapterCodex, preset.Codex, pool); err != nil {
			return err
		}
		presets[preset.ID] = preset
	}

	if err := validatePresetReference(cfg.Defaults.PresetID, presets); err != nil {
		return err
	}
	if err := validateFields(cfg.Defaults.Git); err != nil {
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
		if err := validateFields(rule.Git); err != nil {
			return err
		}
		if err := validateCodexFields(rule.Codex); err != nil {
			return err
		}
	}

	return nil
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
			return newError(ErrInvalidEnvironment, "unsupported Git environment field", key)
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

func validatePool(pool Pool) (map[string]PoolItem, error) {
	byID := make(map[string]PoolItem, len(pool.Items))
	active := make(map[string]string, len(pool.Items))
	for _, item := range pool.Items {
		if strings.TrimSpace(item.ID) == "" {
			return nil, newError(ErrInvalidEnvironment, "pool item ID is required", "")
		}
		if _, exists := byID[item.ID]; exists {
			return nil, newError(ErrInvalidEnvironment, "duplicate pool item ID", item.ID)
		}
		if err := validatePoolValue(item.Adapter, item.Field, item.Value); err != nil {
			return nil, err
		}
		if err := validateUTCTimestamp(item.CreatedAt, "pool item createdAt"); err != nil {
			return nil, err
		}
		if err := validateUTCTimestamp(item.UpdatedAt, "pool item updatedAt"); err != nil {
			return nil, err
		}
		identity := poolIdentity(item.Adapter, item.Field, item.Value)
		if existing, exists := active[identity]; exists {
			return nil, newError(ErrDuplicatePoolItem, "duplicate pool item", existing+" and "+item.ID)
		}
		active[identity] = item.ID
		byID[item.ID] = item
	}

	ignored := make(map[string]struct{}, len(pool.Ignored))
	for _, item := range pool.Ignored {
		if err := validatePoolValue(item.Adapter, item.Field, item.Value); err != nil {
			return nil, err
		}
		if err := validateUTCTimestamp(item.IgnoredAt, "ignored pool item ignoredAt"); err != nil {
			return nil, err
		}
		identity := poolIdentity(item.Adapter, item.Field, item.Value)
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

func validatePresetFields(adapter AdapterName, fields FieldMap, pool map[string]PoolItem) error {
	supported := supportedKeys(adapter)
	if supported == nil {
		return newError(ErrInvalidEnvironment, "unsupported environment adapter", string(adapter))
	}
	for key, intent := range fields {
		if _, ok := supported[key]; !ok {
			return newError(ErrInvalidEnvironment, "unsupported "+string(adapter)+" environment field", key)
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

func validatePoolValue(adapter AdapterName, field, value string) error {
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

func poolIdentity(adapter AdapterName, field, value string) string {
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
