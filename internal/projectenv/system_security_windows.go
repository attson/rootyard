//go:build windows

package projectenv

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func installedSystemOwnerPolicy(simulated bool) (installedSystemPolicy, error) {
	policy := installedSystemPolicy{}
	if simulated {
		owner, err := privilegedWindowsOwner()
		if err != nil {
			return policy, err
		}
		policy.windowsOwner = owner
	}
	return policy, nil
}

func installedSystemSpecialSecurity(info os.FileInfo) string {
	return systemSecurityJSON([]any{uint32(info.Mode()), "unsupported-entry"})
}

func installedSystemEntrySecurity(file *os.File, info os.FileInfo, policy installedSystemPolicy) (string, bool) {
	sd, err := windows.GetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return systemSecurityJSON([]any{uint32(info.Mode()), err.Error()}), false
	}
	metadata := systemSecurityJSON([]any{uint32(info.Mode()), sd.String()})
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return metadata, false
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		return metadata, false
	}
	entries := make([]systemWindowsACE, 0, acl.AceCount)
	for index := uint32(0); index < uint32(acl.AceCount); index++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, index, &ace) != nil || !privilegedWindowsParentACEKnown(ace.Header.AceType) || ace.Header.AceSize < 16 {
			return metadata, false
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if 8+sid.Len() > int(ace.Header.AceSize) || !sid.IsValid() {
			return metadata, false
		}
		entries = append(entries, systemWindowsACE{kind: ace.Header.AceType, flags: ace.Header.AceFlags, mask: uint32(ace.Mask), sid: sid.String()})
	}
	return metadata, safeWindowsSystemSnapshotPolicy(owner.String(), entries, policy.windowsOwner)
}
