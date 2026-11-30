package projectenv

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

const artifactMarkdown = "---\nname: review\ndescription: Review changed code\n---\n\n# Review\n"

func artifactFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	artifactWrite(t, root, "SKILL.md", artifactMarkdown, 0644)
	return root
}

func artifactWrite(t *testing.T, root, name, data string, mode os.FileMode) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func artifactStore(t *testing.T) *SkillArtifactStore {
	t.Helper()
	s := NewSkillArtifactStore(PathsForConfig(filepath.Join(t.TempDir(), "config.json")))
	s.newID = func(string) (string, error) { return "skill_test", nil }
	s.now = func() time.Time { return time.Date(2026, 11, 30, 1, 2, 3, 0, time.UTC) }
	return s
}

// Break: dropping metadata, paths, or sorting makes imports incomplete or unstable.
func TestSkillArtifactInspectParsesFrontmatterAndSortsFiles(t *testing.T) {
	root := artifactFixture(t)
	artifactWrite(t, root, "z.txt", "z", 0644)
	artifactWrite(t, root, "references/a.txt", "a", 0644)
	artifactWrite(t, root, "references.txt", "index", 0644)
	got, err := artifactStore(t).Inspect(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "review" || got.Description != "Review changed code" {
		t.Fatalf("metadata: %+v", got)
	}
	if !reflect.DeepEqual(got.Files, []string{"SKILL.md", "references.txt", "references/a.txt", "z.txt"}) {
		t.Fatalf("files: %q", got.Files)
	}
	if len(got.ContentHash) != 64 {
		t.Fatalf("hash: %q", got.ContentHash)
	}
}

// Break: ignoring executable bits or hashing permission noise changes version identity.
func TestSkillArtifactHashTracksExecutableMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose Unix executable permission bits")
	}
	root := artifactFixture(t)
	artifactWrite(t, root, "run.sh", "echo review\n", 0600)
	s := artifactStore(t)
	plain, err := s.Inspect(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "run.sh"), 0644); err != nil {
		t.Fatal(err)
	}
	noise, err := s.Inspect(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if noise.ContentHash != plain.ContentHash {
		t.Fatal("non-executable permission noise changed hash")
	}
	if err := os.Chmod(filepath.Join(root, "run.sh"), 0755); err != nil {
		t.Fatal(err)
	}
	executable, err := s.Inspect(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if executable.ContentHash == plain.ContentHash {
		t.Fatal("executable change did not change hash")
	}
}

// Break: hashing source locations, creation order, or ignoring authoritative resources duplicates versions.
func TestSkillArtifactImportDeduplicatesCanonicalContent(t *testing.T) {
	first, second := artifactFixture(t), artifactFixture(t)
	artifactWrite(t, first, "z.txt", "z", 0644)
	artifactWrite(t, first, "a.txt", "a", 0644)
	artifactWrite(t, second, "a.txt", "a", 0600)
	artifactWrite(t, second, "z.txt", "z", 0600)
	s := artifactStore(t)
	resource, added, err := s.Import(context.Background(), first, nil)
	if err != nil || !added {
		t.Fatalf("import: %+v %v %v", resource, added, err)
	}
	if resource.Artifact != "skills/skill_test" || resource.CreatedAt != "2026-11-30T01:02:03Z" {
		t.Fatalf("metadata: %+v", resource)
	}
	if err := os.RemoveAll(first); err != nil {
		t.Fatal(err)
	}
	data, err := s.ReadFile(resource, "a.txt")
	if err != nil || string(data) != "a" {
		t.Fatalf("copy: %q %v", data, err)
	}
	s.newID = func(string) (string, error) { return "skill_unexpected", nil }
	duplicate, added, err := s.Import(context.Background(), second, []SkillResource{resource})
	if err != nil || added || !reflect.DeepEqual(duplicate, resource) {
		t.Fatalf("dedup: %+v %v %v", duplicate, added, err)
	}
}

// Break: following directory links or resolving file links outside root reads untrusted files.
func TestSkillArtifactRejectsEscapingAndRecursiveSymlinks(t *testing.T) {
	for _, kind := range []string{"escape", "recursive", "internal-directory", "broken"} {
		t.Run(kind, func(t *testing.T) {
			root := artifactFixture(t)
			target := filepath.Join(t.TempDir(), "outside")
			artifactWrite(t, filepath.Dir(target), "outside", "secret", 0644)
			canonical, err := filepath.EvalSymlinks(target)
			if err != nil {
				t.Fatal(err)
			}
			target = canonical
			if kind == "recursive" {
				target = root
			}
			if kind == "internal-directory" {
				target = filepath.Join(root, "references")
				if err := os.Mkdir(target, 0755); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "broken" {
				target = "missing"
			}
			if err := os.Symlink(target, filepath.Join(root, "link")); err != nil {
				t.Fatal(err)
			}
			_, err = artifactStore(t).Inspect(context.Background(), root)
			if !IsCode(err, ErrSkillLinkUnsafe) {
				t.Fatalf("unsafe link: %v", err)
			}
		})
	}
}

// Break: rejecting root links or safe file links prevents native supported Skill imports.
func TestSkillArtifactResolvesRootAndCopiesInternalFileLinks(t *testing.T) {
	root := artifactFixture(t)
	artifactWrite(t, root, "assets/input", "payload", 0755)
	if err := os.Symlink("assets/input", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "skill")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	s := artifactStore(t)
	resource, added, err := s.Import(context.Background(), link, nil)
	if err != nil || !added {
		t.Fatalf("import: %v %v", added, err)
	}
	path := filepath.Join(s.paths.Resources, filepath.FromSlash(resource.Artifact), "alias")
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm() != 0755) {
		t.Fatalf("copy not normalized regular file: %v", info.Mode())
	}
	data, err := s.ReadFile(resource, "alias")
	if err != nil || string(data) != "payload" {
		t.Fatalf("read: %q %v", data, err)
	}
}

// Break: missing, non-leading, invalid, duplicate, or non-string YAML metadata passes as a Skill.
func TestSkillArtifactRejectsMissingOrMalformedSkillMarkdown(t *testing.T) {
	cases := []struct{ name, data string }{
		{"missing", ""},
		{"no-frontmatter", "# No frontmatter"},
		{"non-leading", "text\n" + artifactMarkdown},
		{"malformed-yaml", "---\nname: [broken\n---\n"},
		{"duplicate-key", "---\nname: review\nname: duplicate\ndescription: x\n---\n"},
		{"numeric-name", "---\nname: 42\ndescription: x\n---\n"},
		{"non-string-description", "---\nname: review\ndescription: []\n---\n"},
		{"unclosed", "---\nname: review\ndescription: x\n"},
		{"blank-name", "---\nname: ' '\ndescription: x\n---\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.data != "" {
				artifactWrite(t, root, "SKILL.md", tc.data, 0644)
			}
			_, err := artifactStore(t).Inspect(context.Background(), root)
			if !IsCode(err, ErrInvalidSkill) {
				t.Fatalf("invalid metadata accepted: %v", err)
			}
		})
	}
}

