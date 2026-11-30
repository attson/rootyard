package codexadapter

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"rootyard/internal/projectenv"
)

func (a *Adapter) Identify(ctx context.Context, path string) (projectenv.Target, error) {
	stdout, stderr, err := a.runner.Run(ctx, path, "rev-parse", "--show-toplevel")
	if err != nil {
		detail := strings.TrimSpace(stderr)
		if detail == "" {
			detail = err.Error()
		}
		return projectenv.Target{}, &projectenv.Error{Code: projectenv.ErrInvalidRepository, Message: "identify Codex project worktree", Detail: detail, Cause: err}
	}
	worktree := strings.TrimSpace(stdout)
	if !filepath.IsAbs(worktree) {
		worktree = filepath.Join(path, worktree)
	}
	return a.IdentifyDirectory(ctx, worktree)
}

// IdentifyDirectory keeps a managed directory's own .codex/config.toml even
// when it is not a repository or is nested below a repository root.
func (a *Adapter) IdentifyDirectory(ctx context.Context, path string) (projectenv.Target, error) {
	if err := ctx.Err(); err != nil {
		return projectenv.Target{}, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return projectenv.Target{}, &projectenv.Error{Code: projectenv.ErrInvalidRepository, Message: "resolve Codex project worktree", Detail: err.Error(), Cause: err}
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return projectenv.Target{}, &projectenv.Error{Code: projectenv.ErrInvalidRepository, Message: "resolve Codex project worktree", Detail: err.Error(), Cause: err}
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return projectenv.Target{}, err
	}
	if !info.IsDir() {
		return projectenv.Target{}, fmt.Errorf("Codex directory target is not a directory: %s", path)
	}
	worktree := filepath.Clean(resolved)
	return projectenv.Target{
		Adapter: a.Name(), ID: worktree, WorktreePath: worktree,
		ConfigPath: filepath.Join(worktree, ".codex", "config.toml"),
	}, nil
}
