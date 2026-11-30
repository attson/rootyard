//go:build !windows

package projectenv

import (
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"syscall"
)

func nativeSystemSkillsPath() (string, error) { return "/etc/codex/skills", nil }

func rewritePrivateResult(root *os.File, name string, data []byte) error {
	fd, err := unix.Openat(int(root.Fd()), name, unix.O_WRONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), filepath.Join(root.Name(), name))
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
	if err := file.Sync(); err != nil {
		return err
	}
	return syncTransactionDir(root)
}

func securePrivateDirectory(dir *os.File) error { return validatePrivateDirectory(dir) }
func validatePrivateDirectory(dir *os.File) error {
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 {
		return fmt.Errorf("request root must have mode 0700")
	}
	return nil
}
func validatePrivateFile(root, file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	parent, err := root.Stat()
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	owner, ownerOK := parent.Sys().(*syscall.Stat_t)
	if !ok || !ownerOK || stat.Nlink != 1 || stat.Uid != owner.Uid || info.Mode().Perm() != 0600 {
		return fmt.Errorf("request/result must be private, singly linked, and owned by request root owner")
	}
	return nil
}
