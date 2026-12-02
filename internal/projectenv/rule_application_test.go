package projectenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func ruleApplicationFixture(t *testing.T) (*Service, string) {
	t.Helper()
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	for _, name := range []string{"one", "two"} {
		if err := os.MkdirAll(filepath.Join(root, name, ".git"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Presets = append(cfg.Presets, Preset{ID: "work", Name: "Work", SkillIDs: []string{}})
		cfg.Rules = append(cfg.Rules, Rule{ID: "company", Name: "Company", Path: root, Recursive: true, PresetID: "work"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, root
}

func TestRuleScanRegistersRepositoriesWithoutNativeWrites(t *testing.T) {
	s, root := ruleApplicationFixture(t)
	ctx := context.Background()
	result, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	views, err := s.ListTargets(ctx)
	if err != nil || len(result.Repositories) != 2 || len(views) != 4 {
		t.Fatalf("scan=%+v targets=%+v err=%v", result, views, err)
	}
	first := views[2].Target
	if _, err := os.Stat(filepath.Join(root, "one", ".agents")); !os.IsNotExist(err) {
		t.Fatalf("scan wrote native skills: %v", err)
	}
	if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := targetTestView(t, s, first.ID); !reflect.DeepEqual(got.Target, first) {
		t.Fatalf("scan changed existing target: %+v", got)
	}
}

func TestRulePreviewDiscoversAndRestrictsSelectedTargets(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	ctx := context.Background()
	plans, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: "company"})
	if err != nil || len(plans) != 2 {
		t.Fatalf("plans=%+v err=%v", plans, err)
	}
	selected, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: "company", TargetIDs: []string{plans[0].Target.ID}})
	if err != nil || len(selected) != 1 || selected[0].Target.ID != plans[0].Target.ID {
		t.Fatalf("selected=%+v err=%v", selected, err)
	}
	if _, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: "company", TargetIDs: []string{UserTargetID}}); err == nil {
		t.Fatal("unrelated global target accepted")
	}
	if _, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: "missing"}); err == nil {
		t.Fatal("unknown rule accepted")
	}
	empty, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: "company", TargetIDs: []string{}})
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty selection expanded to targets: %+v %v", empty, err)
	}
	user, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: UserTargetID})
	if err != nil || len(user) != 1 || user[0].Target.ID != UserTargetID {
		t.Fatalf("user=%+v err=%v", user, err)
	}
}

func TestRuleApplyRetainsBatchProvenanceAndPerTargetResults(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	ctx := context.Background()
	plans, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: "company"})
	if err != nil {
		t.Fatal(err)
	}
	plans[1].Fingerprint = "tampered"
	results, err := s.ApplyRulePlans(ctx, RuleApplyRequest{RuleID: "company", Plans: plans})
	if err != nil || len(results) != 2 || results[0].Status != TargetApplyUnchanged || results[1].Status != TargetApplyStale {
		t.Fatalf("results=%+v err=%v", results, err)
	}
	state, err := s.State(ctx)
	if err != nil || len(state.ApplicationBatches) != 1 {
		t.Fatalf("state=%+v err=%v", state, err)
	}
	batch := state.ApplicationBatches[0]
	if batch.Source.ID != "company" || batch.Source.Name != "Company" || len(batch.Targets) != 2 || batch.Targets[0].PresetName != "Work" || batch.Targets[1].ApplyID != results[1].ApplyID || batch.Targets[1].Result == nil || batch.Targets[1].Result.Status != TargetApplyStale {
		t.Fatalf("batch=%+v", batch)
	}
	doc, _ := s.GetDocument(ctx)
	_, err = s.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		cfg.Rules[0].Name = "Renamed"
		cfg.Presets[0].Name = "Renamed preset"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := s.State(ctx)
	if saved.ApplicationBatches[0].Source.Name != "Company" || saved.ApplicationBatches[0].Targets[0].PresetName != "Work" {
		t.Fatal("history provenance changed with rule")
	}
	if len(saved.TargetHistory[plans[0].Target.ID]) != 1 {
		t.Fatal("native transaction history lost")
	}
}

func TestRuleApplyRejectsUnrelatedAndDuplicateTargetsBeforeRecordingBatch(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	ctx := context.Background()
	plans, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: "company"})
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][]TargetPlan{{plans[0], plans[0]}, {{Target: ManagedTarget{ID: UserTargetID}}}} {
		if _, err := s.ApplyRulePlans(ctx, RuleApplyRequest{RuleID: "company", Plans: invalid}); err == nil {
			t.Fatal("invalid rule batch accepted")
		}
	}
	state, err := s.State(ctx)
	if err != nil || len(state.ApplicationBatches) != 0 || len(state.TargetHistory) != 0 {
		t.Fatalf("invalid request wrote state: %+v %v", state, err)
	}
}

func TestRuleApplyRequiresDurableBatchBeforeTransaction(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	ctx := context.Background()
	plans, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: "company"})
	if err != nil {
		t.Fatal(err)
	}
	writes := 0
	s.state.writeFile = func(string, []byte, os.FileMode) error { writes++; return errors.New("state unavailable") }
	if _, err := s.ApplyRulePlans(ctx, RuleApplyRequest{RuleID: "company", Plans: plans}); err == nil {
		t.Fatal("application proceeded without durable batch")
	}
	if writes != 1 {
		t.Fatalf("transaction attempted after failed batch write: %d", writes)
	}
	state, err := s.State(ctx)
	if err != nil || len(state.ApplicationBatches) != 0 || len(state.TargetHistory) != 0 {
		t.Fatalf("failed batch changed state: %+v %v", state, err)
	}
}

func TestRulePreviewSupportsNonGitDirectoryWithoutNativeWrites(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	_, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Rules = append(cfg.Rules, Rule{ID: "notes", Name: "Notes", Path: root})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.PlanRuleTargets(context.Background(), RulePlanRequest{RuleID: "notes"})
	if err != nil || len(plans) != 1 || plans[0].Target.Path != root || len(plans[0].Skills.Changes) != 0 {
		t.Fatalf("non-Git preview: %+v %v", plans, err)
	}
	for _, name := range []string{".git", ".codex", ".agents"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("preview wrote %s: %v", name, err)
		}
	}
}
