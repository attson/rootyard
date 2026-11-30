package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestApplyTargetStagingCancellationPreservesConcurrentSkills(t *testing.T) {
	s, target, _ := applyFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "skills_staged" {
			artifactWrite(t, target.Path, ".agents/skills/native/concurrent", "outside edit", 0644)
			cancel()
		}
		return nil
	}}
	r := x.apply(ctx, oneTargetPlan(t, s, target.ID))
	if r.Status != TargetApplyFailed {
		t.Fatalf("result = %+v", r)
	}
	b, err := os.ReadFile(filepath.Join(target.Path, ".agents/skills/native/concurrent"))
	if err != nil || string(b) != "outside edit" {
		t.Fatalf("staging cancellation lost outside edit: %q, %v", b, err)
	}
	entries, err := os.ReadDir(filepath.Join(target.Path, ".agents"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "skills" {
		t.Fatalf("staging leak = %v, %v", entries, err)
	}
}

type notStartedLockFailureAdapter struct {
	*transactionAdapter
	commit func()
}

func (a *notStartedLockFailureAdapter) Apply(context.Context, ChangePlan) ApplyResult {
	a.commit() // A competing writer commits before the lock failure is returned.
	return ApplyResult{Status: ApplyFailed, Issues: []Issue{{Code: ErrLockTimeout, Message: "provider lock acquisition failed", Blocking: true}}}
}

func TestApplyTargetDoesNotCompensateProviderLockFailure(t *testing.T) {
	s, target, _ := applyFixture(t)
	s.adapterByName["codex"] = &notStartedLockFailureAdapter{transactionAdapter: s.adapterByName["codex"].(*transactionAdapter), commit: func() { artifactWrite(t, target.Path, ".codex/config.toml", "competing writer", 0644) }}
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplyFailed {
		t.Fatalf("result = %+v", r)
	}
	b, err := os.ReadFile(filepath.Join(target.Path, ".codex/config.toml"))
	if err != nil || string(b) != "competing writer" {
		t.Fatalf("competing commit overwritten: %q, %v", b, err)
	}
	b, err = os.ReadFile(filepath.Join(target.Path, ".git/config"))
	if err != nil || string(b) != "original git\n" {
		t.Fatalf("Git not compensated: %q, %v", b, err)
	}
}

func TestApplyTargetCompensationPreservesExternalCodexAfterPublication(t *testing.T) {
	s, target, _ := applyFixture(t)
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "codex" {
			artifactWrite(t, target.Path, ".codex/config.toml", "external post-publication edit", 0644)
			return errors.New("injected later failure")
		}
		return nil
	}}
	r := x.apply(context.Background(), oneTargetPlan(t, s, target.ID))
	if r.Status != TargetApplyFailed || r.RolledBack {
		t.Fatalf("result = %+v", r)
	}
	b, err := os.ReadFile(filepath.Join(target.Path, ".codex/config.toml"))
	if err != nil || string(b) != "external post-publication edit" {
		t.Fatalf("outside edit overwritten: %q, %v", b, err)
	}
	found := false
	for _, issue := range r.Issues {
		if strings.Contains(issue.Message, "restore codex") {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing compensation conflict: %+v", r)
	}
}

// Break: a restore that fails before its swap is treated as published and
// compensation overwrites an outside edit that the rollback never replaced.
func TestRollbackStagingFailurePreservesConcurrentSkills(t *testing.T) {
	s, target, _ := applyFixture(t)
	applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if applied.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", applied)
	}
	manifest, err := readArchive(s.store.paths, applied.ApplyID, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "archive" {
			for _, entry := range manifest.Entries {
				if entry.Provider == "skills" && entry.StoredPath != "" {
					if err := os.RemoveAll(filepath.Join(s.store.paths.Resources, filepath.FromSlash(entry.StoredPath))); err != nil {
						t.Fatal(err)
					}
				}
			}
			artifactWrite(t, target.Path, ".agents/skills/concurrent", "outside edit", 0644)
		}
		return nil
	}}
	r := x.rollback(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
	if r.Status != TargetApplyFailed || !r.RolledBack {
		t.Fatalf("rollback = %+v", r)
	}
	b, err := os.ReadFile(filepath.Join(target.Path, ".agents/skills/concurrent"))
	if err != nil || string(b) != "outside edit" {
		t.Fatalf("unpublished restore lost outside edit: %q, %v", b, err)
	}
	for _, provider := range r.ProviderResults {
		if provider.Target.Adapter == "skills" && provider.PublicationStarted {
			t.Fatalf("failed staging reported publication: %+v", provider)
		}
	}
}

