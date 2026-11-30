package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestExactSkillPreviewRejectsArtifactMutation(t *testing.T) {
	for _, kind := range []string{"bytes", "executable", "added", "removed"} {
		for _, when := range []string{"after-preview", "during-publication"} {
			t.Run(kind+"_"+when, func(t *testing.T) {
				if kind == "executable" && runtime.GOOS == "windows" {
					t.Skip("Windows has no Unix executable permission bits")
				}
				s, target, resource := applyFixture(t)
				plan := oneTargetPlan(t, s, target.ID)
				root := filepath.Join(s.store.paths.Skills, resource.ID)
				mutate := func() {
					var err error
					switch kind {
					case "bytes":
						err = os.WriteFile(filepath.Join(root, "SKILL.md"), []byte("---\nname: changed\n---\nchanged instructions\n"), 0644)
					case "executable":
						err = os.Chmod(filepath.Join(root, "SKILL.md"), 0755)
					case "added":
						err = os.WriteFile(filepath.Join(root, "extra.txt"), []byte("unapproved"), 0644)
					case "removed":
						err = os.Remove(filepath.Join(root, "SKILL.md"))
					}
					if err != nil {
						t.Fatal(err)
					}
				}
				x := targetExecutor{s: s}
				if when == "after-preview" {
					mutate()
					fresh := oneTargetPlan(t, s, target.ID)
					if fresh.Fingerprint == plan.Fingerprint || len(fresh.Blockers) == 0 {
						t.Errorf("changed canonical artifact left preview valid: %+v", fresh.Skills)
					}
				} else {
					x.afterStage = func(stage string) error {
						if stage == "codex" {
							mutate()
						}
						return nil
					}
				}
				r := x.apply(context.Background(), plan)
				if r.Status == TargetApplySuccess || r.Status == TargetApplyUnchanged {
					t.Fatalf("changed exact-version artifact published: %+v", r)
				}
				if _, err := os.Lstat(filepath.Join(plan.Skills.NativePath, skillLinkName(resource.Name))); err == nil {
					t.Fatal("mutated artifact became a native Skill")
				}
			})
		}
	}
}
