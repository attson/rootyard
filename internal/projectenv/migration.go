package projectenv

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type presetV2 struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Git         FieldMap `json:"git,omitempty"`
	Codex       FieldMap `json:"codex,omitempty"`
}

type configV2 struct {
	Version  int         `json:"version"`
	Pool     Pool        `json:"pool"`
	Defaults LayerConfig `json:"defaults"`
	Presets  []presetV2  `json:"presets"`
	Rules    []Rule      `json:"rules"`
}

func configV3FromV2(legacy configV2) Config {
	result := Config{
		Version:   CurrentConfigVersion,
		Resources: Resources{Settings: legacy.Pool.Items, IgnoredSettings: legacy.Pool.Ignored},
		Defaults:  legacy.Defaults,
		Rules:     legacy.Rules,
	}
	for _, preset := range legacy.Presets {
		result.Presets = append(result.Presets, Preset{ID: preset.ID, Name: preset.Name, Description: preset.Description, Git: preset.Git, Codex: preset.Codex, SkillIDs: []string{}})
	}
	normalizeConfigCollections(&result)
	return result
}

func validateConfigV2(cfg configV2) error {
	if cfg.Version != 2 {
		return newError(ErrUnsupportedVersion, "unsupported project environment version", fmt.Sprintf("version %d", cfg.Version))
	}
	return ValidateConfig(configV3FromV2(cfg))
}

func migrateV2(data []byte, _ func(string) (string, error), now time.Time, roots TargetPaths) (Config, error) {
	var legacy configV2
	if err := decodeStrictJSON(data, &legacy); err != nil {
		return Config{}, err
	}
	if err := validateConfigV2(legacy); err != nil {
		return Config{}, err
	}
	result := configV3FromV2(legacy)
	result.Targets = []ManagedTarget{builtInUserTarget(roots.UserSkills, now), builtInSystemTarget(roots.SystemSkills, now)}
	if err := ValidateConfig(result); err != nil {
		return Config{}, err
	}
	return result, nil
}

func builtInUserTarget(path string, now time.Time) ManagedTarget {
	return ManagedTarget{ID: UserTargetID, Kind: TargetUser, Path: normalizePath(path), CreatedAt: now.UTC().Format(time.RFC3339Nano)}
}

func builtInSystemTarget(path string, now time.Time) ManagedTarget {
	return ManagedTarget{ID: SystemTargetID, Kind: TargetSystem, Path: normalizePath(path), CreatedAt: now.UTC().Format(time.RFC3339Nano)}
}

// migrateToV3 keeps both semantic migrations in memory so the store writes only v3.
func migrateToV3(data []byte, version int, newID func(string) (string, error), now time.Time, roots TargetPaths) (Config, error) {
	if version == 1 {
		legacy, err := migrateV1(data, newID, now)
		if err != nil {
			return Config{}, err
		}
		data, err = json.Marshal(legacy)
		if err != nil {
			return Config{}, err
		}
	}
	return migrateV2(data, newID, now, roots)
}

type fieldIntentV1 struct {
	Mode  Mode   `json:"mode"`
	Value string `json:"value,omitempty"`
}

type fieldMapV1 map[string]fieldIntentV1

type layerConfigV1 struct {
	PresetID string     `json:"presetId,omitempty"`
	Git      fieldMapV1 `json:"git,omitempty"`
	Codex    fieldMapV1 `json:"codex,omitempty"`
}

type presetV1 struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Git         fieldMapV1 `json:"git,omitempty"`
	Codex       fieldMapV1 `json:"codex,omitempty"`
}

type ruleV1 struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Path         string     `json:"path"`
	Recursive    bool       `json:"recursive"`
	AutoDiscover bool       `json:"autoDiscover"`
	PresetID     string     `json:"presetId,omitempty"`
	Git          fieldMapV1 `json:"git,omitempty"`
	Codex        fieldMapV1 `json:"codex,omitempty"`
}

type configV1 struct {
	Version  int           `json:"version"`
	Defaults layerConfigV1 `json:"defaults"`
	Presets  []presetV1    `json:"presets"`
	Rules    []ruleV1      `json:"rules"`
}

