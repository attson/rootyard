//go:build linux

package projectenv

import (
	"encoding/json"
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func clearPrivilegedACL(file *os.File) error {
	for _, name := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		if err := unix.Fremovexattr(int(file.Fd()), name); err != nil && !errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) {
			return err
		}
	}
	return nil
}

func validatePrivilegedACL(file *os.File) error {
	for _, name := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		if _, err := readPrivilegedPOSIXACL(file, name); err != nil {
			return err
		}
	}
	return nil
}

func readPrivilegedPOSIXACL(file *os.File, name string) ([]byte, error) {
	data, err := readRawPOSIXACL(file, name)
	if errors.Is(err, unix.ENOTSUP) {
		return nil, nil
	}
	if err != nil || len(data) == 0 {
		return data, err
	}
	if err := validatePrivilegedPOSIXReadACL(data); err != nil {
		return nil, err
	}
	return data, nil
}

func readRawPOSIXACL(file *os.File, name string) ([]byte, error) {
	data := make([]byte, 65536) // Linux's maximum xattr value size.
	size, err := unix.Fgetxattr(int(file.Fd()), name, data)
	if errors.Is(err, unix.ENODATA) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return data[:size], nil
}

func readSystemACL(file *os.File) ([]byte, bool, error) {
	var values [][]byte
	safe := true
	for _, name := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		data, err := readRawPOSIXACL(file, name)
		if err != nil {
			return nil, false, err
		}
		values = append(values, data)
		if len(data) > 0 && validatePrivilegedPOSIXReadACL(data) != nil {
			safe = false
		}
	}
	data, err := json.Marshal(values)
	return data, safe, err
}

func copyPrivilegedReadACL(source, destination *os.File) error {
	for _, name := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		data, err := readPrivilegedPOSIXACL(source, name)
		if err != nil {
			return err
		}
		if len(data) == 0 {
			err = unix.Fremovexattr(int(destination.Fd()), name)
			if errors.Is(err, unix.ENODATA) || errors.Is(err, unix.ENOTSUP) {
				err = nil
			}
		} else {
			err = unix.Fsetxattr(int(destination.Fd()), name, data, 0)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
