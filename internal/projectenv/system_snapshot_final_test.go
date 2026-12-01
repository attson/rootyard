package projectenv

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// An ordinary Windows process must reach authorization without creating a
// symlink. System payloads also must not depend on the caller's private store.
func TestSystemStagingUsesRegularSkillSnapshots(t *testing.T) {
	s, target, _ := systemFixture(t)
	called := false
	s.privilegedWriter = privilegedWriterFunc(func(_ context.Context, request PrivilegedRequest) error {
		called = true
		err := filepath.WalkDir(request.Operations[0].Source, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.Type()&os.ModeSymlink != 0 {
				t.Errorf("ordinary system staging created a symlink: %s", path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return newError(ErrAuthorizationDenied, "test denial", "")
	})
	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if !called || result.Status != TargetApplyBlocked || !hasIssueCode(result.Issues, ErrAuthorizationDenied) {
		t.Fatalf("did not reach authorization: %+v", result)
	}
}

func TestSystemPublishedSkillIsIndependentAndReadable(t *testing.T) {
	s, target, roots := systemFixture(t)
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, roots, request)
	})
	plan := oneTargetPlan(t, s, target.ID)
	var selected SkillChange
	for _, change := range plan.Skills.Changes {
		if change.ResourceID != "" {
			selected = change
			break
		}
	}
	want, err := os.ReadFile(filepath.Join(selected.LinkTarget, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{plan})[0]
	if result.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", result)
	}
	info, err := os.Lstat(selected.Path)
	if err != nil || !info.IsDir() {
		t.Errorf("system Skill is not an independent directory: %v, %v", info, err)
	}
	if fresh := oneTargetPlan(t, s, target.ID); len(fresh.Blockers) != 0 || len(fresh.Skills.Changes) != 1 || fresh.Skills.Changes[0].Operation != SkillUnchanged {
		t.Errorf("identical installed snapshot is not unchanged: %+v", fresh)
	}
	if err := os.WriteFile(filepath.Join(selected.LinkTarget, "SKILL.md"), []byte("caller changed instructions after authorization"), 0644); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(selected.Path, "SKILL.md")); err != nil || string(data) != string(want) {
		t.Errorf("caller edit changed authorized system content: %q, %v", data, err)
	}
	if err := os.RemoveAll(selected.LinkTarget); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(selected.Path, "SKILL.md")); err != nil || string(data) != string(want) {
		t.Errorf("private artifact removal broke installed system content: %q, %v", data, err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(filepath.Join(selected.Path, "SKILL.md")); err != nil || info.Mode().Perm() != 0644 {
			t.Errorf("system snapshot is not readable: %v, %v", info, err)
		}
	}
}

// A correct raw tree fingerprint alone must not authorize a different Skill
// version, unlisted entry, private mode, or link back into caller storage.
func TestSystemHelperChecksResourceHashAndSnapshotShape(t *testing.T) {
	for _, kind := range []string{"different-content", "extra-entry", "private-mode", "artifact-link"} {
		t.Run(kind, func(t *testing.T) {
			if runtime.GOOS == "windows" && kind != "different-content" && kind != "extra-entry" {
				t.Skip("Unix mode/symlink fixture")
			}
			s, target, roots := systemFixture(t)
			before := filesystemSnapshot(t, target.Path)
			plan := oneTargetPlan(t, s, target.ID)
			var selected SkillChange
			for _, change := range plan.Skills.Changes {
				if change.ResourceID != "" {
					selected = change
					break
				}
			}
			s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
				source := request.Operations[0].Source
				leaf := filepath.Join(source, selected.Name)
				switch kind {
				case "different-content":
					if err := os.RemoveAll(leaf); err != nil {
						t.Fatal(err)
					}
					artifactWrite(t, leaf, "SKILL.md", "---\nname: Review\n---\nDifferent instructions\n", 0644)
				case "extra-entry":
					artifactWrite(t, source, "unlisted/SKILL.md", "---\nname: Unlisted\n---\nExtra instructions\n", 0644)
				case "private-mode":
					if err := os.Chmod(filepath.Join(leaf, "SKILL.md"), 0600); err != nil {
						t.Fatal(err)
					}
				case "artifact-link":
					if err := os.RemoveAll(leaf); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(selected.LinkTarget, leaf); err != nil {
						t.Fatal(err)
					}
				}
				fp, err := privilegedFingerprint(ctx, source)
				if err != nil {
					t.Fatal(err)
				}
				request.Operations[0].SourceFingerprint = fp
				return applyPrivilegedRequest(ctx, roots, request)
			})
			result := s.ApplyTargetPlans(context.Background(), []TargetPlan{plan})[0]
			if result.Status == TargetApplySuccess || !reflect.DeepEqual(before, filesystemSnapshot(t, target.Path)) {
				t.Fatalf("unbound snapshot accepted: %+v", result)
			}
		})
	}
}

