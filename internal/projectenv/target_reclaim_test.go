package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

type reclaimFileAdapter struct{ fail bool }

func (*reclaimFileAdapter) Name() string { return "git" }
func (*reclaimFileAdapter) Identify(_ context.Context, root string) (Target, error) {
	path := filepath.Join(root, ".git", "config")
	return Target{Adapter: "git", ID: filepath.Join(root, ".git"), WorktreePath: root, CommonDir: filepath.Join(root, ".git"), ConfigPath: path}, nil
}
func (a *reclaimFileAdapter) Inspect(ctx context.Context, target Target) (Snapshot, error) {
	data, err := os.ReadFile(target.ConfigPath)
	if err != nil {
		return Snapshot{}, err
	}
	digest := sha256.Sum256(data)
	values := map[string][]OriginValue{}
	if containsBytes(data, []byte("reclaim@example.com")) {
		values["user.email"] = []OriginValue{{Value: "reclaim@example.com", Origin: target.ConfigPath, MainConfig: true}}
	}
	return Snapshot{Target: target, Values: values, Fingerprint: hex.EncodeToString(digest[:]), Exists: true, NativeContent: data}, ctx.Err()
}
func (*reclaimFileAdapter) Plan(resolved ResolvedEnvironment, snapshot Snapshot) ChangePlan {
	plan := ChangePlan{Adapter: "git", Target: snapshot.Target, RepoPath: resolved.RepoPath, Snapshot: snapshot, Fingerprint: snapshot.Fingerprint, Desired: map[string]FieldIntent{}, Changes: []Change{}}
	for key, field := range resolved.Git {
		plan.Desired[key] = field.Intent
		plan.Changes = append(plan.Changes, Change{Key: key, Operation: OperationClear, Current: snapshot.Values[key], Desired: field.Intent, Source: field.Source})
	}
	return plan
}
func (a *reclaimFileAdapter) Apply(ctx context.Context, plan ChangePlan) ApplyResult {
	current, err := a.Inspect(ctx, plan.Target)
	if err != nil || current.Fingerprint != plan.Fingerprint {
		return ApplyResult{Target: plan.Target, Status: ApplyStale}
	}
	after := []byte("[core]\n\trepositoryformatversion = 0\n")
	err = os.WriteFile(plan.Target.ConfigPath, after, 0600)
	status := ApplySuccess
	if err != nil || a.fail {
		status = ApplyFailed
	}
	return ApplyResult{PublicationStarted: true, Target: plan.Target, Status: status, NativeFingerprint: NativeFileStateFingerprint(true, 0600, after), Changes: plan.Changes}
}
func (*reclaimFileAdapter) Doctor(context.Context, Target, ResolvedEnvironment) []Issue { return nil }

func TestTargetReclaimPlanArchivesClearsAndRestoresManagedNativeState(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	adapter := &reclaimFileAdapter{}
	s.adapters = []Adapter{adapter}
	s.adapterByName = map[string]Adapter{"git": adapter}
	ctx := context.Background()
	if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
		t.Fatal(err)
	}
	views, err := s.ListTargets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var target ManagedTarget
	for _, view := range views {
		if view.Target.Kind == TargetDirectory {
			target = view.Target
			break
		}
	}
	gitConfig := filepath.Join(target.Path, ".git", "config")
	originalGit := []byte("[user]\n\temail = reclaim@example.com\n[core]\n\trepositoryformatversion = 0\n")
	if err := os.WriteFile(gitConfig, originalGit, 0600); err != nil {
		t.Fatal(err)
	}
	skill := filepath.Join(target.Path, ".agents", "skills", "sample")
	if err := os.MkdirAll(skill, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: sample\ndescription: reclaim me\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}

	plans, err := s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: []string{target.ID}})
	if err != nil || len(plans) != 1 {
		t.Fatalf("plans = %+v, %v", plans, err)
	}
	plan := plans[0]
	if plan.Purpose != TargetPlanReclaim || len(plan.SettingPlans) == 0 || len(plan.Skills.Changes) != 1 || plan.Skills.Changes[0].Operation != SkillArchiveEntry {
		t.Fatalf("reclaim plan = %+v", plan)
	}
	results := s.ApplyTargetPlans(ctx, plans)
	if len(results) != 1 || results[0].Status != TargetApplySuccess || results[0].Archive == "" {
		t.Fatalf("reclaim result = %+v", results)
	}
	after, err := os.ReadFile(gitConfig)
	if err != nil || string(after) == string(originalGit) || containsBytes(after, []byte("reclaim@example.com")) {
		t.Fatalf("Git not cleared: %q, %v", after, err)
	}
	if _, err := os.Lstat(skill); !os.IsNotExist(err) {
		t.Fatalf("Skill not cleared: %v", err)
	}
	restored := s.RollbackTarget(ctx, RollbackTargetRequest{TargetID: target.ID, ApplyID: results[0].ApplyID})
	if restored.Status != TargetApplyRolledBack {
		t.Fatalf("restore = %+v", restored)
	}
	if data, err := os.ReadFile(gitConfig); err != nil || string(data) != string(originalGit) {
		t.Fatalf("Git restore = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(skill, "SKILL.md")); err != nil {
		t.Fatalf("Skill restore: %v", err)
	}
}

func TestUserReclaimIncludesEveryConfiguredSkillSource(t *testing.T) {
	s, doc := targetTestService(t)
	ctx := context.Background()
	sources := s.store.targetPaths.normalizedUserSkillSources()
	if len(sources) != 2 {
		t.Fatalf("sources = %v", sources)
	}
	for index, source := range sources {
		path := filepath.Join(source, "sample")
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		body := []byte("---\nname: sample-" + string(rune('a'+index)) + "\ndescription: user source\n---\n")
		if err := os.WriteFile(filepath.Join(path, "SKILL.md"), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	plans, err := s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: []string{UserTargetID}})
	if err != nil || len(plans) != 1 || plans[0].Revision != doc.Revision || len(plans[0].Skills.Changes) != 1 || len(plans[0].AdditionalSkills) != 1 || len(plans[0].AdditionalSkills[0].Changes) != 1 {
		t.Fatalf("plan = %+v, %v", plans, err)
	}
	result := s.ApplyTargetPlans(ctx, plans)[0]
	if result.Status != TargetApplySuccess {
		t.Fatalf("result = %+v", result)
	}
	for _, source := range sources {
		entries, err := os.ReadDir(source)
		if err != nil || len(entries) != 0 {
			t.Fatalf("source %s not empty: %+v, %v", source, entries, err)
		}
	}
	restored := s.RollbackTarget(ctx, RollbackTargetRequest{TargetID: UserTargetID, ApplyID: result.ApplyID})
	if restored.Status != TargetApplyRolledBack {
		t.Fatalf("restore = %+v", restored)
	}
	for _, source := range sources {
		if _, err := os.Stat(filepath.Join(source, "sample", "SKILL.md")); err != nil {
			t.Fatalf("source %s not restored: %v", source, err)
		}
	}
}

func containsBytes(value, fragment []byte) bool {
	for index := 0; index+len(fragment) <= len(value); index++ {
		match := true
		for offset := range fragment {
			if value[index+offset] != fragment[offset] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
