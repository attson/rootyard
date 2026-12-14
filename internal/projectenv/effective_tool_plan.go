package projectenv

import "context"

// planEffectiveTargetTool resolves the same precedence used by Settings and
// Skills, while treating one tool's configuration as an atomic source.
func (s *Service) planEffectiveTargetTool(ctx context.Context, targetID, tool string, authorize bool) (ToolPlan, bool, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return ToolPlan{}, false, err
	}
	var target ManagedTarget
	for _, candidate := range doc.Config.Targets {
		if candidate.ID == targetID {
			target = candidate
			break
		}
	}
	if target.ID == "" || target.Kind == TargetSystem {
		return ToolPlan{}, false, nil
	}
	ruleID, found, err := effectiveToolSourceID(doc.Config, target, tool)
	if err != nil || !found {
		return ToolPlan{}, found, err
	}
	request := ToolPlanRequest{RuleID: ruleID, TargetID: target.ID, Tool: tool}
	if authorize {
		plan, err := s.PlanTool(ctx, request)
		return plan, true, err
	}
	plan, err := s.planTool(ctx, request, false)
	return plan, true, err
}

func (s *Service) planGlobalPublishTools(ctx context.Context, targetIDs []string, authorize bool) ([]ToolPlan, error) {
	result := []ToolPlan{}
	for _, targetID := range targetIDs {
		for _, tool := range []string{"codex", "claude", "antigravity"} {
			plan, found, err := s.planEffectiveTargetTool(ctx, targetID, tool, authorize)
			if err != nil {
				return nil, err
			}
			if found {
				result = append(result, plan)
			}
		}
	}
	return result, nil
}

func effectiveToolSourceID(cfg Config, target ManagedTarget, tool string) (string, bool, error) {
	if target.Kind == TargetUser {
		return target.ID, targetHasToolSource(cfg, target, tool), nil
	}
	// An explicit target binding is an exact override. It either supplies this
	// tool or intentionally leaves it unmanaged by lower directory layers.
	if target.PresetID != "" || target.Tools != nil || target.MCPSources != nil {
		if targetHasToolSource(cfg, target, tool) {
			return target.ID, true, nil
		}
		if target.PresetID != "" || target.Tools[tool].Settings != nil || target.MCPSources[tool].Mode != "" {
			return "", false, nil
		}
	}
	winner := ""
	if layerHasToolSource(cfg, cfg.Defaults.PresetID, cfg.Defaults.Tools, tool) {
		winner = "defaults"
	}
	matches, err := matchingDirectoryRules(cfg.Rules, target.Path)
	if err != nil {
		return "", false, err
	}
	for _, rule := range matches {
		if layerHasToolSource(cfg, rule.PresetID, rule.Tools, tool) {
			winner = rule.ID
		}
	}
	return winner, winner != "", nil
}

func targetHasToolSource(cfg Config, target ManagedTarget, tool string) bool {
	if _, ok := target.Tools[tool]; ok {
		return true
	}
	if _, ok := target.MCPSources[tool]; ok {
		return true
	}
	return presetHasToolSource(cfg, target.PresetID, tool)
}

func layerHasToolSource(cfg Config, presetID string, inline map[string]ToolConfiguration, tool string) bool {
	if _, ok := inline[tool]; ok {
		return true
	}
	return presetHasToolSource(cfg, presetID, tool)
}

func presetHasToolSource(cfg Config, presetID, tool string) bool {
	for _, preset := range cfg.Presets {
		if preset.ID == presetID {
			_, ok := preset.Tools[tool]
			return ok
		}
	}
	return false
}
