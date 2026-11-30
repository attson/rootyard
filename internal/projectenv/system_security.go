package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
)

type installedSystemPolicy struct {
	unixUID      uint32
	windowsOwner string
}

// Only the trusted Store/helper root selects the temporary-root exception.
// TargetPlan and privileged-request payloads never choose an administrator.
func installedSystemPolicyFor(configuredRoot string) (installedSystemPolicy, error) {
	native, err := nativeSystemSkillsPath()
	if err != nil {
		return installedSystemPolicy{}, err
	}
	native = privilegedRootsFor(Paths{}, native).Native
	simulated := configuredRoot != "" && normalizePath(privilegedRootsFor(Paths{}, configuredRoot).Native) != normalizePath(native)
	return installedSystemOwnerPolicy(simulated)
}

type systemSecurityInspection struct {
	Fingerprint string
	RootSafe    bool
	Safe        map[string]bool
	identity    os.FileInfo
}

func systemSecurityJSON(value any) string {
	data, _ := json.Marshal(value)
	return string(data)
}

// Inspect every held no-follow entry, including empty directories. Security
// errors make a snapshot unsafe; I/O or identity changes abort the inspection.
// RootSafe describes the root itself; Safe records each complete subtree.
func inspectInstalledSystemSecurity(ctx context.Context, root *os.File, policy installedSystemPolicy) (systemSecurityInspection, error) {
	result := systemSecurityInspection{Safe: map[string]bool{}}
	h := sha256.New()
	var walk func(*os.File, string) (bool, error)
	walk = func(file *os.File, relative string) (bool, error) {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		before, err := file.Stat()
		if err != nil {
			return false, err
		}
		metadata, safe := installedSystemEntrySecurity(file, before, policy)
		fingerprintPart(h, []string{relative, metadata})
		if relative == "." {
			result.RootSafe = safe
		}
		if before.IsDir() {
			children, err := file.ReadDir(-1)
			if err != nil {
				return false, err
			}
			sort.Slice(children, func(i, j int) bool { return children[i].Name() < children[j].Name() })
			for _, child := range children {
				info, err := transactionInfo(file, child.Name())
				if err != nil {
					return false, err
				}
				name := filepath.Join(relative, child.Name())
				if !info.IsDir() && !info.Mode().IsRegular() {
					fingerprintPart(h, []string{name, installedSystemSpecialSecurity(info)})
					result.Safe[name] = false
					safe = false
					continue
				}
				held, err := openSkillChild(file, child.Name(), info.IsDir())
				if err != nil {
					return false, err
				}
				opened, statErr := held.Stat()
				if statErr != nil || !sameNativeFileState(info, opened) {
					held.Close()
					return false, errors.Join(statErr, newError(ErrStalePlan, "system entry changed while opening security policy", name))
				}
				childSafe, err := walk(held, name)
				held.Close()
				if err != nil {
					return false, err
				}
				current, err := transactionInfo(file, child.Name())
				if err != nil || !sameNativeFileState(info, current) {
					return false, errors.Join(err, newError(ErrStalePlan, "system entry replaced while reading security policy", name))
				}
				safe = safe && childSafe
			}
		}
		after, err := file.Stat()
		if err != nil {
			return false, err
		}
		current, _ := installedSystemEntrySecurity(file, after, policy)
		if !sameNativeFileState(before, after) || current != metadata {
			return false, newError(ErrStalePlan, "system security policy changed during inspection", relative)
		}
		result.Safe[relative] = safe
		return safe, nil
	}
	if _, err := walk(root, "."); err != nil {
		return systemSecurityInspection{}, err
	}
	result.Fingerprint = hex.EncodeToString(h.Sum(nil))
	return result, nil
}

func inspectSystemSecurityPath(ctx context.Context, path, configuredRoot string) (systemSecurityInspection, error) {
	policy, err := installedSystemPolicyFor(configuredRoot)
	if err != nil {
		return systemSecurityInspection{}, err
	}
	root, err := openTransactionDir(path, false)
	if errors.Is(err, os.ErrNotExist) {
		return systemSecurityInspection{Fingerprint: "missing", Safe: map[string]bool{}}, nil
	}
	if err != nil {
		return systemSecurityInspection{}, err
	}
	defer root.Close()
	before, err := root.Stat()
	if err != nil {
		return systemSecurityInspection{}, err
	}
	result, err := inspectInstalledSystemSecurity(ctx, root, policy)
	if err != nil {
		return systemSecurityInspection{}, err
	}
	result.identity = before
	current, err := openTransactionDir(path, false)
	if err != nil {
		return systemSecurityInspection{}, err
	}
	defer current.Close()
	after, err := current.Stat()
	if err != nil || !sameNativeFileState(before, after) {
		return systemSecurityInspection{}, errors.Join(err, newError(ErrStalePlan, "system root replaced during security inspection", path))
	}
	return result, nil
}

func systemSecurityFingerprint(ctx context.Context, path string) (string, error) {
	inspection, err := inspectSystemSecurityPath(ctx, path, path)
	return inspection.Fingerprint, err
}
