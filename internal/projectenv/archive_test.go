package projectenv

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// Break: a failure while preparing the swap is reported as native publication.
func TestSwapTransactionEntryPublicationBoundary(t *testing.T) {
	for _, prepared := range []bool{false, true} {
		t.Run(fmt.Sprint(prepared), func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "stage"), []byte("staged"), 0600); err != nil {
				t.Fatal(err)
			}
			parent, err := openSkillAbsoluteDir(root)
			if err != nil {
				t.Fatal(err)
			}
			defer parent.Close()
			name := strings.Repeat("x", 300) // Invalid component: fails before any rename.
			if prepared {
				name = "native"
			}
			started := false
			err = swapTransactionEntry(parent, "stage", name, func() { started = true })
			if started != prepared || (err == nil) != prepared {
				t.Fatalf("started = %v, error = %v, prepared = %v", started, err, prepared)
			}
			if prepared {
				b, err := os.ReadFile(filepath.Join(root, "native"))
				if err != nil || string(b) != "staged" {
					t.Fatalf("native = %q, %v", b, err)
				}
			}
		})
	}
}

// Break: trusting archive traversal, absolute stored paths, or arbitrary native destinations.
func TestRollbackRejectsUnsafeManifestPaths(t *testing.T) {
	for _, mutation := range []string{"absolute", "escape", "other-archive", "native", "provider", "duplicate", "target"} {
		t.Run(mutation, func(t *testing.T) {
			s, target, _ := applyFixture(t)
			r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
			if r.Status != TargetApplySuccess {
				t.Fatalf("apply = %+v", r)
			}
			m, err := readArchive(s.store.paths, r.ApplyID, target.ID)
			if err != nil {
				t.Fatal(err)
			}
			switch mutation {
			case "absolute":
				m.Entries[0].StoredPath = "/tmp/outside"
			case "escape":
				m.Entries[0].StoredPath = "../outside"
			case "other-archive":
				m.Entries[0].StoredPath = "archives/apply_other/target_other/entries/0"
			case "native":
				m.Entries[0].NativePath = filepath.Join(t.TempDir(), "outside")
			case "provider":
				m.Entries[0].Provider = "other"
			case "duplicate":
				m.Entries = append(m.Entries, m.Entries[0])
			case "target":
				m.Target.Path = t.TempDir()
			}
			b, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(s.store.paths.Archives, r.ApplyID, target.ID, "manifest.json"), b, 0600); err != nil {
				t.Fatal(err)
			}
			before := filesystemSnapshot(t, target.Path)
			rb := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: r.ApplyID})
			if rb.Status != TargetApplyBlocked && rb.Status != TargetApplyFailed {
				t.Fatalf("rollback = %+v", rb)
			}
			if !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
				t.Fatal("unsafe manifest modified native paths")
			}
		})
	}
}

// Break: archives are not durable before native publication or are world readable.
func TestArchiveManifestIsCompleteBeforePublication(t *testing.T) {
	s, target, _ := applyFixture(t)
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage != "archive" {
			return nil
		}
		applies, err := os.ReadDir(s.store.paths.Archives)
		if err != nil || len(applies) != 1 {
			t.Fatalf("archives = %v, %v", applies, err)
		}
		m, err := readArchive(s.store.paths, applies[0].Name(), target.ID)
		if err != nil || len(m.Entries) != 3 {
			t.Fatalf("manifest = %+v, %v", m, err)
		}
		for _, e := range m.Entries {
			if e.Existed && (!safeResourceRelativePath(e.StoredPath) || !PathContains(filepath.Join("archives", m.ApplyID, target.ID, "entries"), filepath.FromSlash(e.StoredPath))) {
				t.Fatalf("unsafe path: %+v", e)
			}
		}
		info, err := os.Stat(filepath.Join(s.store.paths.Archives, m.ApplyID, target.ID, "manifest.json"))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("manifest mode = %v, %v", info, err)
		}
		return nil
	}}
	if r := x.apply(context.Background(), oneTargetPlan(t, s, target.ID)); r.Status != TargetApplySuccess {
		t.Fatalf("result = %+v", r)
	}
}

