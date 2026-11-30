//go:build windows

package projectenv

import (
	"context"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestInstalledSystemUnsafeDACLRequiresAuthorization(t *testing.T) {
	for _, relative := range []string{".", "review", "review/SKILL.md", "review/tools", "review/tools/run.sh"} {
		t.Run(relative, func(t *testing.T) {
			s, target, _ := installedSystemFixture(t)
			before := oneTargetPlan(t, s, target.ID)
			if before.AuthorizationRequired {
				t.Fatal("safe snapshot already requires authorization")
			}
			owner, err := privilegedWindowsOwner()
			if err != nil {
				t.Fatal(err)
			}
			sd, err := windows.SecurityDescriptorFromString("O:" + owner + "D:P(A;OICI;FA;;;" + owner + ")(A;OICI;FA;;;SY)(A;OICI;GRGW;;;BU)")
			if err != nil {
				t.Fatal(err)
			}
			acl, _, err := sd.DACL()
			if err != nil {
				t.Fatal(err)
			}
			if err := windows.SetNamedSecurityInfo(filepath.Join(target.Path, relative), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
				t.Fatal(err)
			}
			plan := oneTargetPlan(t, s, target.ID)
			if len(plan.Blockers) != 0 || !plan.AuthorizationRequired || plan.Skills.Changes[0].Operation != SkillReplaceSnapshot || before.Fingerprint == plan.Fingerprint {
				t.Fatalf("unsafe DACL bypassed authorization: %+v", plan)
			}
			if result := s.ApplyTargetPlans(context.Background(), []TargetPlan{before})[0]; result.Status != TargetApplyStale {
				t.Fatalf("old preview accepted after DACL mutation: %+v", result)
			}
		})
	}
}

func TestInstalledSystemWindowsProductionOwnerPolicy(t *testing.T) {
	native, err := nativeSystemSkillsPath()
	if err != nil {
		t.Fatal(err)
	}
	strict, err := installedSystemPolicyFor(native)
	if err != nil || strict.windowsOwner != "" {
		t.Fatalf("production policy accepts ordinary owner: %+v, %v", strict, err)
	}
	s, target, _ := installedSystemFixture(t)
	_ = s
	owner, err := privilegedWindowsOwner()
	if err != nil {
		t.Fatal(err)
	}
	if owner == "BA" {
		t.Skip("elevated test fixture already has administrator ownership")
	}
	root, err := openTransactionDir(target.Path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	inspection, err := inspectInstalledSystemSecurity(context.Background(), root, strict)
	if err != nil || inspection.RootSafe || inspection.Safe["review"] {
		t.Fatalf("production validator accepted ordinary owner: %+v, %v", inspection, err)
	}
}
