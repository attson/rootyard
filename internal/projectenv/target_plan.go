package projectenv

import (
	"context"
	"errors"
)

type TargetPlanRequest struct {
	TargetIDs []string `json:"targetIds"`
}

type TargetPlanPurpose string

const TargetPlanReclaim TargetPlanPurpose = "reclaim"

type TargetPlan struct {
	ID                          string            `json:"id"`
	Purpose                     TargetPlanPurpose `json:"purpose,omitempty"`
	Revision                    string            `json:"revision"`
	Fingerprint                 string            `json:"fingerprint"`
	Target                      ManagedTarget     `json:"target"`
	EffectivePresetID           string            `json:"effectivePresetId"`
	SettingPlans                []ChangePlan      `json:"settingPlans"`
	ObservedSettingFingerprints map[string]string `json:"observedSettingFingerprints"`
	Skills                      SkillPlan         `json:"skills"`
	AdditionalSkills            []SkillPlan       `json:"additionalSkills,omitempty"`
	Warnings                    []Issue           `json:"warnings"`
	Blockers                    []Issue           `json:"blockers"`
	AuthorizationRequired       bool              `json:"authorizationRequired"`
}

func (s *Service) PlanTargets(ctx context.Context, request TargetPlanRequest) ([]TargetPlan, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	targets := doc.Config.Targets
	if len(request.TargetIDs) > 0 {
		byID := make(map[string]ManagedTarget, len(targets))
		for _, target := range targets {
			byID[target.ID] = target
		}
		targets = make([]ManagedTarget, 0, len(request.TargetIDs))
		for _, id := range dedupeStrings(request.TargetIDs) {
			target, ok := byID[id]
			if !ok {
				return nil, newError(ErrTargetNotFound, "managed target not found", id)
			}
			targets = append(targets, target)
		}
	}
	plans := make([]TargetPlan, 0, len(targets))
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		skillSource, err := resolveTargetSkillSource(doc.Config, target)
		if err != nil {
			return nil, err
		}
		preset, presetFound := skillSource.Preset, skillSource.PresetFound
		id, err := s.idGenerator("plan_")
		if err != nil {
			return nil, err
		}
		plan := TargetPlan{ID: id, Revision: doc.Revision, Target: target, EffectivePresetID: preset.ID, SettingPlans: []ChangePlan{}, ObservedSettingFingerprints: map[string]string{}, Warnings: []Issue{}, Blockers: []Issue{}}
		resolved := ResolvedEnvironment{RepoPath: target.Path, Git: map[string]ResolvedField{}, Codex: map[string]ResolvedField{}}
		if presetFound {
			if target.PresetID != "" {
				// An explicit binding selects exactly one Preset; no Defaults or
				// Directory Rule settings are allowed to leak into it.
				pool := poolItemsByID(doc.Config)
				source := Source{Kind: SourcePreset, ID: preset.ID, Name: preset.Name}
				for key, intent := range expandPresetFields(preset.Git, pool) {
					if intent.Mode != ModeInherit {
						resolved.Git[key] = ResolvedField{Intent: intent, Source: source}
					}
				}
				for key, intent := range expandPresetFields(preset.Codex, pool) {
					if intent.Mode != ModeInherit {
						resolved.Codex[key] = ResolvedField{Intent: intent, Source: source}
					}
				}
			} else if target.Kind == TargetDirectory {
				resolved, err = Resolve(doc.Config, target.Path, EnvironmentFields{})
				if err != nil {
					return nil, err
				}
			}
		}
		settingsManaged := presetFound
		if target.Kind != TargetDirectory {
			source := Source{Kind: SourceTarget, ID: target.ID}
			for key, intent := range target.Git {
				if intent.Mode != ModeInherit {
					resolved.Git[key] = ResolvedField{Intent: intent, Source: source}
					settingsManaged = true
				}
			}
			for key, intent := range target.Codex {
				if intent.Mode != ModeInherit {
					resolved.Codex[key] = ResolvedField{Intent: intent, Source: source}
					settingsManaged = true
				}
			}
		}
		plan.Skills, err = planSkills(ctx, s.store.paths, target, doc.Config.Resources.Skills, skillSource.ResourceIDs, skillSource.Managed, s.store.systemAuthority)
		if err != nil {
			return nil, err
		}
		capabilities := s.managedTargetCapabilities(target)
		if capabilities.Available && !hasIssueCode(plan.Skills.Blockers, ErrTargetUnavailable) {
			// Provider order is part of the transaction contract, independent
			// of adapter registration order or map iteration.
			for _, name := range []string{"git", "codex"} {
				if (name == "git" && !capabilities.Git) || (name == "codex" && !capabilities.Codex) {
					continue
				}
				adapter := s.targetAdapter(target, name)
				if adapter == nil {
					continue
				}
				setting, err := planTargetSetting(ctx, adapter, target, resolved, settingsManaged)
				if err != nil {
					return nil, err
				}
				if settingsManaged {
					plan.SettingPlans = append(plan.SettingPlans, setting)
				}
				plan.ObservedSettingFingerprints[name] = setting.Snapshot.Fingerprint
				if target.Kind == TargetSystem {
					security, err := systemSecurityFingerprint(ctx, setting.Target.ConfigPath)
					if err != nil {
						plan.Blockers = append(plan.Blockers, transactionIssue("inspect system settings security", err))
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
		if target.Kind == TargetSystem {
			for _, setting := range plan.SettingPlans {
				if settingHasWrites(setting) {
					plan.AuthorizationRequired = true
				}
			}
			for _, change := range plan.Skills.Changes {
				if change.Operation != SkillUnchanged {
					plan.AuthorizationRequired = true
					break
				}
			}
		}
		plan.Fingerprint = targetPlanFingerprint(plan)
		plans = append(plans, plan)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return plans, nil
}

func planTargetSetting(ctx context.Context, adapter Adapter, target ManagedTarget, resolved ResolvedEnvironment, managed bool) (ChangePlan, error) {
	native, err := identifyManagedTarget(ctx, adapter, target)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return ChangePlan{}, err
		}
		return blockedAdapterPlan(adapter.Name(), target.Path, resolved.MatchingRuleIDs, Target{Adapter: adapter.Name(), ID: target.Path, WorktreePath: target.Path}, ErrInvalidRepository, "identify target environment", err), nil
	}
	snapshot, err := adapter.Inspect(ctx, native)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return ChangePlan{}, err
		}
		code := ErrInvalidGitConfig
		if adapter.Name() == "codex" {
			code = ErrInvalidCodexConfig
		}
		return blockedAdapterPlan(adapter.Name(), target.Path, resolved.MatchingRuleIDs, native, code, "inspect target environment configuration", err), nil
	}
	if managed {
		plan := adapter.Plan(resolved, snapshot)
		plan.Adapter = adapter.Name()
		return plan, nil
	}
	plan := ChangePlan{Adapter: adapter.Name(), Target: native, Snapshot: snapshot, Fingerprint: snapshot.Fingerprint}
	for _, issue := range snapshot.Issues {
		if issue.Blocking {
			plan.Blockers = append(plan.Blockers, issue)
		} else {
			plan.Warnings = append(plan.Warnings, issue)
		}
	}
	return plan, nil
}
