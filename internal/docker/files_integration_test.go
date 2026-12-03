package docker

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt-in: uses only an isolated disposable container, never existing user containers.
func TestContainerFilesIntegration(t *testing.T) {
	if os.Getenv("ROOTYARD_DOCKER_TEST") != "1" {
		t.Skip("set ROOTYARD_DOCKER_TEST=1 to exercise a real Docker daemon")
	}
	c := New()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	name := fmt.Sprintf("rootyard-files-test-%d", time.Now().UnixNano())
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(ctx, c.Command(), args...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker %q: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	id := run("run", "-d", "--name", name, "alpine:latest", "tail", "-f", "/dev/null")
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		exec.CommandContext(cleanupCtx, c.Command(), "rm", "-f", id).Run()
	})
	run("exec", id, "sh", "-c", `mkdir -p /work/sub; printf 'key=original\n' > /work/config; chmod 640 /work/config; chown 123:456 /work/config; touch "/work/空 格'quote"; touch '/work/line
break'; ln -s config /work/link; mkfifo /work/pipe`)
	entries, err := c.ListFiles(ctx, id, "/work")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 6 || entries[0].Name != "sub" || !entries[0].IsDir {
		t.Fatalf("entries=%+v", entries)
	}
	for _, entry := range entries {
		if entry.Name == "link" && !entry.IsSymlink {
			t.Fatal("symlink not identified")
		}
		if entry.Name == "pipe" && !entry.IsSpecial {
			t.Fatal("FIFO not identified")
		}
	}
	original, err := c.ReadFile(ctx, id, "/work/config", 100)
	if err != nil {
		t.Fatal(err)
	}
	if string(original.Data) != "key=original\n" {
		t.Fatalf("read=%q", original.Data)
	}
	saved, err := c.WriteFile(ctx, id, "/work/config", []byte("key=saved\n"), original.Version)
	if err != nil {
		t.Fatal(err)
	}
	if got := run("exec", id, "stat", "-c", "%a:%u:%g", "/work/config"); got != "640:123:456" {
		t.Fatalf("lost metadata: %s", got)
	}
	run("exec", id, "sh", "-c", `printf 'external\n' > /work/config`)
	if _, err = c.WriteFile(ctx, id, "/work/config", []byte("overwrite"), saved.Version); err == nil || !strings.Contains(err.Error(), "stale_version:") {
		t.Fatalf("conflict=%v", err)
	}
	if got := run("exec", id, "cat", "/work/config"); got != "external" {
		t.Fatalf("conflict overwrote file: %s", got)
	}
	run("exec", id, "mv", "/work/config", "/work/renamed-config")
	if _, err = c.WriteFile(ctx, id, "/work/config", []byte("recreated"), saved.Version); err == nil || !strings.Contains(err.Error(), "stale_version: current=missing") {
		t.Fatalf("deleted-file conflict=%v", err)
	}
	run("exec", id, "sh", "-c", `test ! -e /work/config`)
	run("exec", id, "mv", "/work/renamed-config", "/work/config")
	if _, err = c.ReadFile(ctx, id, "/work/link", 100); err == nil {
		t.Fatal("read followed symlink")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "upload '测试.bin")
	payload := []byte{0, 1, 255, 10, 32}
	os.WriteFile(src, payload, 0600)
	uploaded, err := c.UploadFile(ctx, id, "/work", src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.UploadFile(ctx, id, "/work", src); err == nil || !strings.Contains(err.Error(), "destination_exists") {
		t.Fatalf("upload conflict=%v", err)
	}
	dest := filepath.Join(dir, "download.bin")
	if err = c.DownloadFile(ctx, id, uploaded, dest); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("download=%v err=%v", got, err)
	}
	if _, err = c.ListFiles(ctx, id, "/missing"); err == nil {
		t.Fatal("missing directory succeeded")
	}
	readonly := run("run", "-d", "--read-only", "--user", "65534", "alpine:latest", "tail", "-f", "/dev/null")
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		exec.CommandContext(cleanupCtx, c.Command(), "rm", "-f", readonly).Run()
	})
	if _, err = c.UploadFile(ctx, readonly, "/", src); err == nil {
		t.Fatal("read-only filesystem upload succeeded")
	}
	if _, err = c.ListFiles(ctx, readonly, "/root"); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("permission error=%v", err)
	}
	run("exec", id, "rm", "/bin/stat")
	if _, err = c.ListFiles(ctx, id, "/work"); err == nil || !strings.Contains(err.Error(), "requires stat") {
		t.Fatalf("missing stat error=%v", err)
	}
	run("exec", id, "rm", "/bin/sh")
	if _, err = c.ListFiles(ctx, id, "/work"); err == nil {
		t.Fatal("missing shell listing succeeded")
	}
	run("stop", id)
	if _, err = c.ListFiles(ctx, id, "/work"); err == nil {
		t.Fatal("stopped container directory listing succeeded")
	}
	if _, err = c.ReadFile(ctx, id, "/work/config", 100); err != nil {
		t.Fatalf("stopped container read: %v", err)
	}
}

