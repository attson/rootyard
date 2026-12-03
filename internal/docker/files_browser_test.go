package docker

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Run the static container script against an isolated local fixture; Docker is the boundary.
func browserShellClient(t *testing.T) *Client {
	t.Helper()
	return newWithExec(func(ctx context.Context, _ string, args ...string) execResult {
		if len(args) < 5 || args[0] != "exec" || args[2] != "sh" {
			t.Fatalf("unexpected command %q", args)
		}
		cmd := exec.CommandContext(ctx, "sh", args[3:]...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		result := execResult{Stdout: stdout.String(), Stderr: stderr.String()}
		if err != nil {
			if cmd.ProcessState == nil {
				result.Err = err
			} else {
				result.ExitCode = cmd.ProcessState.ExitCode()
			}
		}
		return result
	})
}

func TestContainerMutationsRejectInvalidOrRootPathsBeforeExec(t *testing.T) {
	c := newWithExec(func(context.Context, string, ...string) execResult {
		t.Fatal("invalid mutation executed")
		return execResult{}
	})
	ctx := context.Background()
	for _, p := range []string{"relative", "/a/../b", "/bad\x00path", "/", "/./"} {
		if err := c.RenamePath(ctx, "abc", p, "/valid"); err == nil {
			t.Fatalf("rename source accepted %q", p)
		}
		if err := c.RenamePath(ctx, "abc", "/valid", p); err == nil {
			t.Fatalf("rename destination accepted %q", p)
		}
		if err := c.RemovePath(ctx, "abc", p, true); err == nil {
			t.Fatalf("remove accepted %q", p)
		}
		if _, err := c.CopyPath(ctx, "abc", p, "/valid"); err == nil {
			t.Fatalf("copy accepted %q", p)
		}
		if _, err := c.MovePath(ctx, "abc", "/valid", p); err == nil {
			t.Fatalf("move accepted %q", p)
		}
	}
	if _, err := c.CopyPath(ctx, "-bad", "/valid", "/target"); err == nil {
		t.Fatal("accepted option-like identifier")
	}
}

func TestContainerRenameAndRemovePreserveExistingDestinations(t *testing.T) {
	c := browserShellClient(t)
	ctx := context.Background()
	root := t.TempDir()
	source := filepath.Join(root, "配置 '$(touch injected)'\nsource.txt")
	dest := filepath.Join(root, "renamed\n.txt")
	os.WriteFile(source, []byte("source"), 0600)
	if err := c.RenamePath(ctx, "abc", source, dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("source remains: %v", err)
	}
	os.WriteFile(source, []byte("preserve"), 0600)
	if err := c.RenamePath(ctx, "abc", source, dest); err == nil {
		t.Fatal("overwrote destination")
	}
	if data, _ := os.ReadFile(dest); string(data) != "source" {
		t.Fatalf("destination changed: %q", data)
	}
	link := filepath.Join(root, "dangling")
	os.Symlink("missing", link)
	if err := c.RenamePath(ctx, "abc", source, link); err == nil {
		t.Fatal("overwrote symlink")
	}
	dir := filepath.Join(root, "folder")
	os.Mkdir(dir, 0700)
	os.WriteFile(filepath.Join(dir, "child"), nil, 0600)
	if err := c.RemovePath(ctx, "abc", dir, false); err == nil {
		t.Fatal("removed nonempty directory nonrecursively")
	}
	if err := c.RemovePath(ctx, "abc", dir, true); err != nil {
		t.Fatal(err)
	}
	if err := c.RemovePath(ctx, "abc", source, false); err != nil {
		t.Fatal(err)
	}
	if err := c.RemovePath(ctx, "abc", source, false); err == nil {
		t.Fatal("missing removal succeeded")
	}
}

func TestContainerCopyMoveAutoRenameAndPreserveContent(t *testing.T) {
	c := browserShellClient(t)
	ctx := context.Background()
	root := t.TempDir()
	source := filepath.Join(root, "config.tar.gz")
	os.WriteFile(source, []byte("payload"), 0640)
	for _, want := range []string{"config.tar copy.gz", "config.tar copy 2.gz"} {
		got, err := c.CopyPath(ctx, "abc", source, source)
		if err != nil || got != filepath.Join(root, want) {
			t.Fatalf("copy=%q %v, want %q", got, err, want)
		}
		if data, _ := os.ReadFile(got); string(data) != "payload" {
			t.Fatalf("copy content %q", data)
		}
		if info, _ := os.Stat(got); info.Mode().Perm() != 0640 {
			t.Fatalf("mode %v", info.Mode())
		}
	}
	dest := filepath.Join(root, "target.txt")
	os.Symlink("missing", dest)
	got, err := c.MovePath(ctx, "abc", source, dest)
	if err != nil || got != filepath.Join(root, "target copy.txt") {
		t.Fatalf("move=%q %v", got, err)
	}
	if _, err := os.Lstat(source); !os.IsNotExist(err) {
		t.Fatalf("move source remains: %v", err)
	}
	if link, err := os.Readlink(dest); err != nil || link != "missing" {
		t.Fatalf("destination link changed: %q %v", link, err)
	}
	if data, _ := os.ReadFile(got); string(data) != "payload" {
		t.Fatalf("move content %q", data)
	}
	for _, base := range []string{".env", "folder.ext"} {
		p := filepath.Join(root, base)
		os.Mkdir(p, 0700)
		got, err := c.CopyPath(ctx, "abc", p, p)
		if err != nil || got != p+" copy" {
			t.Fatalf("directory copy=%q %v", got, err)
		}
	}
	hidden := filepath.Join(root, ".settings")
	os.WriteFile(hidden, nil, 0600)
	got, err = c.CopyPath(ctx, "abc", hidden, hidden)
	if err != nil || got != hidden+" copy" {
		t.Fatalf("dotfile copy=%q %v", got, err)
	}
}

func TestContainerRecursiveCopyPreservesLinksAndRejectsSelfAndSpecialFiles(t *testing.T) {
	c := browserShellClient(t)
	ctx := context.Background()
	root := t.TempDir()
	source := filepath.Join(root, "source")
	os.MkdirAll(filepath.Join(source, "nested"), 0750)
	os.WriteFile(filepath.Join(source, "nested", "file\n'$(x)'"), []byte("content"), 0640)
	os.Symlink("/unavailable/external", filepath.Join(source, "link"))
	dest := filepath.Join(root, "copied")
	got, err := c.CopyPath(ctx, "abc", source, dest)
	if err != nil || got != dest {
		t.Fatalf("copy=%q %v", got, err)
	}
	if link, err := os.Readlink(filepath.Join(dest, "link")); err != nil || link != "/unavailable/external" {
		t.Fatalf("link=%q %v", link, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dest, "nested", "file\n'$(x)'")); string(data) != "content" {
		t.Fatalf("nested data=%q", data)
	}
	if info, err := os.Stat(filepath.Join(dest, "nested")); err != nil || info.Mode().Perm() != 0750 {
		t.Fatalf("directory permissions widened: %v %v", info, err)
	}
	for _, action := range []func(context.Context, string, string, string) (string, error){c.CopyPath, c.MovePath} {
		if _, err := action(ctx, "abc", source, filepath.Join(source, "nested", "bad")); err == nil {
			t.Fatal("accepted directory into self")
		}
		alias := filepath.Join(root, "alias")
		os.Symlink(source, alias)
		if _, err := action(ctx, "abc", source, filepath.Join(alias, "bad")); err == nil {
			t.Fatal("accepted symlink alias into self")
		}
		os.Remove(alias)
	}
	pipe := filepath.Join(source, "pipe")
	if out, err := exec.Command("mkfifo", pipe).CombinedOutput(); err != nil {
		t.Fatalf("mkfifo: %v %s", err, out)
	}
	if _, err := c.CopyPath(ctx, "abc", source, filepath.Join(root, "bad-copy")); err == nil {
		t.Fatal("accepted recursive special file")
	}
	if _, err := os.Lstat(filepath.Join(root, "bad-copy")); !os.IsNotExist(err) {
		t.Fatalf("published failed copy: %v", err)
	}
	for _, p := range []string{pipe, filepath.Join(source, "link")} {
		if _, err := c.CopyPath(ctx, "abc", p, filepath.Join(root, "blocked")); err == nil {
			t.Fatalf("copied unsupported %q", p)
		}
		if _, err := c.MovePath(ctx, "abc", p, filepath.Join(root, "blocked")); err == nil {
			t.Fatalf("moved unsupported %q", p)
		}
		if err := c.RenamePath(ctx, "abc", p, filepath.Join(root, "blocked")); err == nil {
			t.Fatalf("renamed unsupported %q", p)
		}
		if err := c.RemovePath(ctx, "abc", p, true); err == nil {
			t.Fatalf("removed unsupported %q", p)
		}
	}
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".rootyard-") {
			t.Fatalf("leaked staging %s", entry.Name())
		}
	}
}

