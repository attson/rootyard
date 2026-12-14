package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// This adapter publishes real temporary files, including partial-write failures.
// Only provider semantics are fake; archives, compensation, locks, and history are real.
type transactionAdapter struct {
	name                   string
	fail                   bool
	failRoot               string
	failIdentityAfterApply bool
	applied                bool
	returnStale            bool
	clearIntents           bool
	failOnReplaceRoot      string
	sharedCommonDir        string
}

func (a *transactionAdapter) Name() string { return a.name }
func (a *transactionAdapter) Identify(_ context.Context, root string) (Target, error) {
	if a.applied && a.failIdentityAfterApply {
		return Target{}, errors.New("provider target cannot be identified after partial publication")
	}
	dir, leaf := ".git", "config"
	if a.name == "codex" {
		dir, leaf = ".codex", "config.toml"
	}
	commonDir := filepath.Join(root, dir)
	if a.sharedCommonDir != "" {
		commonDir = a.sharedCommonDir
	}
	return Target{Adapter: a.name, ID: commonDir, WorktreePath: root, CommonDir: commonDir, ConfigPath: filepath.Join(commonDir, leaf)}, nil
}
func (a *transactionAdapter) Inspect(_ context.Context, target Target) (Snapshot, error) {
	b, err := os.ReadFile(target.ConfigPath)
	if err != nil && !os.IsNotExist(err) {
		return Snapshot{}, err
	}
	sum := sha256.Sum256(append([]byte(fmt.Sprint(err == nil)), b...))
	values := map[string][]OriginValue{}
	if a.clearIntents && err == nil && len(b) > 0 && !strings.HasPrefix(string(b), "published ") {
		values["setting"] = []OriginValue{{Value: string(b), Origin: target.ConfigPath, MainConfig: true}}
	}
	return Snapshot{Target: target, Fingerprint: hex.EncodeToString(sum[:]), Exists: err == nil, Values: values, NativeContent: b}, nil
}
func (a *transactionAdapter) Plan(r ResolvedEnvironment, s Snapshot) ChangePlan {
	if a.clearIntents && (len(r.Git) == 0 && len(r.Codex) == 0 || strings.HasPrefix(string(s.NativeContent), "published ")) {
		return ChangePlan{Adapter: a.name, Target: s.Target, Snapshot: s, Fingerprint: s.Fingerprint, RepoPath: r.RepoPath, Changes: []Change{}}
	}
	operation := OperationReplace
	if a.clearIntents {
		for _, field := range r.Git {
			if field.Intent.Mode == ModeClear {
				operation = OperationClear
			}
		}
		for _, field := range r.Codex {
			if field.Intent.Mode == ModeClear {
				operation = OperationClear
			}
		}
	}
	return ChangePlan{Adapter: a.name, Target: s.Target, Snapshot: s, Fingerprint: s.Fingerprint, RepoPath: r.RepoPath, Changes: []Change{{Key: "setting", Operation: operation}}}
}
func (a *transactionAdapter) Apply(_ context.Context, p ChangePlan) ApplyResult {
	if a.returnStale {
		return ApplyResult{Target: p.Target, Status: ApplyStale}
	}
	a.applied = true
	err := os.MkdirAll(filepath.Dir(p.Target.ConfigPath), 0700)
	if err == nil {
		content := []byte("published " + a.name)
		if a.clearIntents && len(p.Changes) > 0 && p.Changes[0].Operation == OperationClear {
			content = []byte{}
		}
		err = os.WriteFile(p.Target.ConfigPath, content, 0600)
	}
	status := ApplySuccess
	failReplace := a.failOnReplaceRoot == p.Target.WorktreePath && (len(p.Changes) == 0 || p.Changes[0].Operation != OperationClear)
	if err != nil || a.fail || a.failRoot == p.Target.WorktreePath || failReplace {
		status = ApplyFailed
	}
	snapshot, _ := a.Inspect(context.Background(), p.Target)
	native, _ := nativeFileStateFingerprint(context.Background(), p.Target.ConfigPath)
	return ApplyResult{PublicationStarted: true, NativeFingerprint: native, Fingerprint: snapshot.Fingerprint, Target: p.Target, Status: status, Issues: []Issue{}, Changes: p.Changes}
}
func (a *transactionAdapter) Doctor(context.Context, Target, ResolvedEnvironment) []Issue { return nil }