func TestContainerPathMutationsIntegration(t *testing.T) {
	if os.Getenv("ROOTYARD_DOCKER_TEST") != "1" {
		t.Skip("set ROOTYARD_DOCKER_TEST=1 to exercise a real Docker daemon")
	}
	c := New()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(ctx, c.Command(), args...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker %q: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	id := run("run", "-d", "--name", fmt.Sprintf("rootyard-mutations-test-%d", time.Now().UnixNano()), "alpine:latest", "tail", "-f", "/dev/null")
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		exec.CommandContext(cleanupCtx, c.Command(), "rm", "-f", id).Run()
	})
	run("exec", id, "sh", "-c", `mkdir -p /work/source/nested; printf 'payload' > /work/source/nested/file; chmod 640 /work/source/nested/file; ln -s /missing /work/source/link`)
	if err := c.CreateFile(ctx, id, "/work/new file"); err != nil {
		t.Fatal(err)
	}
	if err := c.Mkdir(ctx, id, "/work/new directory"); err != nil {
		t.Fatal(err)
	}
	results, err := c.SearchFiles(ctx, id, "/work", "nested/file", 100)
	if err != nil || len(results.Matches) != 1 {
		t.Fatalf("search=%+v %v", results, err)
	}
	got, err := c.CopyPath(ctx, id, "/work/source", "/work/source")
	if err != nil || got != "/work/source copy" {
		t.Fatalf("copy=%q %v", got, err)
	}
	if data := run("exec", id, "cat", "/work/source copy/nested/file"); data != "payload" {
		t.Fatalf("data=%q", data)
	}
	if link := run("exec", id, "readlink", "/work/source copy/link"); link != "/missing" {
		t.Fatalf("link=%q", link)
	}
	if mode := run("exec", id, "stat", "-c", "%a", "/work/source copy/nested/file"); mode != "640" {
		t.Fatalf("mode=%q", mode)
	}
	got, err = c.MovePath(ctx, id, "/work/source copy", "/work/source")
	if err != nil || got != "/work/source copy 2" {
		t.Fatalf("move=%q %v", got, err)
	}
	if err := c.RenamePath(ctx, id, got, "/work/renamed\n目录"); err != nil {
		t.Fatal(err)
	}
	if err := c.RenamePath(ctx, id, "/work/source", "/work/renamed\n目录"); err == nil {
		t.Fatal("rename overwrote directory")
	}
	run("exec", id, "ln", "-s", "/missing", "/work/dangling")
	got, err = c.CopyPath(ctx, id, "/work/source/nested/file", "/work/dangling")
	if err != nil || got != "/work/dangling copy" {
		t.Fatalf("copy to dangling link=%q %v", got, err)
	}
	if err := c.RemovePath(ctx, id, "/work/renamed\n目录", false); err == nil {
		t.Fatal("nonrecursive delete removed nonempty directory")
	}
	if err := c.RemovePath(ctx, id, "/work/renamed\n目录", true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CopyPath(ctx, id, "/work/source", "/work/source/nested/inside"); err == nil {
		t.Fatal("copied directory into itself")
	}
	run("exec", id, "ln", "-s", "/work/source", "/work/alias")
	if _, err := c.CopyPath(ctx, id, "/work/source", "/work/alias/inside"); err == nil {
		t.Fatal("copied directory into physical alias")
	}
	run("exec", id, "sh", "-c", `mkdir /work/large; i=0; while [ "$i" -lt 50001 ]; do : > "/work/large/$i"; i=$((i + 1)); done`)
	if _, err := c.CopyPath(ctx, id, "/work/large", "/work/too-large"); err == nil || !strings.Contains(err.Error(), "entry_limit:") {
		t.Fatalf("entry cap=%v", err)
	}
	run("exec", id, "sh", "-c", `test ! -e /work/too-large; for p in /work/.rootyard-*; do test ! -e "$p" || exit 1; done`)
	if err := c.RemovePath(ctx, id, "/work/large", true); err == nil || !strings.Contains(err.Error(), "entry_limit:") {
		t.Fatalf("remove entry cap=%v", err)
	}
	run("exec", id, "sh", "-c", `test -f /work/large/0; mkfifo /work/source/pipe`)
	if _, err := c.CopyPath(ctx, id, "/work/source", "/work/with-special"); err == nil || !strings.Contains(err.Error(), "unsupported_type:") {
		t.Fatalf("special entry=%v", err)
	}
	if _, err := c.MovePath(ctx, id, "/work/dangling", "/work/link-moved"); err == nil {
		t.Fatal("moved source symlink")
	}
	if err := c.RemovePath(ctx, id, "/", true); err == nil {
		t.Fatal("removed root")
	}
}