func TestContainerCopyDepthLimitDoesNotPublishOrLeakStaging(t *testing.T) {
	c := browserShellClient(t)
	root := t.TempDir()
	source := filepath.Join(root, "source")
	nested := source
	for i := 0; i < 130; i++ {
		nested = filepath.Join(nested, "d")
	}
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CopyPath(context.Background(), "abc", source, filepath.Join(root, "destination")); err == nil || !strings.Contains(err.Error(), "depth_limit:") {
		t.Fatalf("depth limit=%v", err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 1 || entries[0].Name() != "source" {
		t.Fatalf("failed copy leaked: %v", entries)
	}
}

func TestContainerFailedCopyCleansReadOnlyStagingWithoutFollowingLinks(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires a non-root user to exercise directory write permissions")
	}
	c := browserShellClient(t)
	root := t.TempDir()
	source := filepath.Join(root, "source")
	readonly := filepath.Join(source, "a")
	if err := os.MkdirAll(readonly, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
			if err == nil && entry.IsDir() {
				return os.Chmod(p, 0700)
			}
			return err
		})
	})
	if err := os.WriteFile(filepath.Join(readonly, "file"), []byte("preserve"), 0400); err != nil {
		t.Fatal(err)
	}
	external := t.TempDir()
	t.Cleanup(func() { os.Chmod(external, 0700) })
	if err := os.WriteFile(filepath.Join(external, "sentinel"), []byte("external"), 0400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(external, 0550); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(readonly, "external")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(readonly, 0555); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("mkfifo", filepath.Join(source, "z")).CombinedOutput(); err != nil {
		t.Fatalf("mkfifo: %v %s", err, out)
	}
	if _, err := c.CopyPath(context.Background(), "abc", source, filepath.Join(root, "destination")); err == nil || !strings.Contains(err.Error(), "unsupported_type:") {
		t.Fatalf("copy failure=%v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "source" {
		t.Errorf("failed copy leaked staging: %v", entries)
	}
	if info, err := os.Stat(readonly); err != nil || info.Mode().Perm() != 0555 {
		t.Errorf("source permissions changed: %v %v", info, err)
	}
	if info, err := os.Stat(external); err != nil || info.Mode().Perm() != 0550 {
		t.Errorf("external symlink target permissions changed: %v %v", info, err)
	}
	if data, err := os.ReadFile(filepath.Join(external, "sentinel")); err != nil || string(data) != "external" {
		t.Errorf("external symlink target changed: %q %v", data, err)
	}
}

func TestContainerMutationsSurfaceNativeFailureAndValidateWrittenPath(t *testing.T) {
	for _, response := range []execResult{
		{ExitCode: 1, Stderr: "read-only filesystem"},
		{ExitCode: 1},
		{Stdout: "/unexpected/target\x00"},
		{Stdout: "/work/target"},
		{Stdout: "/work/target\x00extra\x00"},
	} {
		c := newWithExec(func(context.Context, string, ...string) execResult { return response })
		if _, err := c.CopyPath(context.Background(), "abc", "/work/source", "/work/target"); err == nil {
			t.Fatalf("accepted failed/malformed response: %+v", response)
		}
	}
}

func TestContainerCreateRefusesExistingFilesAndLinks(t *testing.T) {
	c := browserShellClient(t)
	ctx := context.Background()
	root := t.TempDir()
	name := filepath.Join(root, "配置 '$(echo marker)'.conf")
	if err := c.CreateFile(ctx, "abc", name); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := c.CreateFile(ctx, "abc", name); err == nil {
		t.Fatal("overwrote existing file")
	}
	data, _ := os.ReadFile(name)
	if string(data) != "preserve" {
		t.Fatal("existing content changed")
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(name, link); err != nil {
		t.Fatal(err)
	}
	if err := c.CreateFile(ctx, "abc", link); err == nil {
		t.Fatal("accepted symlink")
	}
	folder := filepath.Join(root, "new folder")
	if err := c.Mkdir(ctx, "abc", folder); err != nil {
		t.Fatal(err)
	}
	if err := c.Mkdir(ctx, "abc", folder); err == nil {
		t.Fatal("accepted existing directory")
	}
}

func TestContainerBrowserRejectsInvalidPathsBeforeExec(t *testing.T) {
	c := newWithExec(func(context.Context, string, ...string) execResult {
		t.Fatal("invalid input executed")
		return execResult{}
	})
	for _, p := range []string{"relative", "/a/../b", "/bad\x00path"} {
		if err := c.CreateFile(context.Background(), "abc", p); err == nil {
			t.Fatalf("create accepted %q", p)
		}
		if err := c.Mkdir(context.Background(), "abc", p); err == nil {
			t.Fatalf("mkdir accepted %q", p)
		}
		if _, err := c.SearchFiles(context.Background(), "abc", p, "a", 100); err == nil {
			t.Fatalf("search accepted %q", p)
		}
	}
}

func TestContainerSearchMatchesLiteralNamesAndPathsWithoutFollowingLinks(t *testing.T) {
	c := browserShellClient(t)
	root := t.TempDir()
	ctx := context.Background()
	dir := filepath.Join(root, "配置")
	os.Mkdir(dir, 0700)
	os.WriteFile(filepath.Join(dir, "Settings.CONF"), nil, 0600)
	os.WriteFile(filepath.Join(root, "[test]*.txt"), nil, 0600)
	external := t.TempDir()
	os.WriteFile(filepath.Join(external, "secret.conf"), nil, 0600)
	os.Symlink(external, filepath.Join(root, "alias"))
	os.Mkdir(filepath.Join(root, "node_modules"), 0700)
	os.WriteFile(filepath.Join(root, "node_modules", "ignored.conf"), nil, 0600)
	result, err := c.SearchFiles(ctx, "abc", root, "CONF", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 1 || result.Matches[0].Path != filepath.Join(dir, "Settings.CONF") || result.Truncated {
		t.Fatalf("unexpected results %+v", result)
	}
	result, err = c.SearchFiles(ctx, "abc", root, "[test]*", 100)
	if err != nil || len(result.Matches) != 1 || result.Matches[0].Name != "[test]*.txt" {
		t.Fatalf("literal query: %+v %v", result, err)
	}
	result, err = c.SearchFiles(ctx, "abc", root, "配置/Settings", 100)
	if err != nil || len(result.Matches) != 1 {
		t.Fatalf("path query: %+v %v", result, err)
	}
	result, err = c.SearchFiles(ctx, "abc", root, ".", 1)
	if err != nil || len(result.Matches) != 1 || !result.Truncated {
		t.Fatalf("result cap: %+v %v", result, err)
	}
}

func TestContainerSearchReportsVisitLimitAndNativeFailures(t *testing.T) {
	c := newWithExec(func(context.Context, string, ...string) execResult {
		return execResult{Stdout: "file\x00/app/a.conf\x00limit\x00\x00"}
	})
	result, err := c.SearchFiles(context.Background(), "abc", "/app", "absent", 100)
	if err != nil || !result.Truncated || len(result.Matches) != 0 {
		t.Fatalf("visit cap: %+v %v", result, err)
	}
	c = newWithExec(func(context.Context, string, ...string) execResult {
		return execResult{ExitCode: 1, Stderr: "permission denied"}
	})
	if _, err = c.SearchFiles(context.Background(), "abc", "/app", "conf", 100); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("native failure lost: %v", err)
	}
}
