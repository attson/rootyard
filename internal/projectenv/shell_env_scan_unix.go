//go:build !windows

package projectenv

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func defaultShellEnvironmentCollector(ctx context.Context, variables []string) ([]shellEnvironment, []Issue) {
	return collectShellEnvironments(ctx, variables, shellEnvironmentTimeout)
}

func collectShellEnvironments(ctx context.Context, variables []string, timeout time.Duration) ([]shellEnvironment, []Issue) {
	return collectShellEnvironmentsFrom(ctx, variables, timeout, systemShellEnvironmentExecutables())
}

func collectShellEnvironmentsFrom(ctx context.Context, variables []string, timeout time.Duration, shells []shellEnvironmentExecutable) ([]shellEnvironment, []Issue) {
	environments := []shellEnvironment{}
	warnings := []Issue{}
	for _, shell := range shells {
		if ctx.Err() != nil {
			break
		}
		values, err := readShellEnvironment(ctx, shell.Path, variables, timeout)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			warnings = append(warnings, poolScanIssue("", "", "inspect "+shell.Name+" environment", "", errors.New("shell environment is unavailable")))
			continue
		}
		environments = append(environments, shellEnvironment{Name: shell.Name, Path: shell.Path, Values: values})
	}
	return environments, warnings
}

func systemShellEnvironmentExecutables() []shellEnvironmentExecutable {
	candidates := []string{}
	if data, err := os.ReadFile("/etc/shells"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "#") {
				candidates = append(candidates, line)
			}
		}
	}
	candidates = append(candidates, "/bin/zsh", "/usr/bin/zsh", "/bin/bash", "/usr/bin/bash")
	result := make([]shellEnvironmentExecutable, 0, 2)
	for _, name := range []string{"zsh", "bash"} {
		for _, candidate := range candidates {
			candidate = filepath.Clean(candidate)
			if !filepath.IsAbs(candidate) || filepath.Base(candidate) != name {
				continue
			}
			info, err := os.Stat(candidate)
			if err != nil || info.IsDir() || info.Mode().Perm()&0111 == 0 {
				continue
			}
			result = append(result, shellEnvironmentExecutable{Name: name, Path: candidate})
			break
		}
	}
	return result
}

func readShellEnvironment(ctx context.Context, path string, variables []string, timeout time.Duration) (map[string]string, error) {
	commandCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	command := exec.CommandContext(commandCtx, path, "-i", "-c", shellEnvironmentCommand(variables))
	command.Env = environmentWithoutVariables(os.Environ(), variables)
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error {
		if command.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	command.WaitDelay = time.Second
	output := &limitedShellOutput{limit: shellEnvironmentOutputLimit}
	command.Stdout = output
	command.Stderr = io.Discard
	if err := command.Run(); err != nil {
		return nil, errors.New("shell environment command failed")
	}
	if output.exceeded {
		return nil, errors.New("shell environment output exceeded limit")
	}
	return parseShellEnvironmentOutput(output.data.Bytes(), variables)
}

func environmentWithoutVariables(environment, variables []string) []string {
	excluded := make(map[string]struct{}, len(variables))
	for _, variable := range variables {
		excluded[variable] = struct{}{}
	}
	filtered := make([]string, 0, len(environment))
	for _, entry := range environment {
		name := entry
		for index, character := range entry {
			if character == '=' {
				name = entry[:index]
				break
			}
		}
		if _, remove := excluded[name]; !remove {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}
