package projectenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Break: rollback trusts its safety copy after an outside writer changes the
// native provider, or compensation overwrites a later outside edit.
func TestRollbackPreservesOutsideEdits(t *testing.T) {
	for _, scenario := range []struct{ provider, stage string }{
		{"codex", "archive"}, {"skills", "archive"},
		{"git", "git"}, {"codex", "codex"}, {"skills", "skills"},
	} {
		t.Run(scenario.provider+"_after_"+scenario.stage, func(t *testing.T) {
			s, target, _ := applyFixture(t)
			applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
			if applied.Status != TargetApplySuccess {
				t.Fatalf("apply = %+v", applied)
			}
			path := filepath.Join(target.Path, "."+scenario.provider, "config")
			if scenario.provider == "codex" {
				path = filepath.Join(target.Path, ".codex", "config.toml")
			}
			if scenario.provider == "skills" {
				path = filepath.Join(target.Path, ".agents", "skills", "outside")
			}
			const outside = "outside edit after rollback safety capture"
			changed := false
			x := targetExecutor{s: s, afterStage: func(stage string) error {
				if stage != scenario.stage {
					return nil
				}
				changed = true
				if err := os.WriteFile(path, []byte(outside), 0644); err != nil {
					return err
				}
				if stage != "archive" {
					return errors.New("failure after outside edit")
				}
				return nil
			}}
			r := x.rollback(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
			if !changed {
				t.Fatal("outside edit injection was not reached")
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != outside {
				t.Fatalf("outside edit lost: status=%s data=%q error=%v", r.Status, data, err)
			}
			if r.Status == TargetApplyRolledBack {
				t.Fatalf("changed native provider reported restored: %+v", r)
			}
		})
	}
}
