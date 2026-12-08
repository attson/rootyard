package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"rootyard/internal/projectenv"
)

// QuitAfterFactoryReset requests an intentional application exit after the
// frontend has cleared its browser-owned preferences.
func (a *App) QuitAfterFactoryReset() {
	quitRequested.Store(true)
	a.runtimeQuit(a.ctx)
}

// FactoryReset deletes only Rootyard-owned local state. The frontend clears
// its own exact browser keys and quits after this method succeeds.
func (a *App) FactoryReset() (resetErr error) {
	configPath, configDir, err := validateFactoryResetConfigPath(a.configPath)
	if err != nil {
		return err
	}

	if err := a.beginEnvironmentReset(3 * time.Second); err != nil {
		return err
	}
	controlClosed := false
	defer func() {
		a.finishEnvironmentReset()
		if resetErr == nil || !controlClosed || a.control != nil {
			return
		}
		control, err := startControlServer(a, controlStatePath(configPath))
		if err != nil {
			resetErr = errors.Join(resetErr, fmt.Errorf("restart Rootyard control server: %w", err))
			return
		}
		a.control = control
	}()
	if a.updater != nil {
		a.UpdateCancel()
		deadline := time.Now().Add(3 * time.Second)
		for a.updater.downloading.Load() && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if a.updater.downloading.Load() {
			return errors.New("cancel update download: timed out")
		}
	}
	if a.control != nil {
		a.control.Close()
		a.control = nil
		controlClosed = true
	}

	remove := a.removePath
	if remove == nil {
		remove = os.Remove
	}
	removeAll := a.removeAll
	if removeAll == nil {
		removeAll = os.RemoveAll
	}
	removeFile := func(path string) error {
		if err := remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove Rootyard data %s: %w", path, err)
		}
		return nil
	}

	environmentPaths := projectenv.PathsForConfig(configPath)
	files := []string{
		configPath + ".tmp",
		controlStatePath(configPath),
		controlStatePath(configPath) + ".tmp",
		environmentPaths.Config,
		environmentPaths.ConfigLock,
		environmentPaths.State,
		environmentPaths.StateLock,
		environmentPaths.Config + ".tmp",
		environmentPaths.State + ".tmp",
	}
	for _, path := range files {
		if err := removeFile(path); err != nil {
			return err
		}
	}
	for _, pattern := range []string{
		filepath.Join(configDir, "."+filepath.Base(environmentPaths.Config)+".tmp-*"),
		filepath.Join(configDir, "."+filepath.Base(environmentPaths.State)+".tmp-*"),
		filepath.Join(configDir, filepath.Base(environmentPaths.State)+".corrupt-*"),
	} {
		matches, globErr := filepath.Glob(pattern)
		if globErr != nil {
			return fmt.Errorf("resolve Rootyard temporary data: %w", globErr)
		}
		for _, path := range matches {
			if err := removeFile(path); err != nil {
				return err
			}
		}
	}
	if filepath.Dir(environmentPaths.Resources) != configDir || filepath.Base(environmentPaths.Resources) != "environment-resources" {
		return errors.New("refusing unsafe environment resources path")
	}
	if err := removeAll(environmentPaths.Resources); err != nil {
		return fmt.Errorf("remove Rootyard environment resources: %w", err)
	}

	cacheRoot, err := a.userCacheDir()
	if err != nil {
		return fmt.Errorf("resolve Rootyard update cache: %w", err)
	}
	cacheRoot, err = filepath.Abs(cacheRoot)
	if err != nil || strings.TrimSpace(cacheRoot) == "" {
		return errors.New("resolve Rootyard update cache")
	}
	updates := filepath.Join(filepath.Clean(cacheRoot), "rootyard", "updates")
	if filepath.Base(updates) != "updates" || filepath.Base(filepath.Dir(updates)) != "rootyard" {
		return errors.New("refusing unsafe update cache path")
	}
	if err := removeAll(updates); err != nil {
		return fmt.Errorf("remove Rootyard update cache: %w", err)
	}

	// Delete the launcher config last so a partial failure remains retryable.
	if err := removeFile(configPath); err != nil {
		return err
	}
	return nil
}

func validateFactoryResetConfigPath(path string) (string, string, error) {
	if strings.TrimSpace(path) == "" {
		return "", "", errors.New("refusing empty Rootyard config path")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", "", fmt.Errorf("resolve Rootyard config path: %w", err)
	}
	absolute = filepath.Clean(absolute)
	dir := filepath.Dir(absolute)
	if absolute == string(filepath.Separator) || dir == absolute || dir == string(filepath.Separator) {
		return "", "", errors.New("refusing unsafe Rootyard config path")
	}
	return absolute, dir, nil
}

func (a *App) factoryResetInProgress() bool {
	a.environmentScanMu.Lock()
	defer a.environmentScanMu.Unlock()
	return a.factoryResetting
}
