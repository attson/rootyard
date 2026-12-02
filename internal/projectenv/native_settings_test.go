package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// Break: native rules silently discard inline settings or plan only Skills.
func TestNativeRuleInlineSettings(t *testing.T) {
	s, doc := targetTestService(t)
	fields := FieldMap{"user.name": {Mode: ModeSet, Value: "Native Person"}}
	codex := FieldMap{"model": {Mode: ModeSet, Value: "native-model"}}
	doc, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: UserTargetID, Git: fields, Codex: codex})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.Targets[0].Git["user.name"].Value != "Native Person" {
		t.Fatal("native inline fields were not persisted")
	}
	loaded, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Config.Targets[0].Codex["model"].Value != "native-model" {
		t.Fatal("Codex fields were not retained")
	}
	_, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: UserTargetID, Git: FieldMap{"not.allowed": {Mode: ModeSet, Value: "bad"}}})
	if err == nil {
		t.Fatal("unsupported native setting accepted")
	}
}

func TestNativeFilePublicationAndStaleProtection(t *testing.T) {
	root := targetTestDirectory(t)
	path := filepath.Join(root, "new", "config.toml")
	target := Target{Adapter: "codex", ID: "native:user:codex", ConfigPath: path}
	snapshot, mode, err := readNativeSettings(context.Background(), target)
	if err != nil || snapshot.Exists {
		t.Fatalf("read missing: %+v %v", snapshot, err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("preview created native parent")
	}
	result := publishNativeSettings(context.Background(), ChangePlan{Target: target, Fingerprint: snapshot.Fingerprint}, snapshot, mode, []byte("model = \"example\"\n"))
	if result.Status != ApplySuccess {
		t.Fatalf("publish: %+v", result)
	}
	result = publishNativeSettings(context.Background(), ChangePlan{Target: target, Fingerprint: snapshot.Fingerprint}, snapshot, mode, []byte("model = \"stale\"\n"))
	if result.Status != ApplyStale {
		t.Fatalf("stale publication accepted: %+v", result)
	}
	b, _ := os.ReadFile(path)
	if string(b) != "model = \"example\"\n" {
		t.Fatal("stale plan changed config")
	}
}

type nativeFixtureAdapter struct{ *targetPlanningAdapter }

func (a nativeFixtureAdapter) Plan(resolved ResolvedEnvironment, snapshot Snapshot) ChangePlan {
	plan := a.targetPlanningAdapter.Plan(resolved, snapshot)
	sort.Slice(plan.Changes, func(i, j int) bool { return plan.Changes[i].Key < plan.Changes[j].Key })
	return plan
}
func (a nativeFixtureAdapter) InspectNativeSettings(ctx context.Context, target Target, data []byte, exists bool) (Snapshot, error) {
	return Snapshot{Target: target, Exists: exists, NativeContent: data, Values: map[string][]OriginValue{}, Issues: []Issue{}}, nil
}
func (a nativeFixtureAdapter) BuildNativeSettings(ctx context.Context, plan ChangePlan, snapshot Snapshot) ([]byte, error) {
	return []byte("published " + a.Name()), nil
}

func TestNativeRulePlansPresetInlineAndSkillsTogether(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	s.store.targetPaths.UserGit = filepath.Join(root, "gitconfig")
	s.store.targetPaths.UserCodex = filepath.Join(root, "codex", "config.toml")
	for _, name := range []string{"git", "codex"} {
		s.adapterByName[name] = nativeFixtureAdapter{&targetPlanningAdapter{&serviceAdapter{name: name}}}
	}
	resource, _, err := NewSkillArtifactStore(s.store.paths).Import(context.Background(), artifactFixture(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Resources.Skills = []SkillResource{resource}
		cfg.Presets = []Preset{{ID: "native-preset", Name: "Native", Git: FieldMap{"user.email": {Mode: ModeClear}}, SkillIDs: []string{resource.ID}}}
		cfg.Targets[0].PresetID = "native-preset"
		cfg.Targets[0].Git = FieldMap{"user.name": {Mode: ModeSet, Value: "Inline"}}
		cfg.Targets[0].Codex = FieldMap{"model": {Mode: ModeSet, Value: "native-model"}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := oneTargetPlan(t, s, UserTargetID)
	if len(plan.SettingPlans) != 2 || len(plan.Blockers) > 0 {
		t.Fatalf("native settings: %+v", plan)
	}
	if plan.SettingPlans[0].Desired["user.name"].Value != "Inline" || plan.SettingPlans[0].Desired["user.email"].Mode != ModeClear || plan.SettingPlans[1].Desired["model"].Value != "native-model" || len(plan.Skills.DesiredIDs) != 1 {
		t.Fatalf("resolution: %+v", plan)
	}
	if plan.SettingPlans[0].Target.ConfigPath != s.store.targetPaths.UserGit || plan.SettingPlans[1].Target.ConfigPath != s.store.targetPaths.UserCodex {
		t.Fatalf("wrong native paths: %+v", plan)
	}
	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{plan})[0]
	if result.Status != TargetApplySuccess {
		t.Fatalf("apply: %+v", result)
	}
	for _, path := range []string{s.store.targetPaths.UserGit, s.store.targetPaths.UserCodex} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	rolled := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: UserTargetID, ApplyID: result.ApplyID})
	if rolled.Status != TargetApplyRolledBack {
		t.Fatalf("rollback: %+v", rolled)
	}
	for _, path := range []string{s.store.targetPaths.UserGit, s.store.targetPaths.UserCodex} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("rollback did not restore absence: %s %v", path, err)
		}
	}
}

