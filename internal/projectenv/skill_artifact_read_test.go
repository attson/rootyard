package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Break: reopening a path after validating it redirects an in-flight read when
// a concurrent process replaces the held directory with an outside symlink.
func TestSkillArtifactReadRemainsAnchoredDuringConcurrentParentSwap(t *testing.T) {
	s := artifactStore(t)
	source := artifactFixture(t)
	artifactWrite(t, source, "references/note", "original", 0644)
	resource, _, err := s.Import(context.Background(), source, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, parent := range []string{"skills", "artifact", "nested"} {
		t.Run(parent, func(t *testing.T) {
			root, err := openSkillReadRoot(s.paths)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			held := root
			replaced := s.paths.Skills
			relative := resource.ID + "/references/note"
			if parent != "skills" {
				held, err = openSkillChild(root, resource.ID, true)
				if err != nil {
					t.Fatal(err)
				}
				defer held.Close()
				replaced = filepath.Join(s.paths.Skills, resource.ID)
				relative = "references/note"
			}
			if parent == "nested" {
				held, err = openSkillChild(held, "references", true)
				if err != nil {
					t.Fatal(err)
				}
				defer held.Close()
				replaced = filepath.Join(replaced, "references")
				relative = "note"
			}
			t.Cleanup(func() {
				if _, err := os.Lstat(replaced + "-original"); os.IsNotExist(err) {
					return
				}
				if err := os.Remove(replaced); err != nil && !os.IsNotExist(err) {
					t.Error(err)
				}
				if err := os.Rename(replaced+"-original", replaced); err != nil {
					t.Error(err)
				}
			})
			outside := t.TempDir()
			artifactWrite(t, outside, relative, "outside secret", 0644)
			start := make(chan struct{})
			done := make(chan error, 1)
			go func() {
				<-start
				if err := os.Rename(replaced, replaced+"-original"); err != nil {
					done <- err
					return
				}
				done <- os.Symlink(outside, replaced)
			}()
			close(start)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			// The swap happens after the real handle was acquired, before child opens.
			// Reading by its original pathname here would disclose the outside bytes.
			got, err := readSkillArtifact(held, relative, 1024)
			if err != nil || string(got) != "original" {
				t.Fatalf("in-flight read followed replacement: %q %v", got, err)
			}
		})
	}
}
