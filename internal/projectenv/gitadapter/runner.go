package gitadapter

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"time"
)

const defaultGitTimeout = 10 * time.Second

type Runner interface {
	Run(ctx context.Context, dir string, args ...string) (stdout, stderr string, err error)
}

type environmentRunner interface {
	RunWithEnv(ctx context.Context, dir string, env []string, args ...string) (stdout, stderr string, err error)
}

type scopedEnvironmentRunner struct {
	runner environmentRunner
	env    []string
}

func (r scopedEnvironmentRunner) Run(ctx context.Context, dir string, args ...string) (string, string, error) {
	return r.runner.RunWithEnv(ctx, dir, r.env, args...)
}

type commandRunner struct {
	path    string
	timeout time.Duration
}

func (r commandRunner) Run(ctx context.Context, dir string, args ...string) (string, string, error) {
	return r.RunWithEnv(ctx, dir, nil, args...)
}

func (r commandRunner) RunWithEnv(ctx context.Context, dir string, env []string, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.path, args...)
	cmd.Dir = dir
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}
