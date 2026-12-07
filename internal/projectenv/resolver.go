package projectenv

import "sort"

func Resolve(cfg Config, repoPath string, session EnvironmentFields) (ResolvedEnvironment, error) {
	if err := ValidateConfig(cfg); err != nil {
		return ResolvedEnvironment{}, err
	}
	repoPath, err := canonicalResolutionPath(repoPath)
	if err != nil {
		return ResolvedEnvironment{}, newError(ErrInvalidEnvironment, "invalid repository path", err.Error())
	}

	presets := make(map[string]Preset, len(cfg.Presets))
	for _, preset := range cfg.Presets {
		presets[preset.ID] = preset
	}
	poolItems := poolItemsByID(cfg)
	result := ResolvedEnvironment{
		RepoPath: repoPath,
		Git:      make(map[string]ResolvedField),
		Codex:    make(map[string]ResolvedField),
	}
	applyFields := func(destination map[string]ResolvedField, fields FieldMap, source Source) {
		for key, intent := range fields {
			if intent.Mode == ModeInherit {
				continue
			}
			destination[key] = ResolvedField{Intent: intent, Source: source}
		}
	}
	applyLayer := func(presetID string, git, codex FieldMap, source Source) {
		if presetID != "" {
			preset := presets[presetID]
			presetSource := Source{Kind: SourcePreset, ID: preset.ID, Name: preset.Name}
			applyFields(result.Git, expandPresetFields(preset.Git, poolItems), presetSource)
			applyFields(result.Codex, expandPresetFields(preset.Codex, poolItems), presetSource)
		}
		applyFields(result.Git, git, source)
		applyFields(result.Codex, codex, source)
	}

	applyLayer(cfg.Defaults.PresetID, cfg.Defaults.Git, cfg.Defaults.Codex, Source{Kind: SourceDefault, ID: "defaults", Name: "Global Defaults"})

	matching, err := matchingDirectoryRules(cfg.Rules, repoPath)
	if err != nil {
		return ResolvedEnvironment{}, err
	}
	for _, rule := range matching {
		result.MatchingRuleIDs = append(result.MatchingRuleIDs, rule.ID)
		applyLayer(rule.PresetID, rule.Git, rule.Codex, Source{Kind: SourceRule, ID: rule.ID, Name: rule.Name})
	}

	if err := validateGitFieldsForConfig(cfg, session.Git); err != nil {
		return ResolvedEnvironment{}, err
	}
	if err := validateCodexFields(session.Codex); err != nil {
		return ResolvedEnvironment{}, err
	}
	sessionSource := Source{Kind: SourceSession, ID: "session", Name: "Session overrides"}
	applyFields(result.Git, session.Git, sessionSource)
	applyFields(result.Codex, session.Codex, sessionSource)
	return result, nil
}

// EffectivePreset selects one exact Preset for target resource selection. Setting
// fields, including inline rule layers, continue to be resolved through Resolve.
func EffectivePreset(cfg Config, target ManagedTarget) (Preset, Source, bool, error) {
	if err := ValidateConfig(cfg); err != nil {
		return Preset{}, Source{}, false, err
	}
	presetID := target.PresetID
	source := Source{Kind: SourceTarget, ID: target.ID}
	if presetID == "" {
		if target.Kind != TargetDirectory {
			return Preset{}, Source{}, false, nil
		}
		path, err := canonicalResolutionPath(target.Path)
		if err != nil {
			return Preset{}, Source{}, false, newError(ErrInvalidEnvironment, "invalid directory target path", err.Error())
		}
		matching, err := matchingDirectoryRules(cfg.Rules, path)
		if err != nil {
			return Preset{}, Source{}, false, err
		}
		for _, rule := range matching {
			if rule.PresetID != "" {
				presetID = rule.PresetID
				source = Source{Kind: SourceRule, ID: rule.ID, Name: rule.Name}
			}
		}
	}
	if presetID == "" {
		return Preset{}, Source{}, false, nil
	}
	for _, preset := range cfg.Presets {
		if preset.ID == presetID {
			return preset, source, true, nil
		}
	}
	return Preset{}, Source{}, false, newError(ErrPresetNotFound, "environment preset not found", presetID)
}

type resolvedSkillSource struct {
	Mode        ResourceSelectionMode
	ResourceIDs []string
	Managed     bool
	Source      Source
	Preset      Preset
	PresetFound bool
}

func resolveTargetSkillSource(cfg Config, target ManagedTarget) (resolvedSkillSource, error) {
	preset, source, found, err := EffectivePreset(cfg, target)
	if err != nil {
		return resolvedSkillSource{}, err
	}
	resolved := resolvedSkillSource{
		Mode: ResourceSelectionInherit, ResourceIDs: append([]string{}, preset.SkillIDs...),
		Managed: found, Source: source, Preset: preset, PresetFound: found,
	}
	if target.SkillSource == nil {
		return resolved, nil
	}
	resolved.Mode = target.SkillSource.Mode
	resolved.Source = Source{Kind: SourceTarget, ID: target.ID}
	switch target.SkillSource.Mode {
	case ResourceSelectionCustom:
		resolved.ResourceIDs = append([]string{}, target.SkillSource.ResourceIDs...)
		resolved.Managed = true
	case ResourceSelectionUnmanaged:
		resolved.ResourceIDs = []string{}
		resolved.Managed = false
	}
	return resolved, nil
}

// matchingDirectoryRules preserves the resolver's shallow-to-deep, stable order.
// path must already be canonicalized for resolution, including missing paths.
func matchingDirectoryRules(rules []Rule, path string) ([]Rule, error) {
	matching := make([]Rule, 0, len(rules))
	for _, rule := range rules {
		rulePath, err := canonicalResolutionPath(rule.Path)
		if err != nil {
			return nil, newError(ErrInvalidEnvironment, "invalid directory rule path", err.Error())
		}
		if rulePath == path || (rule.Recursive && PathContains(rulePath, path)) {
			matching = append(matching, rule)
		}
	}
	sort.SliceStable(matching, func(i, j int) bool {
		left, _ := canonicalResolutionPath(matching[i].Path)
		right, _ := canonicalResolutionPath(matching[j].Path)
		if len(left) == len(right) {
			return left < right
		}
		return len(left) < len(right)
	})
	return matching, nil
}
