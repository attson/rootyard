//go:build darwin || linux

package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestInstalledSystemProductionPolicyRequiresRootOwnership(t *testing.T) {
	native, err := nativeSystemSkillsPath()
	if err != nil {
		t.Fatal(err)
	}
	strict, err := installedSystemPolicyFor(native)
	if err != nil || strict.unixUID != 0 {
		t.Fatalf("production owner policy = %+v, %v", strict, err)
	}
	s, target, _ := installedSystemFixture(t)
	policy, err := installedSystemPolicyFor(target.Path, s.store.systemAuthority)
	if err != nil || policy.unixUID != uint32(os.Geteuid()) {
		t.Fatalf("injected root owner policy = %+v, %v", policy, err)
	}
	if os.Geteuid() == 0 {
		// The same test also works as root, using only a temporary child.
		if err := os.Chown(filepath.Join(target.Path, "review", "SKILL.md"), 12345, -1); err != nil {
			t.Fatal(err)
		}
	}
	root, err := openTransactionDir(target.Path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	inspection, err := inspectInstalledSystemSecurity(context.Background(), root, strict)
	if err != nil || inspection.Safe["review"] {
		t.Fatalf("ordinary-owned file/tree accepted by production policy: %+v, %v", inspection, err)
	}
}

func TestInstalledSystemReadOnlyGroupRemainsUnchanged(t *testing.T) {
	s, target, _ := installedSystemFixture(t)
	before := oneTargetPlan(t, s, target.ID)
	gid := privilegedTestReaderGroup(t)
	for path, mode := range map[string]os.FileMode{".": 0750, "review": 0750, "review/tools": 0750, "review/SKILL.md": 0640} {
		full := filepath.Join(target.Path, path)
		if err := os.Chown(full, -1, gid); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(full, mode); err != nil {
			t.Fatal(err)
		}
	}
	plan := oneTargetPlan(t, s, target.ID)
	if len(plan.Blockers) != 0 || plan.AuthorizationRequired || plan.Skills.Changes[0].Operation != SkillUnchanged || plan.Fingerprint == before.Fingerprint {
		t.Fatalf("trusted read-only group policy not preserved: %+v", plan)
	}
}

func TestInstalledSystemSecurityRejectsLinksAndUnsafeModes(t *testing.T) {
	for _, kind := range []string{"link", "group-write", "other-write", "setuid", "setgid"} {
		t.Run(kind, func(t *testing.T) {
			root := targetTestDirectory(t)
			artifactWrite(t, root, "file", "content", 0644)
			path := filepath.Join(root, "file")
			if kind == "link" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), path); err != nil {
					t.Fatal(err)
				}
			} else {
				mode := map[string]os.FileMode{"group-write": 0664, "other-write": 0646, "setuid": 0644 | os.ModeSetuid, "setgid": 0644 | os.ModeSetgid}[kind]
				if err := os.Chmod(path, mode); err != nil {
					t.Fatal(err)
				}
			}
			inspection, err := inspectSystemSecurityPath(context.Background(), root, root)
			if err != nil || inspection.Safe["file"] || inspection.Safe["."] {
				t.Fatalf("unsafe entry accepted: %+v, %v", inspection, err)
			}
		})
	}
}
