package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Break: recovery fingerprints require parseable TOML, confuse absent and empty
// files, or follow links to data outside the checked native configuration path.
func TestNativeFileStateFingerprintReadsRawStateWithoutFollowingLinks(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "config.toml")
	absent, err := nativeFileStateFingerprint(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	empty, err := nativeFileStateFingerprint(context.Background(), path)
	if err != nil || empty == absent {
		t.Fatalf("absent and empty conflated: %q, %q, %v", absent, empty, err)
	}
	if err := os.WriteFile(path, []byte("model = [broken\n\x00"), 0600); err != nil {
		t.Fatal(err)
	}
	malformed, err := nativeFileStateFingerprint(context.Background(), path)
	if err != nil || malformed == empty || malformed == absent {
		t.Fatalf("raw malformed content rejected or ignored: %q, %v", malformed, err)
	}
	if err := os.Rename(path, path+"-outside"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+"-outside", path); err != nil {
		t.Skipf("symlink permission unavailable: %v", err)
	}
	if _, err := nativeFileStateFingerprint(context.Background(), path); err == nil {
		t.Fatal("raw-state reader followed a configuration symlink")
	}
}