func applyFixture(t *testing.T) (*Service, ManagedTarget, SkillResource) {
	t.Helper()
	s, _, target, resource := targetPlanFixture(t, true)
	s.adapters = nil
	s.adapterByName = map[string]Adapter{}
	for _, name := range []string{"codex", "git"} {
		a := &transactionAdapter{name: name}
		s.adapters = append(s.adapters, a)
		s.adapterByName[name] = a
	}
	artifactWrite(t, target.Path, ".git/config", "original git\n", 0640)
	artifactWrite(t, target.Path, ".codex/config.toml", "original codex\n", 0644)
	artifactWrite(t, target.Path, ".agents/skills/native/deep/script", "#!/bin/sh\n", 0751)
	artifactWrite(t, target.Path, ".agents/skills/native/empty", "", 0604)
	if err := os.Symlink("deep/script", filepath.Join(target.Path, ".agents/skills/native/link")); err != nil {
		t.Fatal(err)
	}
	return s, target, resource
}

func filesystemSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		value := info.Mode().String()
		if info.Mode()&os.ModeSymlink != 0 {
			raw, e := os.Readlink(path)
			if e != nil {
				return e
			}
			value += " " + raw
		} else if info.Mode().IsRegular() {
			b, e := os.ReadFile(path)
			if e != nil {
				return e
			}
			value += " " + string(b)
		}
		result[rel] = value
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// Break: incomplete provider compensation, mode/link loss, or leaked staging files.
func TestApplyTargetRestoresEveryPublishedProviderOnFailure(t *testing.T) {
	for _, stage := range []string{"archive", "git", "codex", "skills"} {
		t.Run(stage, func(t *testing.T) {
			s, target, _ := applyFixture(t)
			before := filesystemSnapshot(t, target.Path)
			x := targetExecutor{s: s, afterStage: func(s string) error {
				if s == stage {
					return errors.New("injected " + stage)
				}
				return nil
			}}
			r := x.apply(context.Background(), oneTargetPlan(t, s, target.ID))
			if r.Status != TargetApplyFailed || (stage != "archive" && !r.RolledBack) {
				t.Fatalf("result = %+v", r)
			}
			if after := filesystemSnapshot(t, target.Path); !reflect.DeepEqual(before, after) {
				t.Fatalf("not restored\nbefore: %v\nafter: %v", before, after)
			}
			h, err := s.TargetHistory(context.Background(), target.ID)
			if err != nil || len(h) != 1 || h[0].Status != TargetApplyFailed {
				t.Fatalf("history = %+v, %v", h, err)
			}
		})
	}
}

// Break: trusting a copied fingerprint, revision, native state, or altered destinations.
func TestApplyTargetRejectsStaleRevisionAndFingerprint(t *testing.T) {
	for _, mutation := range []string{"revision", "native", "fingerprint", "subplan", "skill", "id", "target", "self-consistent-subplan", "self-consistent-target", "observed"} {
		t.Run(mutation, func(t *testing.T) {
			s, target, _ := applyFixture(t)
			plan := oneTargetPlan(t, s, target.ID)
			switch mutation {
			case "revision":
				plan.Revision = "old"
			case "native":
				artifactWrite(t, target.Path, ".agents/skills/native/new", "external", 0644)
			case "fingerprint":
				plan.Fingerprint = "forged"
			case "subplan":
				plan.SettingPlans[0].Changes[0].Operation = OperationUnchanged
			case "skill":
				plan.Skills.Changes[0].LinkTarget = t.TempDir()
			case "id":
				plan.ID = ""
			case "target":
				plan.Target.Path = t.TempDir()
			case "self-consistent-subplan":
				plan.SettingPlans[0].Changes[0].Operation = OperationUnchanged
				plan.Fingerprint = targetPlanFingerprint(plan)
			case "self-consistent-target":
				plan.Target.Path = t.TempDir()
				plan.Fingerprint = targetPlanFingerprint(plan)
			case "observed":
				plan.ObservedSettingFingerprints["git"] = "forged"
			}
			before := filesystemSnapshot(t, target.Path)
			r := s.ApplyTargetPlans(context.Background(), []TargetPlan{plan})[0]
			if r.Status != TargetApplyStale {
				t.Fatalf("result = %+v", r)
			}
			if !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
				t.Fatal("stale apply wrote native files")
			}
		})
	}
}

