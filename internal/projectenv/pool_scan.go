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
	Adapter AdapterName
	Field   string
	Value   string
}

func (s *Service) collectPoolCandidates(ctx context.Context, repos []RepositoryCandidate) ([]poolCandidate, []Issue) {
	ordered := append([]RepositoryCandidate(nil), repos...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Path < ordered[j].Path })
	candidates := make([]poolCandidate, 0)
	warnings := make([]Issue, 0)
	for _, adapter := range s.adapters {
		inspector, ok := adapter.(PoolDefaultsInspector)
		if !ok {
			continue
		}
		snapshot, err := inspector.InspectPoolDefaults(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return candidates, warnings
			}
			warnings = append(warnings, poolScanIssue("", AdapterName(adapter.Name()), "inspect global environment configuration", "", err))
			continue
		}
		extracted, invalid := snapshotPoolCandidates(AdapterName(adapter.Name()), snapshot)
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
			snapshot, operation, err := inspectPoolRepository(ctx, adapter, repo.Path)
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return candidates, warnings
				}
				warnings = append(warnings, poolScanIssue(repo.Path, adapterName, operation, "", err))
				continue
			}
			extracted, invalid := snapshotPoolCandidates(adapterName, snapshot)
			candidates = append(candidates, extracted...)
			for _, issue := range invalid {
				issue.Path = repo.Path
				warnings = append(warnings, issue)
			}
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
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
	return unique, warnings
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

func snapshotPoolCandidates(adapter AdapterName, snapshot Snapshot) ([]poolCandidate, []Issue) {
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
		for _, origin := range snapshot.Values[key] {
			if !origin.MainConfig {
				continue
			}
			if strings.TrimSpace(origin.Value) == "" {
				err := validatePoolValue(adapter, key, origin.Value)
				warnings = append(warnings, poolScanIssue("", adapter, poolCandidateValidationMessage, key, err))
				continue
			}
			if err := validatePoolValue(adapter, key, origin.Value); err != nil {
				warnings = append(warnings, poolScanIssue("", adapter, poolCandidateValidationMessage, key, err))
				continue
			}
			candidates = append(candidates, poolCandidate{Adapter: adapter, Field: key, Value: origin.Value})
		}
	}
	return candidates, warnings
}

func (s *Service) importPoolCandidates(ctx context.Context, revision string, candidates []poolCandidate, warnings []Issue) (PoolImportResult, error) {
	result := PoolImportResult{AddedItemIDs: []string{}, Invalid: countPoolCandidateValidationIssues(warnings)}
	_, err := s.store.Update(ctx, revision, func(cfg *Config) error {
		active := make(map[string]struct{}, len(cfg.Resources.Settings))
		for _, item := range cfg.Resources.Settings {
			active[poolIdentity(item.Adapter, item.Field, item.Value)] = struct{}{}
		}
		ignored := make(map[string]struct{}, len(cfg.Resources.IgnoredSettings))
		for _, item := range cfg.Resources.IgnoredSettings {
			ignored[poolIdentity(item.Adapter, item.Field, item.Value)] = struct{}{}
		}
		timestamp := s.now().UTC().Format(time.RFC3339Nano)
		for _, candidate := range candidates {
			identity := poolIdentity(candidate.Adapter, candidate.Field, candidate.Value)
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
				CreatedAt: timestamp, UpdatedAt: timestamp,
			})
			active[identity] = struct{}{}
			result.AddedItemIDs = append(result.AddedItemIDs, id)
		}
		return nil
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