func TestSystemRollbackRestoresTrustedExternalArchiveLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix symlink fixture")
	}
	s, target, roots := systemFixture(t)
	plan := oneTargetPlan(t, s, target.ID)
	for _, change := range plan.Skills.Changes {
		if change.ResourceID != "" {
			if err := os.Symlink(change.LinkTarget, filepath.Join(target.Path, "legacy")); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, roots, request)
	})
	applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if applied.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", applied)
	}
	archivedRoot := filepath.Join(s.store.paths.Archives, applied.ApplyID, target.ID, "entries", "0000")
	original := filesystemSnapshot(t, archivedRoot)
	identity, err := os.Lstat(archivedRoot)
	if err != nil {
		t.Fatal(err)
	}
	rolled := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
	if rolled.Status != TargetApplyRolledBack || !reflect.DeepEqual(original, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("trusted original archive was not restored exactly: %+v", rolled)
	}
	if restored, err := os.Lstat(target.Path); err != nil || !os.SameFile(identity, restored) {
		t.Fatalf("rollback did not publish the verified original object: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(s.store.paths.Archives, applied.ApplyID, target.ID, "entries", "0000", "legacy")); err != nil {
		t.Fatalf("trusted legacy archive not retained: %v", err)
	}
}

func TestSystemRollbackCopiesInternalLinksOnlyAfterAuthorization(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("preexisting native symlink fixture requires Windows privilege")
	}
	s, target, roots := systemFixture(t)
	if err := os.Symlink("SKILL.md", filepath.Join(target.Path, "original", "alias.md")); err != nil {
		t.Fatal(err)
	}
	original := filesystemSnapshot(t, target.Path)
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, roots, request)
	})
	applied := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if applied.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", applied)
	}
	called := false
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		called = true
		op := request.Operations[0]
		if op.Source != op.RestoreSource || !PathContains(roots.Archives, op.Source) {
			t.Fatalf("rollback copied archive before authorization: %+v", op)
		}
		return applyPrivilegedRequest(ctx, roots, request)
	})
	rolled := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: applied.ApplyID})
	if !called || rolled.Status != TargetApplyRolledBack || !reflect.DeepEqual(original, filesystemSnapshot(t, target.Path)) {
		t.Fatalf("internal-link recovery = %+v", rolled)
	}
}

func TestSystemEmptySnapshotAndMissingDescriptors(t *testing.T) {
	roots, request := privilegedFixture(t)
	request.Skills = nil
	before := filesystemSnapshot(t, roots.Native)
	if err := applyPrivilegedRequest(context.Background(), roots, request); err == nil || !reflect.DeepEqual(before, filesystemSnapshot(t, roots.Native)) {
		t.Fatalf("unbound publication accepted: %v", err)
	}
	request.Skills = []PrivilegedSkill{}
	if err := os.RemoveAll(filepath.Join(request.Operations[0].Source, "new")); err != nil {
		t.Fatal(err)
	}
	fp, err := privilegedFingerprint(context.Background(), request.Operations[0].Source)
	if err != nil {
		t.Fatal(err)
	}
	request.Operations[0].SourceFingerprint = fp
	if err := applyPrivilegedRequest(context.Background(), roots, request); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(roots.Native); err != nil || len(entries) != 0 {
		t.Fatalf("explicit empty snapshot = %v, %v", entries, err)
	}
}
