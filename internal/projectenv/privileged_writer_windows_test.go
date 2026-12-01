//go:build windows

package projectenv

import (
	"context"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Environment overrides must not widen the elevated helper's native authority.
// This reads the OS-known location only; it never launches runas or writes there.
func TestPrivilegedWindowsRootIgnoresEnvironmentOverrides(t *testing.T) {
	known, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ProgramData", t.TempDir())
	t.Setenv("TMP", t.TempDir())
	want := filepath.Join(known, "Codex", "skills")
	store := NewStore(filepath.Join(t.TempDir(), "config.json"))
	if store.targetPaths.SystemSkills != want {
		t.Fatalf("default Store trusted ProgramData override: %q; want %q", store.targetPaths.SystemSkills, want)
	}
	doc, err := store.Load(context.Background())
	if err != nil || doc.Config.Targets[1].Path != want {
		t.Fatalf("built-in target trusted ProgramData override: %+v, %v", doc, err)
	}
	got, err := nativeSystemSkillsPath()
	if err != nil || got != want {
		t.Fatalf("native system root = %q, %v; want %q", got, err, want)
	}
	config := filepath.Join(t.TempDir(), "config.json")
	writer := NewPrivilegedWriter(config).(*nativePrivilegedWriter)
	if writer.roots.Native != want {
		t.Fatalf("writer trusted an environment override: %q", writer.roots.Native)
	}
	roots, err := SystemHelperRoots(filepath.Join(PathsForConfig(config).Resources, "requests", "unused.json"))
	if err != nil || roots.Native != want {
		t.Fatalf("helper trusted an environment override: %+v, %v", roots, err)
	}
}

func TestPrivilegedWindowsArchiveRestoreRejectsCallerWriteRights(t *testing.T) {
	_, request := privilegedFixture(t)
	source := request.Operations[0].Source
	owner, err := privilegedWindowsOwner()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString("O:" + owner + "D:P(A;;FA;;;" + owner + ")(A;;GRGW;;;BU)")
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(filepath.Join(source, "new", "SKILL.md"), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
	parent, err := openTransactionDir(filepath.Dir(source), false)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	if err := preservePrivilegedReadAccess(context.Background(), parent, "", filepath.Base(source), true); err == nil {
		t.Fatal("archive with caller write access could be restored as the original object")
	}
}

func TestPrivilegedWindowsACLSeparatesPublicReadFromAdministratorControl(t *testing.T) {
	for _, public := range []bool{false, true} {
		sd, err := privilegedWindowsSD(public, "")
		if err != nil {
			t.Fatal(err)
		}
		control, _, err := sd.Control()
		if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
			t.Fatalf("inherited caller ACL remains enabled: %v, %v", control, err)
		}
		acl, _, err := sd.DACL()
		if err != nil {
			t.Fatal(err)
		}
		foundUsers := false
		for i := uint32(0); i < uint32(acl.AceCount); i++ {
			var ace *windows.ACCESS_ALLOWED_ACE
			if err := windows.GetAce(acl, i, &ace); err != nil {
				t.Fatal(err)
			}
			sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
			if sid.String() == "S-1-5-32-545" {
				foundUsers = true
				if ace.Mask != windows.GENERIC_READ|windows.GENERIC_EXECUTE {
					t.Fatalf("ordinary users have publication write/control rights: %#x", ace.Mask)
				}
			}
		}
		if foundUsers != public {
			t.Fatalf("ordinary reader access = %v, public = %v", foundUsers, public)
		}
	}
}
