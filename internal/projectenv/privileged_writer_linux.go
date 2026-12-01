//go:build linux

package projectenv

import (
	"context"
	"errors"
	"os/exec"
)

func launchPrivilegedHelper(ctx context.Context, executable string, args []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Once the authorized helper starts, wait for its result even if the caller
	// cancels. Killing it mid-rename would defeat its compensation contract.
	cmd := exec.Command("pkexec", append([]string{executable}, args...)...)
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && (exit.ExitCode() == 126 || exit.ExitCode() == 127) {
		return newError(ErrAuthorizationDenied, "system authorization denied", "")
	}
	return err
}
