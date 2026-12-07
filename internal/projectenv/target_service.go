package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type AddTargetRequest struct {
	Revision string `json:"revision"`
	Path     string `json:"path"`
	Name     string `json:"name"`
}

type UpdateTargetRequest struct {
	Tools       map[string]ToolConfiguration `json:"tools,omitempty"`
	SkillSource *ResourceSelection           `json:"skillSource,omitempty"`
	MCPSources  map[string]ResourceSelection `json:"mcpSources,omitempty"`
	Revision    string                       `json:"revision"`
	ID          string                       `json:"id"`
	Name        *string                      `json:"name,omitempty"`
	PresetID    *string                      `json:"presetId,omitempty"`
	Git         FieldMap                     `json:"git,omitempty"`
	Codex       FieldMap                     `json:"codex,omitempty"`
}

type DeleteTargetRequest struct {
	Revision string `json:"revision"`
	ID       string `json:"id"`
}

type ProjectScope struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type TargetCapabilities struct {
	Git       bool `json:"git"`
	Codex     bool `json:"codex"`
	Skills    bool `json:"skills"`
	Available bool `json:"available"`
}

type TargetLocationRole string

const (
	TargetLocationPrimary   TargetLocationRole = "primary"
	TargetLocationDiscovery TargetLocationRole = "discovery"
)

type TargetLocation struct {
	Path     string             `json:"path"`
	Provider string             `json:"provider,omitempty"`
	Role     TargetLocationRole `json:"role"`
}

type TargetView struct {
	Target            ManagedTarget      `json:"target"`
	Capabilities      TargetCapabilities `json:"capabilities"`
	Locations         []TargetLocation   `json:"locations"`
	EffectivePresetID string             `json:"effectivePresetId"`
	EffectiveSource   Source             `json:"effectiveSource"`
}

func (s *Service) AddTarget(ctx context.Context, request AddTargetRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		// Registration resolves the selected root once; later reads retain this path.
		path, err := CanonicalRulePath(request.Path)
		if err != nil {
			return newError(ErrTargetUnavailable, "directory target requires an existing directory", err.Error())
		}
		for _, target := range cfg.Targets {
			if target.Path == path {
				return newError(ErrDuplicateTarget, "managed target path already registered", target.ID)
			}
		}
		id, err := s.idGenerator("target_")
		if err != nil {
			return err
		}
		cfg.Targets = append(cfg.Targets, ManagedTarget{
			ID: id, Kind: TargetDirectory, Path: path, Name: request.Name,
			CreatedAt: s.now().UTC().Format(time.RFC3339Nano),
		})
		return nil
	})
}

func (s *Service) UpdateTarget(ctx context.Context, request UpdateTargetRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		for index := range cfg.Targets {
			target := &cfg.Targets[index]
			if target.ID != request.ID {
				continue
			}
			if request.Name != nil {
				if target.Kind != TargetDirectory {
					return newError(ErrInvalidEnvironment, "built-in targets cannot be renamed", request.ID)
				}
				target.Name = *request.Name
			}
			if request.Tools != nil {
				target.Tools = cloneToolConfigurations(request.Tools)
			}
			if request.SkillSource != nil {
				if target.Kind != TargetUser || target.ID != UserTargetID {
					return newError(ErrInvalidEnvironment, "Skill source is supported only for the user target", request.ID)
				}
				if request.SkillSource.Mode != ResourceSelectionCustom && len(request.SkillSource.ResourceIDs) != 0 {
					return newError(ErrInvalidEnvironment, "only a custom Skill source can select resources", request.ID)
				}
				switch request.SkillSource.Mode {
				case ResourceSelectionInherit:
					target.SkillSource = nil
				case ResourceSelectionCustom, ResourceSelectionUnmanaged:
					ids := append([]string{}, request.SkillSource.ResourceIDs...)
					sort.Strings(ids)
					target.SkillSource = &ResourceSelection{Mode: request.SkillSource.Mode, ResourceIDs: ids}
				default:
					return newError(ErrInvalidEnvironment, "invalid Skill source mode", string(request.SkillSource.Mode))
				}
			}
			if request.MCPSources != nil {
				if target.Kind != TargetUser || target.ID != UserTargetID {
					return newError(ErrInvalidEnvironment, "MCP sources are supported only for the user target", request.ID)
				}
				if target.MCPSources == nil {
					target.MCPSources = map[string]ResourceSelection{}
				}
				for tool, selection := range request.MCPSources {
					ids := append([]string{}, selection.ResourceIDs...)
					sort.Strings(ids)
					target.MCPSources[tool] = ResourceSelection{Mode: selection.Mode, ResourceIDs: ids}
					if configuration, ok := target.Tools[tool]; ok {
						configuration.MCPServerIDs = nil
						if len(configuration.Settings) == 0 && configuration.Connection == nil && len(configuration.PoolItemIDs) == 0 {
							delete(target.Tools, tool)
						} else {
							target.Tools[tool] = configuration
						}
					}
				}
			}
			if request.PresetID != nil {
				target.PresetID = *request.PresetID
			}
			if request.Git != nil {
				target.Git = request.Git
			}
			if request.Codex != nil {
				target.Codex = request.Codex
			}
			return nil
		}
		return newError(ErrTargetNotFound, "managed target not found", request.ID)
	})
}