// Break: whole-batch abort or losing caller order.
func TestApplyTargetsAllowsPartialTargetSuccess(t *testing.T) {
	s, target, _ := applyFixture(t)
	doc, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	other := targetTestDirectory(t)
	artifactWrite(t, other, ".git/config", "other git", 0644)
	doc, err = s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: other})
	if err != nil {
		t.Fatal(err)
	}
	otherID := doc.Config.Targets[3].ID
	_, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: otherID, PresetID: stringPointer("preset")})
	if err != nil {
		t.Fatal(err)
	}
	s.adapterByName["codex"].(*transactionAdapter).failRoot = target.Path
	before := filesystemSnapshot(t, target.Path)
	results := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID), oneTargetPlan(t, s, otherID)})
	if len(results) != 2 || results[0].Status != TargetApplyFailed || results[1].Status != TargetApplySuccess || results[0].TargetID != target.ID || results[1].TargetID != otherID {
		t.Fatalf("results = %+v", results)
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatal("failed independent target changed")
	}
}

// Break: removing an unselected entry before durable archival, or publishing an incomplete set.
func TestApplySkillsArchivesUnselectedEntries(t *testing.T) {
	s, target, resource := applyFixture(t)
	before := filesystemSnapshot(t, filepath.Join(target.Path, ".agents/skills"))
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplySuccess {
		t.Fatalf("result = %+v", r)
	}
	entries, err := os.ReadDir(filepath.Join(target.Path, ".agents/skills"))
	if err != nil || len(entries) != 1 || entries[0].Name() != skillLinkName(resource.Name) {
		t.Fatalf("entries = %v, %v", entries, err)
	}
	raw, err := os.Readlink(filepath.Join(target.Path, ".agents/skills", entries[0].Name()))
	if err != nil || raw != filepath.Join(s.store.paths.Skills, resource.ID) {
		t.Fatalf("link = %q, %v", raw, err)
	}
	m, err := readArchive(s.store.paths, r.ApplyID, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range m.Entries {
		if e.Provider == "skills" && e.NativePath == filepath.Join(target.Path, ".agents/skills") {
			if !reflect.DeepEqual(before, filesystemSnapshot(t, filepath.Join(s.store.paths.Resources, filepath.FromSlash(e.StoredPath)))) {
				t.Fatal("archive lost native bytes, modes, or links")
			}
			return
		}
	}
	t.Fatal("missing Skill archive")
}

// Break: custom Skill management is inferred from a Preset binding, so an
// empty custom set without a Preset cannot pass the pre-publication recheck.
func TestApplyUserCustomEmptySkillsArchivesAndRollsBackWithoutPreset(t *testing.T) {
	s, doc := targetTestService(t)
	native := s.store.targetPaths.UserSkills
	artifactWrite(t, native, "existing/SKILL.md", "existing", 0644)
	before := filesystemSnapshot(t, native)

	doc, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{
		Revision: doc.Revision,
		ID:       UserTargetID,
		SkillSource: &ResourceSelection{
			Mode:        ResourceSelectionCustom,
			ResourceIDs: []string{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := oneTargetPlan(t, s, UserTargetID)
	if plan.EffectivePresetID != "" || len(plan.Skills.Changes) != 1 || plan.Skills.Changes[0].Operation != SkillArchiveEntry {
		t.Fatalf("plan = %+v", plan)
	}

	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{plan})[0]
	if result.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", result)
	}
	entries, err := os.ReadDir(native)
	if err != nil || len(entries) != 0 {
		t.Fatalf("custom empty native entries = %v, %v", entries, err)
	}

	rolled := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: UserTargetID, ApplyID: result.ApplyID})
	if rolled.Status != TargetApplyRolledBack || !rolled.RolledBack {
		t.Fatalf("rollback = %+v", rolled)
	}
	if after := filesystemSnapshot(t, native); !reflect.DeepEqual(before, after) {
		t.Fatalf("rollback did not restore native Skills\nbefore: %v\nafter: %v", before, after)
	}
}

