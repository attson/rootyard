//go:build !windows

package projectenv

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func transactionChmodDirectory(dir *os.File, mode os.FileMode) error {
	return dir.Chmod(mode)
}

func transactionMkdir(parent *os.File, name string, mode os.FileMode) error {
	return unix.Mkdirat(int(parent.Fd()), name, uint32(mode.Perm()))
}

func transactionCreate(parent *os.File, name string, mode os.FileMode) (*os.File, error) {
	fd, err := unix.Openat(int(parent.Fd()), name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, uint32(mode.Perm()))
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), filepath.Join(parent.Name(), name)), nil
}

func transactionRename(parent *os.File, old, next string) error {
	return unix.Renameat(int(parent.Fd()), old, int(parent.Fd()), next)
}

func transactionRemove(parent *os.File, name string, directory bool) error {
	flags := 0
	if directory {
		flags = unix.AT_REMOVEDIR
	}
	return unix.Unlinkat(int(parent.Fd()), name, flags)
}

func transactionSymlink(parent *os.File, name, target string) error {
	return unix.Symlinkat(target, int(parent.Fd()), name)
}

func transactionArchiveLink(parent *os.File, name, target string, source os.FileInfo) error {
	if err := transactionSymlink(parent, name, target); err != nil {
		return err
	}
	mode := source.Mode()
	info, err := transactionInfo(parent, name)
	if err != nil {
		return err
	}
	if info.Mode() == mode {
		return nil
	}
	return unix.Fchmodat(int(parent.Fd()), name, uint32(mode.Perm()), unix.AT_SYMLINK_NOFOLLOW)
}

func transactionReadlink(parent *os.File, name string) (string, error) {
	for size := 256; size <= 1<<20; size *= 2 {
		b := make([]byte, size)
		n, err := unix.Readlinkat(int(parent.Fd()), name, b)
		if err != nil {
			return "", err
		}
		if n < len(b) {
			return string(b[:n]), nil
		}
	}
	return "", newError(ErrSkillArchiveFailed, "symlink target is too long", name)
}
