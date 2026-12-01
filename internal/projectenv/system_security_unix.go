//go:build !windows

package projectenv

import (
	"os"
	"syscall"
)

func installedSystemOwnerPolicy(simulated bool) (installedSystemPolicy, error) {
	policy := installedSystemPolicy{unixUID: 0}
	if simulated {
		policy.unixUID = uint32(os.Geteuid())
	}
	return policy, nil
}

func installedSystemSpecialSecurity(info os.FileInfo) string {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "ownership-unavailable"
	}
	return systemSecurityJSON([]any{uint32(info.Mode()), stat.Uid, stat.Gid})
}

func installedSystemEntrySecurity(file *os.File, info os.FileInfo, policy installedSystemPolicy) (string, bool) {
	acl, aclSafe, err := readSystemACL(file)
	detail := ""
	if err != nil {
		detail = err.Error()
	}
	metadata := systemSecurityJSON([]any{installedSystemSpecialSecurity(info), acl, detail})
	stat, ok := info.Sys().(*syscall.Stat_t)
	safe := ok && stat.Uid == policy.unixUID && info.Mode().Perm()&0022 == 0 && info.Mode()&(os.ModeSetuid|os.ModeSetgid) == 0
	return metadata, safe && aclSafe && err == nil
}
