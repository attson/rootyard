//go:build (!darwin && !linux && !windows) || (darwin && !cgo)

package projectenv

import (
	"fmt"
	"os"
)

func clearPrivilegedACL(*os.File) error {
	return fmt.Errorf("system ACL handling is unavailable in this build")
}

func validatePrivilegedACL(file *os.File) error { return clearPrivilegedACL(file) }

func copyPrivilegedReadACL(source, destination *os.File) error { return clearPrivilegedACL(source) }

func readSystemACL(file *os.File) ([]byte, bool, error) {
	return nil, false, clearPrivilegedACL(file)
}
