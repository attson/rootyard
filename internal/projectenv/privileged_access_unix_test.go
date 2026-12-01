//go:build darwin || linux

package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func privilegedTestReaderGroup(t *testing.T) int {
	t.Helper()
	groups, err := os.Getgroups()
	if err != nil {
		t.Fatal(err)
	}
	for _, gid := range groups {
		if gid != 0 && gid != os.Getegid() {
			return gid
		}
	}
	if os.Geteuid() == 0 {
		return 12345
	}
	t.Skip("test process has no distinct supplementary reader group")
	return 0
}

// Break: either staging or elevated copying replaces the group that grants
// existing readers access, including recursively restored archive entries.
func TestSystemReadGroupSurvivesApplyAndRollback(t *testing.T) {
	s, target, roots := systemFixture(t)
	gid := privilegedTestReaderGroup(t)
	modes := map[string]os.FileMode{".": 0750, "original": 0750, "original/SKILL.md": 0640}
	for name, mode := range modes {
		path := filepath.Join(target.Path, name)
		if err := os.Chown(path, -1, gid); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, roots, request)
	})
	check := func(name string, mode os.FileMode) {
		t.Helper()
		info, err := os.Stat(filepath.Join(target.Path, name))
		if err != nil {
			t.Fatal(err)
		}
		stat := info.Sys().(*syscall.Stat_t)
		if int(stat.Gid) != gid || info.Mode().Perm() != mode {
			t.Errorf("reader group/mode lost for %s: gid=%d mode=%o, want gid=%d mode=%o", name, stat.Gid, info.Mode().Perm(), gid, mode)
		}
		uid, _ := privilegedOwner()
		if int(stat.Uid) != uid || info.Mode().Perm()&0022 != 0 {
			t.Errorf("administrator control lost for %s", name)
		}
	}
	applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if applied.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", applied)
	}
	check(".", 0750)
	if _, err := s.PlanTargets(context.Background(), TargetPlanRequest{TargetIDs: []string{target.ID}}); err != nil {
		t.Fatal(err)
	}
	rollback := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
	if rollback.Status != TargetApplyRolledBack {
		t.Fatalf("rollback = %+v", rollback)
	}
	for name, mode := range modes {
		check(name, mode)
	}
}

func TestSystemReadGroupRejectsMutationRights(t *testing.T) {
	s, target, roots := systemFixture(t)
	if err := os.Chmod(target.Path, 0770); err != nil {
		t.Fatal(err)
	}
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, roots, request)
	})
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status == TargetApplySuccess {
		t.Fatal("group-writable native policy accepted")
	}
	if data, err := os.ReadFile(filepath.Join(target.Path, "original/SKILL.md")); err != nil || string(data) != "original system skill" {
		t.Fatalf("refusal changed native content: %q, %v", data, err)
	}
}

func TestPrivilegedFreshRootIgnoresStagedReaderGroup(t *testing.T) {
	roots, request := privilegedFixture(t)
	if err := os.RemoveAll(roots.Native); err != nil {
		t.Fatal(err)
	}
	request.Operations[0].ExpectedFingerprint = "missing"
	request.Operations[0].ExpectedSecurityFingerprint = "missing"
	if err := os.Chown(request.Operations[0].Source, -1, privilegedTestReaderGroup(t)); err != nil {
		t.Fatal(err)
	}
	if err := applyPrivilegedRequest(context.Background(), roots, request); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(roots.Native)
	if err != nil {
		t.Fatal(err)
	}
	stat := info.Sys().(*syscall.Stat_t)
	uid, gid := privilegedOwner()
	if int(stat.Uid) != uid || int(stat.Gid) != gid || info.Mode().Perm() != 0755 {
		t.Fatalf("fresh root adopted staged reader policy: uid=%d gid=%d mode=%o", stat.Uid, stat.Gid, info.Mode().Perm())
	}
}