// Break: an unmanaged Skill source still publishes the bound Preset's Skills.
func TestApplyUserUnmanagedSkillsLeavesNativeDirectoryUntouched(t *testing.T) {
	s, doc := targetTestService(t)
	resource, _, err := NewSkillArtifactStore(s.store.paths).Import(context.Background(), artifactFixture(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Resources.Skills = []SkillResource{resource}
		cfg.Presets = []Preset{{ID: "preset", Name: "Preset", SkillIDs: []string{resource.ID}}}
		cfg.Targets[0].PresetID = "preset"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{
		Revision: doc.Revision,
		ID:       UserTargetID,
		SkillSource: &ResourceSelection{
			Mode:        ResourceSelectionUnmanaged,
			ResourceIDs: []string{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	native := s.store.targetPaths.UserSkills
	artifactWrite(t, native, "existing/SKILL.md", "existing", 0644)
	before := filesystemSnapshot(t, native)
	plan := oneTargetPlan(t, s, UserTargetID)
	if plan.EffectivePresetID != "preset" || len(plan.Skills.DesiredIDs) != 0 || len(plan.Skills.Changes) != 0 {
		t.Fatalf("plan = %+v", plan)
	}

	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{plan})[0]
	if result.Status != TargetApplyUnchanged || result.Archive != "" {
		t.Fatalf("apply = %+v", result)
	}
	if after := filesystemSnapshot(t, native); !reflect.DeepEqual(before, after) {
		t.Fatalf("unmanaged apply changed native Skills\nbefore: %v\nafter: %v", before, after)
	}
}

// Break: rollback reuses the old archive as its only recovery copy or loses original state.
func TestRollbackCreatesSafetyArchiveAndRestoresManifest(t *testing.T) {
	s, target, _ := applyFixture(t)
	before := filesystemSnapshot(t, target.Path)
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", r)
	}
	current := filesystemSnapshot(t, target.Path)
	rb := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: r.ApplyID})
	if rb.Status != TargetApplyRolledBack || rb.ApplyID == r.ApplyID || !rb.RolledBack {
		t.Fatalf("rollback = %+v", rb)
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatal("rollback did not restore exact original tree")
	}
	safety, err := readArchive(s.store.paths, rb.ApplyID, target.ID)
	if err != nil || len(safety.Entries) != 3 {
		t.Fatalf("safety = %+v, %v", safety, err)
	}
	for _, e := range safety.Entries {
		if e.Provider == "git" {
			b, err := os.ReadFile(filepath.Join(s.store.paths.Resources, filepath.FromSlash(e.StoredPath)))
			if err != nil || string(b) != "published git" {
				t.Fatalf("safety bytes = %q, %v; current = %v", b, err, current)
			}
		}
	}
	h, err := s.TargetHistory(context.Background(), target.ID)
	if err != nil || len(h) != 2 || h[1].Status != TargetApplyRolledBack {
		t.Fatalf("history = %+v, %v", h, err)
	}
}

// Break: failed adapters that wrote before returning aren't included in compensation.
func TestApplyTargetRestoresPartialAdapterFailure(t *testing.T) {
	s, target, _ := applyFixture(t)
	s.adapterByName["codex"].(*transactionAdapter).fail = true
	before := filesystemSnapshot(t, target.Path)
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplyFailed || !r.RolledBack || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("result = %+v", r)
	}
}

