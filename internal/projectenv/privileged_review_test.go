package projectenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The helper's administrator owner is a different principal from the app.
// POSIX other-read/search bits must permit that caller to inspect a fresh root.
func TestPrivilegedFreshNativeDirectoriesAreReadable(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("Windows access is covered by its DACL policy test")
	}
	s, doc, _, _ := targetPlanFixture(t, false)
	doc, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: SystemTargetID, PresetID: stringPointer("preset")})
	if err != nil {
		t.Fatal(err)
	}
	target := doc.Config.Targets[1]
	roots := privilegedRootsFor(s.store.paths, target.Path)
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, r PrivilegedRequest) error { return applyPrivilegedRequest(ctx, roots, r) })
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplySuccess {
		t.Fatalf("apply = %+v", r)
	}
	for _, path := range []string{filepath.Dir(target.Path), target.Path} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm()&0005 != 0005 {
			t.Fatalf("ordinary caller cannot inspect %s after administrator creation: %v, %v", path, info, err)
		}
	}
	if _, err := s.PlanTargets(context.Background(), TargetPlanRequest{TargetIDs: []string{target.ID}}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(roots.Archives, r.ApplyID, target.ID))
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("archive privacy changed: %v, %v", info, err)
	}
}

func TestSystemHistoryFailurePreservesOutsideEdit(t *testing.T) {
	s, target, roots := systemFixture(t)
	calls := 0
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		calls++
		err := applyPrivilegedRequest(ctx, roots, request)
		if err == nil && calls == 1 {
			if err := os.WriteFile(filepath.Join(target.Path, "outside"), []byte("after publication"), 0644); err != nil {
				t.Fatal(err)
			}
		}
		return err
	})
	if err := os.Mkdir(s.store.paths.State, 0700); err != nil {
		t.Fatal(err)
	}
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplyFailed || r.RolledBack {
		t.Fatalf("history recovery = %+v", r)
	}
	if data, err := os.ReadFile(filepath.Join(target.Path, "outside")); err != nil || string(data) != "after publication" {
		t.Fatalf("outside edit was overwritten: %q, %v", data, err)
	}
	if r.Archive == "" {
		t.Fatal("original recovery archive not reported")
	}
}

func TestSystemStaleIncompleteCompensationRetainsRecovery(t *testing.T) {
	s, target, roots := systemFixture(t)
	var stagedManifest string
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		stagedManifest = request.Operations[len(request.Operations)-1].Source
		x := privilegedTransaction{roots: roots, request: request, beforeCapture: func(path string) {
			if path == stagedManifest {
				if err := os.WriteFile(path, []byte("changed manifest"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(target.Path, "outside"), []byte("keep"), 0644); err != nil {
					t.Fatal(err)
				}
			}
		}}
		return x.apply(ctx, nil)
	})
	r := s.ApplyTargetPlans(context.Background(), []TargetPlan{oneTargetPlan(t, s, target.ID)})[0]
	if r.Status != TargetApplyFailed || r.RolledBack {
		t.Fatalf("incomplete compensation state = %+v", r)
	}
	if _, err := os.Stat(stagedManifest); err != nil {
		t.Fatalf("recovery input deleted: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(target.Path, "outside")); err != nil || string(data) != "keep" {
		t.Fatalf("outside edit lost: %q, %v", data, err)
	}
	if r.Archive == "" || len(r.ProviderResults) == 0 || !r.ProviderResults[0].PublicationStarted {
		t.Fatalf("publication/recovery state missing: %+v", r)
	}
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		return applyPrivilegedRequest(ctx, roots, request)
	})
	rollback := s.RollbackTarget(context.Background(), RollbackTargetRequest{TargetID: target.ID, ApplyID: r.ApplyID})
	if rollback.Status != TargetApplyRolledBack {
		t.Fatalf("failed publication is not recoverable through rollback: %+v", rollback)
	}
}

func TestSystemHelperResultDeliveryFailureCompensates(t *testing.T) {
	roots, request := privilegedFixture(t)
	before := filesystemSnapshot(t, roots.Native)
	writer := &nativePrivilegedWriter{roots: roots, launch: func(ctx context.Context, _ string, args []string) error {
		return runSystemHelper(ctx, roots, args[2], args[4], func(*os.File, string, []byte) error { return errors.New("injected result delivery failure") })
	}}
	err := writer.Apply(context.Background(), request)
	if err == nil || !strings.Contains(err.Error(), "result delivery failure") {
		t.Fatalf("result delivery error = %v", err)
	}
	if !reflect.DeepEqual(before, filesystemSnapshot(t, roots.Native)) {
		t.Fatal("result write failure left a committed native change")
	}
}

