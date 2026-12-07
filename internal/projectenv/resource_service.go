package projectenv

import "context"

type PresetReference struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type TargetReference struct {
	ID   string     `json:"id"`
	Kind TargetKind `json:"kind"`
	Path string     `json:"path"`
	Name string     `json:"name,omitempty"`
}

type ResourceUsage struct {
	Presets []PresetReference `json:"presets"`
	Targets []TargetReference `json:"targets"`
}

// ResourceRelationships reports exact Preset selections and durable targets,
// independent of whether the target supports the resource's provider.
func ResourceRelationships(cfg Config, resourceID string) (ResourceUsage, error) {
	if err := ValidateConfig(cfg); err != nil {
		return ResourceUsage{}, err
	}
	selected := poolReferencePresetIDs(cfg, resourceID)
	found := findPoolItemIndex(cfg.Resources.Settings, resourceID) >= 0
	isSkill := false
	isMCP := false
	for _, skill := range cfg.Resources.Skills {
		if skill.ID == resourceID {
			found = true
			isSkill = true
			for _, preset := range cfg.Presets {
				for _, id := range preset.SkillIDs {
					if id == resourceID {
						selected[preset.ID] = struct{}{}
					}
				}
			}
			break
		}
	}
	for _, server := range cfg.Resources.MCPServers {
		if server.ID != resourceID {
			continue
		}
		found = true
		isMCP = true
		for _, preset := range cfg.Presets {
			for _, config := range preset.Tools {
				for _, id := range config.MCPServerIDs {
					if id == resourceID {
						selected[preset.ID] = struct{}{}
					}
				}
			}
		}
		break
	}
	if !found {
		return ResourceUsage{}, newError(ErrResourceNotFound, "resource not found", resourceID)
	}
	usage := ResourceUsage{Presets: []PresetReference{}, Targets: []TargetReference{}}
	for _, preset := range cfg.Presets {
		if _, ok := selected[preset.ID]; ok {
			usage.Presets = append(usage.Presets, PresetReference{ID: preset.ID, Name: preset.Name})
		}
	}
	seen := make(map[string]struct{})
	for _, target := range cfg.Targets {
		if _, duplicate := seen[target.ID]; duplicate {
			continue
		}
		if isSkill {
			resolved, err := resolveTargetSkillSource(cfg, target)
			if err != nil {
				return ResourceUsage{}, err
			}
			if !resolved.Managed || !stringSliceContains(resolved.ResourceIDs, resourceID) {
				continue
			}
			seen[target.ID] = struct{}{}
			usage.Targets = append(usage.Targets, TargetReference{ID: target.ID, Kind: target.Kind, Path: target.Path, Name: target.Name})
			continue
		}
		if isMCP && target.ID == UserTargetID && target.Kind == TargetUser {
			for _, tool := range []string{"codex", "claude", "antigravity"} {
				_, source, err := resolveTargetToolSource(cfg, target, tool)
				if err != nil {
					return ResourceUsage{}, err
				}
				if source.Managed && stringSliceContains(source.ResourceIDs, resourceID) {
					seen[target.ID] = struct{}{}
					usage.Targets = append(usage.Targets, TargetReference{ID: target.ID, Kind: target.Kind, Path: target.Path, Name: target.Name})
					break
				}
			}
			continue
		}
		preset, _, found, err := EffectivePreset(cfg, target)
		if err != nil {
			return ResourceUsage{}, err
		}
		if _, ok := selected[preset.ID]; !found || !ok {
			continue
		}
		seen[target.ID] = struct{}{}
		usage.Targets = append(usage.Targets, TargetReference{ID: target.ID, Kind: target.Kind, Path: target.Path, Name: target.Name})
	}
	return usage, nil
}

func (s *Service) SkillResource(ctx context.Context, id string) (SkillResource, error) {
	if err := ctx.Err(); err != nil {
		return SkillResource{}, err
	}
	doc, err := s.store.Load(ctx)
	if err != nil {
		return SkillResource{}, err
	}
	for _, resource := range doc.Config.Resources.Skills {
		if err := ctx.Err(); err != nil {
			return SkillResource{}, err
		}
		if resource.ID == id {
			resource.Files = append([]string{}, resource.Files...)
			return resource, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return SkillResource{}, err
	}
	return SkillResource{}, newError(ErrSkillNotFound, "Skill resource not found", id)
}

// DeleteSkillResource removes metadata only. Immutable artifact files remain
// available for recovery; physical cleanup is a separate operation.
func (s *Service) DeleteSkillResource(ctx context.Context, revision, id string) (Document, error) {
	return s.store.Update(ctx, revision, func(cfg *Config) error {
		index := -1
		for i, resource := range cfg.Resources.Skills {
			if resource.ID == id {
				index = i
				break
			}
		}
		if index < 0 {
			return newError(ErrSkillNotFound, "Skill resource not found", id)
		}
		for _, preset := range cfg.Presets {
			for _, selected := range preset.SkillIDs {
				if selected == id {
					return newError(ErrSkillInUse, "Skill resource is referenced by a preset", preset.ID)
				}
			}
		}
		for _, target := range cfg.Targets {
			resolved, resolveErr := resolveTargetSkillSource(*cfg, target)
			if resolveErr != nil {
				return resolveErr
			}
			if resolved.Managed && stringSliceContains(resolved.ResourceIDs, id) {
				return newError(ErrSkillInUse, "Skill resource is referenced by a target", target.ID)
			}
		}
		for packageIndex := range cfg.Resources.SkillPackages {
			for memberIndex := range cfg.Resources.SkillPackages[packageIndex].Members {
				member := &cfg.Resources.SkillPackages[packageIndex].Members[memberIndex]
				if member.SkillID == id {
					member.SkillID = ""
				}
			}
		}
		cfg.Resources.Skills = append(cfg.Resources.Skills[:index], cfg.Resources.Skills[index+1:]...)
		return nil
	})
}

func stringSliceContains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
