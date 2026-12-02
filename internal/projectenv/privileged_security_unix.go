//go:build !windows

package projectenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func requirePrivilegedIdentity() error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("system helper requires administrator identity")
	}
	return nil
}

// Production enters through requirePrivilegedIdentity. Internal tests run the
// same filesystem operations as their own simulated administrator in temp roots.
func privilegedOwner() (int, int) {
	if os.Geteuid() == 0 {
		return 0, 0
	}
	return os.Geteuid(), os.Getegid()
}

func validatePrivilegedAnchor(dir *os.File) error {
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	uid, _ := privilegedOwner()
	if !ok || int(stat.Uid) != uid || info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("system transaction parent is not administrator controlled: %s", dir.Name())
	}
	if err := validatePrivilegedACL(dir); err != nil {
		return fmt.Errorf("system transaction parent ACL is not private to administrators: %s: %w", dir.Name(), err)
	}
	return nil
}

func makePrivilegedDirectory(parent *os.File, name string, public bool, afterCreate ...func() error) (err error) {
	mode := os.FileMode(0700)
	if public {
		mode = 0755
	}
	if err := transactionMkdir(parent, name, 0700); err != nil {
		return err
	}
	// Native parents register immediately through the callback. Private scratch
	// creation has no outer compensation scope yet, so undo an empty failed one.
	defer func() {
		if err != nil && len(afterCreate) == 0 {
			err = errors.Join(err, transactionRemove(parent, name, true), syncTransactionDir(parent))
		}
	}()
	if len(afterCreate) > 0 {
		if err := afterCreate[0](); err != nil {
			return err
		}
	}
	dir, err := openSkillChild(parent, name, true)
	if err != nil {
		return err
	}
	defer dir.Close()
	uid, gid := privilegedOwner()
	if err := dir.Chown(uid, gid); err != nil {
		return err
	}
	if err := clearPrivilegedACL(dir); err != nil {
		return err
	}
	if err := dir.Chmod(mode); err != nil {
		return err
	}
	return syncTransactionDir(parent)
}

func securePrivilegedNativeParent(path string) error {
	dir, err := openTransactionDir(path, false)
	if err != nil {
		return err
	}
	defer dir.Close()
	uid, gid := privilegedOwner()
	if err := dir.Chown(uid, gid); err != nil {
		return err
	}
	if err := clearPrivilegedACL(dir); err != nil {
		return err
	}
	return dir.Chmod(0755)
}

func securePrivilegedTree(ctx context.Context, parent *os.File, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := transactionInfo(parent, name)
	if err != nil {
		return err
	}
	uid, gid := privilegedOwner()
	if info.Mode()&os.ModeSymlink != 0 {
		return unix.Fchownat(int(parent.Fd()), name, uid, gid, unix.AT_SYMLINK_NOFOLLOW)
	}
	if info.Mode().Perm()&0022 != 0 || info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
		return fmt.Errorf("unsafe system publication permissions: %s", name)
	}
	file, err := openSkillChild(parent, name, info.IsDir())
	if err != nil {
		return err
	}
	defer file.Close()
	if err := file.Chown(uid, gid); err != nil {
		return err
	}
	if err := clearPrivilegedACL(file); err != nil {
		return err
	}
	if err := file.Chmod(info.Mode()); err != nil {
		return err
	}
	if info.IsDir() {
		children, err := file.ReadDir(-1)
		if err != nil {
			return err
		}
		for _, child := range children {
			if err := securePrivilegedTree(ctx, file, child.Name()); err != nil {
				return err
			}
		}
	}
	return file.Sync()
}

// Reader identities come only from a helper-captured native/archive object.
// Staged ownership and ACLs never authorize additional readers.
func preservePrivilegedReadAccess(ctx context.Context, parent *os.File, destination, source string, recursive bool) error {
	dest, err := openSkillChild(parent, destination, true)
	if err != nil {
		return err
	}
	defer dest.Close()
	if source == "" {
		info, err := dest.Stat()
		if err != nil {
			return err
		}
		if info.Mode().Perm() != 0755 {
			return fmt.Errorf("fresh system root requires mode 0755")
		}
		return nil
	}
	original, err := openSkillChild(parent, source, true)
	if err != nil {
		return err
	}
	defer original.Close()
	var copyAccess func(*os.File, *os.File) error
	copyAccess = func(from, to *os.File) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := from.Stat()
		if err != nil {
			return err
		}
		current, err := to.Stat()
		if err != nil {
			return err
		}
		if info.Mode() != current.Mode() || info.Mode().Perm()&0022 != 0 || info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
			return fmt.Errorf("unsafe or changed system reader permissions: %s", from.Name())
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("system reader group unavailable")
		}
		uid, _ := privilegedOwner()
		if int(stat.Uid) != uid {
			return fmt.Errorf("system reader policy is not administrator owned: %s", from.Name())
		}
		if err := to.Chown(uid, int(stat.Gid)); err != nil {
			return err
		}
		if err := to.Chmod(info.Mode()); err != nil {
			return err
		}
		if err := copyPrivilegedReadACL(from, to); err != nil {
			return err
		}
		if recursive && info.IsDir() {
			children, err := from.ReadDir(-1)
			if err != nil {
				return err
			}
			for _, child := range children {
				info, err := transactionInfo(from, child.Name())
				if err != nil {
					return err
				}
				if info.Mode()&os.ModeSymlink != 0 {
					continue
				}
				input, err := openSkillChild(from, child.Name(), info.IsDir())
				if err != nil {
					return err
				}
				output, err := openSkillChild(to, child.Name(), info.IsDir())
				if err == nil {
					err = copyAccess(input, output)
					output.Close()
				}
				input.Close()
				if err != nil {
					return err
				}
			}
		}
		return to.Sync()
	}
	return copyAccess(original, dest)
}

func copyPrivilegedFileSecurity(parent *os.File, source, destination string) error {
	input, err := openSkillChild(parent, source, false)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("file ownership unavailable")
	}
	file, err := openSkillChild(parent, destination, false)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := file.Chown(int(stat.Uid), int(stat.Gid)); err != nil {
		return err
	}
	return file.Chmod(info.Mode())
}

func preservePrivilegedFileReadAccess(ctx context.Context, parent *os.File, destination, source string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := openSkillChild(parent, destination, false)
	if err != nil {
		return err
	}
	defer file.Close()
	if source == "" {
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if info.Mode().Perm() != 0644 && info.Mode().Perm() != 0600 {
			return fmt.Errorf("fresh system file requires mode 0644 or 0600")
		}
		return nil
	}
	original, err := openSkillChild(parent, source, false)
	if err != nil {
		return err
	}
	defer original.Close()
	if err := validatePrivilegedAnchor(original); err != nil {
		return err
	}
	info, err := original.Stat()
	if err != nil {
		return err
	}
	current, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || current.Mode() != info.Mode() {
		return fmt.Errorf("unsafe or changed native file permissions")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("native file group unavailable")
	}
	uid, _ := privilegedOwner()
	if err := file.Chown(uid, int(stat.Gid)); err != nil {
		return err
	}
	if err := file.Chmod(info.Mode()); err != nil {
		return err
	}
	if err := copyPrivilegedReadACL(original, file); err != nil {
		return err
	}
	return file.Sync()
}

func securePrivilegedSettingsFile(ctx context.Context, parent *os.File, name string) error {
	return securePrivilegedTree(ctx, parent, name)
}
