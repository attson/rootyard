package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

type StateDocument struct {
	ApplicationBatches    []ApplicationBatch           `json:"applicationBatches,omitempty"`
	RuleOperations        []RuleReclaimResult          `json:"ruleOperations,omitempty"`
	GlobalRedistributions []GlobalRedistributionResult `json:"globalRedistributions,omitempty"`
	Version               int                          `json:"version"`
	RuleScans             []RuleScanState              `json:"ruleScans"`
	Repositories          []RepositoryRecord           `json:"repositories"`
	// Wails v2's default map-of-slices converter constructs Array(history),
	// which adds a nesting level. Keep the JSON shape and generate element-wise
	// result conversion through Wails' supported field tags instead.
	TargetHistory map[string][]TargetApplyResult `json:"targetHistory" ts_type:"Record<string, Array<TargetApplyResult>>" ts_transform:"Object.fromEntries(Object.entries(__VALUE__ ?? {}).map(([id, history]) => [id, ((history ?? []) as any[]).map(result => new TargetApplyResult(result))]))"`
}

type RuleScanState struct {
	RuleID     string  `json:"ruleId"`
	ScanID     string  `json:"scanId,omitempty"`
	LastScanAt string  `json:"lastScanAt,omitempty"`
	Warnings   []Issue `json:"warnings,omitempty"`
}

type RepositoryRecord struct {
	ID                 string                  `json:"id"`
	Aliases            []RepositoryAlias       `json:"aliases"`
	MatchingRuleIDs    []string                `json:"matchingRuleIds,omitempty"`
	WinningSourceIDs   []string                `json:"winningSourceIds,omitempty"`
	ResolvedTargetHash string                  `json:"resolvedTargetHash,omitempty"`
	Status             string                  `json:"status,omitempty"`
	Adapters           map[string]AdapterState `json:"adapters"`
}

type AdapterState struct {
	TargetID        string  `json:"targetId,omitempty"`
	Fingerprint     string  `json:"fingerprint,omitempty"`
	Status          string  `json:"status,omitempty"`
	LastApplyAt     string  `json:"lastApplyAt,omitempty"`
	LastApplyResult string  `json:"lastApplyResult,omitempty"`
	Blockers        []Issue `json:"blockers,omitempty"`
}

type RepositoryAlias struct {
	Path    string   `json:"path"`
	RuleIDs []string `json:"ruleIds,omitempty"`
}

type StateStore struct {
	paths     Paths
	now       func() time.Time
	writeFile func(string, []byte, os.FileMode) error
}

func NewStateStore(configPath string) *StateStore {
	return &StateStore{paths: PathsForConfig(configPath), now: time.Now, writeFile: atomicWriteFile}
}

func (s *StateStore) Load(ctx context.Context) (StateDocument, error) {
	var state StateDocument
	err := withFileLock(ctx, s.paths.StateLock, func() error {
		var err error
		state, err = s.loadUnlocked()
		return err
	})
	return state, err
}

func (s *StateStore) loadUnlocked() (StateDocument, error) {
	data, err := os.ReadFile(s.paths.State)
	if errors.Is(err, os.ErrNotExist) {
		return emptyState(), nil
	}
	if err != nil {
		return StateDocument{}, err
	}
	var header struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		var state StateDocument
		return state, s.quarantineCorruptState(&state)
	}
	var state StateDocument
	switch header.Version {
	case 1:
		var legacy legacyStateDocument
		if err := decodeStrictJSON(data, &legacy); err != nil {
			return state, s.quarantineCorruptState(&state)
		}
		state = migrateLegacyState(legacy)
	case 2:
		if err := decodeStrictJSON(data, &state); err != nil {
			return state, s.quarantineCorruptState(&state)
		}
	default:
		return state, s.quarantineCorruptState(&state)
	}
	normalizeStateCollections(&state)
	return state, nil
}

func (s *StateStore) quarantineCorruptState(state *StateDocument) error {
	suffix := s.now().UTC().Format("20060102T150405.000000000Z")
	if renameErr := os.Rename(s.paths.State, s.paths.State+".corrupt-"+suffix); renameErr != nil {
		return fmt.Errorf("quarantine corrupt environment state: %w", renameErr)
	}
	*state = emptyState()
	return nil
}

