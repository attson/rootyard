package gitadapter

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"rootyard/internal/projectenv"
	"strings"
)

// Git parses/updates a private independent copy; include files are never opened
// or modified. Native rules manage entries in the displayed scope's main file.
func nativeGitCopy(data []byte) (string, func(), error) {
	dir, err := os.MkdirTemp("", "rootyard-native-git-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, data, 0600); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return path, cleanup, nil
}
func (a *Adapter) InspectNativeSettings(ctx context.Context, target projectenv.Target, data []byte, exists bool) (projectenv.Snapshot, error) {
	return a.InspectNativeSettingsFields(ctx, target, data, exists, nil)
}

func (a *Adapter) InspectNativeSettingsFields(ctx context.Context, target projectenv.Target, data []byte, exists bool, keys []string) (projectenv.Snapshot, error) {
	for _, key := range keys {
		if err := projectenv.ValidateGitSettingKey(key); err != nil {
			return projectenv.Snapshot{}, err
		}
	}
	path, cleanup, err := nativeGitCopy(data)
	if err != nil {
		return projectenv.Snapshot{}, err
	}
	defer cleanup()
	snapshot := projectenv.Snapshot{Target: target, Exists: exists, NativeContent: append([]byte(nil), data...), Values: map[string][]projectenv.OriginValue{}, Issues: []projectenv.Issue{}, Fingerprint: projectenv.NativeFileStateFingerprint(exists, 0600, data)}
	if keys == nil {
		stdout, stderr, err := a.runner.Run(ctx, filepath.Dir(path), "config", "--file", path, "--no-includes", "--null", "--list")
		if err != nil {
			return snapshot, fmt.Errorf("parse native Git configuration: %s: %w", strings.TrimSpace(stderr), err)
		}
		snapshot.Values = parseGitList(stdout, target, false)
		return snapshot, nil
	}
	for _, key := range keys {
		stdout, stderr, err := a.runner.Run(ctx, filepath.Dir(path), "config", "--file", path, "--no-includes", "--null", "--get-all", key)
		if err != nil {
			if isExitCode(err, 1) {
				continue
			}
			return snapshot, fmt.Errorf("parse native Git configuration: %s: %w", strings.TrimSpace(stderr), err)
		}
		for _, value := range strings.Split(strings.TrimSuffix(stdout, "\x00"), "\x00") {
			snapshot.Values[key] = append(snapshot.Values[key], projectenv.OriginValue{Value: value, Origin: target.ConfigPath, MainConfig: true})
		}
	}
	return snapshot, nil
}
func (a *Adapter) BuildNativeSettings(ctx context.Context, plan projectenv.ChangePlan, current projectenv.Snapshot) ([]byte, error) {
	if err := projectenv.ValidateEnvironmentFields(projectenv.EnvironmentFields{Git: plan.Desired}); err != nil {
		return nil, err
	}
	path, cleanup, err := nativeGitCopy(current.NativeContent)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	for _, key := range sortedIntentKeys(plan.Desired) {
		intent := plan.Desired[key]
		var args []string
		switch intent.Mode {
		case projectenv.ModeSet:
			args = []string{"config", "--file", path, "--no-includes", "--replace-all", key, intent.Value}
		case projectenv.ModeClear:
			args = []string{"config", "--file", path, "--no-includes", "--unset-all", key}
		default:
			continue
		}
		_, stderr, err := a.runner.Run(ctx, filepath.Dir(path), args...)
		if err != nil && !(intent.Mode == projectenv.ModeClear && (isExitCode(err, 1) || isExitCode(err, 5))) {
			return nil, fmt.Errorf("build native Git configuration: %s: %w", strings.TrimSpace(stderr), err)
		}
	}
	if err := a.verifyTemporaryConfig(ctx, filepath.Dir(path), path, plan.Desired); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}
