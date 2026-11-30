//go:build windows

package projectenv

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Pin the complete checked ancestor chain without delete sharing. A Win32
// mutation remains bound to this directory until the returned release runs;
// no ancestor can be renamed or replaced between verification and the call.
func transactionParent(parent *os.File) (func(), error) {
	held, err := parent.Stat()
	if err != nil {
		return nil, err
	}
	volume := filepath.VolumeName(parent.Name())
	current, err := openSkillAbsoluteDir(volume + `\`)
	if err != nil {
		return nil, err
	}
	chain := []*os.File{current}
	release := func() {
		for i := len(chain) - 1; i >= 0; i-- {
			_ = chain[i].Close()
		}
	}
	for _, part := range strings.Split(filepath.ToSlash(strings.TrimPrefix(filepath.Clean(parent.Name()), volume)), "/") {
		if part == "" {
			continue
		}
		objectName, err := windows.NewNTUnicodeString(part)
		if err != nil {
			release()
			return nil, err
		}
		attributes := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(current.Fd()), ObjectName: objectName, Attributes: windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE}
		attributes.Length = uint32(unsafe.Sizeof(attributes))
		var handle windows.Handle
		var status windows.IO_STATUS_BLOCK
		err = windows.NtCreateFile(&handle, windows.FILE_GENERIC_READ, &attributes, &status, nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, windows.FILE_OPEN, windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT|windows.FILE_OPEN_FOR_BACKUP_INTENT, 0, 0)
		if err != nil {
			release()
			return nil, err
		}
		next, err := checkedSkillHandle(handle, filepath.Join(current.Name(), part), true)
		if err != nil {
			release()
			return nil, err
		}
		chain = append(chain, next)
		current = next
	}
	info, err := current.Stat()
	if err != nil {
		release()
		return nil, err
	}
	if !os.SameFile(held, info) {
		release()
		return nil, newError(ErrSkillLinkUnsafe, "transaction directory changed", parent.Name())
	}
	return release, nil
}

// Read helpers intentionally lack write access. Pin the checked ancestor chain
// while opening a separate attribute-mutation handle to this exact directory.
func transactionChmodDirectory(dir *os.File, mode os.FileMode) error {
	release, err := transactionParent(dir)
	if err != nil {
		return err
	}
	defer release()
	held, err := dir.Stat()
	if err != nil {
		return err
	}
	path, err := windows.UTF16PtrFromString(dir.Name())
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(path, windows.FILE_READ_ATTRIBUTES|windows.FILE_WRITE_ATTRIBUTES|windows.SYNCHRONIZE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	mutation, err := checkedSkillHandle(handle, dir.Name(), true)
	if err != nil {
		return err
	}
	defer mutation.Close()
	current, err := mutation.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(held, current) {
		return newError(ErrSkillLinkUnsafe, "transaction directory changed", dir.Name())
	}
	return mutation.Chmod(mode)
}

func transactionMkdir(parent *os.File, name string, mode os.FileMode) error {
	release, err := transactionParent(parent)
	if err != nil {
		return err
	}
	defer release()
	return os.Mkdir(filepath.Join(parent.Name(), name), mode)
}
func transactionCreate(parent *os.File, name string, mode os.FileMode) (*os.File, error) {
	release, err := transactionParent(parent)
	if err != nil {
		return nil, err
	}
	defer release()
	return os.OpenFile(filepath.Join(parent.Name(), name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
}
func transactionRename(parent *os.File, old, next string) error {
	release, err := transactionParent(parent)
	if err != nil {
		return err
	}
	defer release()
	src, err := windows.UTF16PtrFromString(filepath.Join(parent.Name(), old))
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(filepath.Join(parent.Name(), next))
	if err != nil {
		return err
	}
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
func transactionRemove(parent *os.File, name string, _ bool) error {
	release, err := transactionParent(parent)
	if err != nil {
		return err
	}
	defer release()
	return os.Remove(filepath.Join(parent.Name(), name))
}
func transactionSymlink(parent *os.File, name, target string) error {
	release, err := transactionParent(parent)
	if err != nil {
		return err
	}
	defer release()
	return os.Symlink(target, filepath.Join(parent.Name(), name))
}
func transactionReadlink(parent *os.File, name string) (string, error) {
	release, err := transactionParent(parent)
	if err != nil {
		return "", err
	}
	defer release()
	return os.Readlink(filepath.Join(parent.Name(), name))
}

func transactionArchiveLink(parent *os.File, name, target string, source os.FileInfo) error {
	release, err := transactionParent(parent)
	if err != nil {
		return err
	}
	defer release()
	path, err := windows.UTF16PtrFromString(filepath.Join(parent.Name(), name))
	if err != nil {
		return err
	}
	raw, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	flags := uint32(2) // SYMBOLIC_LINK_FLAG_ALLOW_UNPRIVILEGED_CREATE (Developer Mode).
	if data, ok := source.Sys().(*syscall.Win32FileAttributeData); ok && data.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		flags |= windows.SYMBOLIC_LINK_FLAG_DIRECTORY
	}
	if err = windows.CreateSymbolicLink(path, raw, flags); err == windows.ERROR_INVALID_PARAMETER {
		err = windows.CreateSymbolicLink(path, raw, flags&^2)
	}
	if err != nil {
		return err
	}
	if source.Mode().Perm()&0200 != 0 {
		return nil
	}
	// Set a read-only link's own attributes through a no-follow handle.
	handle, err := windows.CreateFile(path, windows.FILE_WRITE_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	var basic struct {
		Creation, Access, Write, Change int64
		Attributes, Padding             uint32
	}
	basic.Attributes = windows.FILE_ATTRIBUTE_READONLY
	return windows.SetFileInformationByHandle(handle, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic)))
}
