package projectenv

import (
	"context"
	"sort"
)

// PlanReclaimTargets creates an exact native-clear plan. It deliberately does
// not resolve Presets or rules: reclaim removes only values observed in each
// target's owned native locations.
func (s *Service) PlanReclaimTargets(ctx context.Context, request TargetPlanRequest) ([]TargetPlan, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	targets, err := selectManagedTargets(doc.Config.Targets, request.TargetIDs)
	if err != nil {
		return nil, err
	}
	plans := make([]TargetPlan, 0, len(targets))
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id, err := s.idGenerator("plan_")
		if err != nil {
			return nil, err
		}
		plan := TargetPlan{
			ID: id, Purpose: TargetPlanReclaim, Revision: doc.Revision, Target: target,
			SettingPlans: []ChangePlan{}, ObservedSettingFingerprints: map[string]string{},
			Warnings: []Issue{}, Blockers: []Issue{},
		}
		plan.Skills, err = planSkills(ctx, s.store.paths, target, doc.Config.Resources.Skills, []string{}, true, s.store.systemAuthority)
		if err != nil {
			return nil, err
		}
		if target.Kind == TargetUser {
			for _, source := range s.store.targetPaths.normalizedUserSkillSources()[1:] {
				extraTarget := target
				extraTarget.Path = source
				extra, extraErr := planSkills(ctx, s.store.paths, extraTarget, doc.Config.Resources.Skills, []string{}, true)
				if extraErr != nil {
					return nil, extraErr
				}
				plan.AdditionalSkills = append(plan.AdditionalSkills, extra)
			}
		}
		capabilities := s.managedTargetCapabilities(target)
		if capabilities.Available && !hasIssueCode(plan.Skills.Blockers, ErrTargetUnavailable) {
			for _, name := range []string{"git", "codex"} {
				if name == "git" && !capabilities.Git || name == "codex" && !capabilities.Codex {
					continue
				}
				adapter := s.targetAdapter(target, name)
				if adapter == nil {
					continue
				}
				native, identifyErr := identifyManagedTarget(ctx, adapter, target)
				if identifyErr != nil {
					blocked := blockedAdapterPlan(adapter.Name(), target.Path, nil, Target{Adapter: adapter.Name(), WorktreePath: target.Path}, ErrInvalidRepository, "identify reclaim target", identifyErr)
					plan.SettingPlans = append(plan.SettingPlans, blocked)
					plan.Blockers = append(plan.Blockers, blocked.Blockers...)
					continue
				}
				snapshot, inspectErr := adapter.Inspect(ctx, native)
				if inspectErr != nil {
					code := ErrInvalidGitConfig
					if name == "codex" {
						code = ErrInvalidCodexConfig
					}
					blocked := blockedAdapterPlan(adapter.Name(), target.Path, nil, native, code, "inspect reclaim target", inspectErr)
					plan.SettingPlans = append(plan.SettingPlans, blocked)
					plan.Blockers = append(plan.Blockers, blocked.Blockers...)
					continue
				}
				resolved := ResolvedEnvironment{RepoPath: target.Path, Git: map[string]ResolvedField{}, Codex: map[string]ResolvedField{}}
				keys := make([]string, 0, len(snapshot.Values))
				for key := range snapshot.Values {
					keys = append(keys, key)
				}
				sort.Strings(keys)
				for _, key := range keys {
					owned := name != "git"
					if name == "git" {
						for _, value := range snapshot.Values[key] {
							if value.MainConfig {
								owned = true
								break
							}
						}
					}
					if !owned {
						continue
					}
					field := ResolvedField{Intent: FieldIntent{Mode: ModeClear}, Source: Source{Kind: SourceTarget, ID: target.ID}}
					if name == "git" {
						resolved.Git[key] = field
					} else {
						resolved.Codex[key] = field
					}
				}
				if len(resolved.Git) == 0 && len(resolved.Codex) == 0 {
					plan.ObservedSettingFingerprints[name] = snapshot.Fingerprint
					continue
				}
				setting := adapter.Plan(resolved, snapshot)
				setting.Adapter = name
				plan.SettingPlans = append(plan.SettingPlans, setting)
				plan.ObservedSettingFingerprints[name] = snapshot.Fingerprint
				if target.Kind == TargetSystem {
					security, securityErr := systemSecurityFingerprint(ctx, setting.Target.ConfigPath)
					if securityErr != nil {
						plan.Blockers = append(plan.Blockers, transactionIssue("inspect system settings security", securityErr))
					} else {
						plan.ObservedSettingFingerprints[name+"-security"] = security
					}
				}
				plan.Warnings = append(plan.Warnings, setting.Warnings...)
				plan.Blockers = append(plan.Blockers, setting.Blockers...)
			}
		}
		plan.Warnings = append(plan.Warnings, plan.Skills.Warnings...)
		plan.Blockers = append(plan.Blockers, plan.Skills.Blockers...)
		for _, skills := range plan.AdditionalSkills {
			plan.Warnings = append(plan.Warnings, skills.Warnings...)
			plan.Blockers = append(plan.Blockers, skills.Blockers...)
		}
		if target.Kind == TargetSystem && (targetPlanHasWrites(plan)) {
			plan.AuthorizationRequired = true
		}
		plan.Fingerprint = targetPlanFingerprint(plan)
		plans = append(plans, plan)
	}
	return plans, nil
}

func selectManagedTargets(targets []ManagedTarget, selected []string) ([]ManagedTarget, error) {
	if len(selected) == 0 {
		return append([]ManagedTarget{}, targets...), nil
	}
	byID := make(map[string]ManagedTarget, len(targets))
	for _, target := range targets {
		byID[target.ID] = target
	}
	result := make([]ManagedTarget, 0, len(selected))
	for _, id := range dedupeStrings(selected) {
		target, ok := byID[id]
		if !ok {
			return nil, newError(ErrTargetNotFound, "managed target not found", id)
		}
		result = append(result, target)
	}
	return result, nil
}

func targetPlanHasWrites(plan TargetPlan) bool {
	for _, setting := range plan.SettingPlans {
		if settingHasWrites(setting) {
			return true
		}
	}
	if skillsHaveWrites(plan.Skills) {
		return true
	}
	for _, skills := range plan.AdditionalSkills {
		if skillsHaveWrites(skills) {
			return true
		}
	}
	return false
}
