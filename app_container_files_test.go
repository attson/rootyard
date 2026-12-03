package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"rootyard/internal/docker"
)

func TestContainerFileDialogsCancelWithoutTransfer(t *testing.T) {
	app := newTestApp(t)
	app.docker = docker.NewWithExecForTest(func(context.Context, string, ...string) docker.ExecResult {
		t.Fatal("cancelled picker executed docker")
		return docker.ExecResult{}
	})
	app.containerOpenDialog = func(context.Context, runtime.OpenDialogOptions) (string, error) { return "", nil }
	app.containerSaveDialog = func(_ context.Context, options runtime.SaveDialogOptions) (string, error) {
		if options.DefaultFilename != "config.json" {
			t.Errorf("filename=%q", options.DefaultFilename)
		}
		return "", nil
	}
	upload, err := app.UploadContainerFile("abc", "/etc")
	if err != nil || !upload.Cancelled {
		t.Fatalf("upload=%+v err=%v", upload, err)
	}
	download, err := app.DownloadContainerFile("abc", "/etc/config.json")
	if err != nil || !download.Cancelled {
		t.Fatalf("download=%+v err=%v", download, err)
	}
}

func TestContainerFilePickerErrorIsVisible(t *testing.T) {
	app := newTestApp(t)
	app.containerOpenDialog = func(context.Context, runtime.OpenDialogOptions) (string, error) {
		return "", errors.New("picker failed")
	}
	if _, err := app.UploadContainerFile("abc", "/etc"); err == nil || !strings.Contains(err.Error(), "picker failed") {
		t.Fatalf("err=%v", err)
	}
}

func TestContainerFileBindingHasTimeoutAndUsesAppCancellation(t *testing.T) {
	app := newTestApp(t)
	ctx, cancel := context.WithCancel(context.Background())
	app.ctx = ctx
	app.docker = docker.NewWithExecForTest(func(ctx context.Context, _ string, _ ...string) docker.ExecResult {
		d, ok := ctx.Deadline()
		if !ok || time.Until(d) > 31*time.Second {
			t.Error("missing short timeout")
		}
		return docker.ExecResult{Err: ctx.Err()}
	})
	cancel()
	if _, err := app.ListContainerFiles("abc", "/"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestContainerMutationBindingsUseAppCancellationAndBoundedTimeout(t *testing.T) {
	app := newTestApp(t)
	ctx, cancel := context.WithCancel(context.Background())
	app.ctx = ctx
	app.docker = docker.NewWithExecForTest(func(ctx context.Context, _ string, args ...string) docker.ExecResult {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Minute || time.Until(deadline) <= 0 {
			t.Errorf("missing bounded mutation deadline: %v", deadline)
		}
		if len(args) < 9 || args[0] != "exec" || args[1] != "abc" {
			t.Fatalf("mutation command=%q", args)
		}
		return docker.ExecResult{Err: ctx.Err()}
	})
	cancel()
	operations := []func() error{
		func() error { return app.RenameContainerPath("abc", "/source", "/dest") },
		func() error { return app.RemoveContainerPath("abc", "/source", true) },
		func() error { _, err := app.CopyContainerPath("abc", "/source", "/dest"); return err },
		func() error { _, err := app.MoveContainerPath("abc", "/source", "/dest"); return err },
	}
	for i, operation := range operations {
		if err := operation(); !errors.Is(err, context.Canceled) {
			t.Errorf("mutation %d: %v", i, err)
		}
	}
}
