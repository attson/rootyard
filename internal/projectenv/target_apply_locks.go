package projectenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Managed transactions retain these locks across archive, publication, and
// compensation. They also serialize distinct targets sharing Git common dirs
// or the same native Skill root, without recursively taking adapter Apply locks.
func lockNativeTransactions(ctx context.Context, targets []Target) (func(), error) {
	paths := []string{}
	for _, target := range targets {
		paths = append(paths, AdapterFileLockPath("managed-native-"+target.Adapter, normalizePath(target.ConfigPath)))
	}
	sort.Strings(paths)
	return lockTransactionFiles(ctx, paths)
}

func lockTransactionFiles(ctx context.Context, paths []string) (func(), error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	unlocks := []func() error{}
	unlock := func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			_ = unlocks[i]()
		}
	}
	previous := ""
	for _, path := range paths {
		if path == previous {
			continue
		}
		previous = path
		release, err := AcquireFileLock(ctx, path)
		if err != nil {
			unlock()
			return nil, err
		}
		unlocks = append(unlocks, release)
	}
	return unlock, nil
}

func transactionPlanTargets(plan TargetPlan) []Target {
	targets := []Target{}
	for _, setting := range plan.SettingPlans {
		if settingHasWrites(setting) {
			targets = append(targets, setting.Target)
		}
	}
	if skillsHaveWrites(plan.Skills) {
		targets = append(targets, Target{Adapter: "skills", ID: plan.Target.ID, ConfigPath: plan.Skills.NativePath})
	}
	return targets
}

func (x *targetExecutor) manifestTargets(ctx context.Context, manifest ArchiveManifest) ([]Target, error) {
	targets := []Target{}
	for _, provider := range []string{"git", "codex", "skills"} {
		present := false
		for _, entry := range manifest.Entries {
			if entry.Provider == provider {
				present = true
				break
			}
		}
		if !present {
			continue
		}
		if provider == "skills" {
			path := manifest.Target.Path
			if manifest.Target.Kind == TargetDirectory {
				path = filepath.Join(path, ".agents", "skills")
			}
			targets = append(targets, Target{Adapter: provider, ID: manifest.Target.ID, ConfigPath: path})
			continue
		}
		a := x.s.adapterByName[provider]
		if a == nil {
			return nil, newError(ErrApplyFailed, "rollback provider unavailable", provider)
		}
		native, err := a.Identify(ctx, manifest.Target.Path)
		if err != nil {
			return nil, err
		}
		if err := validateSettingBoundary(manifest.Target, native, provider); err != nil {
			return nil, err
		}
		targets = append(targets, native)
	}
	return targets, nil
}

// Restore coordinates with existing setting Apply calls and Git's native
// config.lock protocol. The same locks cover rollback's safety snapshot.
func lockRestoreTargets(ctx context.Context, targets []Target) (func(), error) {
	paths := []string{}
	for _, target := range targets {
		if target.Adapter != "skills" {
			paths = append(paths, AdapterFileLockPath(target.Adapter, target.ID))
		}
	}
	sort.Strings(paths)
	unlockAdapters, err := lockTransactionFiles(ctx, paths)
	if err != nil {
		return nil, err
	}
	unlocks := []func(){unlockAdapters}
	unlock := func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
	}
	for _, target := range targets {
		if target.Adapter != "git" {
			continue
		}
		release, err := lockRestoreGitConfig(ctx, target.ConfigPath)
		if err != nil {
			unlock()
			return nil, err
		}
		unlocks = append(unlocks, release)
	}
	return unlock, nil
}

func lockRestoreGitConfig(ctx context.Context, path string) (func(), error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	parent, err := openTransactionDir(filepath.Dir(path), false)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(path) + ".lock"
	for {
		file, err := transactionCreate(parent, name, 0600)
		if err == nil {
			return func() {
				_ = file.Close()
				_ = transactionRemove(parent, name, false)
				_ = syncTransactionDir(parent)
				_ = parent.Close()
			}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			_ = parent.Close()
			return nil, err
		}
		timer := time.NewTimer(fileLockRetryInterval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			_ = parent.Close()
			return nil, &Error{Code: ErrLockTimeout, Message: "timed out waiting for native Git restore lock", Detail: path, Cause: ctx.Err()}
		case <-timer.C:
		}
	}
}
