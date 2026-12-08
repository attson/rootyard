package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"rootyard/internal/projectenv"
)

func TestQuitAfterFactoryResetAllowsQuitBeforeRequestingIt(t *testing.T) {
	quitRequested.Store(false)
	t.Cleanup(func() { quitRequested.Store(false) })

	quitCalled := false
	app := &App{
		runtimeQuit: func(context.Context) {
			quitCalled = true
			if !quitRequested.Load() {
				t.Fatal("quitRequested must be set before runtime quit is requested")
			}
		},
	}

	app.QuitAfterFactoryReset()
	if !quitCalled {
		t.Fatal("runtime quit was not requested")
	}
}

func TestFactoryResetWaitsForCanceledEnvironmentScansBeforeDeleting(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, "config", "config.json")
	app := NewAppWithConfig(configPath)
	app.environmentEmit = func(string, any) {}
	app.userCacheDir = func() (string, error) { return filepath.Join(root, "cache"), nil }
	started := make(chan struct{})
	canceled := make(chan struct{})
	release := make(chan struct{})
	var scanCalls atomic.Int32
	app.environmentScan = func(ctx context.Context, _ projectenv.ScanRequest, _ func(projectenv.ScanProgress)) (projectenv.ScanResult, error) {
		if scanCalls.Add(1) > 1 {
			return projectenv.ScanResult{}, nil
		}
		close(started)
		<-ctx.Done()
		close(canceled)
		<-release
		writeFile(t, projectenv.PathsForConfig(configPath).Config, "late scan data")
		return projectenv.ScanResult{}, ctx.Err()
	}

	if _, err := app.StartEnvironmentScan(nil); err != nil {
		t.Fatal(err)
	}
	<-started
	resetDone := make(chan error, 1)
	go func() { resetDone <- app.FactoryReset() }()
	<-canceled
	if state := app.UpdateStartDownload(); state.Error != "factory reset is in progress" {
		close(release)
		<-resetDone
		t.Fatalf("update download was not blocked during factory reset: %+v", state)
	}
	if _, err := app.StartEnvironmentScan(nil); err == nil {
		close(release)
		<-resetDone
		t.Fatal("environment scan started while factory reset was in progress")
	}
	select {
	case err := <-resetDone:
		close(release)
		t.Fatalf("factory reset returned before canceled scan completed: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-resetDone; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(projectenv.PathsForConfig(configPath).Config); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("late scan data survived reset: %v", err)
	}
}

func TestFactoryResetDeletesOnlyRootyardOwnedDataAndIsIdempotent(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, "config", "config.json")
	cacheRoot := filepath.Join(root, "cache")
	app := NewAppWithConfig(configPath)
	app.userCacheDir = func() (string, error) { return cacheRoot, nil }
	paths := projectenv.PathsForConfig(configPath)
	owned := []string{
		configPath, configPath + ".tmp", controlStatePath(configPath), controlStatePath(configPath) + ".tmp",
		paths.Config, paths.ConfigLock, paths.State, paths.StateLock,
		paths.Config + ".tmp", paths.State + ".tmp",
		filepath.Join(filepath.Dir(configPath), ".environments.json.tmp-123"),
		filepath.Join(filepath.Dir(configPath), ".environment-state.json.tmp-123"),
		paths.State + ".corrupt-20261208",
		filepath.Join(paths.Resources, "skills", "demo", "SKILL.md"),
		filepath.Join(cacheRoot, "rootyard", "updates", "v1", "rootyard.tar.gz"),
	}
	for _, path := range owned {
		writeFile(t, path, "owned")
	}
	preserved := []string{
		filepath.Join(root, "repository", ".git", "config"),
		filepath.Join(root, "native", ".codex", "config.toml"),
		filepath.Join(root, "cc-switch", "cc-switch.db"),
		filepath.Join(filepath.Dir(configPath), "unrelated.json"),
	}
	for _, path := range preserved {
		writeFile(t, path, "keep")
	}

	if err := app.FactoryReset(); err != nil {
		t.Fatal(err)
	}
	if err := app.FactoryReset(); err != nil {
		t.Fatalf("idempotent reset: %v", err)
	}
	for _, path := range owned {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("owned path remains: %s (%v)", path, err)
		}
	}
	for _, path := range preserved {
		if data, err := os.ReadFile(path); err != nil || string(data) != "keep" {
			t.Errorf("preserved path changed: %s data=%q err=%v", path, data, err)
		}
	}
	if _, err := os.Stat(filepath.Dir(configPath)); err != nil {
		t.Fatalf("config parent removed: %v", err)
	}
}

func TestFactoryResetRejectsUnsafePathAndKeepsConfigOnFailure(t *testing.T) {
	unsafe := &App{configPath: string(filepath.Separator), userCacheDir: os.UserCacheDir}
	if err := unsafe.FactoryReset(); err == nil {
		t.Fatal("unsafe config path accepted")
	}

	configPath := filepath.Join(t.TempDir(), "config.json")
	writeFile(t, configPath, "config")
	app := NewAppWithConfig(configPath)
	app.userCacheDir = func() (string, error) { return t.TempDir(), nil }
	control, err := startControlServer(app, controlStatePath(configPath))
	if err != nil {
		t.Fatal(err)
	}
	app.control = control
	t.Cleanup(func() {
		if app.control != nil {
			app.control.Close()
		}
	})
	app.removePath = func(path string) error {
		if path == projectenv.PathsForConfig(configPath).State {
			return errors.New("synthetic failure")
		}
		return os.Remove(path)
	}
	if err := app.FactoryReset(); err == nil {
		t.Fatal("reset failure was not returned")
	}
	if _, err := os.Stat(configPath); err != nil {
		t.Fatalf("launcher config removed before failure: %v", err)
	}
	if app.control == nil {
		t.Fatal("control server was not restored after reset failure")
	}
	if _, err := os.Stat(controlStatePath(configPath)); err != nil {
		t.Fatalf("control state was not restored after reset failure: %v", err)
	}
}
