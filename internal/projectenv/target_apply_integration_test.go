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
