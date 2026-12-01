//go:build !windows

package projectenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"golang.org/x/sys/unix"
)

// Break: copying links silently changes modes on platforms supporting lchmod.
func TestArchivePreservesSymlinkMode(t *testing.T) {
	s, target, _ := applyFixture(t)
	parent, err := openSkillAbsoluteDir(filepath.Join(target.Path, ".agents/skills/native"))
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	if err := unix.Fchmodat(int(parent.Fd()), "link", 0600, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOSYS) {
			t.Skip("filesystem does not support symlink modes")
		}
		t.Fatal(err)
	}
	before := filesystemSnapshot(t, target.Path)
	x := targetExecutor{s: s, afterStage: func(stage string) error {
		if stage == "skills" {
			return os.ErrPermission
		}
		return nil
	}}
	r := x.apply(context.Background(), oneTargetPlan(t, s, target.ID))
	if r.Status != TargetApplyFailed || !r.RolledBack || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("result = %+v; before=%v; after=%v", r, before, filesystemSnapshot(t, target.Path))
	}
}