func TestNativeSystemSettingsUsePrivilegedWriterAndRollback(t *testing.T) {
	s, doc := targetTestService(t)
	base := filepath.Dir(s.store.targetPaths.SystemSkills)
	s.store.targetPaths.SystemGit = filepath.Join(base, "gitconfig")
	s.store.targetPaths.SystemCodex = filepath.Join(base, "config.toml")
	for _, name := range []string{"git", "codex"} {
		s.adapterByName[name] = nativeFixtureAdapter{&targetPlanningAdapter{&serviceAdapter{name: name}}}
	}
	doc, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: SystemTargetID, Git: FieldMap{"user.name": {Mode: ModeSet, Value: "System"}}, Codex: FieldMap{"model": {Mode: ModeSet, Value: "system-model"}}})
	if err != nil {
		t.Fatal(err)
	}
	_ = doc
	plan := oneTargetPlan(t, s, SystemTargetID)
	if !plan.AuthorizationRequired || len(plan.SettingPlans) != 2 {
		t.Fatalf("native system preview: %+v", plan)
	}
	calls := 0
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		calls++
		roots := s.systemRoots()
		for _, op := range request.Operations {
			if op.Destination == roots.Native {
				t.Fatal("settings-only request attempted unmanaged Skills publication")
			}
		}
		return applyPrivilegedRequest(ctx, roots, request)
	})
	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{plan})[0]
	if result.Status != TargetApplySuccess || calls != 1 {
		t.Fatalf("apply: %+v calls=%d", result, calls)
	}
	for _, path := range []string{s.store.targetPaths.SystemGit, s.store.targetPaths.SystemCodex} {
		b, err := os.ReadFile(path)
		if err != nil || string(b) == "" {
			t.Fatalf("native settings missing: %s %v", path, err)
		}
	}
	rolled := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: SystemTargetID, ApplyID: result.ApplyID})
	if rolled.Status != TargetApplyRolledBack || calls != 2 {
		t.Fatalf("rollback: %+v calls=%d", rolled, calls)
	}
	for _, path := range []string{s.store.targetPaths.SystemGit, s.store.targetPaths.SystemCodex} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("system rollback failed: %s %v", path, err)
		}
	}
}

func TestNativeSystemCombinedPublicationAndExactRollback(t *testing.T) {
	s, target, _ := systemFixture(t)
	base := filepath.Dir(target.Path)
	s.store.targetPaths.SystemGit = filepath.Join(base, "gitconfig")
	s.store.targetPaths.SystemCodex = filepath.Join(base, "config.toml")
	for _, name := range []string{"git", "codex"} {
		s.adapterByName[name] = nativeFixtureAdapter{&targetPlanningAdapter{&serviceAdapter{name: name}}}
	}
	artifactWrite(t, base, "gitconfig", "original git", 0644)
	artifactWrite(t, base, "config.toml", "original codex", 0640)
	before := filesystemSnapshot(t, base)
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, r PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, s.systemRoots(), r)
	})
	plan := oneTargetPlan(t, s, target.ID)
	if len(plan.SettingPlans) != 2 || !skillsHaveWrites(plan.Skills) {
		t.Fatalf("combined preview: %+v", plan)
	}
	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{plan})[0]
	if result.Status != TargetApplySuccess || len(result.ProviderResults) != 3 {
		t.Fatalf("apply: %+v", result)
	}
	rolled := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: result.ApplyID})
	if rolled.Status != TargetApplyRolledBack {
		t.Fatalf("rollback: %+v", rolled)
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, base)) {
		t.Fatal("combined rollback changed original native state")
	}
}