// Break: missing roots/parents survive compensation.
func TestApplyTargetRestoresAbsentRootsAndParents(t *testing.T) {
	s, target, _ := applyFixture(t)
	for _, dir := range []string{".codex", ".agents"} {
		if err := os.RemoveAll(filepath.Join(target.Path, dir)); err != nil {
			t.Fatal(err)
		}
	}
	before := filesystemSnapshot(t, target.Path)
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "skills" {
			return errors.New("fail")
		}
		return nil
	}}
	r := x.apply(context.Background(), oneTargetPlan(t, s, target.ID))
	if r.Status != TargetApplyFailed || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("result = %+v; tree = %v", r, filesystemSnapshot(t, target.Path))
	}
}

// Break: native system writes are possible before the privileged writer exists.
func TestApplyTargetSystemAuthorizationRequired(t *testing.T) {
	s, doc := targetTestService(t)
	doc, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Presets = []Preset{{ID: "empty", Name: "Empty", SkillIDs: []string{}}}
		cfg.Targets[1].PresetID = "empty"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	plan := oneTargetPlan(t, s, SystemTargetID)
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{plan})[0]
	if r.Status != TargetApplyBlocked || len(r.Issues) == 0 || r.Issues[0].Code != "authorization_required" {
		t.Fatalf("result = %+v", r)
	}
	r = s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: SystemTargetID, ApplyID: "apply_prior"})
	if r.Status != TargetApplyBlocked || r.Issues[0].Code != "authorization_required" {
		t.Fatalf("rollback = %+v", r)
	}
	if _, err := os.Lstat(doc.Config.Targets[1].Path); !os.IsNotExist(err) {
		t.Fatalf("system write = %v", err)
	}
}

// Break: transport round trips invalidate legitimate plans or silently change their content.
func TestApplyTargetAcceptsJSONRoundTrip(t *testing.T) {
	s, target, _ := applyFixture(t)
	b, err := json.Marshal(oneTargetPlan(t, s, target.ID))
	if err != nil {
		t.Fatal(err)
	}
	var p TargetPlan
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{p})[0]
	if r.Status != TargetApplySuccess {
		t.Fatalf("result = %+v", r)
	}
}

// Break: history or archives are dropped due to age, load, or unrelated state updates.
func TestApplyHistoryPersistsLongTerm(t *testing.T) {
	s, target, _ := applyFixture(t)
	s.now = func() time.Time { return time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC) }
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplySuccess {
		t.Fatalf("result = %+v", r)
	}
	if err := s.state.Update(context.Background(), func(state *StateDocument) error {
		state.RuleScans = append(state.RuleScans, RuleScanState{RuleID: "later"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	other := NewService(s.store.paths.Config)
	h, err := other.TargetHistory(context.Background(), target.ID)
	if err != nil || len(h) != 1 || h[0].ApplyID != r.ApplyID || !strings.HasPrefix(h[0].CreatedAt, "2000-") {
		t.Fatalf("history = %+v, %v", h, err)
	}
	if _, err := readArchive(s.store.paths, r.ApplyID, target.ID); err != nil {
		t.Fatal(err)
	}
}

// Break: publishing Skills silently overwrites edits made after the archive.
func TestApplyTargetRejectsSkillChangesDuringProviderPublication(t *testing.T) {
	s, target, _ := applyFixture(t)
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "codex" {
			artifactWrite(t, target.Path, ".agents/skills/native/new", "concurrent edit", 0644)
		}
		return nil
	}}
	r := x.apply(context.Background(), oneTargetPlan(t, s, target.ID))
	if r.Status != TargetApplyStale {
		t.Fatalf("result = %+v", r)
	}
	b, err := os.ReadFile(filepath.Join(target.Path, ".agents/skills/native/new"))
	if err != nil || string(b) != "concurrent edit" {
		t.Fatalf("external edit = %q, %v", b, err)
	}
	for _, p := range []string{".git/config", ".codex/config.toml"} {
		b, err := os.ReadFile(filepath.Join(target.Path, p))
		if err != nil || !strings.HasPrefix(string(b), "original ") {
			t.Fatalf("provider not compensated: %q, %v", b, err)
		}
	}
}

// Break: a late provider or restore failure leaves the current provider outside compensation.
func TestRollbackRestoresSafetyArchiveOnEveryStageFailure(t *testing.T) {
	for _, stage := range []string{"archive", "git", "codex", "skills"} {
		t.Run(stage, func(t *testing.T) {
			s, target, _ := applyFixture(t)
			applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
			before := filesystemSnapshot(t, target.Path)
			x := targetExecutor{s: s, afterStage: func(s string) error {
				if s == stage {
					return errors.New("injected")
				}
				return nil
			}}
			r := x.rollback(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
			if r.Status != TargetApplyFailed || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
				t.Fatalf("result = %+v", r)
			}
		})
	}
}

// Break: cancellation disables compensation or discards transaction history.
func TestApplyTargetCancellationCompensatesAndRecords(t *testing.T) {
	for _, cancelAt := range []string{"git", "codex", "skills"} {
		t.Run(cancelAt, func(t *testing.T) {
			s, target, _ := applyFixture(t)
			before := filesystemSnapshot(t, target.Path)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			x := targetExecutor{s: s, afterStage: func(stage string) error {
				if stage == cancelAt {
					cancel()
				}
				return nil
			}}
			r := x.apply(ctx, oneTargetPlan(t, s, target.ID))
			if r.Status != TargetApplyFailed || !r.RolledBack || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
				t.Fatalf("result = %+v", r)
			}
			h, err := s.TargetHistory(context.Background(), target.ID)
			if err != nil || len(h) != 1 {
				t.Fatalf("history = %+v, %v", h, err)
			}
		})
	}
}

