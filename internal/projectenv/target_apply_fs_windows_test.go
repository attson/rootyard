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

// Break: read-only directory modes are changed using read handles that lack
// FILE_WRITE_ATTRIBUTES, so archive, restore, or transient cleanup fails.
func TestTransactionWindowsReadOnlyArchiveRestoreAndCleanup(t *testing.T) {
	root := t.TempDir()
	native := filepath.Join(root, "skills")
	if err := os.MkdirAll(filepath.Join(native, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(native, "nested", "skill.md"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(native, "nested"), native} {
		if err := os.Chmod(path, 0555); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err == nil && entry.IsDir() {
				_ = os.Chmod(path, 0700)
			}
			return nil
		})
	})
	paths := PathsForConfig(filepath.Join(root, "config.json"))
	manifest, err := captureArchive(context.Background(), paths, ArchiveManifest{
		ApplyID: "apply_windows", TargetID: "target_windows",
		Entries: []ArchiveEntry{{Provider: "skills", NativePath: native}},
	})
	if err != nil {
		t.Fatalf("archive read-only directories: %v", err)
	}
	if err := os.WriteFile(filepath.Join(native, "nested", "skill.md"), []byte("published"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := restoreArchiveProvider(context.Background(), paths, manifest, "skills", nil); err != nil {
		t.Fatalf("restore/cleanup read-only directories: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(native, "nested", "skill.md"))
	if err != nil || string(b) != "original" {
		t.Fatalf("restored content = %q, %v", b, err)
	}
	for _, path := range []string{native, filepath.Join(native, "nested"), filepath.Join(paths.Resources, filepath.FromSlash(manifest.Entries[0].StoredPath))} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm()&0200 != 0 {
			t.Fatalf("read-only mode lost at %s: %v, %v", path, info, err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if len(entry.Name()) >= len(".rootyard-") && entry.Name()[:len(".rootyard-")] == ".rootyard-" {
			t.Fatalf("transient entry leaked: %s", entry.Name())
		}
	}
}

func TestTransactionWindowsDirectoryChmodRejectsReplacedDirectory(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "directory")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	held, err := openSkillAbsoluteDir(path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if err := os.Rename(path, path+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := transactionChmodDirectory(held, 0555); err == nil {
		t.Fatal("chmod accepted a replaced directory")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0200 == 0 {
		t.Fatalf("replacement directory changed: %v, %v", info, err)
	}
}
