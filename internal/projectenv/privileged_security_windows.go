//go:build windows

package projectenv

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

func requirePrivilegedIdentity() error {
	token := windows.GetCurrentProcessToken()
	if !token.IsElevated() {
		return fmt.Errorf("system helper requires an elevated administrator token")
	}
	// Directory traversal privileges can bypass a private parent's DACL. Each
	// copied child must therefore have an administrator owner from creation,
	// before its final explicit security descriptor is installed.
	var data [128]byte // TOKEN_OWNER pointer plus the maximum 68-byte Windows SID.
	var size uint32
	if err := windows.GetTokenInformation(token, windows.TokenOwner, &data[0], uint32(len(data)), &size); err != nil {
		return err
	}
	if size < uint32(unsafe.Sizeof(uintptr(0))) {
		return fmt.Errorf("system helper token creation owner is unavailable")
	}
	owner := *(**windows.SID)(unsafe.Pointer(&data[0]))
	if owner == nil || !privilegedWindowsCreationOwnerSafe(owner.String()) {
		return fmt.Errorf("system helper requires an administrator default creation owner")
	}
	return nil
}

func privilegedWindowsOwner() (string, error) {
	token := windows.GetCurrentProcessToken()
	if token.IsElevated() {
		return "BA", nil
	}
	// Internal temp-root tests simulate the administrator as the test process.
	// The exported helper entry point rejects this non-elevated identity.
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}

func privilegedWindowsSD(public bool, reader string) (*windows.SECURITY_DESCRIPTOR, error) {
	owner, err := privilegedWindowsOwner()
	if err != nil {
		return nil, err
	}
	sddl := "O:" + owner + "D:P(A;OICI;FA;;;" + owner + ")(A;OICI;FA;;;SY)"
	if public {
		sddl += "(A;OICI;GRGX;;;BU)"
	}
	if reader != "" {
		sddl += "(A;;GR;;;" + reader + ")"
	}
	return windows.SecurityDescriptorFromString(sddl)
}

func validatePrivilegedAnchor(dir *os.File) error {
	sd, err := windows.GetSecurityInfo(windows.Handle(dir.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	want, err := privilegedWindowsOwner()
	if err != nil {
		return err
	}
	admin, err := windows.StringToSid("S-1-5-32-544")
	if err != nil {
		return err
	}
	if !owner.Equals(admin) && owner.String() != "S-1-5-18" && owner.String() != want {
		return fmt.Errorf("system parent is not administrator owned")
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		return fmt.Errorf("system parent DACL unavailable: %v", err)
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return err
		}
		if !privilegedWindowsParentACEKnown(ace.Header.AceType) {
			return fmt.Errorf("system parent has an unsupported access-control entry")
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
			continue
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if sid.Equals(admin) || sid.String() == "S-1-5-18" || sid.String() == want {
			continue
		}
		if unsafeWindowsSystemParentAccess(uint32(ace.Mask)) {
			return fmt.Errorf("system parent grants non-administrator replacement rights")
		}
	}
	return nil
}

func makePrivilegedDirectory(parent *os.File, name string, public bool, afterCreate ...func() error) error {
	release, err := transactionParent(parent)
	if err != nil {
		return err
	}
	defer release()
	sd, err := privilegedWindowsSD(public, "")
	if err != nil {
		return err
	}
	path, err := windows.UTF16PtrFromString(filepath.Join(parent.Name(), name))
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	if err := windows.CreateDirectory(path, &sa); err != nil {
		return err
	}
	if len(afterCreate) > 0 {
		return afterCreate[0]()
	}
	return nil
}

func setPrivilegedWindowsSecurity(path string, public bool, reader string) error {
	sd, err := privilegedWindowsSD(public, reader)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	encoded, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(encoded, windows.WRITE_DAC|windows.WRITE_OWNER|windows.READ_CONTROL, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	return windows.SetSecurityInfo(handle, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, owner, nil, acl, nil)
}

func securePrivilegedNativeParent(path string) error {
	dir, err := openTransactionDir(path, false)
	if err != nil {
		return err
	}
	defer dir.Close()
	release, err := transactionParent(dir)
	if err != nil {
		return err
	}
	defer release()
	return setPrivilegedWindowsSecurity(path, true, "")
}

func securePrivilegedTree(ctx context.Context, parent *os.File, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := transactionInfo(parent, name)
	if err != nil {
		return err
	}
	path := filepath.Join(parent.Name(), name)
	if err := setPrivilegedWindowsSecurity(path, true, ""); err != nil {
		return err
	}
	if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		dir, err := openSkillChild(parent, name, true)
		if err != nil {
			return err
		}
		defer dir.Close()
		children, err := dir.ReadDir(-1)
		if err != nil {
			return err
		}
		for _, child := range children {
			if err := securePrivilegedTree(ctx, dir, child.Name()); err != nil {
				return err
			}
		}
	}
	return nil
}

// New Windows snapshots retain their explicit administrator/Users DACL.
// Exact rollback publishes the captured original, so verify its owner/DACL at
// every entry first, including reparse-point handles without following links.
func preservePrivilegedReadAccess(ctx context.Context, parent *os.File, _, source string, recursive bool) error {
	if !recursive {
		return nil
	}
	var validate func(*os.File, string) error
	validate = func(dir *os.File, name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		release, err := transactionParent(dir)
		if err != nil {
			return err
		}
		defer release()
		info, err := transactionInfo(dir, name)
		if err != nil {
			return err
		}
		path := filepath.Join(dir.Name(), name)
		wide, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return err
		}
		handle, err := windows.CreateFile(wide, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES|windows.FILE_LIST_DIRECTORY, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if err != nil {
			return err
		}
		file := os.NewFile(uintptr(handle), path)
		defer file.Close()
		opened, err := file.Stat()
		if err != nil {
			return err
		}
		if !os.SameFile(info, opened) || info.Mode() != opened.Mode() {
			return newError(ErrStalePlan, "archive identity changed while validating access", path)
		}
		if err := validatePrivilegedAnchor(file); err != nil {
			return err
		}
		if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			entries, err := file.ReadDir(-1)
			if err != nil {
				return err
			}
			for _, entry := range entries {
				if err := validate(file, entry.Name()); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return validate(parent, source)
}

func copyPrivilegedFileSecurity(parent *os.File, source, destination string) error {
	file, err := openSkillChild(parent, source, false)
	if err != nil {
		return err
	}
	defer file.Close()
	sd, err := windows.GetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	return setPrivilegedWindowsSecurity(filepath.Join(parent.Name(), destination), false, owner.String())
}

func securePrivilegedSettingsFile(ctx context.Context, parent *os.File, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return setPrivilegedWindowsSecurity(filepath.Join(parent.Name(), name), false, "")
}
func preservePrivilegedFileReadAccess(ctx context.Context, parent *os.File, destination, source string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if source == "" {
		return setPrivilegedWindowsSecurity(filepath.Join(parent.Name(), destination), true, "")
	}
	original, err := openSkillChild(parent, source, false)
	if err != nil {
		return err
	}
	defer original.Close()
	if err := validatePrivilegedAnchor(original); err != nil {
		return err
	}
	sd, err := windows.GetSecurityInfo(windows.Handle(original.Fd()), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		return fmt.Errorf("native file DACL unavailable: %v", err)
	}
	release, err := transactionParent(parent)
	if err != nil {
		return err
	}
	defer release()
	return windows.SetNamedSecurityInfo(filepath.Join(parent.Name(), destination), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
