//go:build darwin && cgo

package projectenv

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Break: compensation compares bytes/modes but silently discards an ACL-only
// edit made after publication. Both safe and unsafe edits belong to the editor.
func TestSystemSecurityOnlyPublishedEditSurvivesCompensation(t *testing.T) {
	for _, grant := range []string{"everyone allow read,readattr,readsecurity", "everyone allow write,writesecurity"} {
		for _, relative := range []string{".", "review", "review/SKILL.md"} {
			t.Run(grant+"/"+relative, func(t *testing.T) {
				s, target, roots := installedSystemFixture(t)
				artifactWrite(t, target.Path, "obsolete", "original native bytes", 0644)
				plan := oneTargetPlan(t, s, target.ID)
				var failure *privilegedFailure
				var editedACL, archive string
				s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
					archive = request.Operations[0].Archive
					x := privilegedTransaction{roots: roots, request: request}
					err := x.apply(ctx, func() error {
						before, err := privilegedFingerprint(ctx, target.Path)
						if err != nil {
							t.Fatal(err)
						}
						path := filepath.Join(target.Path, relative)
						addSystemTestACL(t, path, grant)
						editedACL = privilegedTestACL(t, path)
						if after, err := privilegedFingerprint(ctx, target.Path); err != nil || after != before {
							t.Fatalf("ACL-only edit changed raw fingerprint: %q, %v", after, err)
						}
						return errors.New("injected finish failure after outside ACL edit")
					})
					if !errors.As(err, &failure) {
						t.Fatalf("missing outcome: %v", err)
					}
					return err
				})
				result := s.ApplyTargetPlans(context.Background(), []TargetPlan{plan})[0]
				if result.Status != TargetApplyFailed || result.RolledBack || failure.Outcome.CompensationComplete || !failure.Outcome.PublicationStarted {
					t.Fatalf("compensation discarded security-only outside edit: status=%s rolledBack=%v outcome=%+v", result.Status, result.RolledBack, failure.Outcome)
				}
				if got := privilegedTestACL(t, filepath.Join(target.Path, relative)); got != editedACL {
					t.Fatalf("outside ACL not restored to publication path: %q, want %q", got, editedACL)
				}
				if data, err := os.ReadFile(filepath.Join(archive, "obsolete")); err != nil || string(data) != "original native bytes" {
					t.Fatalf("original recovery archive lost: %q, %v", data, err)
				}
				if failure.Outcome.RecoveryPath == "" {
					t.Fatal("missing retained recovery path")
				}
				if _, err := os.Stat(failure.Outcome.RecoveryPath); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestSystemSecurityOnlyArchivedEditSurvivesCompensation(t *testing.T) {
	for _, grant := range []string{"everyone allow read,readattr,readsecurity", "everyone allow write,writesecurity"} {
		t.Run(grant, func(t *testing.T) {
			roots, request := privilegedFixture(t)
			path := filepath.Join(request.Operations[0].Archive, "old", "SKILL.md")
			var editedACL string
			x := privilegedTransaction{roots: roots, request: request}
			err := x.apply(context.Background(), func() error {
				addSystemTestACL(t, path, grant)
				editedACL = privilegedTestACL(t, path)
				return errors.New("injected finish failure after archived ACL edit")
			})
			var failure *privilegedFailure
			if !errors.As(err, &failure) || failure.Outcome.CompensationComplete || failure.Outcome.RecoveryPath == "" {
				t.Fatalf("compensation discarded archived security edit: %v", err)
			}
			if got := privilegedTestACL(t, path); got != editedACL {
				t.Fatalf("archived ACL lost: %q, want %q", got, editedACL)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != "old" {
				t.Fatalf("archived original lost: %q, %v", data, err)
			}
		})
	}
}

func addSystemTestACL(t *testing.T, path, grant string) {
	t.Helper()
	if output, err := exec.Command("/bin/chmod", "+a", grant, path).CombinedOutput(); err != nil {
		t.Fatalf("temporary ACL: %v: %s", err, output)
	}
}

func TestInstalledSystemSnapshotUnsafeACLRequiresAuthorization(t *testing.T) {
	for _, relative := range []string{".", "review", "review/SKILL.md", "review/tools", "review/tools/run.sh"} {
		t.Run(relative, func(t *testing.T) {
			s, target, _ := installedSystemFixture(t)
			before := oneTargetPlan(t, s, target.ID)
			if before.AuthorizationRequired || before.Skills.Changes[0].Operation != SkillUnchanged {
				t.Fatalf("safe installed snapshot not unchanged: %+v", before)
			}
			raw, err := privilegedFingerprint(context.Background(), target.Path)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(target.Path, relative)
			addSystemTestACL(t, path, "everyone allow write,writeattr,writesecurity")
			held, err := openSkillAbsoluteDir(filepath.Dir(path))
			if err != nil {
				t.Fatal(err)
			}
			info, _ := os.Lstat(path)
			entry, err := openSkillChild(held, filepath.Base(path), info.IsDir())
			held.Close()
			if err != nil {
				t.Fatal(err)
			}
			if err := validatePrivilegedAnchor(entry); err == nil {
				t.Fatal("fixture ACL is not unsafe under the helper policy")
			}
			entry.Close()
			if after, err := privilegedFingerprint(context.Background(), target.Path); err != nil || after != raw {
				t.Fatalf("security-only edit changed raw content/modes: %q, %v", after, err)
			}
			plan := oneTargetPlan(t, s, target.ID)
			if len(plan.Blockers) != 0 || !plan.AuthorizationRequired || plan.Skills.Changes[0].Operation != SkillReplaceSnapshot {
				t.Fatalf("unsafe installed snapshot bypassed authorization: %+v", plan)
			}
			if plan.Fingerprint == before.Fingerprint {
				t.Fatal("security edit absent from preview fingerprint")
			}
			if result := s.ApplyTargetPlans(context.Background(), []TargetPlan{before})[0]; result.Status != TargetApplyStale {
				t.Fatalf("old safe preview accepted after ACL change: %+v", result)
			}
		})
	}
}

func TestInstalledSystemReadOnlyACLRemainsUnchangedButInvalidatesPreview(t *testing.T) {
	s, target, _ := installedSystemFixture(t)
	before := oneTargetPlan(t, s, target.ID)
	addSystemTestACL(t, filepath.Join(target.Path, "review", "SKILL.md"), "everyone allow read,readattr,readsecurity")
	plan := oneTargetPlan(t, s, target.ID)
	if len(plan.Blockers) != 0 || plan.AuthorizationRequired || plan.Skills.Changes[0].Operation != SkillUnchanged {
		t.Fatalf("safe reader ACL lost the unchanged path: %+v", plan)
	}
	if plan.Fingerprint == before.Fingerprint {
		t.Fatal("read-only security change absent from preview fingerprint")
	}
	if result := s.ApplyTargetPlans(context.Background(), []TargetPlan{before})[0]; result.Status != TargetApplyStale {
		t.Fatalf("old preview accepted after reader-policy change: %+v", result)
	}
}

func TestSystemSecurityChangeAtHelperCapturePreservesNativeState(t *testing.T) {
	s, target, roots := installedSystemFixture(t)
	artifactWrite(t, target.Path, "obsolete", "retain on stale refusal", 0644)
	plan := oneTargetPlan(t, s, target.ID)
	changed := false
	s.privilegedWriter = privilegedWriterFunc(func(ctx context.Context, request PrivilegedRequest) error {
		transaction := privilegedTransaction{roots: roots, request: request, beforeCapture: func(source string) {
			if source == roots.Native {
				changed = true
				addSystemTestACL(t, filepath.Join(target.Path, "review", "SKILL.md"), "everyone allow write")
			}
		}}
		return transaction.apply(ctx, nil)
	})
	result := s.ApplyTargetPlans(context.Background(), []TargetPlan{plan})[0]
	if !changed || result.Status != TargetApplyStale {
		t.Fatalf("security edit at capture accepted: %+v", result)
	}
	if data, err := os.ReadFile(filepath.Join(target.Path, "obsolete")); err != nil || string(data) != "retain on stale refusal" {
		t.Fatalf("stale refusal changed native bytes: %q, %v", data, err)
	}
	if acl := privilegedTestACL(t, filepath.Join(target.Path, "review", "SKILL.md")); acl == "" {
		t.Fatal("stale refusal discarded outside ACL edit")
	}
}
