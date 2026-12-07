package projectenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type targetPlanningAdapter struct{ *serviceAdapter }

func (a *targetPlanningAdapter) Plan(resolved ResolvedEnvironment, snapshot Snapshot) ChangePlan {
	fields := resolved.Git
	if a.Name() == "codex" {
		fields = resolved.Codex
	}
	plan := ChangePlan{Adapter: a.Name(), Target: snapshot.Target, RepoPath: resolved.RepoPath, Snapshot: snapshot, Fingerprint: snapshot.Fingerprint, Desired: map[string]FieldIntent{}, MatchingRuleIDs: resolved.MatchingRuleIDs}
	for key, field := range fields {
		plan.Desired[key] = field.Intent
		plan.Changes = append(plan.Changes, Change{Key: key, Desired: field.Intent, Source: field.Source, Operation: OperationClear})
	}
	for _, issue := range snapshot.Issues {
		if issue.Blocking {
			plan.Blockers = append(plan.Blockers, issue)
		} else {
			plan.Warnings = append(plan.Warnings, issue)
		}
	}
	return plan
}

func targetPlanFixture(t *testing.T, git bool) (*Service, Document, ManagedTarget, SkillResource) {
	t.Helper()
	s, doc := targetTestService(t)
	path := targetTestDirectory(t)
	if git {
		if err := os.Mkdir(filepath.Join(path, ".git"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	var err error
	doc, err = s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: path})
	if err != nil {
		t.Fatal(err)
	}
	target := doc.Config.Targets[2]
	resource, _, err := NewSkillArtifactStore(s.store.paths).Import(context.Background(), artifactFixture(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Resources.Skills = []SkillResource{resource}
		cfg.Presets = []Preset{{ID: "preset", Name: "Preset", Git: FieldMap{"user.email": {Mode: ModeClear}}, Codex: FieldMap{"model": {Mode: ModeClear}}, SkillIDs: []string{resource.ID}}}
		cfg.Targets[2].PresetID = "preset"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	target = doc.Config.Targets[2]
	for _, name := range []string{"codex", "git"} {
		a := &targetPlanningAdapter{&serviceAdapter{name: name, targets: map[string]Target{path: {Adapter: name, ID: name + "-target", WorktreePath: path}}}}
		s.adapters = append(s.adapters, a)
		s.adapterByName[name] = a
	}
	return s, doc, target, resource
}

func oneTargetPlan(t *testing.T, s *Service, id string) TargetPlan {
	t.Helper()
	plans, err := s.PlanTargets(context.Background(), TargetPlanRequest{TargetIDs: []string{id}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 {
		t.Fatalf("plans = %+v", plans)
	}
	return plans[0]
}

// Break: providers remain separate top-level plans, or registration order affects provider order.
func TestTargetPlanGroupsSettingsAndSkills(t *testing.T) {
	s, doc, target, resource := targetPlanFixture(t, true)
	plan := oneTargetPlan(t, s, target.ID)
	if plan.ID == "" || plan.Revision != doc.Revision || !reflect.DeepEqual(plan.Target, target) || plan.EffectivePresetID != "preset" || len(plan.Blockers) != 0 || plan.AuthorizationRequired {
		t.Fatalf("plan = %+v", plan)
	}
	if len(plan.SettingPlans) != 2 || plan.SettingPlans[0].Adapter != "git" || plan.SettingPlans[1].Adapter != "codex" {
		t.Fatalf("settings = %+v", plan.SettingPlans)
	}
	if plan.SettingPlans[0].Desired["user.email"].Mode != ModeClear || plan.SettingPlans[1].Desired["model"].Mode != ModeClear || len(plan.Skills.Changes) != 1 || plan.Skills.Changes[0].ResourceID != resource.ID {
		t.Fatalf("plan = %+v", plan)
	}
	if again := oneTargetPlan(t, s, target.ID); again.Fingerprint != plan.Fingerprint || again.ID == plan.ID {
		t.Fatalf("non-deterministic plan: %+v vs %+v", plan, again)
	}
}

// Break: absent Git on an ordinary directory or built-in settings create blockers.
func TestTargetPlanMarksUnsupportedProvidersNotApplicable(t *testing.T) {
	s, doc, target, _ := targetPlanFixture(t, false)
	plan := oneTargetPlan(t, s, target.ID)
	if len(plan.Blockers) != 0 || len(plan.SettingPlans) != 1 || plan.SettingPlans[0].Adapter != "codex" {
		t.Fatalf("ordinary = %+v", plan)
	}
	_, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: UserTargetID, PresetID: stringPointer("preset")})
	if err != nil {
		t.Fatal(err)
	}
	plan = oneTargetPlan(t, s, UserTargetID)
	if len(plan.Blockers) != 0 || len(plan.SettingPlans) != 0 || len(plan.Skills.Changes) != 1 || plan.Skills.NativePath != s.store.targetPaths.UserSkills {
		t.Fatalf("user = %+v", plan)
	}
}

// Break: native changes, desired output, revision, or target identity are absent from stale-input hashing.
func TestTargetPlanFingerprintChangesWithNativeStateOrRevision(t *testing.T) {
	s, doc, target, _ := targetPlanFixture(t, true)
	before := oneTargetPlan(t, s, target.ID)
	artifactWrite(t, target.Path, ".agents/skills/native/nested/file", "one", 0644)
	after := oneTargetPlan(t, s, target.ID)
	if before.Fingerprint == after.Fingerprint {
		t.Fatal("native state ignored")
	}
	before = after
	doc, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error { cfg.Presets[0].Description = "new revision"; return nil })
	if err != nil {
		t.Fatal(err)
	}
	after = oneTargetPlan(t, s, target.ID)
	if before.Fingerprint == after.Fingerprint || after.Revision != doc.Revision {
		t.Fatal("revision ignored")
	}
	before = after
	s.adapters[1].(*targetPlanningAdapter).snapshots = map[string]Snapshot{"git-target": {Fingerprint: "new git state"}}
	after = oneTargetPlan(t, s, target.ID)
	if before.Fingerprint == after.Fingerprint {
		t.Fatal("provider state ignored")
	}
	before = after
	s.adapters[0], s.adapters[1] = s.adapters[1], s.adapters[0]
	if reordered := oneTargetPlan(t, s, target.ID); reordered.Fingerprint != before.Fingerprint {
		t.Fatal("adapter registration order changed fingerprint")
	}
}

// Break: manual bindings inherit unrelated Defaults or Directory Rule fields.
func TestTargetPlanManualBindingOverridesAllSettingLayers(t *testing.T) {
	s, doc, target, _ := targetPlanFixture(t, true)
	_, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Defaults.Git = FieldMap{"user.name": {Mode: ModeSet, Value: "default"}}
		cfg.Rules = []Rule{{ID: "rule", Path: target.Path, PresetID: "preset", Git: FieldMap{"user.email": {Mode: ModeSet, Value: "rule"}, "commit.gpgSign": {Mode: ModeSet, Value: "true"}}}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := oneTargetPlan(t, s, target.ID)
	if !reflect.DeepEqual(plan.SettingPlans[0].Desired, map[string]FieldIntent{"user.email": {Mode: ModeClear}}) || len(plan.SettingPlans[0].MatchingRuleIDs) != 0 {
		t.Fatalf("manual layering = %+v", plan)
	}
}

// Break: rule-selected settings lose existing Defaults and inline rule layering.
func TestTargetPlanRuleBindingPreservesResolverLayers(t *testing.T) {
	s, doc, target, _ := targetPlanFixture(t, true)
	_, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Targets[2].PresetID = ""
		cfg.Defaults.Git = FieldMap{"user.name": {Mode: ModeSet, Value: "default"}}
		cfg.Rules = []Rule{{ID: "rule", Path: target.Path, PresetID: "preset", Git: FieldMap{"user.email": {Mode: ModeSet, Value: "rule"}}}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := oneTargetPlan(t, s, target.ID)
	if plan.EffectivePresetID != "preset" || plan.SettingPlans[0].Desired["user.name"].Value != "default" || plan.SettingPlans[0].Desired["user.email"].Value != "rule" || !reflect.DeepEqual(plan.SettingPlans[0].MatchingRuleIDs, []string{"rule"}) {
		t.Fatalf("rule layering = %+v", plan)
	}
}

// Break: no effective Preset means an empty strict set and archives native Skills.
func TestTargetPlanUnboundTargetsInspectWithoutDesiredChanges(t *testing.T) {
	s, doc, target, _ := targetPlanFixture(t, true)
	_, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Targets[2].PresetID = ""
		cfg.Defaults.Git = FieldMap{"user.name": {Mode: ModeSet, Value: "default"}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	artifactWrite(t, target.Path, ".agents/skills/keep/file", "native", 0644)
	s.adapters[0].(*targetPlanningAdapter).snapshots = map[string]Snapshot{"codex-target": {Fingerprint: "codex-state", Issues: []Issue{{Code: ErrInvalidCodexConfig, Blocking: true}}}}
	plan := oneTargetPlan(t, s, target.ID)
	if plan.EffectivePresetID != "" || len(plan.SettingPlans) != 0 || len(plan.Skills.Changes) != 0 || plan.Skills.Fingerprint == "" || !hasIssueCode(plan.Blockers, ErrInvalidCodexConfig) {
		t.Fatalf("unbound = %+v", plan)
	}
	before := plan.Fingerprint
	s.adapters[1].(*targetPlanningAdapter).snapshots = map[string]Snapshot{"git-target": {Fingerprint: "changed-unmanaged-git"}}
	if oneTargetPlan(t, s, target.ID).Fingerprint == before {
		t.Fatal("unmanaged provider inspection omitted from fingerprint")
	}
}

func TestTargetPlanUserSkillSourceOverridesPresetWithoutChangingPresetBinding(t *testing.T) {
	s, doc, _, resource := targetPlanFixture(t, false)
	artifactWrite(t, s.store.targetPaths.UserSkills, "native/SKILL.md", "native", 0644)
	presetID := "preset"

	doc, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{
		Revision: doc.Revision, ID: UserTargetID, PresetID: &presetID,
		SkillSource: &ResourceSelection{Mode: ResourceSelectionCustom, ResourceIDs: []string{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	customEmpty := oneTargetPlan(t, s, UserTargetID)
	if customEmpty.EffectivePresetID != presetID || len(customEmpty.Skills.DesiredIDs) != 0 || len(customEmpty.Skills.Changes) != 1 || customEmpty.Skills.Changes[0].Operation != SkillArchiveEntry {
		t.Fatalf("custom empty source = %+v", customEmpty)
	}

	doc, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{
		Revision: doc.Revision, ID: UserTargetID,
		SkillSource: &ResourceSelection{Mode: ResourceSelectionUnmanaged, ResourceIDs: []string{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	unmanaged := oneTargetPlan(t, s, UserTargetID)
	if unmanaged.EffectivePresetID != presetID || len(unmanaged.Skills.DesiredIDs) != 0 || len(unmanaged.Skills.Changes) != 0 || unmanaged.Skills.Fingerprint == "" {
		t.Fatalf("unmanaged source = %+v", unmanaged)
	}
	if !reflect.DeepEqual(doc.Config.Presets[0].SkillIDs, []string{resource.ID}) {
		t.Fatalf("Skill source changed preset: %+v", doc.Config.Presets[0])
	}
}

func TestTargetPlanSelectionOrderMissingTargetsAndAuthorization(t *testing.T) {
	s, doc, target, resource := targetPlanFixture(t, false)
	doc, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: SystemTargetID, PresetID: stringPointer("preset")})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.PlanTargets(context.Background(), TargetPlanRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 3 || plans[0].Target.ID != UserTargetID || plans[1].Target.ID != SystemTargetID || plans[2].Target.ID != target.ID || !plans[1].AuthorizationRequired || plans[0].AuthorizationRequired {
		t.Fatalf("all = %+v", plans)
	}
	plans, err = s.PlanTargets(context.Background(), TargetPlanRequest{TargetIDs: []string{target.ID, SystemTargetID, target.ID}})
	if err != nil || len(plans) != 2 || plans[0].Target.ID != target.ID || plans[1].Target.ID != SystemTargetID {
		t.Fatalf("selected = %+v, %v", plans, err)
	}
	if _, err = s.PlanTargets(context.Background(), TargetPlanRequest{TargetIDs: []string{target.ID, "missing"}}); !IsCode(err, ErrTargetNotFound) {
		t.Fatalf("missing id = %v", err)
	}
	if err := os.MkdirAll(s.store.targetPaths.SystemSkills, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(s.store.paths.Skills, resource.ID), filepath.Join(s.store.targetPaths.SystemSkills, "review")); err != nil {
		t.Fatal(err)
	}
	legacy := oneTargetPlan(t, s, SystemTargetID)
	if !legacy.AuthorizationRequired || legacy.Skills.Changes[0].Operation != SkillReplaceSnapshot {
		t.Fatalf("legacy system link does not require authorized snapshot replacement: %+v", legacy)
	}
	roots := privilegedRootsFor(s.store.paths, s.store.targetPaths.SystemSkills)
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, roots, request)
	})
	if result := s.ApplyTargetPlans(context.Background(), []TargetPlan{legacy})[0]; result.Status != TargetApplySuccess {
		t.Fatalf("replace legacy system link: %+v", result)
	}
	if plan := oneTargetPlan(t, s, SystemTargetID); plan.AuthorizationRequired {
		t.Fatalf("unchanged system requires authorization: %+v", plan)
	}
	_ = os.RemoveAll(target.Path)
	if plan := oneTargetPlan(t, s, target.ID); !hasIssueCode(plan.Blockers, ErrTargetUnavailable) {
		t.Fatalf("missing directory = %+v", plan)
	}
	_ = doc
}

func TestTargetPlanContinuesAfterProviderFailureAndHonorsCancellation(t *testing.T) {
	s, _, target, _ := targetPlanFixture(t, true)
	s.adapters[0].(*targetPlanningAdapter).inspectErr = &Error{Code: ErrInvalidCodexConfig, Message: "invalid", Detail: "broken TOML"}
	plan := oneTargetPlan(t, s, target.ID)
	if len(plan.SettingPlans) != 2 || !hasIssueCode(plan.Blockers, ErrInvalidCodexConfig) || len(plan.Skills.Changes) != 1 {
		t.Fatalf("failure = %+v", plan)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.PlanTargets(ctx, TargetPlanRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel = %v", err)
	}
	s.adapters[0].(*targetPlanningAdapter).inspectErr = context.Canceled
	if _, err := s.PlanTargets(context.Background(), TargetPlanRequest{TargetIDs: []string{target.ID}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("provider cancel = %v", err)
	}
}

// Break: planning a batch reloads config after one provider inspects state.
func TestTargetPlanUsesOneAuthoritativeDocumentForWholeBatch(t *testing.T) {
	s, doc, target, _ := targetPlanFixture(t, true)
	other := targetTestDirectory(t)
	var err error
	doc, err = s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: other})
	if err != nil {
		t.Fatal(err)
	}
	otherID := doc.Config.Targets[3].ID
	doc, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: otherID, PresetID: stringPointer("preset")})
	if err != nil {
		t.Fatal(err)
	}
	codex := s.adapterByName["codex"].(*targetPlanningAdapter)
	codex.targets[other] = Target{Adapter: "codex", ID: "other", WorktreePath: other}
	var updated Document
	codex.inspectFunc = func(ctx context.Context, native Target) (Snapshot, error) {
		if updated.Revision == "" {
			updated, err = s.store.Update(ctx, doc.Revision, func(cfg *Config) error {
				cfg.Presets[0].Description = "changed while inspecting"
				cfg.Targets[3].PresetID = ""
				return nil
			})
			if err != nil {
				return Snapshot{}, err
			}
		}
		return Snapshot{Target: native, Fingerprint: "actual-state"}, nil
	}
	plans, err := s.PlanTargets(context.Background(), TargetPlanRequest{TargetIDs: []string{target.ID, otherID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 || plans[0].Revision != doc.Revision || plans[1].Revision != doc.Revision || plans[1].EffectivePresetID != "preset" || plans[1].Revision == updated.Revision {
		t.Fatalf("batch lost its authoritative snapshot: %+v", plans)
	}
}

// Break: a durable root replaced by a link is inspected as the outside target.
func TestTargetPlanDoesNotInspectProvidersThroughReplacedDirectoryLink(t *testing.T) {
	s, _, target, _ := targetPlanFixture(t, true)
	if err := os.RemoveAll(target.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetTestDirectory(t), target.Path); err != nil {
		t.Fatal(err)
	}
	plan := oneTargetPlan(t, s, target.ID)
	if len(plan.SettingPlans) != 0 || !hasIssueCode(plan.Blockers, ErrTargetUnavailable) {
		t.Fatalf("linked target inspected: %+v", plan)
	}
}