// Break: failed rename, ID generation, or a changing source leaves a published or temporary tree.
func TestSkillArtifactImportFailurePublishesNothing(t *testing.T) {
	for _, kind := range []string{"rename", "id", "changed-source", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			root := artifactFixture(t)
			s := artifactStore(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch kind {
			case "rename":
				s.rename = func(string, string) error { return errors.New("injected rename failure") }
			case "id":
				s.newID = func(string) (string, error) { return "", errors.New("injected ID failure") }
			case "changed-source":
				s.newID = func(string) (string, error) {
					artifactWrite(t, root, "SKILL.md", artifactMarkdown+"changed", 0644)
					return "skill_test", nil
				}
			case "cancelled":
				s.newID = func(string) (string, error) { cancel(); return "skill_test", nil }
			}
			_, added, err := s.Import(ctx, root, nil)
			if err == nil || added {
				t.Fatalf("failed import: added=%v err=%v", added, err)
			}
			entries, err := os.ReadDir(s.paths.Skills)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Fatalf("failed import left entries: %v", entries)
			}
		})
	}
}

// Break: an oversized tree or special file is accepted, potentially hanging inspection.
func TestSkillArtifactRejectsOversizedTreesAndSpecialFiles(t *testing.T) {
	t.Run("total-bytes", func(t *testing.T) {
		root := artifactFixture(t)
		artifactWrite(t, root, "first", strings.Repeat("a", 16<<20), 0644)
		artifactWrite(t, root, "second", strings.Repeat("b", 16<<20), 0644)
		_, err := artifactStore(t).Inspect(context.Background(), root)
		if !IsCode(err, ErrInvalidSkill) {
			t.Fatalf("oversized: %v", err)
		}
	})
	t.Run("fifo", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("FIFO requires Unix")
		}
		root := artifactFixture(t)
		if out, err := exec.Command("mkfifo", filepath.Join(root, "fifo")).CombinedOutput(); err != nil {
			t.Fatalf("mkfifo: %s %v", out, err)
		}
		_, err := artifactStore(t).Inspect(context.Background(), root)
		if !IsCode(err, ErrInvalidSkill) {
			t.Fatalf("special file: %v", err)
		}
	})
}