// Break: two transactions on one target can publish concurrently.
func TestApplyTargetHonorsHeldTargetLock(t *testing.T) {
	s, target, _ := applyFixture(t)
	plan := oneTargetPlan(t, s, target.ID)
	unlock, err := AcquireFileLock(context.Background(), AdapterFileLockPath("managed-target", target.ID))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	before := filesystemSnapshot(t, target.Path)
	r := s.ApplyTargetPlans(ctx, []TargetPlan{plan})[0]
	if r.Status != TargetApplyFailed || len(r.Issues) == 0 || r.Issues[0].Code != ErrLockTimeout || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("result = %+v", r)
	}
}

// Break: history write failures leave committed native state or duplicate a result.
func TestApplyTargetHistoryFailureCompensates(t *testing.T) {
	s, target, _ := applyFixture(t)
	before := filesystemSnapshot(t, target.Path)
	writes := 0
	s.state.writeFile = func(path string, b []byte, mode os.FileMode) error {
		writes++
		if err := atomicWriteFile(path, b, mode); err != nil {
			return err
		}
		if writes == 1 {
			return errors.New("injected post-rename history failure")
		}
		return nil
	}
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplyFailed || !r.RolledBack || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("result = %+v", r)
	}
	h, err := s.TargetHistory(context.Background(), target.ID)
	if err != nil || len(h) != 1 || h[0].Status != TargetApplyFailed {
		t.Fatalf("history = %+v, %v", h, err)
	}
}

// Break: rollback races an adapter writer that already holds its native target lock.
func TestRollbackHonorsAdapterLock(t *testing.T) {
	s, target, _ := applyFixture(t)
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	native, err := s.adapterByName["git"].Identify(context.Background(), target.Path)
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := AcquireFileLock(context.Background(), AdapterFileLockPath("git", native.ID))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	before := filesystemSnapshot(t, target.Path)
	rb := s.RollbackTarget(ctx, RollbackTargetRequest{TargetID: target.ID, ApplyID: r.ApplyID})
	if rb.Status != TargetApplyFailed || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("result = %+v", rb)
	}
}

// Break: linked worktrees or user/directory aliases can run overlapping transactions.
func TestApplyTargetHonorsSharedNativeTransactionLock(t *testing.T) {
	s, target, _ := applyFixture(t)
	plan := oneTargetPlan(t, s, target.ID)
	unlock, err := AcquireFileLock(context.Background(), AdapterFileLockPath("git", plan.SettingPlans[0].Target.ID))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	before := filesystemSnapshot(t, target.Path)
	r := s.ApplyTargetPlans(ctx, []TargetPlan{plan})[0]
	if r.Status != TargetApplyFailed || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("result = %+v", r)
	}
}

