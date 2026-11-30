//go:build darwin && cgo

package projectenv

import (
	"os/exec"
	"testing"
)

func TestPrivilegedAnchorRejectsExtendedACLReplacementRights(t *testing.T) {
	path := targetTestDirectory(t)
	cmd := exec.Command("/bin/chmod", "+a", "everyone allow delete_child,writeattr,writesecurity", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("temporary ACL setup: %v: %s", err, output)
	}
	dir, err := openTransactionDir(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := validatePrivilegedAnchor(dir); err == nil {
		t.Fatal("extended ACL allowed replacement of the protected transaction directory")
	}
}
