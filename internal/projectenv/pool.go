package projectenv

type PoolPresetUsage struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type PoolRuleUsage struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type PoolTargetUsage struct {
	ID   string     `json:"id"`
	Kind TargetKind `json:"kind"`
	Path string     `json:"path"`
}

type PoolUsage struct {
	Targets  []PoolTargetUsage `json:"targets"`
	Presets  []PoolPresetUsage `json:"presets"`
	Defaults bool              `json:"defaults"`
	Rules    []PoolRuleUsage   `json:"rules"`
}

func poolItemsByID(cfg Config) map[string]PoolItem {
	items := make(map[string]PoolItem, len(cfg.Resources.Settings))
	for _, item := range cfg.Resources.Settings {
		items[item.ID] = item
	}
	return items
}

func expandPresetFields(fields FieldMap, items map[string]PoolItem) FieldMap {
	if fields == nil {
		return nil
	}
	expanded := make(FieldMap, len(fields))
	for key, intent := range fields {
		if intent.Mode == ModeSet {
			item := items[intent.PoolItemID]
			expanded[key] = FieldIntent{Mode: ModeSet, Value: item.Value}
			continue
		}
		expanded[key] = intent
	}
	return expanded
}

func PoolItemUsage(cfg Config, id string) (PoolUsage, error) {
	items := poolItemsByID(cfg)
	item, ok := items[id]
	if !ok {
		return PoolUsage{}, newError(ErrPoolItemNotFound, "configuration pool item not found", id)
	}
	usage := PoolUsage{Presets: []PoolPresetUsage{}, Rules: []PoolRuleUsage{}, Targets: []PoolTargetUsage{}}
	legacyPresets := make(map[string]bool)
	toolPresets := make(map[string]bool)
	for _, preset := range cfg.Presets {
		fields := preset.Git
		if item.Adapter == AdapterCodex {
			fields = preset.Codex
		}
		legacy := (item.Adapter == AdapterGit || item.Adapter == AdapterCodex) && fields[item.Field].PoolItemID == id
		tool := toolsReferencePool(preset.Tools, id)
		legacyPresets[preset.ID], toolPresets[preset.ID] = legacy, tool
		if legacy || tool {
			usage.Presets = append(usage.Presets, PoolPresetUsage{ID: preset.ID, Name: preset.Name})
		}
	}
	uses := func(presetID string, git, codex FieldMap, tools map[string]ToolConfiguration) bool {
		if toolsReferencePool(tools, id) {
			return true
		}
		if legacyPresets[presetID] && layerDoesNotOverride(git, codex, item) {
			return true
		}
		_, overridden := tools[string(item.Adapter)]
		return toolPresets[presetID] && !overridden
	}
	usage.Defaults = uses(cfg.Defaults.PresetID, cfg.Defaults.Git, cfg.Defaults.Codex, cfg.Defaults.Tools)
	for _, rule := range cfg.Rules {
		if uses(rule.PresetID, rule.Git, rule.Codex, rule.Tools) {
			usage.Rules = append(usage.Rules, PoolRuleUsage{ID: rule.ID, Name: rule.Name, Path: rule.Path})
		}
	}
	for _, target := range cfg.Targets {
		if uses(target.PresetID, target.Git, target.Codex, target.Tools) {
			usage.Targets = append(usage.Targets, PoolTargetUsage{ID: target.ID, Kind: target.Kind, Path: target.Path})
		}
	}
	return usage, nil
}

func layerDoesNotOverride(git, codex FieldMap, item PoolItem) bool {
	fields := git
	if item.Adapter == AdapterCodex {
		fields = codex
	}
	intent, exists := fields[item.Field]
	return !exists || intent.Mode == ModeInherit
}
