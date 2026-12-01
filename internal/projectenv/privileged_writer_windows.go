//go:build windows

package projectenv

import (
	"context"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"unsafe"
)

type shellExecuteInfo struct {
	Size                              uint32
	Mask                              uint32
	Window                            windows.Handle
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance                          windows.Handle
	IDList                            unsafe.Pointer
	Class                             *uint16
	ClassKey                          windows.Handle
	HotKey                            uint32
	Icon                              windows.Handle
	Process                           windows.Handle
}

var shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

func nativeSystemSkillsPath() (string, error) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return "", fmt.Errorf("resolve platform ProgramData directory: %w", err)
	}
	return filepath.Join(root, "Codex", "skills"), nil
}

func launchPrivilegedHelper(ctx context.Context, executable string, args []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(executable)
	if err != nil {
		return err
	}
	parameters, err := windows.UTF16PtrFromString(encodeWindowsArgv(args))
	if err != nil {
		return err
	}
	info := shellExecuteInfo{Mask: 0x40 | 0x100, Verb: verb, File: file, Parameters: parameters, Show: 0}
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, callErr := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		if callErr == windows.ERROR_CANCELLED || callErr == windows.ERROR_ACCESS_DENIED {
			return newError(ErrAuthorizationDenied, "system authorization denied", "")
		}
		return callErr
	}
	if info.Process == 0 {
		return fmt.Errorf("authorized helper process handle missing")
	}
	defer windows.CloseHandle(info.Process)
	if _, err := windows.WaitForSingleObject(info.Process, windows.INFINITE); err != nil {
		return err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.Process, &code); err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("system helper exited with code %d", code)
	}
	return nil
}
func transactionRenameBetween(from *os.File, source string, to *os.File, destination string) error {
	release, err := transactionParent(from)
	if err != nil {
		return err
	}
	defer release()
	releaseTo, err := transactionParent(to)
	if err != nil {
		return err
	}
	defer releaseTo()
	src, err := windows.UTF16PtrFromString(filepath.Join(from.Name(), source))
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(filepath.Join(to.Name(), destination))
	if err != nil {
		return err
	}
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_WRITE_THROUGH)
}
func rewritePrivateResult(root *os.File, name string, data []byte) error {
	release, err := transactionParent(root)
	if err != nil {
		return err
	}
	defer release()
	path, err := windows.UTF16PtrFromString(filepath.Join(root.Name(), name))
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(path, windows.GENERIC_WRITE|windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	file, err := checkedSkillHandle(handle, filepath.Join(root.Name(), name), false)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid result file")
	}
	if err := validatePrivateFile(root, file); err != nil {
		return err
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	return file.Sync()
}

// Windows has no POSIX 0600/0700 bits. The equivalent is a protected DACL
// granting access only to the owning user, SYSTEM and Administrators.
func securePrivateDirectory(dir *os.File) error {
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir.Name(), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
func validatePrivateDirectory(dir *os.File) error { return validatePrivateACL(dir) }
func validatePrivateACL(file *os.File) error {
	sd, err := windows.GetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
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
	if acl == nil || acl.AceCount == 0 {
		return fmt.Errorf("private DACL required")
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return err
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || (!sid.Equals(owner) && sid.String() != "S-1-5-18" && sid.String() != "S-1-5-32-544") {
			return fmt.Errorf("request/result ACL is not private")
		}
	}
	return nil
}
func validatePrivateFile(root, file *os.File) error {
	if err := validatePrivateACL(file); err != nil {
		return err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &info); err != nil {
		return err
	}
	if info.NumberOfLinks != 1 {
		return fmt.Errorf("request/result must be singly linked")
	}
	rootSD, err := windows.GetSecurityInfo(windows.Handle(root.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	fileSD, err := windows.GetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := rootSD.Owner()
	if err != nil {
		return err
	}
	fileOwner, _, err := fileSD.Owner()
	if err != nil {
		return err
	}
	if !owner.Equals(fileOwner) {
		return fmt.Errorf("request/result owner mismatch")
	}
	return nil
}
