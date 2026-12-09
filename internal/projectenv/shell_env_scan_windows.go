//go:build windows

package projectenv

import (
	"context"
	"time"
)

func defaultShellEnvironmentCollector(context.Context, []string) ([]shellEnvironment, []Issue) {
	return nil, nil
}

func collectShellEnvironments(context.Context, []string, time.Duration) ([]shellEnvironment, []Issue) {
	return nil, nil
}

func collectShellEnvironmentsFrom(context.Context, []string, time.Duration, []shellEnvironmentExecutable) ([]shellEnvironment, []Issue) {
	return nil, nil
}
