package projectenv

import (
	"context"
)

// TargetInspection contains observations only. It never resolves a Preset or Rule
// and cannot be submitted as an application plan.
type TargetInspection struct {
	TargetID      string           `json:"targetId"`
	Settings      []Snapshot       `json:"settings"`
	Skills        []InstalledSkill `json:"skills"`
	SkillPackages []SkillPackage   `json:"skillPackages"`
	Issues        []Issue          `json:"issues"`
	SkillCount    int              `json:"skillCount"`
	EntryTokens   int              `json:"entryTokens"`
}

type TargetInspectionRequest struct {
	TargetIDs   []string `json:"targetIds"`
	MetricsOnly bool     `json:"metricsOnly,omitempty"`
}

type InstalledSkill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Scope       string `json:"scope"`
	Path        string `json:"path"`
	LinkTarget  string `json:"linkTarget,omitempty"`
	PackageID   string `json:"packageId,omitempty"`
}

type currentInspector interface {
	InspectCurrent(context.Context, Target) (Snapshot, error)
}

func (s *Service) InspectTargets(ctx context.Context, request TargetInspectionRequest) ([]TargetInspection, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[string]ManagedTarget{}
	ids := request.TargetIDs
	for _, target := range doc.Config.Targets {
		byID[target.ID] = target
		if len(request.TargetIDs) == 0 && target.Kind == TargetDirectory {
			ids = append(ids, target.ID)
		}
	}
	result := make([]TargetInspection, 0, len(ids))
	skills := newAvailableSkillReader(s.store.targetPaths, s.configuredCodexSkillSource(), projectSkillDiscoveryPaths(doc.Config))
	for _, id := range dedupeStrings(ids) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		target, ok := byID[id]
		if !ok {
			return nil, newError(ErrTargetNotFound, "managed target not found", id)
		}
		inspection := TargetInspection{TargetID: id, Settings: []Snapshot{}, Skills: []InstalledSkill{}, Issues: []Issue{}}
		inspection.Skills, inspection.Issues = skills.inspect(ctx, target)
		inspection.SkillPackages = associateObservedSkillPackages(inspection.Skills, doc.Config.Resources.SkillPackages, s.store.paths.Skills)
		inspection.SkillCount = len(inspection.Skills)
		for _, skill := range inspection.Skills {
			inspection.EntryTokens += EstimateTextTokens(skill.Name + "\n" + skill.Description)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if request.MetricsOnly {
			result = append(result, inspection)
			continue
		}
		capabilities := s.managedTargetCapabilities(target)
		if capabilities.Available {
			for _, name := range []string{"git", "codex"} {
				if name == "git" && !capabilities.Git || name == "codex" && !capabilities.Codex {
					continue
				}
				adapter := s.targetAdapter(target, name)
				if adapter == nil {
					continue
				}
				setting, err := inspectCurrentTargetSetting(ctx, adapter, target)
				if err != nil {
					return nil, err
				}
				snapshot := setting.Snapshot
				if snapshot.Target.Adapter == "" {
					snapshot.Target = setting.Target
				}
				inspection.Settings = append(inspection.Settings, snapshot)
				inspection.Issues = append(inspection.Issues, setting.Blockers...)
				inspection.Issues = append(inspection.Issues, setting.Warnings...)
			}
		}
		result = append(result, inspection)
	}
	return result, nil
}

func inspectCurrentTargetSetting(ctx context.Context, adapter Adapter, target ManagedTarget) (ChangePlan, error) {
	current, ok := adapter.(currentInspector)
	if !ok {
		return planTargetSetting(ctx, adapter, target, ResolvedEnvironment{}, false)
	}
	native, err := identifyManagedTarget(ctx, adapter, target)
	if err != nil {
		if ctx.Err() != nil {
			return ChangePlan{}, ctx.Err()
		}
		return blockedAdapterPlan(adapter.Name(), target.Path, nil, Target{Adapter: adapter.Name(), WorktreePath: target.Path}, ErrInvalidRepository, "identify current configuration", err), nil
	}
	snapshot, err := current.InspectCurrent(ctx, native)
	if err != nil {
		if ctx.Err() != nil {
			return ChangePlan{}, ctx.Err()
		}
		return blockedAdapterPlan(adapter.Name(), target.Path, nil, native, ErrInvalidGitConfig, "inspect current configuration", err), nil
	}
	return ChangePlan{Snapshot: snapshot}, nil
}
