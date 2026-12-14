package projectenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

type adapterTransactionKey struct{}
type adapterTransaction struct {
	active  atomic.Bool
	targets map[string]Target
}

// AcquireAdapterTransaction is shared by ordinary Adapter.Apply and complete
// target transactions. Borrowing a matching active context does not reacquire
// locks. Extending an active lease is rejected to preserve global lock ordering.
// Git's config.lock is a sentinel retained until release, never the publish temp.
func AcquireAdapterTransaction(ctx context.Context, targets []Target) (context.Context, func(), error) {
	if lease, ok := ctx.Value(adapterTransactionKey{}).(*adapterTransaction); ok && lease.active.Load() {
		for _, target := range targets {
			held, ok := lease.targets[adapterTransactionIdentity(target)]
			if !ok || held != target {
				return ctx, nil, newError(ErrInvalidRepository, "adapter transaction target changed", target.ConfigPath)
			}
		}
		return ctx, func() {}, nil
	}
	paths := []string{}
	for _, target := range targets {
		paths = append(paths, AdapterFileLockPath("native-config-path", normalizePath(target.ConfigPath)))
		if target.Adapter == "skills" {
			paths = append(paths, AdapterFileLockPath("managed-native-skills", normalizePath(target.ConfigPath)))
		} else {
			paths = append(paths, AdapterFileLockPath(target.Adapter, target.ID))
		}
	}
	sort.Strings(paths)
	unlockFiles, err := lockTransactionFiles(ctx, paths)
	if err != nil {
		return ctx, nil, err
	}
	unlocks := []func(){unlockFiles}
	release := func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
	}
	native := append([]Target{}, targets...)
	sort.Slice(native, func(i, j int) bool { return native[i].ConfigPath < native[j].ConfigPath })
	seen := map[string]bool{}
	for _, target := range native {
		if target.Adapter == "git" && !strings.HasPrefix(target.ID, "native:") && !seen[target.ConfigPath] {
			seen[target.ConfigPath] = true
			unlock, err := lockRestoreGitConfig(ctx, target.ConfigPath)
			if err != nil {
				release()
				return ctx, nil, err
			}
			unlocks = append(unlocks, unlock)
		}
	}
	lease := &adapterTransaction{targets: map[string]Target{}}
	for _, target := range targets {
		lease.targets[adapterTransactionIdentity(target)] = target
	}
	lease.active.Store(true)
	return context.WithValue(ctx, adapterTransactionKey{}, lease), func() {
		if lease.active.Swap(false) {
			release()
		}
	}, nil
}

func adapterTransactionIdentity(target Target) string { return target.Adapter + "\x00" + target.ID }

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
		targets = append(targets, setting.Target)
	}
	if skillsHaveWrites(plan.Skills) {
		targets = append(targets, Target{Adapter: "skills", ID: plan.Target.ID, ConfigPath: plan.Skills.NativePath})
	}
	for index, skills := range plan.AdditionalSkills {
		if skillsHaveWrites(skills) {
			targets = append(targets, Target{Adapter: fmt.Sprintf("skills:%d", index+1), ID: plan.Target.ID, ConfigPath: skills.NativePath})
		}
	}
	return targets
}

func (x *targetExecutor) manifestTargets(ctx context.Context, manifest ArchiveManifest) ([]Target, error) {
	targets := []Target{}
	for _, provider := range manifestProviders(manifest) {
		if strings.HasPrefix(provider, "skills") {
			path, err := x.manifestSkillPath(manifest, provider)
			if err != nil {
				return nil, err
			}
			targets = append(targets, Target{Adapter: provider, ID: manifest.Target.ID, ConfigPath: path})
			continue
		}
		a := x.s.targetAdapter(manifest.Target, provider)
		if a == nil {
			return nil, newError(ErrApplyFailed, "rollback provider unavailable", provider)
		}
		native, err := identifyManagedTarget(ctx, a, manifest.Target)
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

func manifestProviders(manifest ArchiveManifest) []string {
	present := map[string]bool{}
	for _, entry := range manifest.Entries {
		present[entry.Provider] = true
	}
	result := []string{}
	for _, provider := range []string{"git", "codex", "skills"} {
		if present[provider] {
			result = append(result, provider)
			delete(present, provider)
		}
	}
	extra := make([]string, 0, len(present))
	for provider := range present {
		extra = append(extra, provider)
	}
	sort.Strings(extra)
	return append(result, extra...)
}

func (x *targetExecutor) manifestSkillPath(manifest ArchiveManifest, provider string) (string, error) {
	if provider == "skills" {
		path := manifest.Target.Path
		if manifest.Target.Kind == TargetDirectory {
			path = filepath.Join(path, ".agents", "skills")
		}
		return path, nil
	}
	var index int
	if _, err := fmt.Sscanf(provider, "skills:%d", &index); err != nil || index < 1 || manifest.Target.Kind != TargetUser {
		return "", newError(ErrApplyFailed, "invalid additional Skill provider", provider)
	}
	sources := x.s.store.targetPaths.normalizedUserSkillSources()
	if index >= len(sources) {
		return "", newError(ErrApplyFailed, "additional Skill source unavailable", provider)
	}
	return sources[index], nil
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
