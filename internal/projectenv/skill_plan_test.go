package projectenv

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func skillPlanFixture(t *testing.T) (Paths, ManagedTarget, SkillResource) {
	t.Helper()
	root := targetTestDirectory(t)
	paths := PathsForConfig(filepath.Join(root, "config.json"))
	resource, _, err := NewSkillArtifactStore(paths).Import(context.Background(), artifactFixture(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	target := ManagedTarget{ID: "target_test", Kind: TargetDirectory, Path: filepath.Join(root, "native")}
	if err := os.MkdirAll(filepath.Join(target.Path, ".agents", "skills"), 0755); err != nil {
		t.Fatal(err)
	}
	return paths, target, resource
}

func runSkillPlan(t *testing.T, paths Paths, target ManagedTarget, resources []SkillResource, ids []string, managed bool) SkillPlan {
	t.Helper()
	plan, err := planSkills(context.Background(), paths, target, resources, ids, managed)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

// Break: comparing raw relative links instead of resolved absolute artifact paths.
func TestSkillPlanLeavesCorrectLinksUnchanged(t *testing.T) {
	paths, target, resource := skillPlanFixture(t)
	native := filepath.Join(target.Path, ".agents", "skills")
	link, err := filepath.Rel(native, filepath.Join(paths.Skills, resource.ID))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(link, filepath.Join(native, "review")); err != nil {
		t.Fatal(err)
	}
	plan := runSkillPlan(t, paths, target, []SkillResource{resource}, []string{resource.ID}, true)
	if len(plan.Blockers) != 0 || len(plan.Changes) != 1 || plan.Changes[0].Operation != SkillUnchanged || plan.Changes[0].LinkTarget != filepath.Join(paths.Skills, resource.ID) {
		t.Fatalf("plan = %+v", plan)
	}
	if !reflect.DeepEqual(plan.DesiredIDs, []string{resource.ID}) || plan.NativePath != native || plan.Fingerprint == "" {
		t.Fatalf("plan = %+v", plan)
	}
}

// Break: omitting a native directory replacement or a missing desired link.
func TestSkillPlanAddsAndReplacesLinks(t *testing.T) {
	paths, target, resource := skillPlanFixture(t)
	for _, existing := range []string{"missing", "directory", "file", "old-link"} {
		t.Run(existing, func(t *testing.T) {
			name := filepath.Join(target.Path, ".agents", "skills", "review")
			_ = os.RemoveAll(name)
			want := SkillReplaceLink
			switch existing {
			case "missing":
				want = SkillAddLink
			case "directory":
				artifactWrite(t, name, "note.txt", "native", 0644)
			case "file":
				artifactWrite(t, filepath.Dir(name), "review", "native", 0644)
			case "old-link":
				old := filepath.Join(paths.Skills, "skill_old")
				if err := os.MkdirAll(old, 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(old, name); err != nil {
					t.Fatal(err)
				}
			}
			plan := runSkillPlan(t, paths, target, []SkillResource{resource}, []string{resource.ID}, true)
			if len(plan.Blockers) != 0 || len(plan.Changes) != 1 || plan.Changes[0].Operation != want || plan.Changes[0].ResourceID != resource.ID {
				t.Fatalf("plan = %+v", plan)
			}
		})
	}
}

// Break: strict-set removal only considers valid Skill directories.
func TestSkillPlanArchivesUnselectedNativeEntries(t *testing.T) {
	paths, target, resource := skillPlanFixture(t)
	native := filepath.Join(target.Path, ".agents", "skills")
	artifactWrite(t, native, "notes.txt", "notes", 0640)
	artifactWrite(t, native, "old/nested/file", "old", 0644)
	if err := os.Symlink(filepath.Join(paths.Skills, resource.ID), filepath.Join(native, "old-link")); err != nil {
		t.Fatal(err)
	}
	plan := runSkillPlan(t, paths, target, []SkillResource{resource}, nil, true)
	if len(plan.Blockers) != 0 || len(plan.Changes) != 3 {
		t.Fatalf("plan = %+v", plan)
	}
	for i, name := range []string{"notes.txt", "old", "old-link"} {
		if plan.Changes[i].Name != name || plan.Changes[i].Path != filepath.Join(native, name) || plan.Changes[i].Operation != SkillArchiveEntry {
			t.Fatalf("change = %+v", plan.Changes[i])
		}
	}
	if _, err := os.Stat(filepath.Join(native, "old/nested/file")); err != nil {
		t.Fatal("preview changed native state", err)
	}
}

// Break: unsafe links or filesystem normalization collisions can be applied.
func TestSkillPlanBlocksBrokenAndCollidingEntries(t *testing.T) {
	for _, kind := range []string{"broken", "escaping", "nested-link", "collision", "desired-collision", "missing-artifact", "linked-root", "linked-agents", "unreadable"} {
		t.Run(kind, func(t *testing.T) {
			paths, target, resource := skillPlanFixture(t)
			native := filepath.Join(target.Path, ".agents", "skills")
			resources := []SkillResource{resource}
			ids := []string{resource.ID}
			want := ErrSkillLinkUnsafe
			switch kind {
			case "broken":
				_ = os.Symlink("missing", filepath.Join(native, "bad"))
			case "escaping":
				_ = os.Symlink(targetTestDirectory(t), filepath.Join(native, "bad"))
			case "nested-link":
				artifactWrite(t, native, "old/data", "safe", 0644)
				_ = os.Symlink(targetTestDirectory(t), filepath.Join(native, "old", "escape"))
			case "collision":
				artifactWrite(t, native, "a b", "one", 0644)
				artifactWrite(t, native, "a-b", "two", 0644)
				want = ErrSkillNameConflict
			case "desired-collision":
				resource.Name = "Review Code"
				resources = []SkillResource{resource, {ID: "other", Name: "review-code", Artifact: "skills/other"}}
				ids = []string{resource.ID, "other"}
				want = ErrSkillNameConflict
			case "missing-artifact":
				_ = os.RemoveAll(filepath.Join(paths.Skills, resource.ID))
				want = ErrSkillArtifactUnavailable
			case "linked-root":
				_ = os.Remove(native)
				_ = os.Symlink(targetTestDirectory(t), native)
			case "linked-agents":
				_ = os.RemoveAll(filepath.Dir(native))
				_ = os.Symlink(targetTestDirectory(t), filepath.Dir(native))
			case "unreadable":
				if runtime.GOOS == "windows" || os.Geteuid() == 0 {
					t.Skip("Unix permissions required")
				}
				artifactWrite(t, native, "secret", "private", 0000)
				want = ErrSkillArchiveFailed
			}
			plan := runSkillPlan(t, paths, target, resources, ids, true)
			if !hasIssueCode(plan.Blockers, want) {
				t.Fatalf("expected %s: %+v", want, plan)
			}
		})
	}
}

// Break: safe ASCII names are not normalized or case aliases silently overwrite.
func TestSkillPlanNormalizesSafeNamesAndBlocksCaseAliases(t *testing.T) {
	paths, target, resource := skillPlanFixture(t)
	resource.Name = "Review / Code 🚀"
	plan := runSkillPlan(t, paths, target, []SkillResource{resource}, []string{resource.ID}, true)
	if len(plan.Blockers) != 0 || len(plan.Changes) != 1 || plan.Changes[0].Name != "review-code" {
		t.Fatalf("plan = %+v", plan)
	}
	artifactWrite(t, plan.NativePath, "Review-Code", "existing", 0644)
	plan = runSkillPlan(t, paths, target, []SkillResource{resource}, []string{resource.ID}, true)
	if !hasIssueCode(plan.Blockers, ErrSkillNameConflict) {
		t.Fatalf("case alias accepted: %+v", plan)
	}
}

// Break: fingerprints ignore names, modes, type, raw links, or nested bytes.
func TestSkillPlanFingerprintTracksAllNativeState(t *testing.T) {
	paths, target, resource := skillPlanFixture(t)
	native := filepath.Join(target.Path, ".agents", "skills")
	artifactWrite(t, native, "old/nested/file", "one", 0644)
	previous := runSkillPlan(t, paths, target, nil, nil, false).Fingerprint
	mutations := []func(){
		func() { artifactWrite(t, native, "old/nested/file", "two", 0644) },
		func() {
			if runtime.GOOS != "windows" {
				_ = os.Chmod(filepath.Join(native, "old/nested/file"), 0600)
			} else {
				artifactWrite(t, native, "mode-fallback", "x", 0644)
			}
		},
		func() {
			_ = os.Rename(filepath.Join(native, "old/nested/file"), filepath.Join(native, "old/nested/renamed"))
		},
		func() {
			_ = os.Remove(filepath.Join(native, "old/nested/renamed"))
			_ = os.Mkdir(filepath.Join(native, "old/nested/renamed"), 0755)
		},
		func() { _ = os.Symlink(filepath.Join(paths.Skills, resource.ID), filepath.Join(native, "link")) },
		func() {
			_ = os.Remove(filepath.Join(native, "link"))
			rel, _ := filepath.Rel(native, filepath.Join(paths.Skills, resource.ID))
			_ = os.Symlink(rel, filepath.Join(native, "link"))
		},
	}
	for i, mutate := range mutations {
		mutate()
		plan := runSkillPlan(t, paths, target, nil, nil, false)
		if plan.Fingerprint == previous || plan.Fingerprint == "" || len(plan.Changes) != 0 {
			t.Fatalf("mutation %d: %+v", i, plan)
		}
		previous = plan.Fingerprint
	}
}

func TestSkillPlanMissingLeavesAreEmptyAndMissingTargetBlocks(t *testing.T) {
	paths, target, _ := skillPlanFixture(t)
	_ = os.RemoveAll(filepath.Join(target.Path, ".agents"))
	plan := runSkillPlan(t, paths, target, nil, nil, true)
	if len(plan.Blockers) != 0 || len(plan.Changes) != 0 {
		t.Fatalf("missing leaf = %+v", plan)
	}
	_ = os.RemoveAll(target.Path)
	plan = runSkillPlan(t, paths, target, nil, nil, true)
	if !hasIssueCode(plan.Blockers, ErrTargetUnavailable) {
		t.Fatalf("missing target = %+v", plan)
	}
	target.Kind = TargetUser
	plan = runSkillPlan(t, paths, target, nil, nil, true)
	if len(plan.Blockers) != 0 || plan.NativePath != target.Path {
		t.Fatalf("built-in = %+v", plan)
	}
}

// Break: cleaning a broken link hides a missing component or traversed link.
func TestSkillPlanValidatesRawLinkComponents(t *testing.T) {
	for _, kind := range []string{"missing-dot-dot", "directory-alias", "nested-escape"} {
		t.Run(kind, func(t *testing.T) {
			paths, target, resource := skillPlanFixture(t)
			native := filepath.Join(target.Path, ".agents", "skills")
			var raw string
			switch kind {
			case "missing-dot-dot":
				raw = paths.Skills + "/missing/../" + resource.ID
			case "directory-alias":
				alias := filepath.Join(filepath.Dir(paths.Skills), "alias")
				if err := os.Symlink(paths.Skills, alias); err != nil {
					t.Fatal(err)
				}
				raw = alias + "/../skills/" + resource.ID
			case "nested-escape":
				artifactWrite(t, native, "old/data", "one", 0644)
				artifactWrite(t, native, "sibling", "outside this Skill", 0644)
				raw = "../sibling"
				native = filepath.Join(native, "old")
			}
			if err := os.Symlink(raw, filepath.Join(native, "review")); err != nil {
				t.Fatal(err)
			}
			plan := runSkillPlan(t, paths, target, []SkillResource{resource}, []string{resource.ID}, true)
			if !hasIssueCode(plan.Blockers, ErrSkillLinkUnsafe) {
				t.Fatalf("unsafe raw link accepted: %+v", plan)
			}
		})
	}
}

// Break: a blocked child stops fingerprinting its remaining native siblings.
func TestSkillPlanFingerprintsEntriesAfterNestedBlocker(t *testing.T) {
	paths, target, _ := skillPlanFixture(t)
	native := filepath.Join(target.Path, ".agents", "skills")
	artifactWrite(t, native, "old/z-file", "one", 0644)
	if err := os.Symlink("missing", filepath.Join(native, "old/a-broken")); err != nil {
		t.Fatal(err)
	}
	before := runSkillPlan(t, paths, target, nil, nil, false)
	artifactWrite(t, native, "old/z-file", "two", 0644)
	after := runSkillPlan(t, paths, target, nil, nil, false)
	if len(before.Blockers) == 0 || len(after.Blockers) == 0 || before.Fingerprint == after.Fingerprint {
		t.Fatalf("blocked sibling fingerprint lost: %+v / %+v", before, after)
	}
}

func TestSkillPlanBlocksSpecialFilesWithoutOpeningThem(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix FIFO fixture")
	}
	paths, target, _ := skillPlanFixture(t)
	if output, err := exec.Command("mkfifo", filepath.Join(target.Path, ".agents", "skills", "pipe")).CombinedOutput(); err != nil {
		t.Fatalf("mkfifo: %v: %s", err, output)
	}
	plan := runSkillPlan(t, paths, target, nil, nil, true)
	if !hasIssueCode(plan.Blockers, ErrSkillArchiveFailed) {
		t.Fatalf("special file accepted: %+v", plan)
	}
}

// Break: the trusted macOS /etc alias blocks an otherwise empty built-in scope.
func TestSkillPlanDarwinSystemAliasMissingLeafIsEmpty(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS platform alias regression")
	}
	info, err := os.Lstat("/etc")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Skip("host has no /etc platform alias")
	}
	missing := filepath.Join("/etc", ".rootyard-skill-plan-"+filepath.Base(filepath.Dir(t.TempDir())), "skills")
	if _, err := os.Lstat(filepath.Dir(missing)); !os.IsNotExist(err) {
		t.Fatalf("fixture must remain absent: %v", err)
	}
	target := ManagedTarget{ID: SystemTargetID, Kind: TargetSystem, Path: missing}
	plan := runSkillPlan(t, PathsForConfig(filepath.Join(t.TempDir(), "config.json")), target, nil, nil, true)
	if len(plan.Blockers) != 0 || len(plan.Changes) != 0 {
		t.Fatalf("missing system leaf through /etc alias = %+v", plan)
	}
}

// Break: Windows casing is folded for one operand only, blocking or replacing
// a valid direct immutable-artifact link. These comparisons run on every OS.
func TestSkillPlanArtifactPathComparisonUsesConsistentCasing(t *testing.T) {
	for _, test := range []struct {
		name, root, actual, desired string
		foldCase, allowed, equal    bool
	}{
		{"windows mixed case", "C:/Users/Alice/Environment-Resources/Skills", "c:/users/alice/environment-resources/skills/Skill_ABC", "C:/Users/Alice/Environment-Resources/Skills/skill_abc", true, true, true},
		{"windows reversed case", "c:/users/alice/environment-resources/skills", "C:/Users/Alice/Environment-Resources/Skills/skill_abc", "c:/users/alice/environment-resources/skills/SKILL_ABC", true, true, true},
		{"windows sibling outside root", "C:/Users/Alice/Resources/Skills", "c:/users/alice/resources/skills-other/skill_abc", "C:/Users/Alice/Resources/Skills/skill_abc", true, false, false},
		{"windows nested outside direct artifact", "C:/Users/Alice/Resources/Skills", "c:/users/alice/resources/skills/nested/skill_abc", "C:/Users/Alice/Resources/Skills/skill_abc", true, false, false},
		{"unix case sensitive", "/tmp/Resources/Skills", "/tmp/resources/skills/skill_abc", "/tmp/Resources/Skills/skill_abc", false, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := skillPlanArtifactLinkAllowed(test.root, test.actual, test.foldCase); got != test.allowed {
				t.Errorf("artifact containment = %v; want %v", got, test.allowed)
			}
			if got := sameSkillPlanPath(test.actual, test.desired, test.foldCase); got != test.equal {
				t.Fatalf("artifact identity = %v; want %v", got, test.equal)
			}
		})
	}
}

