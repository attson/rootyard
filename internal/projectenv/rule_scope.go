package projectenv

import (
	"context"
	"sort"
)

type RuleScopeKind string

type RuleResourceKind string

const (
	RuleScopeUser      RuleScopeKind = "user"
	RuleScopeSystem    RuleScopeKind = "system"
	RuleScopeDefaults  RuleScopeKind = "defaults"
	RuleScopeDirectory RuleScopeKind = "directory"

	RuleResourceSettings RuleResourceKind = "settings"
	RuleResourceSkills   RuleResourceKind = "skills"
	RuleResourceMCP      RuleResourceKind = "mcp"
)

type RuleScopeCapability struct {
	ResourceKind RuleResourceKind `json:"resourceKind"`
	Inspect      bool             `json:"inspect"`
	Reclaim      bool             `json:"reclaim"`
	Publish      bool             `json:"publish"`
	Reason       string           `json:"reason,omitempty"`
}

type RuleScopeTarget struct {
	ID              string             `json:"id"`
	Kind            TargetKind         `json:"kind"`
	Path            string             `json:"path"`
	Name            string             `json:"name,omitempty"`
	Available       bool               `json:"available"`
	EffectiveSource Source             `json:"effectiveSource"`
	Locations       []TargetLocation   `json:"locations"`
	Capabilities    TargetCapabilities `json:"capabilities"`
}

type RuleScopeView struct {
	ID                    string                `json:"id"`
	Kind                  RuleScopeKind         `json:"kind"`
	Name                  string                `json:"name"`
	Path                  string                `json:"path,omitempty"`
	Recursive             bool                  `json:"recursive,omitempty"`
	Protected             bool                  `json:"protected"`
	AuthorizationRequired bool                  `json:"authorizationRequired"`
	Locations             []TargetLocation      `json:"locations"`
	Targets               []RuleScopeTarget     `json:"targets"`
	Capabilities          []RuleScopeCapability `json:"capabilities"`
}

func (s *Service) ListRuleScopes(ctx context.Context) ([]RuleScopeView, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	targets, err := s.ListTargets(ctx)
	if err != nil {
		return nil, err
	}
	return ruleScopesFromDocument(doc.Config, targets)
}

func ruleScopesFromDocument(cfg Config, views []TargetView) ([]RuleScopeView, error) {
	byID := make(map[string]TargetView, len(views))
	for _, view := range views {
		byID[view.Target.ID] = view
	}
	makeTargets := func(ids []string) []RuleScopeTarget {
		result := make([]RuleScopeTarget, 0, len(ids))
		for _, id := range ids {
			view, ok := byID[id]
			if !ok {
				continue
			}
			result = append(result, RuleScopeTarget{
				ID: id, Kind: view.Target.Kind, Path: view.Target.Path, Name: view.Target.Name,
				Available: view.Capabilities.Available, EffectiveSource: view.EffectiveSource,
				Locations: append([]TargetLocation{}, view.Locations...), Capabilities: view.Capabilities,
			})
		}
		sort.SliceStable(result, func(i, j int) bool {
			if result[i].Path == result[j].Path {
				return result[i].ID < result[j].ID
			}
			return result[i].Path < result[j].Path
		})
		return result
	}

	makeScope := func(scope RuleScopeView, ids []string) RuleScopeView {
		scope.Targets = makeTargets(ids)
		scope.Capabilities = ruleScopeCapabilities(scope.Kind)
		seen := map[string]bool{}
		for _, target := range scope.Targets {
			for _, location := range target.Locations {
				key := string(location.Role) + "\x00" + location.Provider + "\x00" + location.Path
				if !seen[key] {
					seen[key] = true
					scope.Locations = append(scope.Locations, location)
				}
			}
		}
		sort.SliceStable(scope.Locations, func(i, j int) bool {
			if scope.Locations[i].Path == scope.Locations[j].Path {
				return scope.Locations[i].Provider < scope.Locations[j].Provider
			}
			return scope.Locations[i].Path < scope.Locations[j].Path
		})
		return scope
	}

	scopes := []RuleScopeView{
		makeScope(RuleScopeView{ID: UserTargetID, Kind: RuleScopeUser, Name: "User", Protected: true}, []string{UserTargetID}),
		makeScope(RuleScopeView{ID: SystemTargetID, Kind: RuleScopeSystem, Name: "System", Protected: true, AuthorizationRequired: true}, []string{SystemTargetID}),
	}
	if layerConfigured(cfg.Defaults) {
		ids, err := ruleApplicationTargets(cfg, "defaults")
		if err != nil {
			return nil, err
		}
		scopes = append(scopes, makeScope(RuleScopeView{ID: "defaults", Kind: RuleScopeDefaults, Name: "Global Defaults", Protected: true}, ids))
	}
	for _, rule := range cfg.Rules {
		ids, err := ruleApplicationTargets(cfg, rule.ID)
		if err != nil {
			return nil, err
		}
		scopes = append(scopes, makeScope(RuleScopeView{
			ID: rule.ID, Kind: RuleScopeDirectory, Name: rule.Name, Path: rule.Path,
			Recursive: rule.Recursive,
		}, ids))
	}
	return scopes, nil
}

func ruleScopeCapabilities(kind RuleScopeKind) []RuleScopeCapability {
	capabilities := []RuleScopeCapability{
		{ResourceKind: RuleResourceSettings, Inspect: true, Reclaim: true, Publish: true},
		{ResourceKind: RuleResourceSkills, Inspect: true, Reclaim: true, Publish: true},
		{ResourceKind: RuleResourceMCP, Inspect: true, Reclaim: true, Publish: true},
	}
	if kind == RuleScopeSystem {
		capabilities[2] = RuleScopeCapability{
			ResourceKind: RuleResourceMCP,
			Reason:       "system MCP locations are not supported by the native tool adapters",
		}
	}
	return capabilities
}

func layerConfigured(layer LayerConfig) bool {
	if layer.PresetID != "" || len(layer.Tools) > 0 {
		return true
	}
	for _, fields := range []FieldMap{layer.Git, layer.Codex} {
		for _, intent := range fields {
			if intent.Mode != ModeInherit {
				return true
			}
		}
	}
	return false
}
