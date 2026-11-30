//go:build windows

package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// Runtime contract: a successful guard pins every ancestor until release, so
// Win32 operations cannot be redirected after no-reparse identity validation.
func TestTransactionWindowsGuardPinsAncestor(t *testing.T) {
	root := t.TempDir()
	parentPath := filepath.Join(root, "ancestor", "parent")
	if err := os.MkdirAll(parentPath, 0700); err != nil {
		t.Fatal(err)
	}
	parent, err := openSkillAbsoluteDir(parentPath)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	release, err := transactionParent(parent)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "ancestor"), filepath.Join(root, "moved")); err == nil {
		release()
		t.Fatal("ancestor renamed while transaction guard held")
	}
	release()
	if err := os.Rename(filepath.Join(root, "ancestor"), filepath.Join(root, "moved")); err != nil {
		t.Fatalf("guard did not release handles: %v", err)
	}
}

func TestTransactionWindowsGuardRejectsReplacedParent(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "parent")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	parent, err := openSkillAbsoluteDir(path)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	if err := os.Rename(path, path+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := transactionMkdir(parent, "escape", 0700); err == nil {
		t.Fatal("mutated replacement directory through stale parent")
	}
	if _, err := os.Stat(filepath.Join(path, "escape")); !os.IsNotExist(err) {
		t.Fatalf("replacement was touched: %v", err)
	}
}

// A relative directory link can be dangling inside the archive until its target
// is copied. Inferring its kind from that new location would create a file link.
func TestTransactionWindowsCopiesDirectorySymlinkKind(t *testing.T) {
	root := t.TempDir()
	sourcePath := filepath.Join(root, "source")
	destPath := filepath.Join(root, "archive")
	if err := os.MkdirAll(filepath.Join(sourcePath, "later"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(destPath, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("later", filepath.Join(sourcePath, "link")); err != nil {
		t.Skipf("symlink permission unavailable: %v", err)
	}
	source, err := openSkillAbsoluteDir(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	dest, err := openSkillAbsoluteDir(destPath)
	if err != nil {
		t.Fatal(err)
	}
	defer dest.Close()
	if err := copyTransactionEntry(context.Background(), source, "link", dest, "link"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(destPath, "link"))
	if err != nil {
		t.Fatal(err)
	}
	data := info.Sys().(*syscall.Win32FileAttributeData)
	if data.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		t.Fatal("directory symlink was converted to file symlink")
	}
}
