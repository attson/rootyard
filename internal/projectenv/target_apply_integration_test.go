package projectenv_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"rootyard/internal/projectenv"
	"rootyard/internal/projectenv/codexadapter"
	"rootyard/internal/projectenv/gitadapter"
)

// Real Git and Codex adapters must accept the exact transported plan and restore
// original bytes and absent parent directories through the transaction layer.
func TestApplyTargetWithRealAdaptersAndRollback(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "absent-global"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_CONFIG", "GIT_CONFIG_COUNT"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	repo := filepath.Join(root, "repo")
	if err := os.Mkdir(repo, 0755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, b)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "--quiet")
	git("config", "user.email", "before@example.test")
	gitPath := filepath.Join(repo, ".git", "config")
	before, err := os.ReadFile(gitPath)
	if err != nil {
		t.Fatal(err)
	}
	s := projectenv.NewService(filepath.Join(root, "data", "config.json"), gitadapter.New(), codexadapter.New())
	ctx := context.Background()
	doc, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.AddTarget(ctx, projectenv.AddTargetRequest{Revision: doc.Revision, Path: repo})
	if err != nil {
		t.Fatal(err)
	}
	id := doc.Config.Targets[2].ID
	name := "Transaction"
	doc, err = s.SavePreset(ctx, projectenv.SavePresetRequest{Revision: doc.Revision, Name: &name, Git: projectenv.FieldMap{"user.email": {Mode: projectenv.ModeSet, Value: "after@example.test"}}, Codex: projectenv.FieldMap{"model": {Mode: projectenv.ModeSet, Value: "gpt-test"}}})
	if err != nil {
		t.Fatal(err)
	}
	presetID := doc.Config.Presets[0].ID
	_, err = s.UpdateTarget(ctx, projectenv.UpdateTargetRequest{Revision: doc.Revision, ID: id, PresetID: &presetID})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.PlanTargets(ctx, projectenv.TargetPlanRequest{TargetIDs: []string{id}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(plans)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &plans); err != nil {
		t.Fatal(err)
	}
	result := s.ApplyTargetPlans(ctx, plans)[0]
	if result.Status != projectenv.TargetApplySuccess {
		t.Fatalf("apply = %+v", result)
	}
	if got := git("config", "--local", "user.email"); got != "after@example.test" {
		t.Fatalf("email = %q", got)
	}
	codex, err := os.ReadFile(filepath.Join(repo, ".codex", "config.toml"))
	if err != nil || !strings.Contains(string(codex), `model = "gpt-test"`) {
		t.Fatalf("Codex = %q, %v", codex, err)
	}
	rollback := s.RollbackTarget(ctx, projectenv.RollbackTargetRequest{TargetID: id, ApplyID: result.ApplyID})
	if rollback.Status != projectenv.TargetApplyRolledBack {
		t.Fatalf("rollback = %+v", rollback)
	}
	after, err := os.ReadFile(gitPath)
	if err != nil || string(after) != string(before) {
		t.Fatalf("Git original bytes not restored: %q, %v", after, err)
	}
	if _, err := os.Lstat(filepath.Join(repo, ".codex")); !os.IsNotExist(err) {
		t.Fatalf("created .codex parent remains: %v", err)
	}
	if _, err := os.Lstat(gitPath + ".lock"); !os.IsNotExist(err) {
		t.Fatalf("native Git lock leaked: %v", err)
	}
}

// Break: semantic Codex inspection prevents rollback from repairing malformed
// native TOML, or prevents restoring malformed bytes from the safety archive.
func TestRollbackRecoversMalformedCodexWithRealAdapters(t *testing.T) {
	for _, failAfterCodex := range []bool{false, true} {
		t.Run(map[bool]string{false: "restore_prior", true: "restore_malformed_safety"}[failAfterCodex], func(t *testing.T) {
			s, plan, repo := interleavingTarget(t, gitadapter.New())
			codexPath := filepath.Join(repo, ".codex", "config.toml")
			if err := os.Mkdir(filepath.Dir(codexPath), 0700); err != nil {
				t.Fatal(err)
			}
			const original = "model = \"before-model\"\n"
			if err := os.WriteFile(codexPath, []byte(original), 0640); err != nil {
				t.Fatal(err)
			}
			skills := filepath.Join(repo, ".agents", "skills")
			if err := os.MkdirAll(skills, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(skills, "original"), []byte("original skill"), 0644); err != nil {
				t.Fatal(err)
			}
			plans, err := s.PlanTargets(context.Background(), projectenv.TargetPlanRequest{TargetIDs: []string{plan.Target.ID}})
			if err != nil {
				t.Fatal(err)
			}
			applied := s.ApplyTargetPlans(context.Background(), plans)[0]
			if applied.Status != projectenv.TargetApplySuccess {
				t.Fatalf("apply = %+v", applied)
			}
			const malformed = "model = [broken\n"
			if err := os.WriteFile(codexPath, []byte(malformed), 0640); err != nil {
				t.Fatal(err)
			}
			gitSafety, err := os.ReadFile(filepath.Join(repo, ".git", "config"))
			if err != nil {
				t.Fatal(err)
			}
			if failAfterCodex {
				paths := projectenv.PathsForConfig(filepath.Join(filepath.Dir(repo), "data", "config.json"))
				b, err := os.ReadFile(filepath.Join(paths.Resources, filepath.FromSlash(applied.Archive)))
				if err != nil {
					t.Fatal(err)
				}
				var manifest projectenv.ArchiveManifest
				if err := json.Unmarshal(b, &manifest); err != nil {
					t.Fatal(err)
				}
				for _, entry := range manifest.Entries {
					if entry.Provider == "skills" && entry.StoredPath != "" {
						if err := os.RemoveAll(filepath.Join(paths.Resources, filepath.FromSlash(entry.StoredPath))); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			r := s.RollbackTarget(context.Background(), projectenv.RollbackTargetRequest{TargetID: plan.Target.ID, ApplyID: applied.ApplyID})
			want, status := original, projectenv.TargetApplyRolledBack
			if failAfterCodex {
				want, status = malformed, projectenv.TargetApplyFailed
			}
			b, err := os.ReadFile(codexPath)
			if r.Status != status || !r.RolledBack || err != nil || string(b) != want {
				t.Fatalf("rollback = %+v; Codex = %q, %v; want %q", r, b, err, want)
			}
			if failAfterCodex {
				gitAfter, err := os.ReadFile(filepath.Join(repo, ".git", "config"))
				if err != nil || string(gitAfter) != string(gitSafety) {
					t.Fatalf("Git safety state not restored: %q, %v", gitAfter, err)
				}
			}
			paths := projectenv.PathsForConfig(filepath.Join(filepath.Dir(repo), "data", "config.json"))
			b, err = os.ReadFile(filepath.Join(paths.Resources, filepath.FromSlash(r.Archive)))
			if err != nil {
				t.Fatal(err)
			}
			var safety projectenv.ArchiveManifest
			if err := json.Unmarshal(b, &safety); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, entry := range safety.Entries {
				if entry.Provider == "codex" && entry.NativePath == codexPath {
					b, err := os.ReadFile(filepath.Join(paths.Resources, filepath.FromSlash(entry.StoredPath)))
					if err != nil || string(b) != malformed {
						t.Fatalf("malformed safety archive = %q, %v", b, err)
					}
					found = true
				}
			}
			if !found {
				t.Fatal("malformed current Codex state missing from safety archive")
			}
		})
	}
}