// Break: archive reads follow a replaced stored file or Skill directory link.
func TestRollbackRejectsReplacedArchiveDirectory(t *testing.T) {
	s, target, _ := applyFixture(t)
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	m, err := readArchive(s.store.paths, r.ApplyID, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	for _, entry := range m.Entries {
		if entry.Provider == "skills" {
			stored = filepath.Join(s.store.paths.Resources, filepath.FromSlash(entry.StoredPath))
		}
	}
	if err := os.RemoveAll(stored); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), stored); err != nil {
		t.Fatal(err)
	}
	before := filesystemSnapshot(t, target.Path)
	rb := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: r.ApplyID})
	if rb.Status != TargetApplyFailed && rb.Status != TargetApplyBlocked {
		t.Fatalf("rollback = %+v", rb)
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatal("tampered archive changed native files")
	}
}

// Break: a forged ancestor entry can swap or chmod an entire user home directory.
func TestRollbackRejectsArchiveAncestorReplacement(t *testing.T) {
	s, doc := targetTestService(t)
	_, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Presets = []Preset{{ID: "empty", Name: "Empty", SkillIDs: []string{}}}
		cfg.Targets[0].PresetID = "empty"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Force a root change while the existing home directory must be preserved.
	artifactWrite(t, s.store.targetPaths.UserSkills, "old/file", "old", 0644)
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, UserTargetID)})[0]
	if r.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", r)
	}
	m, err := readArchive(s.store.paths, r.ApplyID, UserTargetID)
	if err != nil {
		t.Fatal(err)
	}
	m.Entries[0].NativePath = filepath.Dir(filepath.Dir(s.store.targetPaths.UserSkills))
	b, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(s.store.paths.Archives, r.ApplyID, UserTargetID, "manifest.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	before := filesystemSnapshot(t, filepath.Dir(filepath.Dir(s.store.targetPaths.UserSkills)))
	rb := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: UserTargetID, ApplyID: r.ApplyID})
	if rb.Status != TargetApplyBlocked {
		t.Fatalf("rollback = %+v", rb)
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, filepath.Dir(filepath.Dir(s.store.targetPaths.UserSkills)))) {
		t.Fatal("ancestor was replaced")
	}
}

// Break: executable, sticky, setuid, or setgid permission bits disappear in archives.
func TestArchivePreservesSpecialPermissionBits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits")
	}
	s, target, _ := applyFixture(t)
	if err := os.Chmod(filepath.Join(target.Path, ".agents/skills/native/deep/script"), 0751|os.ModeSetuid|os.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(target.Path, ".agents/skills/native"), 0755|os.ModeSticky); err != nil {
		t.Fatal(err)
	}
	before := filesystemSnapshot(t, target.Path)
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "skills" {
			return fmt.Errorf("injected")
		}
		return nil
	}}
	r := x.apply(context.Background(), oneTargetPlan(t, s, target.ID))
	if r.Status != TargetApplyFailed || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("result = %+v\nbefore: %v\nafter: %v", r, before, filesystemSnapshot(t, target.Path))
	}
}

// Break: deleting a transient copy of a read-only native directory leaks backups
// or turns an otherwise safe publication into a partially compensated failure.
func TestApplySkillsArchivesReadOnlyDirectories(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix directory permissions")
	}
	s, target, _ := applyFixture(t)
	t.Cleanup(func() {
		for _, root := range []string{s.store.paths.Resources, target.Path} {
			_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
				if err == nil && entry.IsDir() {
					_ = os.Chmod(path, 0700)
				}
				return nil
			})
		}
	})
	if err := os.Chmod(filepath.Join(target.Path, ".agents/skills/native"), 0555); err != nil {
		t.Fatal(err)
	}
	before := filesystemSnapshot(t, target.Path)
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", r)
	}
	rb := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: r.ApplyID})
	if rb.Status != TargetApplyRolledBack || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("rollback = %+v", rb)
	}
}
