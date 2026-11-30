//go:build darwin && cgo

package projectenv

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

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