func TestPrivilegedResultTransportsIncompleteCompensation(t *testing.T) {
	roots, request := privilegedFixture(t)
	writer := &nativePrivilegedWriter{roots: roots, launch: func(ctx context.Context, _ string, args []string) error {
		writes := 0
		return runSystemHelper(ctx, roots, args[2], args[4], func(root *os.File, name string, data []byte) error {
			writes++
			if writes == 1 {
				if err := os.WriteFile(filepath.Join(roots.Native, "outside"), []byte("preserve"), 0644); err != nil {
					t.Fatal(err)
				}
				return errors.New("result delivery interrupted")
			}
			return rewritePrivateResult(root, name, data)
		})
	}}
	err := writer.Apply(context.Background(), request)
	var failure *privilegedFailure
	if !errors.As(err, &failure) || !failure.Outcome.PublicationStarted || failure.Outcome.CompensationComplete || failure.Outcome.RecoveryPath == "" {
		t.Fatalf("transported failure = %#v: %v", failure, err)
	}
	if data, err := os.ReadFile(filepath.Join(roots.Native, "outside")); err != nil || string(data) != "preserve" {
		t.Fatalf("outside edit lost: %q, %v", data, err)
	}
	if entries, err := os.ReadDir(roots.Requests); err != nil || len(entries) == 0 {
		t.Fatalf("uncertain protocol recovery files removed: %v, %v", entries, err)
	}
}

func TestPrivilegedPreauthorizationFailureReportsNoPublication(t *testing.T) {
	roots, request := privilegedFixture(t)
	request.Operations[0].Destination = "relative"
	writer := &nativePrivilegedWriter{roots: roots, launch: func(context.Context, string, []string) error { t.Fatal("invalid request authorized"); return nil }}
	err := writer.Apply(context.Background(), request)
	var failure *privilegedFailure
	if !errors.As(err, &failure) || failure.Outcome.PublicationStarted {
		t.Fatalf("preauthorization state is ambiguous: %#v, %v", failure, err)
	}
}

func TestPrivilegedParentCreationFailureIsCompensated(t *testing.T) {
	base := targetTestDirectory(t)
	path := filepath.Join(base, "new-native-parent", "skills")
	created := []string{}
	want := errors.New("injected post-mkdir failure")
	err := privilegedParents(path, &created, 0755, func(string) error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("creation error = %v", err)
	}
	x := privilegedTransaction{created: created}
	if err := x.compensate(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("post-mkdir failure left an untracked native parent: created=%v, stat=%v", created, err)
	}
}

func TestPrivilegedRestoreReaderSourceIsVerified(t *testing.T) {
	for _, kind := range []string{"outside-archives", "mismatched-payload"} {
		t.Run(kind, func(t *testing.T) {
			roots, request := privilegedFixture(t)
			before := filesystemSnapshot(t, roots.Native)
			path := filepath.Join(roots.Archives, "apply_previous", SystemTargetID, "entries", "0000")
			if kind == "outside-archives" {
				path = filepath.Join(filepath.Dir(filepath.Dir(roots.Native)), "forged-read-source")
			}
			content := "new"
			if kind == "mismatched-payload" {
				content = "different unapproved archive"
			}
			artifactWrite(t, path, "new/SKILL.md", content, 0644)
			request.Operations[0].RestoreSource = path
			if err := applyPrivilegedRequest(context.Background(), roots, request); err == nil {
				t.Fatal("forged reader-policy source authorized publication")
			}
			if !reflect.DeepEqual(before, filesystemSnapshot(t, roots.Native)) {
				t.Fatal("forged reader-policy source changed native state")
			}
		})
	}
}

func TestPrivilegedWindowsParentRejectsDirectMutationRights(t *testing.T) {
	for name, mask := range map[string]uint32{
		"delete parent": 0x00010000, "write data or reparse point": 0x00000002,
		"write extended attributes": 0x00000010, "write attributes": 0x00000100,
	} {
		t.Run(name, func(t *testing.T) {
			if !unsafeWindowsSystemParentAccess(mask) {
				t.Fatal("non-administrator can mutate or replace the system parent")
			}
		})
	}
	// ProgramData permits readers and creating new subdirectories. The helper
	// creates its random private child with an administrator-only DACL.
	if unsafeWindowsSystemParentAccess(0x80000000 | 0x20000000 | 0x00020000 | 0x00000004) {
		t.Fatal("ordinary ProgramData read/create-directory rights rejected")
	}
}

func TestPrivilegedWindowsCreationAndACLPolicyFailsClosed(t *testing.T) {
	if privilegedWindowsCreationOwnerSafe("S-1-5-21-1-2-3-1001") {
		t.Fatal("elevation alone permits caller ownership during protected copying")
	}
	for _, owner := range []string{"S-1-5-32-544", "S-1-5-18"} {
		if !privilegedWindowsCreationOwnerSafe(owner) {
			t.Fatalf("administrator creation owner rejected: %s", owner)
		}
	}
	for _, kind := range []uint8{5, 9, 11} {
		if privilegedWindowsParentACEKnown(kind) {
			t.Fatalf("unsupported access-granting ACE type accepted: %d", kind)
		}
	}
	if !privilegedWindowsParentACEKnown(0) || !privilegedWindowsParentACEKnown(1) {
		t.Fatal("standard allow/deny ACE rejected")
	}
}

