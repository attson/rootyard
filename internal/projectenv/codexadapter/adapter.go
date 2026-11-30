package codexadapter

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"time"

	"rootyard/internal/projectenv"
)

const defaultGitTimeout = 10 * time.Second

type runner interface {
	Run(context.Context, string, ...string) (string, string, error)
}

type environmentRunner interface {
	RunWithEnv(context.Context, string, []string, ...string) (string, string, error)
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

type Adapter struct {
	runner      runner
	lookPath    func(string) (string, error)
	writeConfig func(*secureConfigDir, []byte, os.FileMode) error
	lockTimeout time.Duration
	beforeWrite func()
}

var _ projectenv.Adapter = (*Adapter)(nil)
var _ projectenv.PoolDefaultsInspector = (*Adapter)(nil)
var _ projectenv.PoolRepositoryInspector = (*Adapter)(nil)

func New() *Adapter {
	path, err := exec.LookPath("git")
	if err != nil {
		path = "git"
	}
	return &Adapter{
		runner: commandRunner{path: path, timeout: defaultGitTimeout}, lookPath: exec.LookPath,
		writeConfig: secureAtomicWrite, lockTimeout: 2 * time.Second,
	}
}

func (a *Adapter) Name() string { return "codex" }