// Break: fixing a trusted platform alias accidentally follows arbitrary
// built-in ancestors or the native .agents/skills directory components.
func TestSkillPlanBuiltInsRejectUntrustedDirectoryLinks(t *testing.T) {
	for _, kind := range []TargetKind{TargetUser, TargetSystem} {
		for _, component := range []string{"ancestor", ".agents", "skills"} {
			t.Run(string(kind)+"/"+component, func(t *testing.T) {
				paths, target, _ := skillPlanFixture(t)
				native := filepath.Join(target.Path, ".agents", "skills")
				switch component {
				case "ancestor":
					alias := filepath.Join(filepath.Dir(target.Path), "alias")
					if err := os.Symlink(target.Path, alias); err != nil {
						t.Fatal(err)
					}
					native = filepath.Join(alias, ".agents", "skills")
				case ".agents":
					if err := os.RemoveAll(filepath.Dir(native)); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(targetTestDirectory(t), filepath.Dir(native)); err != nil {
						t.Fatal(err)
					}
				case "skills":
					if err := os.Remove(native); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(targetTestDirectory(t), native); err != nil {
						t.Fatal(err)
					}
				}
				target.Kind = kind
				target.Path = native
				plan := runSkillPlan(t, paths, target, nil, nil, true)
				if !hasIssueCode(plan.Blockers, ErrSkillLinkUnsafe) {
					t.Fatalf("untrusted built-in component followed: %+v", plan)
				}
			})
		}
	}
}

// Break: case normalization changes or drops the native raw-link fingerprint.
func TestSkillPlanRawLinkCasingRemainsInFingerprint(t *testing.T) {
	paths, target, resource := skillPlanFixture(t)
	native := filepath.Join(target.Path, ".agents", "skills")
	actual := filepath.Join(paths.Skills, resource.ID)
	link := filepath.Join(native, "review")
	if err := os.Symlink(actual, link); err != nil {
		t.Fatal(err)
	}
	before := runSkillPlan(t, paths, target, []SkillResource{resource}, []string{resource.ID}, true)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(paths.Skills, strings.ToUpper(resource.ID)), link); err != nil {
		t.Fatal(err)
	}
	after := runSkillPlan(t, paths, target, []SkillResource{resource}, []string{resource.ID}, true)
	if before.Fingerprint == after.Fingerprint {
		t.Fatal("raw link case change did not invalidate native fingerprint")
	}
}
