package projectenv

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
)

const poolCandidateValidationMessage = "invalid repository environment value"

type PoolImportResult struct {
	AddedItemIDs []string `json:"addedItemIds"`
	Existing     int      `json:"existing"`
	Ignored      int      `json:"ignored"`
	Invalid      int      `json:"invalid"`
}

type poolCandidate struct {
	Adapter     AdapterName
	Field       string
	Value       string
	Source      ResourceSource
	Name        string
	Description string
}

func (s *Service) collectPoolCandidates(ctx context.Context, repos []RepositoryCandidate, configs ...Config) ([]poolCandidate, []Issue) {
	ordered := append([]RepositoryCandidate(nil), repos...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Path < ordered[j].Path })
	candidates := make([]poolCandidate, 0)
	warnings := make([]Issue, 0)
	for _, adapter := range s.adapters {
		inspector, ok := adapter.(PoolDefaultsInspector)
		if !ok {
			continue
		}
		snapshot, err := s.inspectPoolDefaults(ctx, adapter, inspector)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return candidates, warnings
			}
			warnings = append(warnings, poolScanIssue("", AdapterName(adapter.Name()), "inspect global environment configuration", "", err))
			continue
		}
		extracted, invalid := snapshotPoolCandidates(AdapterName(adapter.Name()), snapshot, configs...)
		candidates = append(candidates, extracted...)
		warnings = append(warnings, invalid...)
	}
	for _, repo := range ordered {
		for _, adapter := range s.adapters {
			if ctx.Err() != nil {
				return candidates, warnings
			}
			adapterName := AdapterName(adapter.Name())
			if adapterName != AdapterGit && adapterName != AdapterCodex {
				continue
			}
			snapshot, operation, err := s.inspectPoolRepository(ctx, adapter, repo.Path)
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return candidates, warnings
				}
				warnings = append(warnings, poolScanIssue(repo.Path, adapterName, operation, "", err))
				continue
			}
			extracted, invalid := snapshotPoolCandidates(adapterName, snapshot, configs...)
			candidates = append(candidates, extracted...)
			for _, issue := range invalid {
				issue.Path = repo.Path
				warnings = append(warnings, issue)
			}
		}
	}

	return deduplicatePoolCandidates(candidates), warnings
}

func deduplicatePoolCandidates(candidates []poolCandidate) []poolCandidate {
	sort.SliceStable(candidates, func(i, j int) bool {
		return poolIdentity(candidates[i].Adapter, candidates[i].Field, candidates[i].Value) <
			poolIdentity(candidates[j].Adapter, candidates[j].Field, candidates[j].Value)
	})
	unique := candidates[:0]
	lastIdentity := ""
	for _, candidate := range candidates {
		identity := poolIdentity(candidate.Adapter, candidate.Field, candidate.Value)
		if len(unique) > 0 && identity == lastIdentity {
			continue
		}
		unique = append(unique, candidate)
		lastIdentity = identity
	}
	return unique
}

func normalizeConnectionPoolCandidates(candidates []poolCandidate) []poolCandidate {
	for index := range candidates {
		candidate := &candidates[index]
		target, ok := toolConnectionTargetField(candidate.Adapter, candidate.Field)
		if !ok || target == candidate.Field {
			continue
		}
		if strings.TrimSpace(candidate.Name) == "" {
			candidate.Name = candidate.Source.Label + " / " + candidate.Field
		}
		candidate.Field = target
	}
	return candidates
}

// Codex's legacy defaults inspector predates bounded native tool reads. Keep
// its field codec, while resolving and opening the source through the same
// bounded, link-rejecting reader as the additional tool Settings sources.
func (s *Service) inspectPoolDefaults(ctx context.Context, adapter Adapter, inspector PoolDefaultsInspector) (Snapshot, error) {
	codec, ok := adapter.(NativeSettingsCodec)
	if adapter.Name() != string(AdapterCodex) || !ok {
		return inspector.InspectPoolDefaults(ctx)
	}
	return s.inspectNativeCodexPool(ctx, ManagedTarget{ID: UserTargetID, Kind: TargetUser}, codec)
}

func (s *Service) inspectPoolRepository(ctx context.Context, adapter Adapter, path string) (Snapshot, string, error) {
	if codec, ok := adapter.(NativeSettingsCodec); adapter.Name() == string(AdapterCodex) && ok {
		snapshot, err := s.inspectNativeCodexPool(ctx, ManagedTarget{ID: "scan", Kind: TargetDirectory, Path: path}, codec)
		return snapshot, "inspect repository environment", err
	}
	return inspectPoolRepository(ctx, adapter, path)
}

func (s *Service) inspectNativeCodexPool(ctx context.Context, target ManagedTarget, codec NativeSettingsCodec) (Snapshot, error) {
	paths, err := s.toolPaths(Config{Targets: []ManagedTarget{target}}, target.ID, "codex")
	if err != nil {
		return Snapshot{}, err
	}
	snapshot, _, err := readNativeSettings(ctx, toolNativeTarget(paths[0], "codex"))
	if err != nil {
		return Snapshot{}, err
	}
	return codec.InspectNativeSettings(ctx, snapshot.Target, snapshot.NativeContent, snapshot.Exists)
}

