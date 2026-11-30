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

type failDirectoryCodex struct {
	*codexadapter.Adapter
	fail bool
}

func (a *failDirectoryCodex) Apply(ctx context.Context, plan projectenv.ChangePlan) projectenv.ApplyResult {
	r := a.Adapter.Apply(ctx, plan)
	if a.fail && r.Status == projectenv.ApplySuccess {
		r.Status = projectenv.ApplyFailed
		r.Issues = append(r.Issues, projectenv.Issue{Code: projectenv.ErrApplyFailed, Message: "injected after Codex publication", Blocking: true})
	}
	return r
}

// A managed ordinary directory owns its local Codex config, including when it
// is nested inside a repository. Legacy repository Identify keeps resolving Git.
func TestDirectoryTargetCodexWithoutGit(t *testing.T) {
	for _, nested := range []bool{false, true} {
		for _, fail := range []bool{false, true} {
			name := map[bool]string{false: "ordinary", true: "nested_in_repository"}[nested] + map[bool]string{false: "/rollback", true: "/compensation"}[fail]
			t.Run(name, func(t *testing.T) {
				ctx := context.Background()
				root, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				t.Setenv("HOME", root)
				t.Setenv("CODEX_HOME", filepath.Join(root, "global-codex"))
				t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "absent-global"))
				t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
				for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_CONFIG", "GIT_CONFIG_COUNT"} {
					t.Setenv(key, "")
					if err := os.Unsetenv(key); err != nil {
						t.Fatal(err)
					}
				}
				if nested {
					cmd := exec.Command("git", "init", "--quiet", root)
					if b, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("git init: %v: %s", err, b)
					}
				}
				dir := filepath.Join(root, "notes")
				config := filepath.Join(dir, ".codex", "config.toml")
				if err := os.MkdirAll(filepath.Dir(config), 0700); err != nil {
					t.Fatal(err)
				}
				before := "# local configuration\nmodel = \"before\"\n"
				if err := os.WriteFile(config, []byte(before), 0640); err != nil {
					t.Fatal(err)
				}
				adapter := &failDirectoryCodex{Adapter: codexadapter.New(), fail: fail}
				s := projectenv.NewService(filepath.Join(root, "data", "config.json"), gitadapter.New(), adapter)
				doc, err := s.GetDocument(ctx)
				if err != nil {
					t.Fatal(err)
				}
				doc, err = s.AddTarget(ctx, projectenv.AddTargetRequest{Revision: doc.Revision, Path: dir})
				if err != nil {
					t.Fatal(err)
				}
				id := doc.Config.Targets[2].ID
				presetName := "Directory"
				doc, err = s.SavePreset(ctx, projectenv.SavePresetRequest{Revision: doc.Revision, Name: &presetName, Codex: projectenv.FieldMap{"model": {Mode: projectenv.ModeSet, Value: "directory-model"}}})
				if err != nil {
					t.Fatal(err)
				}
				preset := doc.Config.Presets[0].ID
				if _, err = s.UpdateTarget(ctx, projectenv.UpdateTargetRequest{Revision: doc.Revision, ID: id, PresetID: &preset}); err != nil {
					t.Fatal(err)
				}
				preview := func() []projectenv.TargetPlan {
					t.Helper()
					plans, err := s.PlanTargets(ctx, projectenv.TargetPlanRequest{TargetIDs: []string{id}})
					if err != nil {
						t.Fatal(err)
					}
					if len(plans) != 1 || len(plans[0].Blockers) != 0 || len(plans[0].SettingPlans) != 1 {
						t.Fatalf("directory preview = %+v", plans)
					}
					setting := plans[0].SettingPlans[0]
					if setting.Adapter != "codex" || setting.Target.WorktreePath != dir || setting.Target.ConfigPath != config {
						t.Fatalf("directory Codex escaped its target: %+v", setting.Target)
					}
					b, err := json.Marshal(plans)
					if err != nil {
						t.Fatal(err)
					}
					if err := json.Unmarshal(b, &plans); err != nil {
						t.Fatal(err)
					}
					return plans
				}
				plans := preview()
				before = "# external edit\nmodel = \"external\"\n"
				if err := os.WriteFile(config, []byte(before), 0640); err != nil {
					t.Fatal(err)
				}
				stale := s.ApplyTargetPlans(ctx, plans)[0]
				if stale.Status != projectenv.TargetApplyStale {
					t.Fatalf("stale apply = %+v", stale)
				}
				if b, err := os.ReadFile(config); err != nil || string(b) != before {
					t.Fatalf("stale apply changed local file: %q, %v", b, err)
				}
				result := s.ApplyTargetPlans(ctx, preview())[0]
				if fail {
					if result.Status != projectenv.TargetApplyFailed || !result.RolledBack {
						t.Fatalf("compensation = %+v", result)
					}
				} else {
					if result.Status != projectenv.TargetApplySuccess {
						t.Fatalf("apply = %+v", result)
					}
					if b, err := os.ReadFile(config); err != nil || !strings.Contains(string(b), `model = "directory-model"`) {
						t.Fatalf("directory config = %q, %v", b, err)
					}
					rollback := s.RollbackTarget(ctx, projectenv.RollbackTargetRequest{TargetID: id, ApplyID: result.ApplyID})
					if rollback.Status != projectenv.TargetApplyRolledBack {
						t.Fatalf("rollback = %+v", rollback)
					}
				}
				if b, err := os.ReadFile(config); err != nil || string(b) != before {
					t.Fatalf("original bytes not restored: %q, %v", b, err)
				}
				if info, err := os.Stat(config); err != nil || info.Mode().Perm() != 0640 {
					t.Fatalf("original mode not restored: %v, %v", info, err)
				}
				if _, err := os.Stat(filepath.Join(root, ".codex")); !os.IsNotExist(err) {
					t.Fatalf("parent Codex path modified: %v", err)
				}
			})
		}
	}
}