// Break: unbound targets are treated as an empty strict Skill selection, or
// unchanged transactions create archives despite having no changing providers.
func TestApplyTargetUnchangedDoesNotArchiveOrWrite(t *testing.T) {
	s, target, _ := applyFixture(t)
	doc, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: target.ID, PresetID: stringPointer("")})
	if err != nil {
		t.Fatal(err)
	}
	before := filesystemSnapshot(t, target.Path)
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplyUnchanged || r.Archive != "" || r.Issues == nil || r.ProviderResults == nil || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("result = %+v", r)
	}
	if _, err := os.Stat(s.store.paths.Archives); !os.IsNotExist(err) {
		t.Fatalf("unexpected archive: %v", err)
	}
}

// Break: an unusable archive store is discovered only after native publication.
func TestApplyTargetArchiveFailurePreventsPublication(t *testing.T) {
	s, target, _ := applyFixture(t)
	outside := targetTestDirectory(t)
	if err := os.Symlink(outside, s.store.paths.Archives); err != nil {
		t.Fatal(err)
	}
	before := filesystemSnapshot(t, target.Path)
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplyFailed || len(r.ProviderResults) != 0 || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("result = %+v", r)
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("archive escaped: %v, %v", entries, err)
	}
}

// Break: compensation tries to identify a provider whose partial write made its
// native state unreadable, instead of restoring the trusted archived destination.
func TestApplyTargetCompensatesWithoutReidentifyingPartialPublication(t *testing.T) {
	s, target, _ := applyFixture(t)
	s.adapterByName["git"].(*transactionAdapter).failIdentityAfterApply = true
	before := filesystemSnapshot(t, target.Path)
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "git" {
			return errors.New("injected")
		}
		return nil
	}}
	r := x.apply(context.Background(), oneTargetPlan(t, s, target.ID))
	if r.Status != TargetApplyFailed || !r.RolledBack || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("result = %+v", r)
	}
}

// Break: a provider's stale result causes compensation to overwrite the outside
// edit that made that provider stale, even though it never published anything.
func TestApplyTargetPreservesExternalEditFromStaleProvider(t *testing.T) {
	s, target, _ := applyFixture(t)
	s.adapterByName["codex"].(*transactionAdapter).returnStale = true
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "git" {
			artifactWrite(t, target.Path, ".codex/config.toml", "external edit", 0644)
		}
		return nil
	}}
	r := x.apply(context.Background(), oneTargetPlan(t, s, target.ID))
	if r.Status != TargetApplyStale || !r.RolledBack {
		t.Fatalf("result = %+v", r)
	}
	b, err := os.ReadFile(filepath.Join(target.Path, ".codex/config.toml"))
	if err != nil || string(b) != "external edit" {
		t.Fatalf("external edit lost: %q, %v", b, err)
	}
	b, err = os.ReadFile(filepath.Join(target.Path, ".git/config"))
	if err != nil || string(b) != "original git\n" {
		t.Fatalf("Git not compensated: %q, %v", b, err)
	}
}

// Break: Skill staging leaves a long unchecked interval before the final swap.
func TestApplyTargetRechecksSkillsAfterStaging(t *testing.T) {
	s, target, _ := applyFixture(t)
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "skills_staged" {
			artifactWrite(t, target.Path, ".agents/skills/native/new", "staged edit", 0644)
		}
		return nil
	}}
	r := x.apply(context.Background(), oneTargetPlan(t, s, target.ID))
	if r.Status != TargetApplyStale || !r.RolledBack {
		t.Fatalf("result = %+v", r)
	}
	b, err := os.ReadFile(filepath.Join(target.Path, ".agents/skills/native/new"))
	if err != nil || string(b) != "staged edit" {
		t.Fatalf("external edit lost: %q, %v", b, err)
	}
	entries, err := os.ReadDir(filepath.Join(target.Path, ".agents"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "skills" {
		t.Fatalf("staging leak: %v, %v", entries, err)
	}
}
