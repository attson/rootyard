//go:build (!darwin && !linux && !windows) || (darwin && !cgo)

package projectenv

import "context"

func launchPrivilegedHelper(context.Context, string, []string) error {
	return newError("authorization_required", "native authorization is unavailable in this build", "")
}
