package projectenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (s *Service) systemRoots() privilegedRoots {
	roots := privilegedRootsFor(s.store.paths, s.store.targetPaths.SystemSkills)
	roots.Git = canonicalSystemAlias(s.store.targetPaths.SystemGit)
	roots.Codex = canonicalSystemAlias(s.store.targetPaths.SystemCodex)
	return roots
}
func (r privilegedRoots) nativeFile(path string) bool {
	return path != "" && (path == r.Git || path == r.Codex)
}
func (r privilegedRoots) nativeDestination(path string) bool {
	return path == r.Native || r.nativeFile(path)
}
func (r privilegedRoots) settingSlot(path string) (string, string) {
	if path != "" && path == r.Git {
		return "git", "0002"
	}
	if path != "" && path == r.Codex {
		return "codex", "0003"
	}
	return "", ""
}
func validatePrivilegedSettingsRequest(ctx context.Context, roots privilegedRoots, r PrivilegedRequest) error {
	if r.TargetID != SystemTargetID || !strings.HasPrefix(r.ApplyID, "apply_") || len(r.ApplyID) <= 6 || !archiveLeaf(r.ApplyID) || len(r.Operations) < 2 || len(r.Operations) > 5 {
		return fmt.Errorf("invalid native settings transaction identity")
	}
	for _, path := range []string{roots.Native, roots.Staging, roots.Archives, roots.Requests} {
		if err := privilegedPath(path); err != nil {
			return err
		}
	}
	stage := filepath.Join(roots.Staging, r.ApplyID, r.TargetID)
	archive := filepath.Join(roots.Archives, r.ApplyID, r.TargetID)
	if r.Operations[len(r.Operations)-1].Destination != filepath.Join(archive, "manifest.json") {
		return fmt.Errorf("native settings transaction requires a final manifest")
	}
	legacy := r
	legacy.Operations = nil
	seen := map[string]bool{}
	lastOrder := -1
	for i, op := range r.Operations {
		if err := privilegedPath(op.Destination); err != nil {
			return err
		}
		if seen[op.Destination] {
			return fmt.Errorf("duplicate native destination")
		}
		seen[op.Destination] = true
		if op.Destination == roots.Native {
			if i != 0 {
				return fmt.Errorf("Skills publication must precede settings")
			}
			legacy.Operations = append(legacy.Operations, op)
			continue
		}
		if op.Destination == filepath.Dir(roots.Native) {
			legacy.Operations = append(legacy.Operations, op)
			continue
		}
		provider, slot := roots.settingSlot(op.Destination)
		if provider == "" {
			if i != len(r.Operations)-1 || op.Destination != filepath.Join(archive, "manifest.json") || op.Source != filepath.Join(stage, "manifest.json") || op.Archive != "" || op.RestoreSource != "" || op.ExpectedSecurityFingerprint != "" {
				return fmt.Errorf("destination is not allowlisted")
			}
			if err := validatePrivilegedSettingSource(ctx, op.Source, op.SourceFingerprint); err != nil {
				return err
			}
			if op.ExpectedFingerprint != "missing" {
				return fmt.Errorf("manifest destination must be absent")
			}
			if fp, err := privilegedFingerprint(ctx, op.Destination); err != nil || fp != "missing" {
				return errors.Join(err, fmt.Errorf("manifest destination exists"))
			}
			if len(legacy.Operations) > 0 {
				legacy.Operations = append(legacy.Operations, op)
			}
			continue
		}
		order := 0
		if provider == "codex" {
			order = 1
		}
		if order <= lastOrder {
			return fmt.Errorf("invalid native settings order")
		}
		lastOrder = order
		if op.Archive != filepath.Join(archive, "entries", slot) {
			return fmt.Errorf("invalid native settings archive")
		}
		if err := privilegedPath(op.Archive); err != nil {
			return err
		}
		if fp, err := privilegedFingerprint(ctx, op.Archive); err != nil || fp != "missing" {
			return errors.Join(err, fmt.Errorf("archive already exists"))
		}
		expectedSource := filepath.Join(stage, provider)
		if op.RestoreSource != "" {
			if err := privilegedPath(op.RestoreSource); err != nil {
				return err
			}
			relative, err := filepath.Rel(roots.Archives, op.RestoreSource)
			parts := strings.Split(filepath.ToSlash(relative), "/")
			if err != nil || len(parts) != 4 || !strings.HasPrefix(parts[0], "apply_") || !archiveLeaf(parts[0]) || parts[0] == r.ApplyID || parts[1] != r.TargetID || parts[2] != "entries" || parts[3] != slot {
				return fmt.Errorf("settings restore source is not allowlisted")
			}
			expectedSource = op.RestoreSource
		}
		if op.Source == "" {
			if op.SourceFingerprint != "missing" || op.RestoreSource != "" {
				return fmt.Errorf("invalid absent settings source")
			}
		} else {
			if op.Source != expectedSource {
				return fmt.Errorf("settings source is not allowlisted")
			}
			if err := validatePrivilegedSettingSource(ctx, op.Source, op.SourceFingerprint); err != nil {
				return err
			}
		}
		if fp, err := privilegedFingerprint(ctx, op.Destination); err != nil || op.ExpectedFingerprint == "" || fp != op.ExpectedFingerprint {
			return errors.Join(err, newError(ErrStalePlan, "native settings changed", op.Destination))
		}
		if fp, err := systemSecurityFingerprint(ctx, op.Destination); err != nil || op.ExpectedSecurityFingerprint == "" || fp != op.ExpectedSecurityFingerprint {
			return errors.Join(err, newError(ErrStalePlan, "native settings security changed", op.Destination))
		}
	}
	if len(legacy.Operations) > 0 {
		if err := validatePrivilegedSkillsRequest(ctx, roots, legacy); err != nil {
			return err
		}
	} else if len(r.Skills) > 0 {
		return fmt.Errorf("Skills metadata without native Skills operation")
	}
	if lastOrder < 0 {
		return fmt.Errorf("no native settings selected")
	}
	return nil
}
func validatePrivilegedSettingSource(ctx context.Context, path, expected string) error {
	if err := privilegedPath(path); err != nil {
		return err
	}
	parent, err := openTransactionDir(filepath.Dir(path), false)
	if err != nil {
		return err
	}
	defer parent.Close()
	file, err := openSkillChild(parent, filepath.Base(path), false)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 || info.Mode().Perm()&0022 != 0 || info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
		return fmt.Errorf("invalid staged settings file")
	}
	if fp, err := privilegedFingerprint(ctx, path); err != nil || expected == "" || fp != expected {
		return errors.Join(err, newError(ErrStalePlan, "staged settings changed", path))
	}
	return nil
}

// Validates captured file identity/type/size again before it can become native.
func validateCapturedSettings(ctx context.Context, path string) error {
	fp, err := privilegedFingerprint(ctx, path)
	if err != nil {
		return err
	}
	return validatePrivilegedSettingSource(ctx, path, fp)
}
