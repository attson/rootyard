//go:build darwin && cgo

package projectenv

import (
	"context"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func privilegedTestACL(t *testing.T, path string) string {
	t.Helper()
	output, err := exec.Command("/bin/ls", "-lde", path).CombinedOutput()
	if err != nil {
		t.Fatalf("read temporary ACL: %v: %s", err, output)
	}
	_, entries, _ := strings.Cut(string(output), "\n")
	return strings.TrimSpace(entries)
}

func TestSystemReadACLSurvivesApplyAndRollback(t *testing.T) {
	s, target, roots := systemFixture(t)
	want := map[string]string{}
	for _, name := range []string{".", "original", "original/SKILL.md"} {
		path := filepath.Join(target.Path, name)
		mode := os.FileMode(0700)
		grant := "everyone allow list,search,readattr,readextattr,readsecurity"
		if name == "original/SKILL.md" {
			mode = 0600
			grant = "everyone allow read,readattr,readextattr,readsecurity"
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if output, err := exec.Command("/bin/chmod", "+a", grant, path).CombinedOutput(); err != nil {
			t.Fatalf("temporary read ACL: %v: %s", err, output)
		}
		want[name] = privilegedTestACL(t, path)
		if want[name] == "" {
			t.Fatal("read ACL fixture is empty")
		}
	}
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, roots, request)
	})
	applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if applied.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", applied)
	}
	if got := privilegedTestACL(t, target.Path); got != want["."] {
		t.Errorf("native read ACL lost after publication: %q, want %q", got, want["."])
	}
	rollback := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
	if rollback.Status != TargetApplyRolledBack {
		t.Fatalf("rollback = %+v", rollback)
	}
	for name, acl := range want {
		if got := privilegedTestACL(t, filepath.Join(target.Path, name)); got != acl {
			t.Errorf("read ACL lost for restored %s: %q, want %q", name, got, acl)
		}
	}
}

func TestSystemReadACLRejectsMutationRights(t *testing.T) {
	s, target, roots := systemFixture(t)
	if output, err := exec.Command("/bin/chmod", "+a", "everyone allow write,delete_child,writesecurity,chown", target.Path).CombinedOutput(); err != nil {
		t.Fatalf("temporary write ACL: %v: %s", err, output)
	}
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, roots, request)
	})
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status == TargetApplySuccess {
		t.Fatal("mutation-capable native ACL accepted")
	}
	if data, err := os.ReadFile(filepath.Join(target.Path, "original/SKILL.md")); err != nil || string(data) != "original system skill" {
		t.Fatalf("refusal changed native content: %q, %v", data, err)
	}
}

func TestSystemStagedReaderMetadataCannotWidenAccess(t *testing.T) {
	s, target, roots := systemFixture(t)
	gid := privilegedTestReaderGroup(t)
	if err := os.Chown(target.Path, -1, gid); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target.Path, 0700); err != nil {
		t.Fatal(err)
	}
	currentUser, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	grant := "user:" + currentUser.Username + " allow list,search,readattr,readsecurity"
	if output, err := exec.Command("/bin/chmod", "+a", grant, target.Path).CombinedOutput(); err != nil {
		t.Fatalf("temporary native read ACL: %v: %s", err, output)
	}
	want := privilegedTestACL(t, target.Path)
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		stage := request.Operations[0].Source
		if err := os.Chown(stage, -1, os.Getegid()); err != nil {
			t.Fatal(err)
		}
		if output, err := exec.Command("/bin/chmod", "+a", "everyone allow list,search,readattr,readsecurity", stage).CombinedOutput(); err != nil {
			t.Fatalf("forged staged ACL: %v: %s", err, output)
		}
		return applyPrivilegedRequest(ctx, roots, request)
	})
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", r)
	}
	if got := privilegedTestACL(t, target.Path); got != want {
		t.Fatalf("staged ACL widened native readers: %q, want %q", got, want)
	}
	info, err := os.Stat(target.Path)
	if err != nil {
		t.Fatal(err)
	}
	if int(info.Sys().(*syscall.Stat_t).Gid) != gid {
		t.Fatal("staged GID changed native reader group")
	}
}

func TestPrivilegedAnchorRejectsExtendedACLReplacementRights(t *testing.T) {
	path := targetTestDirectory(t)
	cmd := exec.Command("/bin/chmod", "+a", "everyone allow delete_child,writeattr,writesecurity", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("temporary ACL setup: %v: %s", err, output)
	}
	dir, err := openTransactionDir(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := validatePrivilegedAnchor(dir); err == nil {
		t.Fatal("extended ACL allowed replacement of the protected transaction directory")
	}
}
