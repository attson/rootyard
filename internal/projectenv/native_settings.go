package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// NativeSettingsCodec reuses provider parsing and planning without allowing a
// provider to choose a publication path. Only Service's native paths select it.
type NativeSettingsCodec interface {
	InspectNativeSettings(context.Context, Target, []byte, bool) (Snapshot, error)
	BuildNativeSettings(context.Context, ChangePlan, Snapshot) ([]byte, error)
}

type nativeSettingsAdapter struct {
	Adapter
	codec  NativeSettingsCodec
	native Target
}

func (s *Service) targetAdapter(target ManagedTarget, name string) Adapter {
	adapter := s.adapterByName[name]
	if adapter == nil || target.Kind == TargetDirectory {
		return adapter
	}
	codec, ok := adapter.(NativeSettingsCodec)
	path := s.store.targetPaths.settingsPath(target.Kind, name)
	if !ok || path == "" {
		return nil
	}
	return &nativeSettingsAdapter{Adapter: adapter, codec: codec, native: Target{Adapter: name, ID: "native:" + string(target.Kind) + ":" + name, WorktreePath: filepath.Dir(path), ConfigPath: path}}
}
func (a *nativeSettingsAdapter) Identify(ctx context.Context, _ string) (Target, error) {
	return a.native, ctx.Err()
}
func (a *nativeSettingsAdapter) Inspect(ctx context.Context, target Target) (Snapshot, error) {
	if target != a.native {
		return Snapshot{}, fmt.Errorf("native configuration identity changed")
	}
	snapshot, _, err := readNativeSettings(ctx, target)
	if err != nil {
		return Snapshot{}, err
	}
	parsed, err := a.codec.InspectNativeSettings(ctx, target, snapshot.NativeContent, snapshot.Exists)
	if err != nil {
		return Snapshot{}, err
	}
	parsed.Fingerprint = snapshot.Fingerprint
	parsed.NativeContent = snapshot.NativeContent
	parsed.Exists = snapshot.Exists
	return parsed, nil
}
func (a *nativeSettingsAdapter) Apply(ctx context.Context, plan ChangePlan) ApplyResult {
	result := ApplyResult{Target: plan.Target, Changes: plan.Changes, Status: ApplyBlocked}
	if plan.Target != a.native || len(plan.Blockers) > 0 {
		result.Issues = plan.Blockers
		return result
	}
	ctx, unlock, err := AcquireAdapterTransaction(ctx, []Target{a.native})
	if err != nil {
		result.Issues = []Issue{transactionIssue("lock native configuration", err)}
		return result
	}
	defer unlock()
	snapshot, mode, err := readNativeSettings(ctx, a.native)
	if err != nil {
		result.Issues = []Issue{transactionIssue("read native configuration", err)}
		return result
	}
	if snapshot.Fingerprint != plan.Fingerprint {
		result.Status = ApplyStale
		return result
	}
	if !settingHasWrites(plan) {
		result.Status = ApplyUnchanged
		return result
	}
	if a.Name() == "git" {
		parent, err := openTransactionDir(filepath.Dir(a.native.ConfigPath), true)
		if err != nil {
			result.Issues = []Issue{transactionIssue("create native Git parent", err)}
			return result
		}
		parent.Close()
		release, err := lockRestoreGitConfig(ctx, a.native.ConfigPath)
		if err != nil {
			result.Issues = []Issue{transactionIssue("lock native Git file", err)}
			return result
		}
		defer release()
	}
	data, err := a.codec.BuildNativeSettings(ctx, plan, snapshot)
	if err != nil {
		result.Issues = []Issue{transactionIssue("validate native configuration edits", err)}
		return result
	}
	return publishNativeSettings(ctx, plan, snapshot, mode, data)
}

func readNativeSettings(ctx context.Context, target Target) (Snapshot, os.FileMode, error) {
	snapshot := Snapshot{Target: target, Values: map[string][]OriginValue{}, Issues: []Issue{}}
	if err := ctx.Err(); err != nil {
		return snapshot, 0, err
	}
	parent, err := openTransactionDir(filepath.Dir(target.ConfigPath), false)
	mode := os.FileMode(0600)
	if errors.Is(err, os.ErrNotExist) {
		snapshot.Fingerprint = NativeFileStateFingerprint(false, 0, nil)
		return snapshot, mode, nil
	}
	if err != nil {
		return snapshot, 0, err
	}
	defer parent.Close()
	file, err := openSkillChild(parent, filepath.Base(target.ConfigPath), false)
	if errors.Is(err, os.ErrNotExist) {
		snapshot.Fingerprint = NativeFileStateFingerprint(false, 0, nil)
		return snapshot, mode, nil
	}
	if err != nil {
		return snapshot, 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return snapshot, 0, err
	}
	if !info.Mode().IsRegular() {
		return snapshot, 0, fmt.Errorf("native settings must be a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, 1<<20+1))
	if err != nil {
		return snapshot, 0, err
	}
	if len(data) > 1<<20 {
		return snapshot, 0, fmt.Errorf("native settings exceed size limit")
	}
	snapshot.Exists = true
	snapshot.NativeContent = data
	snapshot.Fingerprint = NativeFileStateFingerprint(true, info.Mode(), data)
	return snapshot, info.Mode(), ctx.Err()
}
func nativeSettingsEntryFingerprint(snapshot Snapshot, mode os.FileMode) string {
	if !snapshot.Exists {
		return "missing"
	}
	h := sha256.New()
	fingerprintPart(h, []any{".", uint32(mode)})
	content := sha256.Sum256(snapshot.NativeContent)
	fingerprintPart(h, hex.EncodeToString(content[:]))
	return hex.EncodeToString(h.Sum(nil))
}
func publishNativeSettings(ctx context.Context, plan ChangePlan, snapshot Snapshot, mode os.FileMode, data []byte) ApplyResult {
	result := ApplyResult{Target: plan.Target, Changes: plan.Changes, Status: ApplyFailed, Issues: []Issue{}}
	fail := func(err error) ApplyResult {
		result.Issues = append(result.Issues, transactionIssue("publish native settings", err))
		if IsCode(err, ErrStalePlan) {
			result.Status = ApplyStale
		}
		return result
	}
	latest, _, err := readNativeSettings(ctx, plan.Target)
	if err != nil {
		return fail(err)
	}
	if latest.Fingerprint != plan.Fingerprint {
		return fail(newError(ErrStalePlan, "native settings changed after preview", plan.Target.ConfigPath))
	}
	parent, err := openTransactionDir(filepath.Dir(plan.Target.ConfigPath), true)
	if err != nil {
		return fail(err)
	}
	defer parent.Close()
	stage, err := transactionName()
	if err != nil {
		return fail(err)
	}
	file, err := transactionCreate(parent, stage, mode.Perm())
	if err != nil {
		return fail(err)
	}
	defer transactionRemove(parent, stage, false)
	if err := file.Chmod(mode.Perm()); err != nil {
		file.Close()
		return fail(err)
	}
	_, err = file.Write(data)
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
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	err = swapTransactionEntryGuarded(ctx, parent, stage, filepath.Base(plan.Target.ConfigPath), nativeSettingsEntryFingerprint(snapshot, mode), func() {
		result.PublicationStarted = true
		result.NativeFingerprint = NativeFileStateFingerprint(true, mode, data)
	})
	if err != nil {
		return fail(err)
	}
	result.Status = ApplySuccess
	result.Fingerprint = NativeFileStateFingerprint(true, mode, data)
	return result
}
