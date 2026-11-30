//go:build windows

package projectenv

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// Environment overrides must not widen the elevated helper's native authority.
// This reads the OS-known location only; it never launches runas or writes there.
func TestPrivilegedWindowsRootIgnoresEnvironmentOverrides(t *testing.T) {
	known, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ProgramData", t.TempDir())
	t.Setenv("TMP", t.TempDir())
	want := filepath.Join(known, "Codex", "skills")
	got, err := nativeSystemSkillsPath()
	if err != nil || got != want {
		t.Fatalf("native system root = %q, %v; want %q", got, err, want)
	}
	config := filepath.Join(t.TempDir(), "config.json")
	writer := NewPrivilegedWriter(config).(*nativePrivilegedWriter)
	if writer.roots.Native != want {
		t.Fatalf("writer trusted an environment override: %q", writer.roots.Native)
	}
	roots, err := SystemHelperRoots(filepath.Join(PathsForConfig(config).Resources, "requests", "unused.json"))
	if err != nil || roots.Native != want {
		t.Fatalf("helper trusted an environment override: %+v, %v", roots, err)
	}
}
