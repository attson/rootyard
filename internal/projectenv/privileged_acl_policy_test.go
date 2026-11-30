package projectenv

import (
	"encoding/hex"
	"testing"
)

func TestPrivilegedPOSIXReadACLPolicy(t *testing.T) {
	// Linux xattr v2: owner rwx; named uid 1001 r--; group r-x;
	// mask r-x; other ---. UID/GID fields for non-named entries are -1.
	read, err := hex.DecodeString("02000000" + "01000700ffffffff" + "02000400e9030000" + "04000500ffffffff" + "10000500ffffffff" + "20000000ffffffff")
	if err != nil {
		t.Fatal(err)
	}
	if err := validatePrivilegedPOSIXReadACL(read); err != nil {
		t.Fatalf("read-only named ACL rejected: %v", err)
	}
	for name, index := range map[string]int{"named-user-write": 14, "group-write": 22, "mask-write": 30, "other-write": 38} {
		t.Run(name, func(t *testing.T) {
			data := append([]byte{}, read...)
			data[index] |= 2
			if validatePrivilegedPOSIXReadACL(data) == nil {
				t.Fatal("mutation-capable POSIX ACL accepted")
			}
		})
	}
	for _, data := range [][]byte{{}, {2, 0, 0, 0}, {2, 0, 0, 0, 1}, {3, 0, 0, 0}} {
		if validatePrivilegedPOSIXReadACL(data) == nil {
			t.Fatalf("malformed ACL accepted: %x", data)
		}
	}
}
