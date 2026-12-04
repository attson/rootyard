package gitadapter

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"

	"rootyard/internal/projectenv"
)

func (a *Adapter) InspectPoolDefaults(ctx context.Context) (projectenv.Snapshot, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return projectenv.Snapshot{}, &projectenv.Error{
			Code: projectenv.ErrInvalidGitConfig, Message: "locate global Git configuration", Detail: err.Error(), Cause: err,
		}
	}
	snapshot := projectenv.Snapshot{
		Target: projectenv.Target{Adapter: a.Name(), ID: "global", WorktreePath: home},
		Values: make(map[string][]projectenv.OriginValue, len(projectenv.SupportedGitKeys)),
	}
	for _, key := range projectenv.SupportedGitKeys {
		stdout, stderr, runErr := a.runner.Run(ctx, home, "config", "--global", "--includes", "--show-origin", "--null", "--get-all", key)
		if runErr != nil {
			var exitErr *exec.ExitError
			if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 1 && strings.TrimSpace(stdout) == "" {
				snapshot.Values[key] = []projectenv.OriginValue{}
				continue
			}
			detail := strings.TrimSpace(stderr)
			if detail == "" {
				detail = runErr.Error()
			}
			return projectenv.Snapshot{}, &projectenv.Error{
				Code: projectenv.ErrInvalidGitConfig, Message: "inspect global Git configuration", Detail: detail, Cause: runErr,
			}
		}
		snapshot.Values[key] = parsePoolDefaultValues(stdout, home)
	}
	return snapshot, nil
}

func parsePoolDefaultValues(output, base string) []projectenv.OriginValue {
	fields := strings.Split(strings.TrimSuffix(output, "\x00"), "\x00")
	if len(fields) == 1 && fields[0] == "" {
		return []projectenv.OriginValue{}
	}
	values := make([]projectenv.OriginValue, 0, len(fields)/2)
	for index := 0; index+1 < len(fields); index += 2 {
		origin := fields[index]
		value := fields[index+1]
		origin = strings.TrimPrefix(origin, "file:")
		values = append(values, projectenv.OriginValue{
			Value: value, Origin: canonicalOriginPath(base, origin), MainConfig: true,
		})
	}
	return values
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
	snapshot, err := adapter.Inspect(ctx, target)
	if err != nil {
		return snapshot, err
	}
	// Custom discovery uses the bounded main-file inspector. Legacy pool reads
	// retain their built-in-only contract, including its historical includes.
	values := make(map[string][]projectenv.OriginValue, len(projectenv.SupportedGitKeys))
	for _, key := range projectenv.SupportedGitKeys {
		values[key] = snapshot.Values[key]
	}
	snapshot.Values = values
	return snapshot, nil
}