func inspectPoolRepository(ctx context.Context, adapter Adapter, path string) (Snapshot, string, error) {
	if inspector, ok := adapter.(PoolRepositoryInspector); ok {
		snapshot, err := inspector.InspectPoolRepository(ctx, path)
		return snapshot, "inspect repository environment", err
	}
	target, err := adapter.Identify(ctx, path)
	if err != nil {
		return Snapshot{}, "identify repository environment", err
	}
	snapshot, err := adapter.Inspect(ctx, target)
	return snapshot, "inspect repository environment", err
}

func snapshotPoolCandidates(adapter AdapterName, snapshot Snapshot, configs ...Config) ([]poolCandidate, []Issue) {
	supported := supportedKeys(adapter)
	if supported == nil {
		return nil, nil
	}
	keys := make([]string, 0, len(snapshot.Values))
	for key := range snapshot.Values {
		if _, ok := supported[key]; ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	candidates := make([]poolCandidate, 0)
	warnings := make([]Issue, 0)
	for _, key := range keys {
		if len(configs) > 0 {
			field, ok := SettingFieldFor(configs[0], adapter, key)
			if !ok || !field.Enabled {
				continue
			}
		}
		for _, origin := range snapshot.Values[key] {
			if !origin.MainConfig {
				continue
			}
			if strings.TrimSpace(origin.Value) == "" {
				err := validatePoolValue(adapter, key, origin.Value, configs...)
				warnings = append(warnings, poolScanIssue("", adapter, poolCandidateValidationMessage, key, err))
				continue
			}
			if err := validatePoolValue(adapter, key, origin.Value, configs...); err != nil {
				warnings = append(warnings, poolScanIssue("", adapter, poolCandidateValidationMessage, key, err))
				continue
			}
			path := snapshot.Target.ConfigPath
			if path == "" {
				path = snapshot.Target.WorktreePath
			}
			candidates = append(candidates, poolCandidate{Adapter: adapter, Field: key, Value: origin.Value, Source: nativeResourceSource(path, adapter)})
		}
	}
	return candidates, warnings
}

func (s *Service) importPoolCandidates(ctx context.Context, revision string, candidates []poolCandidate, warnings []Issue, repositories []RepositoryCandidate, extraPaths ...[]string) (PoolImportResult, error) {
	result := PoolImportResult{AddedItemIDs: []string{}, Invalid: countPoolCandidateValidationIssues(warnings)}
	_, err := s.store.Update(ctx, revision, func(cfg *Config) error {
		active := make(map[string]struct{}, len(cfg.Resources.Settings))
		for _, item := range cfg.Resources.Settings {
			active[poolItemIdentity(item, *cfg)] = struct{}{}
		}
		ignored := make(map[string]struct{}, len(cfg.Resources.IgnoredSettings))
		for _, item := range cfg.Resources.IgnoredSettings {
			ignored[ignoredPoolItemIdentity(item, *cfg)] = struct{}{}
		}
		timestamp := s.now().UTC().Format(time.RFC3339Nano)
		for _, candidate := range candidates {
			if err := ctx.Err(); err != nil {
				return err
			}
			identity := poolIdentity(candidate.Adapter, candidate.Field, candidate.Value, *cfg)
			if _, ok := active[identity]; ok {
				result.Existing++
				continue
			}
			if _, ok := ignored[identity]; ok {
				result.Ignored++
				continue
			}
			id, err := s.idGenerator("pool_")
			if err != nil {
				return err
			}
			cfg.Resources.Settings = append(cfg.Resources.Settings, PoolItem{
				ID: id, Adapter: candidate.Adapter, Field: candidate.Field, Value: candidate.Value,
				Source: candidate.Source,
				Name:   candidate.Name, Description: candidate.Description,
				CreatedAt: timestamp, UpdatedAt: timestamp,
			})
			active[identity] = struct{}{}
			result.AddedItemIDs = append(result.AddedItemIDs, id)
		}
		paths := make([]string, 0, len(repositories))
		for _, repository := range repositories {
			paths = append(paths, repository.Path)
		}
		for _, additional := range extraPaths {
			paths = append(paths, additional...)
		}
		return s.registerScanPaths(ctx, cfg, paths)
	})
	return result, err
}

func countPoolCandidateValidationIssues(warnings []Issue) int {
	count := 0
	for _, warning := range warnings {
		if warning.Message == poolCandidateValidationMessage {
			count++
		}
	}
	return count
}

func poolScanIssue(path string, adapter AdapterName, message, key string, err error) Issue {
	detail := string(adapter)
	if err != nil {
		detail += ": " + err.Error()
	}
	return Issue{Code: ErrScanWarning, Message: message, Detail: detail, Path: path, Key: key}
}
