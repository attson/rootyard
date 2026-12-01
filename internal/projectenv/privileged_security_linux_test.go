//go:build linux

package projectenv

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSystemReadACLSurvivesApplyAndRollback(t *testing.T) {
	s, target, roots := systemFixture(t)
	want := map[string][]byte{}
	for _, name := range []string{".", "original", "original/SKILL.md"} {
		entries := "01000700ffffffff02000500e903000004000500ffffffff10000500ffffffff20000000ffffffff"
		if name == "original/SKILL.md" {
			entries = "01000600ffffffff02000400e903000004000400ffffffff10000400ffffffff20000000ffffffff"
		}
		acl, err := hex.DecodeString("02000000" + entries)
		if err != nil {
			t.Fatal(err)
		}
		if err := unix.Setxattr(filepath.Join(target.Path, name), "system.posix_acl_access", acl, 0); errors.Is(err, unix.ENOTSUP) {
			t.Skip("temporary filesystem has no POSIX ACL support")
		} else if err != nil {
			t.Fatal(err)
		}
		want[name] = acl
	}
	check := func(name string) {
		t.Helper()
		data := make([]byte, 4096)
		size, err := unix.Getxattr(filepath.Join(target.Path, name), "system.posix_acl_access", data)
		if err != nil {
			t.Errorf("read ACL lost for %s: %v", name, err)
			return
		}
		if !bytes.Equal(data[:size], want[name]) {
			t.Errorf("read ACL lost for %s: %x", name, data[:size])
		}
	}
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, roots, request)
	})
	applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if applied.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", applied)
	}
	check(".")
	rollback := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
	if rollback.Status != TargetApplyRolledBack {
		t.Fatalf("rollback = %+v", rollback)
	}
	for name := range want {
		check(name)
	}
}