// Break: omitting path names or file bytes from identity merges distinct versions.
func TestSkillArtifactHashTracksPathsAndBytes(t *testing.T) {
	root := artifactFixture(t)
	artifactWrite(t, root, "one", "data", 0644)
	s := artifactStore(t)
	first, err := s.Inspect(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "one"), filepath.Join(root, "two")); err != nil {
		t.Fatal(err)
	}
	second, err := s.Inspect(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	artifactWrite(t, root, "two", "changed", 0644)
	third, err := s.Inspect(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if first.ContentHash == second.ContentHash || second.ContentHash == third.ContentHash {
		t.Fatal("path or bytes omitted from hash")
	}
}

// Break: arbitrary metadata or paths allow reading outside the imported file allowlist.
func TestSkillArtifactReadFileRejectsUnlistedEscapingAndLinkedPaths(t *testing.T) {
	root := artifactFixture(t)
	s := artifactStore(t)
	resource, _, err := s.Import(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	artifactWrite(t, filepath.Join(s.paths.Skills, resource.ID), "unlisted", "private", 0644)
	for _, name := range []string{"../SKILL.md", "/SKILL.md", "./SKILL.md", "missing", "unlisted", `..\SKILL.md`} {
		if _, err := s.ReadFile(resource, name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	forged := resource
	forged.Artifact = "../outside"
	if _, err := s.ReadFile(forged, "SKILL.md"); err == nil {
		t.Fatal("accepted escaping artifact")
	}
	outside := filepath.Join(t.TempDir(), "secret")
	artifactWrite(t, filepath.Dir(outside), "secret", "secret", 0644)
	path := filepath.Join(s.paths.Skills, resource.ID, "SKILL.md")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadFile(resource, "SKILL.md"); !IsCode(err, ErrSkillLinkUnsafe) {
		t.Fatalf("linked read: %v", err)
	}
}

// Break: generated collisions overwrite an existing immutable artifact.
func TestSkillArtifactImportDoesNotReplaceExistingID(t *testing.T) {
	root := artifactFixture(t)
	s := artifactStore(t)
	_, _, err := s.Import(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	artifactWrite(t, root, "SKILL.md", artifactMarkdown+"changed", 0644)
	_, added, err := s.Import(context.Background(), root, nil)
	if err == nil || added {
		t.Fatalf("ID collision: %v %v", added, err)
	}
	data, err := os.ReadFile(filepath.Join(s.paths.Skills, "skill_test", "SKILL.md"))
	if err != nil || string(data) != artifactMarkdown {
		t.Fatalf("artifact overwritten: %q %v", data, err)
	}
	entries, err := os.ReadDir(s.paths.Skills)
	if err != nil || len(entries) != 1 {
		t.Fatalf("collision left temp: %v %v", entries, err)
	}
}

// Break: accepting a root swapped to a link imports an uninspected directory.
func TestSkillArtifactImportRejectsRootChangedToLink(t *testing.T) {
	root := artifactFixture(t)
	other := artifactFixture(t)
	s := artifactStore(t)
	s.newID = func(string) (string, error) {
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(other, root); err != nil {
			t.Fatal(err)
		}
		return "skill_test", nil
	}
	_, added, err := s.Import(context.Background(), root, nil)
	if err == nil || added {
		t.Fatalf("changed root imported: %v %v", added, err)
	}
	entries, err := os.ReadDir(s.paths.Skills)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("left artifacts: %v", entries)
	}
}

// Break: OS-specific path syntax bypasses canonical slash-separated path checks.
func TestSkillArtifactReadFileRejectsPortablePathEscapes(t *testing.T) {
	root := artifactFixture(t)
	s := artifactStore(t)
	resource, _, err := s.Import(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{`a\b`, "C:/secret", `C:\secret`, "file:stream"} {
		if runtime.GOOS != "windows" {
			artifactWrite(t, filepath.Join(s.paths.Skills, resource.ID), name, "untrusted", 0644)
		}
		forged := resource
		forged.Files = []string{name}
		if _, err := s.ReadFile(forged, name); err == nil {
			t.Fatalf("accepted nonportable path %q", name)
		}
	}
}

// Break: resolving only a link's final target hides directory links or external
// intermediate hops that return to the Skill tree.
func TestSkillArtifactRejectsHiddenDirectoryAndReentrantLinks(t *testing.T) {
	for _, kind := range []string{"directory-hop", "external-hop"} {
		t.Run(kind, func(t *testing.T) {
			root := artifactFixture(t)
			canonical, err := filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}
			root = canonical
			artifactWrite(t, root, "real/file", "payload", 0644)
			var target string
			if kind == "directory-hop" {
				// Sort the leaf first so it cannot be rejected only when walking the directory link.
				if err := os.Symlink("real", filepath.Join(root, "z-directory")); err != nil {
					t.Fatal(err)
				}
				target = "z-directory/file"
			} else {
				outside := filepath.Join(t.TempDir(), "back")
				if err := os.Symlink(filepath.Join(root, "real/file"), outside); err != nil {
					t.Fatal(err)
				}
				target = outside
			}
			if err := os.Symlink(target, filepath.Join(root, "SKILL.md"+".link")); err != nil {
				t.Fatal(err)
			}
			// Read just the leaf to prove the target resolver itself rejects the hidden hop.
			_, err = readSkillFile(context.Background(), root, "SKILL.md.link", 1024, true)
			if !IsCode(err, ErrSkillLinkUnsafe) {
				t.Fatalf("hidden link: %v", err)
			}
		})
	}
}

// Break: requiring an optional description rejects valid name-only Skills.
func TestSkillArtifactAcceptsOptionalDescription(t *testing.T) {
	for _, description := range []string{"", "description: ''\n", "description: '   '\n"} {
		t.Run(description, func(t *testing.T) {
			root := t.TempDir()
			artifactWrite(t, root, "SKILL.md", "---\nname: review\n"+description+"---\n# Review\n", 0644)
			got, err := artifactStore(t).Inspect(context.Background(), root)
			if err != nil {
				t.Fatal(err)
			}
			if got.Name != "review" || got.Description != "" {
				t.Fatalf("metadata: %+v", got)
			}
		})
	}
}

// Break: cleaning a link target fabricates a valid file through a missing or
// non-directory component that native filesystem traversal would reject.
func TestSkillArtifactPreservesLinkTargetTraversal(t *testing.T) {
	for _, tc := range []struct {
		target string
		valid  bool
	}{
		{"missing/../SKILL.md", false},
		{"SKILL.md/../SKILL.md", false},
		{"SKILL.md/", false},
		{"real/../SKILL.md", true},
		{"real/./../SKILL.md", true},
		{"./SKILL.md", true},
	} {
		t.Run(tc.target, func(t *testing.T) {
			root := artifactFixture(t)
			if err := os.Mkdir(filepath.Join(root, "real"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(tc.target, filepath.Join(root, "alias")); err != nil {
				t.Fatal(err)
			}
			_, nativeErr := os.Stat(filepath.Join(root, "alias"))
			if (nativeErr == nil) != tc.valid {
				t.Fatalf("bad native fixture: %v", nativeErr)
			}
			_, err := artifactStore(t).Inspect(context.Background(), root)
			if tc.valid && err != nil {
				t.Fatal(err)
			}
			if !tc.valid && !IsCode(err, ErrSkillLinkUnsafe) {
				t.Fatalf("broken link accepted: %v", err)
			}
		})
	}
}

// Break: a symlink replacing either artifact parent redirects allowlisted reads
// to an outside tree even when the resource ID and filename are unchanged.
func TestSkillArtifactReadFileRejectsReplacedArtifactParents(t *testing.T) {
	for _, parent := range []string{"resources", "skills"} {
		t.Run(parent, func(t *testing.T) {
			s := artifactStore(t)
			resource, _, err := s.Import(context.Background(), artifactFixture(t), nil)
			if err != nil {
				t.Fatal(err)
			}
			outside := t.TempDir()
			replaced := s.paths.Skills
			outsideSkill := filepath.Join(outside, resource.ID)
			if parent == "resources" {
				replaced = s.paths.Resources
				outsideSkill = filepath.Join(outside, "skills", resource.ID)
			}
			artifactWrite(t, outsideSkill, "SKILL.md", "outside secret", 0644)
			if err := os.Rename(replaced, replaced+"-original"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, replaced); err != nil {
				t.Fatal(err)
			}
			data, err := s.ReadFile(resource, "SKILL.md")
			if !IsCode(err, ErrSkillLinkUnsafe) {
				t.Fatalf("replacement read: %q %v", data, err)
			}
		})
	}
}

// Break: exposing a joined metadata path would allow forged/linked artifact roots.
func TestSkillArtifactPathRejectsForgedAndLinkedArtifacts(t *testing.T) {
	store := artifactStore(t)
	source := t.TempDir()
	artifactWrite(t, source, "SKILL.md", "---\nname: review\n---\nReview.\n", 0o644)
	resource, _, err := store.Import(context.Background(), source, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(store.paths.Skills, resource.ID))
	if err != nil {
		t.Fatal(err)
	}
	path, err := store.ArtifactPath(context.Background(), resource)
	if err != nil || path != want {
		t.Fatalf("path = %q, %v", path, err)
	}
	forged := resource
	forged.Artifact = "../../outside"
	if _, err := store.ArtifactPath(context.Background(), forged); err == nil {
		t.Fatal("forged artifact accepted")
	}
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, path); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ArtifactPath(context.Background(), resource); err == nil {
		t.Fatal("linked artifact accepted")
	}
}
