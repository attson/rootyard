package projectenv

import (
	"context"
	"path/filepath"
	"time"
)

type RulePlanRequest struct {
	RuleID    string   `json:"ruleId"`
	TargetIDs []string `json:"targetIds,omitempty"`
}
type RuleApplyRequest struct {
	RuleID string       `json:"ruleId"`
	Plans  []TargetPlan `json:"plans"`
}
type ApplicationBatchTarget struct {
	PlanID     string             `json:"planId"`
	TargetID   string             `json:"targetId"`
	Path       string             `json:"path"`
	PresetID   string             `json:"presetId"`
	PresetName string             `json:"presetName"`
	ApplyID    string             `json:"applyId"`
	Result     *TargetApplyResult `json:"result,omitempty"`
}
type ApplicationBatch struct {
	ID        string                   `json:"id"`
	CreatedAt string                   `json:"createdAt"`
	Source    Source                   `json:"source"`
	Targets   []ApplicationBatchTarget `json:"targets"`
}

func ruleApplicationSource(cfg Config, id string) (Source, error) {
	if id == UserTargetID || id == SystemTargetID {
		return Source{Kind: SourceTarget, ID: id}, nil
	}
	if id == "defaults" {
		return Source{Kind: SourceDefault, ID: id}, nil
	}
	for _, rule := range cfg.Rules {
		if rule.ID == id {
			return Source{Kind: SourceRule, ID: id, Name: rule.Name}, nil
		}
	}
	return Source{}, newError(ErrRuleNotFound, "directory rule not found", id)
}

func ruleApplicationTargets(cfg Config, id string) ([]string, error) {
	source, err := ruleApplicationSource(cfg, id)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, target := range cfg.Targets {
		if source.Kind == SourceTarget {
			if target.ID == id {
				ids = append(ids, target.ID)
			}
			continue
		}
		if target.Kind != TargetDirectory {
			continue
		}
		if id == "defaults" {
			ids = append(ids, target.ID)
			continue
		}
		matches, err := matchingDirectoryRules(cfg.Rules, target.Path)
		if err != nil {
			return nil, err
		}
		for _, rule := range matches {
			if rule.ID == id {
				ids = append(ids, target.ID)
				break
			}
		}
	}
	return ids, nil
}

// Rule preview discovers real destinations; registration changes only Rootyard metadata.
func (s *Service) PlanRuleTargets(ctx context.Context, request RulePlanRequest) ([]TargetPlan, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	source, err := ruleApplicationSource(doc.Config, request.RuleID)
	if err != nil {
		return nil, err
	}
	if source.Kind == SourceRule {
		result, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{request.RuleID}}, nil)
		if err != nil {
			return nil, err
		}
		if result.Canceled {
			return nil, context.Canceled
		}
		if len(result.Repositories) == 0 {
			for _, rule := range doc.Config.Rules {
				if rule.ID == request.RuleID {
					// A directory with no Git repositories can still manage local Codex and Skills.
					path, err := CanonicalRulePath(rule.Path)
					if err != nil {
						return nil, err
					}
					if _, err = s.SyncProjectScopes(ctx, []ProjectScope{{Name: filepath.Base(path), Path: path}}); err != nil {
						return nil, err
					}
				}
			}
		}
		doc, err = s.store.Load(ctx)
		if err != nil {
			return nil, err
		}
	}
	ids, err := ruleApplicationTargets(doc.Config, request.RuleID)
	if err != nil {
		return nil, err
	}
	if request.TargetIDs != nil {
		allowed := map[string]bool{}
		for _, id := range ids {
			allowed[id] = true
		}
		ids = dedupeStrings(request.TargetIDs)
		for _, id := range ids {
			if !allowed[id] {
				return nil, newError(ErrTargetNotFound, "target does not match this rule", id)
			}
		}
	}
	if len(ids) == 0 {
		return []TargetPlan{}, nil
	}
	return s.PlanTargets(ctx, TargetPlanRequest{TargetIDs: ids})
}

// Metadata wraps the existing exact-plan transaction engine; it never substitutes a new plan.
func (s *Service) ApplyRulePlans(ctx context.Context, request RuleApplyRequest) ([]TargetApplyResult, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	source, err := ruleApplicationSource(doc.Config, request.RuleID)
	if err != nil {
		return nil, err
	}
	ids, err := ruleApplicationTargets(doc.Config, request.RuleID)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, id := range ids {
		allowed[id] = true
	}
	seen := map[string]bool{}
	for _, plan := range request.Plans {
		if !allowed[plan.Target.ID] || seen[plan.Target.ID] {
			return nil, newError(ErrInvalidEnvironment, "invalid rule application target", plan.Target.ID)
		}
		seen[plan.Target.ID] = true
	}
	if len(request.Plans) == 0 {
		return []TargetApplyResult{}, nil
	}
	id, err := s.idGenerator("batch_")
	if err != nil {
		return nil, err
	}
	batch := ApplicationBatch{ID: id, Source: source, CreatedAt: s.now().UTC().Format(time.RFC3339Nano), Targets: []ApplicationBatchTarget{}}
	// Persist the source/Preset snapshot before native writes, so interruption cannot lose provenance.
	for _, plan := range request.Plans {
		item := ApplicationBatchTarget{PlanID: plan.ID, TargetID: plan.Target.ID}
		for _, target := range doc.Config.Targets {
			if target.ID == item.TargetID {
				item.Path = target.Path
				preset, _, _, err := EffectivePreset(doc.Config, target)
				if err != nil {
					return nil, err
				}
				item.PresetID = preset.ID
				break
			}
		}
		for _, p := range doc.Config.Presets {
			if p.ID == item.PresetID {
				item.PresetName = p.Name
			}
		}
		batch.Targets = append(batch.Targets, item)
	}
	if err = s.state.Update(ctx, func(state *StateDocument) error {
		state.ApplicationBatches = append(state.ApplicationBatches, batch)
		return nil
	}); err != nil {
		return nil, err
	}
	results := s.ApplyTargetPlans(ctx, request.Plans)
	err = s.state.Update(context.WithoutCancel(ctx), func(state *StateDocument) error {
		for i := range state.ApplicationBatches {
			if state.ApplicationBatches[i].ID == id {
				for j, result := range results {
					state.ApplicationBatches[i].Targets[j].ApplyID = result.ApplyID
					state.ApplicationBatches[i].Targets[j].Result = &results[j]
				}
			}
		}
		return nil
	})
	if err != nil {
		// Per-target history already retains authoritative results and recovery archives.
		for i := range results {
			results[i].Issues = append(results[i].Issues, transactionIssue("record application batch results", err))
		}
	}
	return results, nil
}
