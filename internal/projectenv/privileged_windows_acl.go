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
