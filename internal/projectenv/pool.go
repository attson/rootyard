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

type PoolUsage struct {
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
	usage := PoolUsage{Presets: []PoolPresetUsage{}, Rules: []PoolRuleUsage{}}
	presetIDs := make(map[string]struct{})
	for _, preset := range cfg.Presets {
		fields := preset.Git
		if item.Adapter == AdapterCodex {
			fields = preset.Codex
		}
		intent, exists := fields[item.Field]
		if !exists || intent.PoolItemID != id {
			continue
		}
		presetIDs[preset.ID] = struct{}{}
		usage.Presets = append(usage.Presets, PoolPresetUsage{ID: preset.ID, Name: preset.Name})
	}
	if _, referenced := presetIDs[cfg.Defaults.PresetID]; referenced && layerDoesNotOverride(cfg.Defaults.Git, cfg.Defaults.Codex, item) {
		usage.Defaults = true
	}
	for _, rule := range cfg.Rules {
		if _, referenced := presetIDs[rule.PresetID]; !referenced {
			continue
		}
		if !layerDoesNotOverride(rule.Git, rule.Codex, item) {
			continue
		}
		usage.Rules = append(usage.Rules, PoolRuleUsage{ID: rule.ID, Name: rule.Name, Path: rule.Path})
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
