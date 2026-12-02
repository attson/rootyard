package projectenv

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func (x *targetExecutor) prepareSystemRequest(ctx context.Context, r TargetApplyResult, target ManagedTarget, plan *TargetPlan, restore *ArchiveManifest) (PrivilegedRequest, ArchiveManifest, func(), error) {
	hasSettings := false
	if plan != nil {
		for _, setting := range plan.SettingPlans {
			hasSettings = hasSettings || settingHasWrites(setting)
		}
	}
	if restore != nil {
		for _, entry := range restore.Entries {
			hasSettings = hasSettings || entry.Provider == "git" || entry.Provider == "codex"
		}
	}
	if !hasSettings {
		return x.prepareSystemSkillRequest(ctx, r, target, plan, restore)
	}
	roots := x.s.systemRoots()
	request := PrivilegedRequest{TargetID: target.ID, ApplyID: r.ApplyID, Operations: []PrivilegedOperation{}}
	manifest := ArchiveManifest{ApplyID: r.ApplyID, TargetID: target.ID, CreatedAt: r.CreatedAt, Target: target, SelectedSkillIDs: []string{}, Entries: []ArchiveEntry{}, ProviderFingerprints: map[string]string{}}
	if target.ID != SystemTargetID || target.Kind != TargetSystem || target.Path != x.s.store.targetPaths.SystemSkills || !archiveLeaf(r.ApplyID) {
		return request, manifest, func() {}, fmt.Errorf("invalid native system identity")
	}
	hasSkills := plan != nil && skillsHaveWrites(plan.Skills)
	if restore != nil {
		for _, entry := range restore.Entries {
			hasSkills = hasSkills || entry.Provider == "skills"
		}
	}
	cleanup := func() {}
	if hasSkills {
		var err error
		request, manifest, cleanup, err = x.prepareSystemSkillRequest(ctx, r, target, plan, restore)
		if err != nil {
			return request, manifest, cleanup, err
		}
		request.Operations = request.Operations[:len(request.Operations)-1]
	}
	// A missing shared parent must be removed after both Skills and settings,
	// otherwise the still-present configuration makes the parent nonempty.
	var parentOperation *PrivilegedOperation
	if hasSkills {
		operations := []PrivilegedOperation{}
		for _, op := range request.Operations {
			if op.Destination == filepath.Dir(roots.Native) {
				copy := op
				parentOperation = &copy
			} else {
				operations = append(operations, op)
			}
		}
		request.Operations = operations
	}
	staging := filepath.Join(roots.Staging, r.ApplyID, target.ID)
	stage, err := openTransactionDir(staging, true)
	if err != nil {
		cleanup()
		return request, manifest, func() {}, err
	}
	defer stage.Close()
	oldCleanup := cleanup
	cleanup = func() {
		oldCleanup()
		if dir, err := openTransactionDir(filepath.Dir(staging), false); err == nil {
			_ = removeTransactionEntry(dir, target.ID)
			dir.Close()
		}
		_ = os.Remove(filepath.Dir(staging))
	}
	fail := func(err error) (PrivilegedRequest, ArchiveManifest, func(), error) {
		cleanup()
		return request, manifest, func() {}, err
	}
	archive := filepath.Join(roots.Archives, r.ApplyID, target.ID)
	if manifest.ProviderFingerprints == nil {
		manifest.ProviderFingerprints = map[string]string{}
	}
	for _, provider := range []string{"git", "codex"} {
		path := x.s.store.targetPaths.settingsPath(TargetSystem, provider)
		if path == "" {
			continue
		}
		_, slot := roots.settingSlot(path)
		if slot == "" {
			return fail(fmt.Errorf("system path is not canonical"))
		}
		adapter := x.s.targetAdapter(target, provider)
		nativeAdapter, ok := adapter.(*nativeSettingsAdapter)
		if !ok {
			return fail(fmt.Errorf("native settings provider unavailable"))
		}
		var stored *ChangePlan
		if plan != nil {
			for i := range plan.SettingPlans {
				setting := &plan.SettingPlans[i]
				if setting.Adapter == provider && settingHasWrites(*setting) {
					stored = setting
					break
				}
			}
		}
		var previous *ArchiveEntry
		if restore != nil {
			for i := range restore.Entries {
				entry := &restore.Entries[i]
				if entry.Provider == provider && entry.NativePath == path {
					previous = entry
					break
				}
			}
		}
		if stored == nil && previous == nil {
			continue
		}
		snapshot, mode, err := readNativeSettings(ctx, nativeAdapter.native)
		if err != nil {
			return fail(err)
		}
		source := filepath.Join(staging, provider)
		restoreSource := ""
		if stored != nil {
			if snapshot.Fingerprint != stored.Fingerprint {
				return fail(newError(ErrStalePlan, "system settings changed before staging", path))
			}
			content, err := nativeAdapter.codec.BuildNativeSettings(ctx, *stored, snapshot)
			if err != nil {
				return fail(err)
			}
			if !snapshot.Exists {
				mode = 0644
			}
			file, err := transactionCreate(stage, provider, mode.Perm())
			if err != nil {
				return fail(err)
			}
			if err := file.Chmod(mode.Perm()); err != nil {
				file.Close()
				return fail(err)
			}
			_, err = file.Write(content)
			if err == nil {
				err = file.Sync()
			}
			closeErr := file.Close()
			if err != nil {
				return fail(err)
			}
			if closeErr != nil {
				return fail(closeErr)
			}
			manifest.ProviderFingerprints[provider] = snapshot.Fingerprint
		} else if previous.Existed {
			expected := filepath.ToSlash(filepath.Join("archives", restore.ApplyID, target.ID, "entries", slot))
			if previous.StoredPath != expected || previous.Symlink || !os.FileMode(previous.Mode).IsRegular() {
				return fail(fmt.Errorf("invalid native settings archive"))
			}
			source = filepath.Join(x.s.store.paths.Resources, filepath.FromSlash(previous.StoredPath))
			restoreSource = source
		} else {
			source = ""
		}
		expected := nativeSettingsEntryFingerprint(snapshot, mode)
		security, err := systemSecurityFingerprint(ctx, path)
		if err != nil {
			return fail(err)
		}
		if plan != nil && security != plan.ObservedSettingFingerprints[provider+"-security"] {
			return fail(newError(ErrStalePlan, "system settings security changed after preview", path))
		}
		sourceFP := "missing"
		if source != "" {
			sourceFP, err = privilegedFingerprint(ctx, source)
			if err != nil {
				return fail(err)
			}
		}
		entry := ArchiveEntry{Provider: provider, NativePath: path, Existed: snapshot.Exists}
		if snapshot.Exists {
			entry.Mode = uint32(mode)
			entry.StoredPath = filepath.ToSlash(filepath.Join("archives", r.ApplyID, target.ID, "entries", slot))
		}
		manifest.Entries = append(manifest.Entries, entry)
		request.Operations = append(request.Operations, PrivilegedOperation{Source: source, RestoreSource: restoreSource, Destination: path, Archive: filepath.Join(archive, "entries", slot), ExpectedFingerprint: expected, ExpectedSecurityFingerprint: security, SourceFingerprint: sourceFP})
	}
	if parentOperation != nil {
		request.Operations = append(request.Operations, *parentOperation)
	}
	_ = transactionRemove(stage, "manifest.json", false)
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fail(err)
	}
	if err := writePrivateFile(stage, "manifest.json", append(data, '\n')); err != nil {
		return fail(err)
	}
	source := filepath.Join(staging, "manifest.json")
	fp, err := privilegedFingerprint(ctx, source)
	if err != nil {
		return fail(err)
	}
	request.Operations = append(request.Operations, PrivilegedOperation{Source: source, Destination: filepath.Join(archive, "manifest.json"), ExpectedFingerprint: "missing", SourceFingerprint: fp})
	if err := syncTransactionDir(stage); err != nil {
		return fail(err)
	}
	if err := validatePrivilegedRequest(ctx, roots, request); err != nil {
		return fail(err)
	}
	created := []string{}
	if err := privilegedParents(filepath.Join(archive, "entries", "0002"), &created, 0700); err != nil {
		return fail(err)
	}
	previousCleanup := cleanup
	cleanup = func() {
		previousCleanup()
		for i := len(created) - 1; i >= 0; i-- {
			_ = os.Remove(created[i])
		}
	}
	return request, manifest, cleanup, nil
}
