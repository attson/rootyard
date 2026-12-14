package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"
)

func (s *Service) toolHistoryDir(create bool) (*os.File, error) {
	return openTransactionDir(filepath.Join(s.store.paths.Resources, "tool-history"), create)
}
func (s *Service) saveToolHistory(entry ToolHistoryEntry) error {
	parent, err := s.toolHistoryDir(true)
	if err != nil {
		return err
	}
	defer parent.Close()
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	name, err := transactionName()
	if err != nil {
		return err
	}
	file, err := transactionCreate(parent, name, 0600)
	if err != nil {
		return err
	}
	defer transactionRemove(parent, name, false)
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err != nil {
		return err
	}
	if err = transactionRename(parent, name, entry.ID+".json"); err != nil {
		return err
	}
	return syncTransactionDir(parent)
}
func (s *Service) readToolHistory(id string) (ToolHistoryEntry, error) {
	var entry ToolHistoryEntry
	if !strings.HasPrefix(id, "toolapply_") || !mcpNamePattern.MatchString(id) {
		return entry, fmt.Errorf("invalid tool history ID")
	}
	parent, err := s.toolHistoryDir(false)
	if err != nil {
		return entry, err
	}
	defer parent.Close()
	file, err := openSkillChild(parent, id+".json", false)
	if err != nil {
		return entry, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 32<<20+1))
	if err != nil {
		return entry, err
	}
	if len(raw) > 32<<20 {
		return entry, fmt.Errorf("tool archive exceeds size limit")
	}
	if err := decodeStrictJSON(raw, &entry); err != nil {
		return entry, err
	}
	if len(entry.Files) != len(entry.Plan.Files) {
		return entry, fmt.Errorf("tool archive file inventory mismatch")
	}
	for i, f := range entry.Plan.Files {
		if entry.Files[i].Path != f.Path || f.BeforeFingerprint != NativeFileStateFingerprint(f.BeforeExists, os.FileMode(f.BeforeMode), []byte(f.BeforeContent)) {
			return entry, fmt.Errorf("tool archive native snapshot mismatch")
		}
	}
	if entry.ID != id {
		return entry, fmt.Errorf("tool history identity mismatch")
	}
	return entry, nil
}
func (s *Service) ToolHistory(ctx context.Context, targetID, tool string) ([]ToolHistoryEntry, error) {
	s.toolMu.Lock()
	defer s.toolMu.Unlock()
	return s.toolHistory(ctx, targetID, tool)
}
func (s *Service) toolHistory(ctx context.Context, targetID, tool string) ([]ToolHistoryEntry, error) {
	out := []ToolHistoryEntry{}
	parent, err := s.toolHistoryDir(false)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	entries, err := parent.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	for _, f := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(f.Name(), "toolapply_") || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		entry, err := s.readToolHistory(strings.TrimSuffix(f.Name(), ".json"))
		if err != nil {
			return nil, err
		}
		if entry.TargetID == targetID && entry.Tool == tool {
			out = append(out, entry)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}
func (s *Service) ApplyToolPlan(ctx context.Context, plan ToolPlan) (ToolApplyResult, error) {
	s.toolMu.Lock()
	defer s.toolMu.Unlock()
	result := ToolApplyResult{TargetID: plan.TargetID, Tool: plan.Tool, Files: []ToolFileResult{}, Status: "failed"}
	if s.toolPlans[plan.ID] == "" || s.toolPlans[plan.ID] != toolPlanDigest(plan) || len(plan.Blockers) > 0 {
		return result, newError(ErrStalePlan, "tool preview is forged, expired, or blocked", "preview again")
	}
	// Target transactions acquire native locks before reading environments.json.
	// The capability-checked preview supplies trusted lock identities; canonical
	// paths and document revision are checked under ConfigLock after acquisition.
	targets := make([]Target, 0, len(plan.Files))
	for _, file := range plan.Files {
		targets = append(targets, toolNativeTarget(file.Path, plan.Tool))
	}
	ctx, unlock, err := AcquireAdapterTransaction(ctx, targets)
	if err != nil {
		return result, err
	}
	defer unlock()
	err = withFileLock(ctx, s.store.paths.ConfigLock, func() error {
		doc, err := s.store.loadUnlocked()
		if err != nil {
			return err
		}
		if doc.Revision != plan.Revision {
			return newError(ErrEnvironmentStale, "saved tool configuration changed after preview", "")
		}
		if plan.Purpose != RuleOperationReclaim {
			request := ToolPlanRequest{RuleID: plan.RuleID, TargetID: plan.TargetID, Tool: plan.Tool}
			if plan.RuleID == "" {
				request.PresetID = plan.PresetID
			}
			_, presetID, mcpSource, err := savedToolConfigurationWithMCPSource(doc.Config, request)
			if err != nil {
				return err
			}
			if presetID != plan.PresetID || !reflect.DeepEqual(mcpSource, plan.MCPSource) {
				return newError(ErrStalePlan, "tool source changed after preview", "")
			}
		} else if plan.RuleID != "" || plan.PresetID != "" || len(plan.Environment) != 0 || !reflect.DeepEqual(plan.MCPSource, ResolvedMCPSource{}) {
			return newError(ErrStalePlan, "invalid MCP reclaim plan", "")
		}
		paths, err := s.toolPaths(doc.Config, plan.TargetID, plan.Tool)
		if err != nil {
			return err
		}
		allowed := map[string]bool{}
		for _, p := range paths {
			allowed[p] = true
		}
		for _, f := range plan.Files {
			if err := validateToolCreatedParents(f, nil); err != nil {
				return err
			}
			if !allowed[f.Path] {
				return fmt.Errorf("tool canonical path changed")
			}
		}
		for _, f := range plan.Files {
			snapshot, _, err := readNativeSettings(ctx, toolNativeTarget(f.Path, plan.Tool))
			if err != nil {
				return err
			}
			if snapshot.Fingerprint != f.BeforeFingerprint {
				return newError(ErrStalePlan, "native tool configuration changed", f.Path)
			}
		}
		result.ID, err = s.idGenerator("toolapply_")
		if err != nil {
			return err
		}
		entry := ToolHistoryEntry{RuleID: plan.RuleID, ID: result.ID, TargetID: plan.TargetID, PresetID: plan.PresetID, Tool: plan.Tool, CreatedAt: s.now().UTC().Format(time.RFC3339Nano), Status: "pending", Files: []ToolFileResult{}, Plan: plan}
		for _, f := range plan.Files {
			entry.Files = append(entry.Files, ToolFileResult{Path: f.Path, Status: "pending"})
		}
		if err := s.saveToolHistory(entry); err != nil {
			return err
		}
		delete(s.toolPlans, plan.ID)
		result.Status = "success"
		createdParents := map[string]bool{}
		for i, f := range plan.Files {
			snapshot, mode, err := readNativeSettings(ctx, toolNativeTarget(f.Path, plan.Tool))
			if err == nil {
				err = validateToolCreatedParents(f, createdParents)
			}
			if err == nil && snapshot.Fingerprint != f.BeforeFingerprint {
				err = newError(ErrStalePlan, "native tool configuration changed", f.Path)
			}
			fileResult := ToolFileResult{Path: f.Path, Status: "failed"}
			if err == nil {
				if f.BeforeContent == f.AfterContent {
					fileResult.Status = "unchanged"
				} else {
					published := publishNativeSettings(ctx, ChangePlan{Target: toolNativeTarget(f.Path, plan.Tool), Fingerprint: f.BeforeFingerprint}, snapshot, mode, []byte(f.AfterContent))
					if published.Status == ApplySuccess {
						fileResult.Status = "success"
						for _, parent := range f.CreatedParents {
							createdParents[parent] = true
						}
					} else {
						if published.PublicationStarted {
							fileResult.Status = "pending"
						}
						err = fmt.Errorf("native publication %s: %+v", published.Status, published.Issues)
					}
				}
			}
			if err != nil {
				fileResult.Error = err.Error()
				result.Status = "partial"
			}
			result.Files = append(result.Files, fileResult)
			entry.Files[i] = fileResult
			entry.Status = result.Status
			if saveErr := s.saveToolHistory(entry); saveErr != nil {
				return errors.Join(err, fmt.Errorf("native file result is retained in pending archive %s; history update failed: %w", entry.ID, saveErr))
			}
		}
		entry.Status = result.Status
		return s.saveToolHistory(entry)
	})
	return result, err
}
func (s *Service) RollbackTool(ctx context.Context, id string) (ToolApplyResult, error) {
	s.toolMu.Lock()
	defer s.toolMu.Unlock()
	entry, err := s.readToolHistory(id)
	if err != nil {
		return ToolApplyResult{}, err
	}
	result := ToolApplyResult{ID: id, TargetID: entry.TargetID, Tool: entry.Tool, Status: "failed", Files: []ToolFileResult{}}
	if entry.RolledBack {
		return result, fmt.Errorf("tool archive already rolled back")
	}
	doc, err := s.store.Load(ctx)
	if err != nil {
		return result, err
	}
	paths, err := s.toolPaths(doc.Config, entry.TargetID, entry.Tool)
	if err != nil {
		return result, err
	}
	allowed := map[string]bool{}
	for _, p := range paths {
		allowed[p] = true
	}
	targets := []Target{}
	for _, f := range entry.Plan.Files {
		if !allowed[f.Path] {
			return result, fmt.Errorf("tool history native path changed")
		}
		targets = append(targets, toolNativeTarget(f.Path, entry.Tool))
	}
	ctx, unlock, err := AcquireAdapterTransaction(ctx, targets)
	if err != nil {
		return result, err
	}
	defer unlock()
	// Validate every independently published file before restoring any file.
	for i, f := range entry.Plan.Files {
		if i >= len(entry.Files) || !oneOf(entry.Files[i].Status, "success", "pending") {
			continue
		}
		snapshot, _, err := readNativeSettings(ctx, toolNativeTarget(f.Path, entry.Tool))
		if err != nil {
			return result, err
		}
		if err := validateToolRollbackSnapshot(f, snapshot); err != nil {
			return result, err
		}
	}
	result.Status = "success"
	for i, f := range entry.Plan.Files {
		if i >= len(entry.Files) || !oneOf(entry.Files[i].Status, "success", "pending") {
			continue
		}
		snapshot, mode, err := readNativeSettings(ctx, toolNativeTarget(f.Path, entry.Tool))
		if err != nil {
			return result, err
		}
		// Preflight does not authorize a later outside edit. Bind the fresh
		// snapshot to the archive before passing its fingerprint to publication.
		if err := validateToolRollbackSnapshot(f, snapshot); err != nil {
			return result, err
		}
		fr := ToolFileResult{Path: f.Path, Status: "unchanged"}
		if snapshot.Fingerprint != f.BeforeFingerprint {
			if f.BeforeExists {
				pub := publishNativeSettings(ctx, ChangePlan{Target: snapshot.Target, Fingerprint: snapshot.Fingerprint}, snapshot, os.FileMode(f.BeforeMode), []byte(f.BeforeContent))
				if pub.Status != ApplySuccess {
					err = fmt.Errorf("rollback failed: %+v", pub.Issues)
				}
			} else {
				parent, e := openTransactionDir(filepath.Dir(f.Path), false)
				if e != nil {
					err = e
				} else {
					err = swapTransactionEntryGuarded(ctx, parent, "", filepath.Base(f.Path), nativeSettingsEntryFingerprint(snapshot, mode), nil)
					parent.Close()
				}
			}
			fr.Status = "success"
		}
		if err != nil {
			fr.Status = "failed"
			fr.Error = err.Error()
			result.Status = "partial"
		}
		result.Files = append(result.Files, fr)
	}
	if result.Status == "success" {
		for i, f := range entry.Plan.Files {
			if !oneOf(entry.Files[i].Status, "success", "pending") {
				continue
			}
			for _, path := range f.CreatedParents {
				if !PathContains(filepath.Dir(path), f.Path) || !PathContains(path, f.Path) || path == f.Path {
					return result, fmt.Errorf("invalid created native parent marker")
				}
				parent, err := openTransactionDir(filepath.Dir(path), false)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return result, err
				}
				child, err := openSkillChild(parent, filepath.Base(path), true)
				if errors.Is(err, os.ErrNotExist) {
					parent.Close()
					continue
				}
				if err != nil {
					parent.Close()
					return result, err
				}
				entries, err := child.ReadDir(1)
				child.Close()
				if errors.Is(err, io.EOF) && len(entries) == 0 {
					err = transactionRemove(parent, filepath.Base(path), true)
					if err == nil {
						err = syncTransactionDir(parent)
					}
				} else if len(entries) > 0 {
					err = nil
				}
				parent.Close()
				if err != nil {
					return result, err
				}
			}
		}
		entry.RolledBack = true
	}
	if err := s.saveToolHistory(entry); err != nil {
		return result, err
	}
	return result, nil
}

// NativeFileStateFingerprint includes the platform's canonical permission state.
// Windows exposes writable files as 0666 even when publication requested 0600.
func validateToolRollbackSnapshot(file ToolFilePlan, snapshot Snapshot) error {
	after := NativeFileStateFingerprint(true, os.FileMode(file.BeforeMode), []byte(file.AfterContent))
	if snapshot.Fingerprint != file.BeforeFingerprint && snapshot.Fingerprint != after {
		return newError(ErrStalePlan, "native tool configuration changed after publication", file.Path)
	}
	return nil
}

func validateToolCreatedParents(file ToolFilePlan, createdByTransaction map[string]bool) error {
	for _, parent := range file.CreatedParents {
		if createdByTransaction[parent] {
			continue
		}
		if _, err := os.Lstat(parent); !errors.Is(err, os.ErrNotExist) {
			return newError(ErrStalePlan, "native parent changed after preview", parent)
		}
	}
	return nil
}