func (s *Service) DeleteTarget(ctx context.Context, request DeleteTargetRequest) (Document, error) {
	return s.store.Update(ctx, request.Revision, func(cfg *Config) error {
		for index, target := range cfg.Targets {
			if target.ID != request.ID {
				continue
			}
			if target.Kind != TargetDirectory {
				return newError(ErrInvalidEnvironment, "built-in targets cannot be deleted", request.ID)
			}
			cfg.Targets = append(cfg.Targets[:index], cfg.Targets[index+1:]...)
			return nil
		}
		return newError(ErrTargetNotFound, "managed target not found", request.ID)
	})
}

func (s *Service) SyncProjectScopes(ctx context.Context, scopes []ProjectScope) (Document, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return Document{}, err
	}
	existing := make(map[string]bool, len(doc.Config.Targets))
	for _, target := range doc.Config.Targets {
		existing[target.Path] = true
	}
	missing := make([]ProjectScope, 0, len(scopes))
	for _, scope := range scopes {
		path, pathErr := canonicalPathWithoutIO(scope.Path)
		if pathErr != nil || existing[path] {
			continue
		}
		existing[path] = true
		scope.Path = path
		missing = append(missing, scope)
	}
	if len(missing) == 0 {
		return doc, nil
	}
	return s.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		for _, scope := range missing {
			id, idErr := s.idGenerator("target_")
			if idErr != nil {
				return idErr
			}
			cfg.Targets = append(cfg.Targets, ManagedTarget{
				ID: id, Kind: TargetDirectory, Path: scope.Path, Name: scope.Name,
				CreatedAt: s.now().UTC().Format(time.RFC3339Nano),
			})
		}
		return nil
	})
}

func (s *Service) ListTargets(ctx context.Context) ([]TargetView, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]TargetView, 0, len(doc.Config.Targets))
	for _, target := range doc.Config.Targets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		preset, source, _, err := EffectivePreset(doc.Config, target)
		if err != nil {
			return nil, err
		}
		views = append(views, TargetView{
			Target: target, Capabilities: s.managedTargetCapabilities(target),
			Locations:         s.targetLocations(target),
			EffectivePresetID: preset.ID, EffectiveSource: source,
		})
	}
	return views, nil
}

func (s *Service) targetLocations(target ManagedTarget) []TargetLocation {
	settings := []TargetLocation{}
	if target.Kind != TargetDirectory {
		for _, provider := range []string{"git", "codex"} {
			if s.targetAdapter(target, provider) != nil {
				settings = append(settings, TargetLocation{Path: s.store.targetPaths.settingsPath(target.Kind, provider), Role: TargetLocationPrimary, Provider: provider})
			}
		}
	}

	if target.Kind != TargetUser {
		return append(settings, TargetLocation{Path: target.Path, Role: TargetLocationPrimary})
	}
	paths := s.store.targetPaths.normalizedUserSkillSources()
	locations := make([]TargetLocation, 0, len(paths))
	for index, path := range paths {
		role := TargetLocationDiscovery
		if index == 0 {
			role = TargetLocationPrimary
		}
		locations = append(locations, TargetLocation{Path: path, Role: role})
	}
	return append(settings, locations...)
}

func targetCapabilities(target ManagedTarget) TargetCapabilities {
	if target.Kind == TargetUser || target.Kind == TargetSystem {
		// A missing native Skill root is an empty manageable state for built-ins.
		return TargetCapabilities{Skills: true, Available: true}
	}
	info, err := os.Stat(target.Path)
	if err != nil || !info.IsDir() {
		return TargetCapabilities{}
	}
	capabilities := TargetCapabilities{Codex: true, Skills: true, Available: true}
	git, err := os.Stat(filepath.Join(target.Path, ".git"))
	capabilities.Git = err == nil && (git.IsDir() || git.Mode().IsRegular())
	return capabilities
}

func (s *Service) managedTargetCapabilities(target ManagedTarget) TargetCapabilities {
	capabilities := targetCapabilities(target)
	if target.Kind != TargetDirectory {
		capabilities.Git = s.targetAdapter(target, "git") != nil
		capabilities.Codex = s.targetAdapter(target, "codex") != nil
	}
	return capabilities
}