func (s *StateStore) Save(ctx context.Context, state StateDocument) error {
	return withFileLock(ctx, s.paths.StateLock, func() error {
		return s.saveUnlocked(state)
	})
}

func (s *StateStore) Update(ctx context.Context, mutate func(*StateDocument) error) error {
	return withFileLock(ctx, s.paths.StateLock, func() error {
		state, err := s.loadUnlocked()
		if err != nil {
			return err
		}
		if err := mutate(&state); err != nil {
			return err
		}
		return s.saveUnlocked(state)
	})
}

func (s *StateStore) saveUnlocked(state StateDocument) error {
	if state.Version == 0 {
		state.Version = 2
	}
	if state.Version != 2 {
		return newError(ErrUnsupportedVersion, "unsupported project environment state version", fmt.Sprintf("version %d", state.Version))
	}
	normalizeStateCollections(&state)
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return s.writeFile(s.paths.State, data, 0o600)
}

func emptyState() StateDocument {
	return StateDocument{Version: 2, RuleScans: []RuleScanState{}, Repositories: []RepositoryRecord{}, TargetHistory: map[string][]TargetApplyResult{}}
}

func normalizeStateCollections(state *StateDocument) {
	if state.GlobalRedistributions == nil {
		state.GlobalRedistributions = []GlobalRedistributionResult{}
	}
	if state.RuleOperations == nil {
		state.RuleOperations = []RuleReclaimResult{}
	}
	if state.TargetHistory == nil {
		state.TargetHistory = map[string][]TargetApplyResult{}
	}
	for id, results := range state.TargetHistory {
		if results == nil {
			results = []TargetApplyResult{}
		}
		for i := range results {
			normalizeTargetApplyResult(&results[i])
		}
		state.TargetHistory[id] = results
	}
	if state.RuleScans == nil {
		state.RuleScans = []RuleScanState{}
	}
	if state.Repositories == nil {
		state.Repositories = []RepositoryRecord{}
	}
	for index := range state.Repositories {
		if state.Repositories[index].Aliases == nil {
			state.Repositories[index].Aliases = []RepositoryAlias{}
		}
		if state.Repositories[index].Adapters == nil {
			state.Repositories[index].Adapters = map[string]AdapterState{}
		}
	}
}

type legacyStateDocument struct {
	Version      int                      `json:"version"`
	RuleScans    []RuleScanState          `json:"ruleScans"`
	Repositories []legacyRepositoryRecord `json:"repositories"`
}

type legacyRepositoryRecord struct {
	ID                 string            `json:"id"`
	TargetID           string            `json:"targetId,omitempty"`
	Aliases            []RepositoryAlias `json:"aliases"`
	MatchingRuleIDs    []string          `json:"matchingRuleIds,omitempty"`
	WinningSourceIDs   []string          `json:"winningSourceIds,omitempty"`
	Fingerprint        string            `json:"fingerprint,omitempty"`
	ResolvedTargetHash string            `json:"resolvedTargetHash,omitempty"`
	Status             string            `json:"status,omitempty"`
	LastApplyAt        string            `json:"lastApplyAt,omitempty"`
	LastApplyResult    string            `json:"lastApplyResult,omitempty"`
	Blockers           []Issue           `json:"blockers,omitempty"`
}

func migrateLegacyState(legacy legacyStateDocument) StateDocument {
	state := StateDocument{Version: 2, RuleScans: legacy.RuleScans, Repositories: make([]RepositoryRecord, 0, len(legacy.Repositories))}
	for _, record := range legacy.Repositories {
		migrated := RepositoryRecord{
			ID: record.ID, Aliases: record.Aliases, MatchingRuleIDs: record.MatchingRuleIDs,
			WinningSourceIDs: record.WinningSourceIDs, ResolvedTargetHash: record.ResolvedTargetHash,
			Status: record.Status, Adapters: map[string]AdapterState{},
		}
		if record.TargetID != "" || record.Fingerprint != "" || record.LastApplyResult != "" || len(record.Blockers) > 0 {
			migrated.Adapters["git"] = AdapterState{
				TargetID: record.TargetID, Fingerprint: record.Fingerprint, Status: record.Status,
				LastApplyAt: record.LastApplyAt, LastApplyResult: record.LastApplyResult, Blockers: record.Blockers,
			}
		}
		state.Repositories = append(state.Repositories, migrated)
	}
	normalizeStateCollections(&state)
	return state
}