func TestPrivilegedNativeSettingsRejectEscapesAndTampering(t *testing.T) {
	for _, mutation := range []string{"destination", "archive", "source", "symlink", "security", "content"} {
		t.Run(mutation, func(t *testing.T) {
			s, doc := targetTestService(t)
			base := filepath.Dir(s.store.targetPaths.SystemSkills)
			s.store.targetPaths.SystemCodex = filepath.Join(base, "config.toml")
			s.adapterByName["codex"] = nativeFixtureAdapter{&targetPlanningAdapter{&serviceAdapter{name: "codex"}}}
			doc, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: SystemTargetID, Codex: FieldMap{"model": {Mode: ModeSet, Value: "system"}}})
			if err != nil {
				t.Fatal(err)
			}
			plan := oneTargetPlan(t, s, SystemTargetID)
			x := targetExecutor{s: s}
			request, _, cleanup, err := x.prepareSystemRequest(context.Background(), x.result(SystemTargetID, plan.ID), doc.Config.Targets[1], &plan, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			op := &request.Operations[0]
			switch mutation {
			case "destination":
				op.Destination = filepath.Join(base, "other")
			case "archive":
				op.Archive = filepath.Join(base, "escape")
			case "source":
				op.Source = filepath.Join(base, "source")
			case "symlink":
				path := op.Source
				_ = os.Remove(path)
				if err := os.Symlink(filepath.Join(base, "outside"), path); err != nil {
					t.Fatal(err)
				}
			case "security":
				op.ExpectedSecurityFingerprint = "forged"
			case "content":
				if err := os.WriteFile(op.Source, []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := validatePrivilegedRequest(context.Background(), s.systemRoots(), request); err == nil {
				t.Fatal("unsafe privileged request accepted")
			}
			if _, err := os.Stat(s.store.targetPaths.SystemCodex); !os.IsNotExist(err) {
				t.Fatal("validation changed native settings")
			}
		})
	}
}

func TestNativeSystemFailureCompensatesEarlierProvider(t *testing.T) {
	s, doc := targetTestService(t)
	base := filepath.Dir(s.store.targetPaths.SystemSkills)
	s.store.targetPaths.SystemGit = filepath.Join(base, "gitconfig")
	s.store.targetPaths.SystemCodex = filepath.Join(base, "config.toml")
	for _, name := range []string{"git", "codex"} {
		s.adapterByName[name] = nativeFixtureAdapter{&targetPlanningAdapter{&serviceAdapter{name: name}}}
	}
	artifactWrite(t, base, "gitconfig", "before git", 0644)
	artifactWrite(t, base, "config.toml", "before codex", 0644)
	before := filesystemSnapshot(t, base)
	doc, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: SystemTargetID, Git: FieldMap{"user.name": {Mode: ModeSet, Value: "System"}}, Codex: FieldMap{"model": {Mode: ModeSet, Value: "system"}}})
	if err != nil {
		t.Fatal(err)
	}
	_ = doc
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, r PrivilegedRequest) error {
		transaction := privilegedTransaction{roots: s.systemRoots(), request: r, beforeCapture: func(path string) {
			if filepath.Base(path) == "codex" {
				if err := os.WriteFile(path, []byte("tampered after verification"), 0644); err != nil {
					t.Fatal(err)
				}
			}
		}}
		return transaction.apply(ctx, nil)
	})
	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, SystemTargetID)})[0]
	if result.Status == TargetApplySuccess || !result.RolledBack {
		t.Fatalf("failed transaction: %+v", result)
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, base)) {
		t.Fatal("failed native transaction left a provider changed")
	}
}

func TestNativeSystemCombinedRollbackRestoresMissingRoot(t *testing.T) {
	s, doc := targetTestService(t)
	base := filepath.Dir(s.store.targetPaths.SystemSkills)
	s.store.targetPaths.SystemGit = filepath.Join(filepath.Dir(base), "gitconfig")
	s.store.targetPaths.SystemCodex = filepath.Join(base, "config.toml")
	for _, name := range []string{"git", "codex"} {
		s.adapterByName[name] = nativeFixtureAdapter{&targetPlanningAdapter{&serviceAdapter{name: name}}}
	}
	resource, _, err := NewSkillArtifactStore(s.store.paths).Import(context.Background(), artifactFixture(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Resources.Skills = []SkillResource{resource}
		cfg.Presets = []Preset{{ID: "combined", Name: "Combined", Codex: FieldMap{"model": {Mode: ModeClear}}, SkillIDs: []string{resource.ID}}}
		cfg.Targets[1].PresetID = "combined"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = doc
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, r PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, s.systemRoots(), r)
	})
	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, SystemTargetID)})[0]
	if result.Status != TargetApplySuccess {
		t.Fatalf("apply: %+v", result)
	}
	rolled := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: SystemTargetID, ApplyID: result.ApplyID})
	if rolled.Status != TargetApplyRolledBack {
		t.Fatalf("rollback: %+v", rolled)
	}
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Fatalf("originally missing system folder was not restored: %v", err)
	}
}
