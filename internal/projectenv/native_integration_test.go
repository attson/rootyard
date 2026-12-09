package projectenv_test

import (
	"context"
	"os"
	"path/filepath"
	"rootyard/internal/projectenv"
	"rootyard/internal/projectenv/codexadapter"
	"rootyard/internal/projectenv/gitadapter"
	"testing"
)

// Break: orchestration works with test codecs but fails with the real Git/TOML providers.
func TestNativeUserRealProvidersRoundTrip(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	t.Setenv("CODEX_HOME", filepath.Join(root, ".codex"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, ".config"))
	gitPath := filepath.Join(root, ".gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", gitPath)
	codexPath := filepath.Join(root, ".codex", "config.toml")
	originalGit := []byte("# original\n[core]\n editor = vim\n[user]\n name = Before\n")
	originalCodex := []byte("# original\nmodel = \"before\"\n[projects.\"/fixture\"]\ntrust_level = \"trusted\"\n")
	if err := os.WriteFile(gitPath, originalGit, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(codexPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(codexPath, originalCodex, 0600); err != nil {
		t.Fatal(err)
	}
	s := projectenv.NewService(filepath.Join(root, "rootyard", "config.json"), gitadapter.New(), codexadapter.New())
	ctx := context.Background()
	doc, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.UpdateTarget(ctx, projectenv.UpdateTargetRequest{Revision: doc.Revision, ID: projectenv.UserTargetID, Git: projectenv.FieldMap{"user.name": {Mode: projectenv.ModeSet, Value: "After"}}, Codex: projectenv.FieldMap{"model": {Mode: projectenv.ModeSet, Value: "after"}}})
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.PlanTargets(ctx, projectenv.TargetPlanRequest{TargetIDs: []string{projectenv.UserTargetID}})
	if err != nil || len(plans) != 1 || len(plans[0].SettingPlans) != 2 || len(plans[0].Blockers) > 0 {
		t.Fatalf("preview: %+v %v", plans, err)
	}
	for path, want := range map[string][]byte{gitPath: originalGit, codexPath: originalCodex} {
		got, _ := os.ReadFile(path)
		if string(got) != string(want) {
			t.Fatal("preview changed native file")
		}
	}
	result := s.ApplyTargetPlans(ctx, plans)[0]
	if result.Status != projectenv.TargetApplySuccess {
		t.Fatalf("apply: %+v", result)
	}
	current, err := s.InspectTargets(ctx, projectenv.TargetInspectionRequest{TargetIDs: []string{projectenv.UserTargetID}})
	if err != nil || len(current[0].Settings) != 2 {
		t.Fatalf("inspection: %+v %v", current, err)
	}
	for _, snapshot := range current[0].Settings {
		key, want := "user.name", "After"
		if snapshot.Target.Adapter == "codex" {
			key, want = "model", "after"
		}
		if snapshot.Values[key][0].Value != want {
			t.Fatalf("native value: %+v", snapshot)
		}
	}
	rolled := s.RollbackTarget(ctx, projectenv.RollbackTargetRequest{TargetID: projectenv.UserTargetID, ApplyID: result.ApplyID})
	if rolled.Status != projectenv.TargetApplyRolledBack {
		t.Fatalf("rollback: %+v", rolled)
	}
	for path, want := range map[string][]byte{gitPath: originalGit, codexPath: originalCodex} {
		got, _ := os.ReadFile(path)
		if string(got) != string(want) {
			t.Fatalf("rollback changed original: %s", path)
		}
	}
}
