package projectenv

import (
	"context"
	"path/filepath"
	"sort"
	"time"
)

// Scan registration belongs to the same revision-checked update as imported
// resources. Reusing a path must preserve all user-authored scope metadata.
// Metadata discovery never authorizes automatic Skill imports for a new scope.
func (s *Service) registerScanPaths(ctx context.Context, cfg *Config, paths []string) error {
	existing := make(map[string]bool, len(cfg.Targets))
	for _, target := range cfg.Targets {
		existing[target.Path] = true
	}
	ordered := append([]string(nil), paths...)
	sort.Strings(ordered)
	for _, raw := range ordered {
		if err := ctx.Err(); err != nil {
			return err
		}
		path, err := canonicalPathWithoutIO(raw)
		if err != nil {
			return err
		}
		if existing[path] {
			continue
		}
		id, err := s.idGenerator("target_")
		if err != nil {
			return err
		}
		cfg.Targets = append(cfg.Targets, ManagedTarget{
			ID: id, Kind: TargetDirectory, Path: path, Name: filepath.Base(path),
			PendingSkillImport: true,
			CreatedAt:          s.now().UTC().Format(time.RFC3339Nano),
		})
		existing[path] = true
	}
	return ctx.Err()
}