func migrateV1(data []byte, newID func(string) (string, error), now time.Time) (configV2, error) {
	var legacy configV1
	if err := decodeStrictJSON(data, &legacy); err != nil {
		return configV2{}, err
	}
	if err := validateConfigV1(legacy); err != nil {
		return configV2{}, err
	}

	timestamp := now.UTC().Format(time.RFC3339Nano)
	result := configV2{
		Version: 2,
		Pool: Pool{
			Items:   []PoolItem{},
			Ignored: []IgnoredPoolItem{},
		},
		Defaults: LayerConfig{
			PresetID: legacy.Defaults.PresetID,
			Git:      concreteFieldMapFromV1(legacy.Defaults.Git),
			Codex:    concreteFieldMapFromV1(legacy.Defaults.Codex),
		},
		Presets: make([]presetV2, 0, len(legacy.Presets)),
		Rules:   make([]Rule, 0, len(legacy.Rules)),
	}
	identities := make(map[string]string)
	poolReference := func(adapter AdapterName, field, value string) (string, error) {
		identity := poolIdentity(adapter, field, value)
		if id := identities[identity]; id != "" {
			return id, nil
		}
		id, err := newID("pool_")
		if err != nil {
			return "", err
		}
		identities[identity] = id
		result.Pool.Items = append(result.Pool.Items, PoolItem{
			ID: id, Adapter: adapter, Field: field, Value: value,
			CreatedAt: timestamp, UpdatedAt: timestamp,
		})
		return id, nil
	}

	for _, legacyPreset := range legacy.Presets {
		preset := presetV2{
			ID: legacyPreset.ID, Name: legacyPreset.Name, Description: legacyPreset.Description,
			Git: FieldMap{}, Codex: FieldMap{},
		}
		for _, key := range SupportedGitKeys {
			intent, ok := legacyPreset.Git[key]
			if !ok {
				continue
			}
			converted, err := migratePresetIntent(AdapterGit, key, intent, poolReference)
			if err != nil {
				return configV2{}, err
			}
			preset.Git[key] = converted
		}
		for _, key := range SupportedCodexKeys {
			intent, ok := legacyPreset.Codex[key]
			if !ok {
				continue
			}
			converted, err := migratePresetIntent(AdapterCodex, key, intent, poolReference)
			if err != nil {
				return configV2{}, err
			}
			preset.Codex[key] = converted
		}
		result.Presets = append(result.Presets, preset)
	}

	for _, legacyRule := range legacy.Rules {
		result.Rules = append(result.Rules, Rule{
			ID: legacyRule.ID, Name: legacyRule.Name, Path: legacyRule.Path,
			Recursive: legacyRule.Recursive, AutoDiscover: legacyRule.AutoDiscover,
			PresetID: legacyRule.PresetID,
			Git:      concreteFieldMapFromV1(legacyRule.Git),
			Codex:    concreteFieldMapFromV1(legacyRule.Codex),
		})
	}
	if err := validateConfigV2(result); err != nil {
		return configV2{}, err
	}
	return result, nil
}

func migratePresetIntent(adapter AdapterName, field string, intent fieldIntentV1, reference func(AdapterName, string, string) (string, error)) (FieldIntent, error) {
	if intent.Mode != ModeSet {
		return FieldIntent{Mode: intent.Mode}, nil
	}
	id, err := reference(adapter, field, intent.Value)
	if err != nil {
		return FieldIntent{}, err
	}
	return FieldIntent{Mode: ModeSet, PoolItemID: id}, nil
}

func concreteFieldMapFromV1(fields fieldMapV1) FieldMap {
	if fields == nil {
		return nil
	}
	result := make(FieldMap, len(fields))
	for key, intent := range fields {
		result[key] = FieldIntent{Mode: intent.Mode, Value: intent.Value}
	}
	return result
}

func validateConfigV1(cfg configV1) error {
	if cfg.Version != 1 {
		return newError(ErrUnsupportedVersion, "unsupported project environment version", fmt.Sprintf("version %d", cfg.Version))
	}
	presets := make(map[string]struct{}, len(cfg.Presets))
	for _, preset := range cfg.Presets {
		if strings.TrimSpace(preset.ID) == "" || strings.TrimSpace(preset.Name) == "" {
			return newError(ErrInvalidEnvironment, "preset ID and name are required", preset.ID)
		}
		if _, exists := presets[preset.ID]; exists {
			return newError(ErrInvalidEnvironment, "duplicate preset ID", preset.ID)
		}
		if err := validateFields(concreteFieldMapFromV1(preset.Git)); err != nil {
			return err
		}
		if err := validateCodexFields(concreteFieldMapFromV1(preset.Codex)); err != nil {
			return err
		}
		presets[preset.ID] = struct{}{}
	}
	if err := validatePresetReferenceV1(cfg.Defaults.PresetID, presets); err != nil {
		return err
	}
	if err := validateFields(concreteFieldMapFromV1(cfg.Defaults.Git)); err != nil {
		return err
	}
	if err := validateCodexFields(concreteFieldMapFromV1(cfg.Defaults.Codex)); err != nil {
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
		if err := validatePresetReferenceV1(rule.PresetID, presets); err != nil {
			return err
		}
		if err := validateFields(concreteFieldMapFromV1(rule.Git)); err != nil {
			return err
		}
		if err := validateCodexFields(concreteFieldMapFromV1(rule.Codex)); err != nil {
			return err
		}
	}
	return nil
}

func validatePresetReferenceV1(id string, presets map[string]struct{}) error {
	if id == "" {
		return nil
	}
	if _, ok := presets[id]; !ok {
		return newError(ErrPresetNotFound, "environment preset not found", id)
	}
	return nil
}
