package codexadapter

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"rootyard/internal/projectenv"
)

func (a *Adapter) InspectPoolDefaults(ctx context.Context) (projectenv.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return projectenv.Snapshot{}, err
	}
	configPath, err := codexUserConfigPath()
	if err != nil {
		return projectenv.Snapshot{}, &projectenv.Error{
			Code: projectenv.ErrInvalidCodexConfig, Message: "locate Codex user configuration", Detail: err.Error(), Cause: err,
		}
	}
	target := projectenv.Target{
		Adapter: a.Name(), ID: configPath, WorktreePath: filepath.Dir(configPath), ConfigPath: configPath,
	}
	info, err := os.Stat(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return emptySnapshot(target), nil
	}
	if err != nil {
		return projectenv.Snapshot{}, codexUserConfigError("inspect Codex user configuration", configPath, err)
	}
	if !info.Mode().IsRegular() {
		return projectenv.Snapshot{}, codexUserConfigError("inspect Codex user configuration", configPath, errors.New("configuration must be a regular file"))
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return projectenv.Snapshot{}, codexUserConfigError("read Codex user configuration", configPath, err)
	}
	if err := ctx.Err(); err != nil {
		return projectenv.Snapshot{}, err
	}
	parsed, err := parseDocument(data)
	if err != nil {
		return projectenv.Snapshot{}, err
	}
	values := make(map[string][]projectenv.OriginValue, len(projectenv.SupportedCodexKeys))
	for _, key := range projectenv.SupportedCodexKeys {
		assignment, ok := parsed.Assignments[key]
		if !ok {
			continue
		}
		values[key] = []projectenv.OriginValue{{Value: assignment.Value, Origin: configPath, MainConfig: true}}
	}
	return projectenv.Snapshot{
		Target: target, Values: values, Fingerprint: configFingerprint(true, data), Issues: []projectenv.Issue{}, Exists: true,
	}, nil
}

func (a *Adapter) InspectPoolRepository(ctx context.Context, path string) (projectenv.Snapshot, error) {
	snapshot, err := inspectPoolRepositoryWithAdapter(ctx, a, path)
	if err == nil || ctx.Err() != nil {
		return snapshot, err
	}
	runner, ok := a.runner.(environmentRunner)
	if !ok {
		return projectenv.Snapshot{}, err
	}
	isolated := *a
	isolated.runner = scopedEnvironmentRunner{
		runner: runner,
		env:    []string{"GIT_CONFIG_GLOBAL=" + os.DevNull},
	}
	return inspectPoolRepositoryWithAdapter(ctx, &isolated, path)
}

func inspectPoolRepositoryWithAdapter(ctx context.Context, adapter *Adapter, path string) (projectenv.Snapshot, error) {
	target, err := adapter.Identify(ctx, path)
	if err != nil {
		return projectenv.Snapshot{}, err
	}
	return adapter.Inspect(ctx, target)
}

func codexUserConfigPath() (string, error) {
	configHome := os.Getenv("CODEX_HOME")
	if configHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		configHome = filepath.Join(home, ".codex")
	}
	abs, err := filepath.Abs(configHome)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Clean(abs), "config.toml"), nil
}

func codexUserConfigError(message, path string, err error) error {
	return &projectenv.Error{
		Code: projectenv.ErrInvalidCodexConfig, Message: message, Detail: err.Error() + ": " + path, Cause: err,
	}
}