// Move bookkeeping must already carry its guard when rename succeeds but a
// following durability step fails before the caller resumes.
func TestPrivilegedMoveImmediatelyGuardsCompensation(t *testing.T) {
	roots, request := privilegedFixture(t)
	if err := os.RemoveAll(roots.Native); err != nil {
		t.Fatal(err)
	}
	scratch, err := openTransactionDir(filepath.Dir(request.Operations[0].Source), false)
	if err != nil {
		t.Fatal(err)
	}
	defer scratch.Close()
	x := privilegedTransaction{roots: roots, scratch: scratch}
	if err := x.move(request.Operations[0].Source, roots.Native); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(roots.Native, "outside"), []byte("after rename"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := x.compensate(); err == nil {
		t.Fatal("unguarded compensation accepted an edit after rename")
	}
	if data, err := os.ReadFile(filepath.Join(roots.Native, "outside")); err != nil || string(data) != "after rename" {
		t.Fatalf("outside edit lost: %q, %v", data, err)
	}
}

// A native leaf can change type after preflight. Its metadata guard must still
// describe that exact captured object so stale refusal returns the outside edit.
func TestPrivilegedNativeSecurityGuardReturnsSubstitutedLeaf(t *testing.T) {
	for _, kind := range []string{"file", "link"} {
		t.Run(kind, func(t *testing.T) {
			roots, request := privilegedFixture(t)
			outside := filepath.Join(filepath.Dir(roots.Native), "outside")
			artifactWrite(t, outside, "keep", "unfollowed outside content", 0644)
			x := privilegedTransaction{roots: roots, request: request, beforeCapture: func(source string) {
				if source != roots.Native {
					return
				}
				if err := os.Rename(source, source+"-original"); err != nil {
					t.Fatal(err)
				}
				if kind == "file" {
					if err := os.WriteFile(source, []byte("outside replacement"), 0644); err != nil {
						t.Fatal(err)
					}
				} else if err := os.Symlink(outside, source); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			}}
			err := x.apply(context.Background(), nil)
			var failure *privilegedFailure
			if !errors.As(err, &failure) || !failure.Outcome.CompensationComplete {
				t.Fatalf("security guard prevented return of changed native leaf: %v", err)
			}
			if kind == "file" {
				if data, err := os.ReadFile(roots.Native); err != nil || string(data) != "outside replacement" {
					t.Fatalf("replacement file lost: %q, %v", data, err)
				}
			} else if link, err := os.Readlink(roots.Native); err != nil || link != outside {
				t.Fatalf("replacement link lost: %q, %v", link, err)
			}
			if data, err := os.ReadFile(filepath.Join(outside, "keep")); err != nil || string(data) != "unfollowed outside content" {
				t.Fatalf("link target changed: %q, %v", data, err)
			}
		})
	}
}

// An elevated publication must create administrator-owned objects, not move the
// caller's existing writable directory/file handles into a system directory.
func TestPrivilegedPublicationUsesIndependentAdministratorCopy(t *testing.T) {
	roots, request := privilegedFixture(t)
	source, err := os.Stat(request.Operations[0].Source)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(request.Operations[0].Source, "new/SKILL.md"), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := applyPrivilegedRequest(context.Background(), roots, request); err != nil {
		t.Fatal(err)
	}
	published, err := os.Stat(roots.Native)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(source, published) {
		t.Fatal("caller-owned staged directory became the system directory")
	}
	if _, err := file.WriteAt([]byte("unapproved"), 0); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(roots.Native, "new/SKILL.md")); err != nil || string(data) != privilegedSkillMarkdown {
		t.Fatalf("caller's retained writable handle changed the publication: %q, %v", data, err)
	}
}

func TestPrivilegedCaptureRejectsSubstitutedObjects(t *testing.T) {
	for _, kind := range []string{"staged_symlink", "native_edit"} {
		t.Run(kind, func(t *testing.T) {
			roots, request := privilegedFixture(t)
			mutated := false
			x := privilegedTransaction{roots: roots, request: request, beforeCapture: func(path string) {
				if mutated {
					return
				}
				if kind == "staged_symlink" && path == request.Operations[0].Source {
					if err := os.Rename(path, path+"-approved"); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(path+"-approved", path); err != nil {
						t.Fatal(err)
					}
					mutated = true
				}
				if kind == "native_edit" && path == roots.Native {
					if err := os.WriteFile(filepath.Join(path, "old/SKILL.md"), []byte("external edit"), 0640); err != nil {
						t.Fatal(err)
					}
					mutated = true
				}
			}}
			if err := x.apply(context.Background(), nil); !IsCode(err, ErrStalePlan) {
				t.Fatalf("substitution = %v", err)
			}
			want := "old"
			if kind == "native_edit" {
				want = "external edit"
			}
			if data, err := os.ReadFile(filepath.Join(roots.Native, "old/SKILL.md")); err != nil || string(data) != want {
				t.Fatalf("native state changed: %q, %v", data, err)
			}
			if _, err := os.Stat(filepath.Join(roots.Native, "new")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unvalidated object published: %v", err)
			}
		})
	}
}