// Break: native locks are released before durable history is written, allowing
// an ordinary writer to commit before a history failure requires compensation.
func TestApplyTargetHoldsAdapterLocksThroughHistory(t *testing.T) {
	s, target, _ := applyFixture(t)
	checked := false
	s.state.writeFile = func(path string, b []byte, mode os.FileMode) error {
		for _, provider := range []string{"git", "codex"} {
			native, err := s.adapterByName[provider].Identify(context.Background(), target.Path)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
			unlock, err := AcquireFileLock(ctx, AdapterFileLockPath(provider, native.ID))
			cancel()
			if err == nil {
				_ = unlock()
				t.Errorf("%s adapter lock released before history commit", provider)
			}
		}
		file, err := os.OpenFile(filepath.Join(target.Path, ".git/config.lock"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			_ = file.Close()
			_ = os.Remove(file.Name())
			t.Error("Git sentinel released before history commit")
		} else if !os.IsExist(err) {
			t.Fatal(err)
		}
		checked = true
		return atomicWriteFile(path, b, mode)
	}
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplySuccess || !checked {
		t.Fatalf("result = %+v, checked history = %v", r, checked)
	}
}

// Break: archives predating provider fingerprint metadata cannot compensate a
// failed rollback after Codex has been restored to the chosen archive state.
func TestRollbackLegacyArchiveCompensatesAfterCodexRestore(t *testing.T) {
	for _, existed := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "present"}[existed], func(t *testing.T) {
			s, target, _ := applyFixture(t)
			if !existed {
				if err := os.RemoveAll(filepath.Join(target.Path, ".codex")); err != nil {
					t.Fatal(err)
				}
			}
			applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
			if applied.Status != TargetApplySuccess {
				t.Fatalf("apply = %+v", applied)
			}
			path := filepath.Join(s.store.paths.Resources, filepath.FromSlash(applied.Archive))
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var manifest map[string]json.RawMessage
			if err := json.Unmarshal(b, &manifest); err != nil {
				t.Fatal(err)
			}
			delete(manifest, "providerFingerprints")
			b, err = json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, b, 0600); err != nil {
				t.Fatal(err)
			}
			before := filesystemSnapshot(t, target.Path)
			x := targetExecutor{s: s, afterStage: func(stage string) error {
				if stage == "codex" {
					return errors.New("injected failure after legacy Codex restore")
				}
				return nil
			}}
			r := x.rollback(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
			if r.Status != TargetApplyFailed || !r.RolledBack || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
				t.Fatalf("legacy rollback did not restore safety state: %+v\nbefore: %v\nafter: %v", r, before, filesystemSnapshot(t, target.Path))
			}
		})
	}
}

// Break: byte-identical states with different permissions are mistaken for an
// already-restored safety state, leaving the rollback's published mode behind.
func TestRollbackCompensatesCodexModeWithIdenticalBytes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits")
	}
	s, target, _ := applyFixture(t)
	applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if applied.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", applied)
	}
	path := filepath.Join(target.Path, ".codex/config.toml")
	if err := os.WriteFile(path, []byte("original codex\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	before := filesystemSnapshot(t, target.Path)
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "codex" {
			return errors.New("injected failure after Codex mode restore")
		}
		return nil
	}}
	r := x.rollback(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
	if r.Status != TargetApplyFailed || !r.RolledBack || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("Codex safety mode not restored: %+v\nbefore: %v\nafter: %v", r, before, filesystemSnapshot(t, target.Path))
	}
}
