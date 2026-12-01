package projectenv

func privilegedWindowsCreationOwnerSafe(owner string) bool {
	return owner == "S-1-5-32-544" || owner == "S-1-5-18"
}

func privilegedWindowsParentACEKnown(kind uint8) bool {
	// Basic ACCESS_ALLOWED_ACE and ACCESS_DENIED_ACE are the only layouts
	// validated by the helper. Object/callback grants must never be skipped.
	return kind == 0 || kind == 1
}

// Windows access-mask policy is platform independent so the rights that protect
// a system parent can be regression tested without requesting elevation.
func unsafeWindowsSystemParentAccess(mask uint32) bool {
	const (
		fileWriteData   = 0x00000002
		fileWriteEA     = 0x00000010
		fileDeleteChild = 0x00000040
		fileWriteAttrs  = 0x00000100
		deleteObject    = 0x00010000
		writeDAC        = 0x00040000
		writeOwner      = 0x00080000
		genericAll      = 0x10000000
		genericWrite    = 0x40000000
	)
	return mask&(fileWriteData|fileWriteEA|fileDeleteChild|fileWriteAttrs|deleteObject|writeDAC|writeOwner|genericAll|genericWrite) != 0
}

type systemWindowsACE struct {
	kind, flags uint8
	mask        uint32
	sid         string
}

// Installed files/directories also reject APPEND_DATA/ADD_SUBDIRECTORY, which
// the helper's ancestor policy permits for unrelated sibling directories.
func safeWindowsSystemSnapshotPolicy(owner string, entries []systemWindowsACE, simulatedOwner string) bool {
	administrator := func(sid string) bool {
		return privilegedWindowsCreationOwnerSafe(sid) || (simulatedOwner != "" && sid == simulatedOwner)
	}
	if !administrator(owner) {
		return false
	}
	const readMask = uint32(0x80000000 | 0x20000000 | 0x00100000 | 0x00020000 | 0x00000001 | 0x00000008 | 0x00000020 | 0x00000080)
	for _, entry := range entries {
		if !privilegedWindowsParentACEKnown(entry.kind) || entry.flags & ^uint8(0x1f) != 0 {
			return false
		}
		if entry.kind == 1 || administrator(entry.sid) {
			continue
		}
		// Inherit-only mutation grants are unsafe for installed directories,
		// even if they do not apply to the directory object itself.
		if entry.mask & ^readMask != 0 {
			return false
		}
	}
	return true
}
