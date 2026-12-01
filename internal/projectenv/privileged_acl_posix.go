package projectenv

import (
	"encoding/binary"
	"fmt"
)

// Linux POSIX ACL xattr version 2 uses an eight-byte entry after its header.
// Only the administrator owner entry may grant mutation rights.
func validatePrivilegedPOSIXReadACL(data []byte) error {
	if len(data) < 28 || (len(data)-4)%8 != 0 || binary.LittleEndian.Uint32(data) != 2 {
		return fmt.Errorf("invalid POSIX ACL encoding")
	}
	counts := map[uint16]int{}
	named := false
	for offset := 4; offset < len(data); offset += 8 {
		tag := binary.LittleEndian.Uint16(data[offset:])
		permissions := binary.LittleEndian.Uint16(data[offset+2:])
		if permissions&^uint16(7) != 0 {
			return fmt.Errorf("unknown POSIX ACL permission")
		}
		switch tag {
		case 1: // ACL_USER_OBJ: owner is always the administrator at publication.
		case 2, 8: // ACL_USER, ACL_GROUP.
			named = true
			if permissions&2 != 0 {
				return fmt.Errorf("POSIX ACL grants non-owner write access")
			}
		case 4, 16, 32: // ACL_GROUP_OBJ, ACL_MASK, ACL_OTHER.
			if permissions&2 != 0 {
				return fmt.Errorf("POSIX ACL grants non-owner write access")
			}
		default:
			return fmt.Errorf("unknown POSIX ACL entry")
		}
		counts[tag]++
	}
	if counts[1] != 1 || counts[4] != 1 || counts[32] != 1 || counts[16] > 1 || (named && counts[16] != 1) {
		return fmt.Errorf("incomplete POSIX ACL")
	}
	return nil
}
