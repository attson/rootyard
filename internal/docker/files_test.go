package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func fileArchive(t *testing.T, name string, kind byte, data []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	h := &tar.Header{Name: name, Typeflag: kind, Mode: 0640, Uid: 123, Gid: 456}
	if kind == tar.TypeReg {
		h.Size = int64(len(data))
	}
	if kind == tar.TypeSymlink {
		h.Linkname = "/elsewhere"
	}
	if err := w.WriteHeader(h); err != nil {
		t.Fatal(err)
	}
	if kind == tar.TypeReg {
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestContainerFilePathsRejectBeforeExec(t *testing.T) {
	c := newWithExec(func(context.Context, string, ...string) execResult {
		t.Fatal("invalid input executed Docker")
		return execResult{}
	})
	c.stream = func(context.Context, []string, io.Reader, io.Writer) error {
		t.Fatal("invalid input transferred data")
		return nil
	}
	for _, input := range []struct{ id, path string }{
		{"", "/"}, {"-bad", "/"}, {"abc:other", "/"}, {"abc", "relative"},
		{"abc", "/etc/../secret"}, {"abc", "/a\x00b"}, {"abc", ""},
	} {
		if _, err := c.ListFiles(context.Background(), input.id, input.path); err == nil {
			t.Errorf("accepted %+v", input)
		}
		if _, err := c.ReadFile(context.Background(), input.id, input.path, 10); err == nil {
			t.Errorf("read accepted %+v", input)
		}
	}
}

func TestContainerFileListingPreservesNamesAndSorts(t *testing.T) {
	c := newWithExec(func(ctx context.Context, name string, args ...string) execResult {
		if args[len(args)-1] != "/a 'quoted'" {
			t.Fatalf("path must be separate argument: %q", args)
		}
		return execResult{Stdout: "file\x000\x0012\x00123\x00line\nbreak.txt\x00dir\x000\x000\x00120\x00配置\x00link\x001\x005\x00122\x00alias\x00"}
	})
	got, err := c.ListFiles(context.Background(), "abc123", "/a 'quoted'")
	if err != nil {
		t.Fatal(err)
	}
	want := []FileEntry{
		{Name: "配置", Path: "/a 'quoted'/配置", IsDir: true, Size: 0, ModTime: 120},
		{Name: "alias", Path: "/a 'quoted'/alias", IsSymlink: true, Size: 5, ModTime: 122},
		{Name: "line\nbreak.txt", Path: "/a 'quoted'/line\nbreak.txt", Size: 12, ModTime: 123},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestContainerFileListingRejectsMalformedAndOverflow(t *testing.T) {
	for _, output := range []string{"file\x000\x001\x002\x00../escape\x00", "file\x000\x00not-size\x002\x00a\x00", "file\x000\x001\x002\x00unfinished", strings.Repeat("file\x000\x001\x002\x00a\x00", 10001)} {
		c := newWithExec(func(context.Context, string, ...string) execResult { return execResult{Stdout: output} })
		if _, err := c.ListFiles(context.Background(), "abc", "/"); err == nil {
			t.Fatal("accepted malformed or excessive listing")
		}
	}
}

func TestContainerFileReadsBoundedRegularFiles(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    byte
		data    []byte
		max     int
		wantErr string
		binary  bool
	}{
		{"text", tar.TypeReg, []byte("hello 世界"), 100, "", false},
		{"binary", tar.TypeReg, []byte{0, 1, 2}, 100, "", true},
		{"invalid UTF8", tar.TypeReg, []byte{255, 254}, 100, "", true},
		{"size", tar.TypeReg, []byte("123456"), 5, "file_too_large", false},
		{"symlink", tar.TypeSymlink, nil, 100, "regular file", false},
		{"directory", tar.TypeDir, nil, 100, "regular file", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := New()
			archive := fileArchive(t, "config", tc.kind, tc.data)
			c.stream = func(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
				if !reflect.DeepEqual(args, []string{"cp", "abc:/etc/config", "-"}) {
					t.Errorf("args=%q", args)
				}
				_, err := out.Write(archive)
				return err
			}
			got, err := c.ReadFile(context.Background(), "abc", "/etc/config", tc.max)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err=%v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Data, tc.data) || got.IsBinary != tc.binary || len(got.Version) != 64 || got.Mode != 0640 {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestContainerFileSaveChecksVersionAndPreservesMetadata(t *testing.T) {
	c := New()
	current := fileArchive(t, "config", tar.TypeReg, []byte("original"))
	var writes int
	c.stream = func(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
		if in == nil {
			_, err := out.Write(current)
			return err
		}
		writes++
		if !reflect.DeepEqual(args, []string{"cp", "-a", "-", "abc:/etc"}) {
			t.Fatalf("save args %q", args)
		}
		tr := tar.NewReader(in)
		h, err := tr.Next()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		if h.Name != "config" || h.Mode != 0640 || h.Uid != 123 || h.Gid != 456 || string(data) != "updated" {
			t.Fatalf("header=%+v data=%q", h, data)
		}
		_, err = io.Copy(io.Discard, in)
		return err
	}
	original, err := c.ReadFile(context.Background(), "abc", "/etc/config", 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.WriteFile(context.Background(), "abc", "/etc/config", []byte("updated"), strings.Repeat("0", 64)); err == nil || !strings.Contains(err.Error(), "stale_version: current="+original.Version) {
		t.Fatalf("conflict=%v", err)
	}
	if writes != 0 {
		t.Fatal("conflicting save wrote data")
	}
	result, err := c.WriteFile(context.Background(), "abc", "/etc/config", []byte("updated"), original.Version)
	if err != nil {
		t.Fatal(err)
	}
	if writes != 1 || result.Version == original.Version {
		t.Fatalf("writes=%d result=%+v", writes, result)
	}
}

func TestContainerFileSaveRejectsMissingVersionAndOversizedData(t *testing.T) {
	c := New()
	c.stream = func(context.Context, []string, io.Reader, io.Writer) error {
		t.Fatal("invalid save executed")
		return nil
	}
	for _, tc := range []struct {
		data    []byte
		version string
	}{{[]byte("x"), ""}, {make([]byte, 2*1024*1024+1), strings.Repeat("a", 64)}} {
		if _, err := c.WriteFile(context.Background(), "abc", "/etc/config", tc.data, tc.version); err == nil {
			t.Fatal("invalid save accepted")
		}
	}
}

func TestContainerSaveMissingFileDoesNotRecreate(t *testing.T) {
	c := New()
	c.stream = func(_ context.Context, _ []string, in io.Reader, _ io.Writer) error {
		if in != nil {
			t.Fatal("a deleted file was recreated")
		}
		return errors.New("Could not find the file /etc/config in container abc")
	}
	if _, err := c.WriteFile(context.Background(), "abc", "/etc/config", []byte("changes"), strings.Repeat("a", 64)); err == nil || !strings.Contains(err.Error(), "stale_version: current=missing") {
		t.Fatalf("missing-file conflict=%v", err)
	}
}

func TestContainerDownloadFailureKeepsExistingFile(t *testing.T) {
	for _, fail := range []bool{true, false} {
		t.Run(map[bool]string{true: "failure", false: "success"}[fail], func(t *testing.T) {
			dir := t.TempDir()
			dst := filepath.Join(dir, "download.txt")
			os.WriteFile(dst, []byte("keep"), 0600)
			c := New()
			archive := fileArchive(t, "config", tar.TypeReg, []byte("downloaded"))
			c.stream = func(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
				_, err := out.Write(archive)
				if fail {
					return errors.New("transfer failed")
				}
				return err
			}
			err := c.DownloadFile(context.Background(), "abc", "/etc/config", dst)
			if fail && err == nil {
				t.Fatal("lost transfer error")
			}
			if !fail && err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(dst)
			want := "downloaded"
			if fail {
				want = "keep"
			}
			if string(got) != want {
				t.Fatalf("got %q", got)
			}
			entries, _ := os.ReadDir(dir)
			if len(entries) != 1 {
				t.Fatalf("leaked temporary files: %v", entries)
			}
		})
	}
}

func TestContainerUploadRefusesExistingName(t *testing.T) {
	c := newWithExec(func(context.Context, string, ...string) execResult {
		return execResult{ExitCode: 1, Stderr: "destination_exists"}
	})
	c.stream = func(context.Context, []string, io.Reader, io.Writer) error {
		t.Fatal("overwrote existing file")
		return nil
	}
	src := filepath.Join(t.TempDir(), "config")
	os.WriteFile(src, []byte("x"), 0600)
	if _, err := c.UploadFile(context.Background(), "abc", "/etc", src); err == nil || !strings.Contains(err.Error(), "destination_exists") {
		t.Fatalf("err=%v", err)
	}
}

func TestContainerFileSubprocessFailuresAndCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX executable fixture")
	}
	dir := t.TempDir()
	command := filepath.Join(dir, "docker-fixture")
	writeCommand := func(source string) {
		t.Helper()
		if err := os.WriteFile(command, []byte("#!/bin/sh\n"+source), 0700); err != nil {
			t.Fatal(err)
		}
	}
	c := &Client{command: command, exec: defaultExec}
	writeCommand("printf 'permission denied from Docker\\n' >&2\nexit 7\n")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := c.ReadFile(ctx, "abc", "/config", 10); err == nil || !strings.Contains(err.Error(), "permission denied from Docker") {
		t.Fatalf("lost subprocess stderr: %v", err)
	}
	archive := filepath.Join(dir, "directory.tar")
	os.WriteFile(archive, fileArchive(t, "directory", tar.TypeDir, nil), 0600)
	t.Setenv("ROOTYARD_TEST_ARCHIVE", archive)
	writeCommand("cat \"$ROOTYARD_TEST_ARCHIVE\"\nexec sleep 30\n")
	start := time.Now()
	if _, err := c.ReadFile(ctx, "abc", "/directory", 10); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("type error=%v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("archive rejection did not cancel/reap producer")
	}
	writeCommand("printf 'upload refused\\n' >&2\nexit 9\n")
	h := &tar.Header{Name: "large", Typeflag: tar.TypeReg, Size: 4 * 1024 * 1024, Mode: 0600}
	if err := c.sendFile(ctx, "abc", "/", h, bytes.NewReader(make([]byte, h.Size))); err == nil || !strings.Contains(err.Error(), "upload refused") {
		t.Fatalf("early upload error=%v", err)
	}
}
