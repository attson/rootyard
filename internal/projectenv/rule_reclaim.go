package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type RuleReclaimPlan struct {
	AuthorizationID string                   `json:"authorizationId,omitempty"`
	RuleID          string                   `json:"ruleId"`
	Revision        string                   `json:"revision"`
	TargetIDs       []string                 `json:"targetIds"`
	Preview         RuleOperationPreviewPlan `json:"preview"`
	Fingerprint     string                   `json:"fingerprint"`
}

type RuleReclaimApplyRequest struct {
	AuthorizationID string `json:"authorizationId"`
	Fingerprint     string `json:"fingerprint"`
}

type RuleReclaimImported struct {
	SettingIDs []string `json:"settingIds"`
	SkillIDs   []string `json:"skillIds"`
	MCPIDs     []string `json:"mcpIds"`
}

type RuleReclaimStatus string

const (
	RuleReclaimPending          RuleReclaimStatus = "pending"
	RuleReclaimSuccess          RuleReclaimStatus = "success"
	RuleReclaimFailed           RuleReclaimStatus = "failed"
	RuleReclaimRecoveryRequired RuleReclaimStatus = "recovery_required"
	RuleReclaimRestored         RuleReclaimStatus = "restored"
)

type RuleReclaimResult struct {
	ID            string                   `json:"id"`
	RuleID        string                   `json:"ruleId"`
	Operation     RuleOperation            `json:"operation"`
	Status        RuleReclaimStatus        `json:"status"`
	CreatedAt     string                   `json:"createdAt"`
	Imported      RuleReclaimImported      `json:"imported"`
	TargetResults []TargetApplyResult      `json:"targetResults"`
	ToolResults   []ToolApplyResult        `json:"toolResults"`
	Issues        []Issue                  `json:"issues"`
	Preview       RuleOperationPreviewPlan `json:"preview"`
}

type preparedRuleReclaim struct {
	Plan        RuleReclaimPlan
	TargetPlans []TargetPlan
	ToolPlans   []ToolPlan
}

type reclaimImportSet struct {
	settings   []poolCandidate
	skillPaths []string
	mcp        []discoveredMCPServer
	warnings   []Issue
	blockers   []Issue
}

func (s *Service) PrepareRuleReclaim(ctx context.Context, request RuleOperationPreviewRequest) (RuleReclaimPlan, error) {
	request.Operation = RuleOperationReclaim
	preview, err := s.PreviewRuleOperation(ctx, request)
	if err != nil {
		return RuleReclaimPlan{}, err
	}
	ids := make([]string, 0, len(preview.Targets))
	for _, target := range preview.Targets {
		ids = append(ids, target.TargetID)
	}
	targetPlans, err := s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: ids})
	if err != nil {
		return RuleReclaimPlan{}, err
	}
	imports, err := s.collectReclaimImports(ctx, targetPlans)
	if err != nil {
		return RuleReclaimPlan{}, err
	}
	preview.Warnings = append(preview.Warnings, imports.warnings...)
	preview.Blockers = append(preview.Blockers, imports.blockers...)
	for _, target := range targetPlans {
		preview.Blockers = append(preview.Blockers, target.Blockers...)
	}
	toolPlans, err := s.planRuleReclaimTools(ctx, ids)
	if err != nil {
		return RuleReclaimPlan{}, err
	}
	for _, toolPlan := range toolPlans {
		preview.Blockers = append(preview.Blockers, toolPlan.Blockers...)
	}
	plan := RuleReclaimPlan{RuleID: request.RuleID, Revision: request.Revision, TargetIDs: ids, Preview: preview}
	plan.Fingerprint = ruleReclaimFingerprint(plan, targetPlans, toolPlans)
	if len(preview.Blockers) > 0 {
		return plan, nil
	}
	plan.AuthorizationID, err = s.idGenerator("reclaim_")
	if err != nil {
		return RuleReclaimPlan{}, err
	}
	s.reclaimMu.Lock()
	if s.reclaimPlans == nil {
		s.reclaimPlans = map[string]preparedRuleReclaim{}
	}
	s.reclaimPlans[plan.AuthorizationID] = preparedRuleReclaim{Plan: plan, TargetPlans: targetPlans, ToolPlans: toolPlans}
	s.reclaimMu.Unlock()
	return plan, nil
}

func (s *Service) ApplyRuleReclaim(ctx context.Context, request RuleReclaimApplyRequest) (RuleReclaimResult, error) {
	s.reclaimMu.Lock()
	prepared, ok := s.reclaimPlans[request.AuthorizationID]
	if ok {
		delete(s.reclaimPlans, request.AuthorizationID)
	}
	s.reclaimMu.Unlock()
	if !ok || request.Fingerprint == "" || request.Fingerprint != prepared.Plan.Fingerprint {
		return RuleReclaimResult{}, newError(ErrStalePlan, "reclaim authorization is missing, expired, or changed", "preview again")
	}
	preview, err := s.PreviewRuleOperation(ctx, RuleOperationPreviewRequest{RuleID: prepared.Plan.RuleID, Operation: RuleOperationReclaim, TargetIDs: append([]string{}, prepared.Plan.TargetIDs...), Revision: prepared.Plan.Revision})
	if err != nil {
		return RuleReclaimResult{}, err
	}
	targetPlans, err := s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: prepared.Plan.TargetIDs})
	if err != nil {
		return RuleReclaimResult{}, err
	}
	fresh := RuleReclaimPlan{RuleID: prepared.Plan.RuleID, Revision: prepared.Plan.Revision, TargetIDs: append([]string{}, prepared.Plan.TargetIDs...), Preview: preview}
	imports, err := s.collectReclaimImports(ctx, targetPlans)
	if err != nil {
		return RuleReclaimResult{}, err
	}
	fresh.Preview.Warnings = append(fresh.Preview.Warnings, imports.warnings...)
	fresh.Preview.Blockers = append(fresh.Preview.Blockers, imports.blockers...)
	for _, target := range targetPlans {
		fresh.Preview.Blockers = append(fresh.Preview.Blockers, target.Blockers...)
	}
	toolPlans, err := s.planRuleReclaimTools(ctx, fresh.TargetIDs)
	if err != nil {
		return RuleReclaimResult{}, err
	}
	for _, toolPlan := range toolPlans {
		fresh.Preview.Blockers = append(fresh.Preview.Blockers, toolPlan.Blockers...)
	}
	fresh.Fingerprint = ruleReclaimFingerprint(fresh, targetPlans, toolPlans)
	if fresh.Fingerprint != prepared.Plan.Fingerprint || len(fresh.Preview.Blockers) > 0 {
		return RuleReclaimResult{}, newError(ErrStalePlan, "reclaim inputs changed after confirmation", "preview again")
	}

	result := RuleReclaimResult{RuleID: fresh.RuleID, Operation: RuleOperationReclaim, Status: RuleReclaimPending, CreatedAt: s.now().UTC().Format(time.RFC3339Nano), TargetResults: []TargetApplyResult{}, ToolResults: []ToolApplyResult{}, Issues: []Issue{}, Preview: fresh.Preview}
	result.ID, err = s.idGenerator("ruleop_")
	if err != nil {
		return result, err
	}
	doc, err := s.importReclaimResources(ctx, fresh.Revision, imports, &result.Imported)
	if err != nil {
		return result, err
	}
	// Resource publication changes the document revision by design. Rebind the
	// exact native-clear plans to that authoritative resource-pool snapshot.
	if err := s.state.Update(ctx, func(state *StateDocument) error {
		state.RuleOperations = append(state.RuleOperations, result)
		return nil
	}); err != nil {
		return result, err
	}

	failed := false
	for _, targetID := range fresh.TargetIDs {
		replanned, planErr := s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: []string{targetID}})
		if planErr != nil || len(replanned) != 1 {
			if planErr == nil {
				planErr = fmt.Errorf("target %s reclaim plan was not unique", targetID)
			}
			result.Issues = append(result.Issues, transactionIssue("replan reclaimed target", planErr))
			failed = true
			break
		}
		targetPlan := replanned[0]
		if targetPlan.Revision != doc.Revision {
			result.Issues = append(result.Issues, Issue{Code: ErrEnvironmentStale, Message: "resource import revision changed", Blocking: true})
			failed = true
			break
		}
		if !targetPlanHasWrites(targetPlan) {
			continue
		}
		targetResult := s.ApplyTargetPlans(ctx, []TargetPlan{targetPlan})[0]
		result.TargetResults = append(result.TargetResults, targetResult)
		if persistErr := s.updateRuleReclaimResult(context.WithoutCancel(ctx), result); persistErr != nil {
			result.Issues = append(result.Issues, transactionIssue("persist reclaimed target", persistErr))
			failed = true
			break
		}
		if targetResult.Status != TargetApplySuccess && targetResult.Status != TargetApplyUnchanged {
			result.Issues = append(result.Issues, targetResult.Issues...)
			failed = true
			break
		}
	}
	if !failed {
		for _, targetID := range fresh.TargetIDs {
			supportsTools, supportErr := s.targetSupportsTools(ctx, targetID)
			if supportErr != nil {
				result.Issues = append(result.Issues, transactionIssue("load target tool support", supportErr))
				failed = true
				break
			}
			if !supportsTools {
				continue
			}
			for _, tool := range []string{"codex", "claude", "antigravity"} {
				toolPlan, planErr := s.PlanToolReclaim(ctx, targetID, tool)
				if planErr != nil {
					result.Issues = append(result.Issues, transactionIssue("plan MCP reclaim", planErr))
					failed = true
					break
				}
				if len(toolPlan.Blockers) > 0 {
					result.Issues = append(result.Issues, toolPlan.Blockers...)
					failed = true
					break
				}
				if len(toolPlan.Files) == 0 || toolPlan.Files[0].BeforeContent == toolPlan.Files[0].AfterContent {
					continue
				}
				toolResult, applyErr := s.ApplyToolPlan(ctx, toolPlan)
				if toolResult.ID != "" {
					result.ToolResults = append(result.ToolResults, toolResult)
					if persistErr := s.updateRuleReclaimResult(context.WithoutCancel(ctx), result); persistErr != nil {
						result.Issues = append(result.Issues, transactionIssue("persist reclaimed tool", persistErr))
						failed = true
						break
					}
				}
				if applyErr != nil || toolResult.Status != "success" {
					if applyErr != nil {
						result.Issues = append(result.Issues, transactionIssue("clear MCP configuration", applyErr))
					}
					failed = true
					break
				}
			}
			if failed {
				break
			}
		}
	}
	if failed {
		beforeRestore := len(result.Issues)
		s.restoreReclaimChildren(ctx, &result)
		result.Status = RuleReclaimFailed
		if len(result.Issues) > beforeRestore {
			result.Status = RuleReclaimRecoveryRequired
		}
	} else if verifyErr := s.verifyReclaimEmpty(ctx, fresh.TargetIDs); verifyErr != nil {
		result.Issues = append(result.Issues, transactionIssue("verify reclaimed targets are empty", verifyErr))
		beforeRestore := len(result.Issues)
		s.restoreReclaimChildren(ctx, &result)
		result.Status = RuleReclaimFailed
		if len(result.Issues) > beforeRestore {
			result.Status = RuleReclaimRecoveryRequired
		}
	} else {
		result.Status = RuleReclaimSuccess
	}
	if err := s.updateRuleReclaimResult(context.WithoutCancel(ctx), result); err != nil {
		result.Issues = append(result.Issues, transactionIssue("record rule reclaim result", err))
	}
	return result, nil
}

func (s *Service) RuleOperationHistory(ctx context.Context, ruleID string) ([]RuleReclaimResult, error) {
	state, err := s.state.Load(ctx)
	if err != nil {
		return nil, err
	}
	result := []RuleReclaimResult{}
	for _, entry := range state.RuleOperations {
		if entry.RuleID == ruleID {
			result = append(result, entry)
		}
	}
	return result, nil
}

func (s *Service) RestoreRuleReclaim(ctx context.Context, id string) (RuleReclaimResult, error) {
	state, err := s.state.Load(ctx)
	if err != nil {
		return RuleReclaimResult{}, err
	}
	var result RuleReclaimResult
	for _, entry := range state.RuleOperations {
		if entry.ID == id {
			result = entry
			break
		}
	}
	if result.ID == "" {
		return result, newError(ErrInvalidEnvironment, "rule reclaim history not found", id)
	}
	if result.Status != RuleReclaimSuccess && result.Status != RuleReclaimRecoveryRequired {
		return result, newError(ErrInvalidEnvironment, "rule reclaim is not restorable", string(result.Status))
	}
	beforeRestore := len(result.Issues)
	s.restoreReclaimChildren(ctx, &result)
	if len(result.Issues) == beforeRestore {
		result.Status = RuleReclaimRestored
	} else {
		result.Status = RuleReclaimRecoveryRequired
	}
	return result, s.updateRuleReclaimResult(context.WithoutCancel(ctx), result)
}

func (s *Service) collectReclaimImports(ctx context.Context, plans []TargetPlan) (reclaimImportSet, error) {
	result := reclaimImportSet{settings: []poolCandidate{}, skillPaths: []string{}, mcp: []discoveredMCPServer{}, warnings: []Issue{}, blockers: []Issue{}}
	doc, err := s.store.Load(ctx)
	if err != nil {
		return result, err
	}
	byTarget := map[string]ManagedTarget{}
	for _, target := range doc.Config.Targets {
		byTarget[target.ID] = target
	}
	for _, plan := range plans {
		for _, setting := range plan.SettingPlans {
			candidates, warnings := snapshotPoolCandidates(AdapterName(setting.Adapter), setting.Snapshot, doc.Config)
			result.settings = append(result.settings, candidates...)
			for _, warning := range warnings {
				warning.Blocking = true
				result.blockers = append(result.blockers, warning)
			}
		}
		for _, change := range plan.Skills.Changes {
			if change.Operation == SkillArchiveEntry {
				result.skillPaths = append(result.skillPaths, change.Path)
			}
		}
		for _, skills := range plan.AdditionalSkills {
			for _, change := range skills.Changes {
				if change.Operation == SkillArchiveEntry {
					result.skillPaths = append(result.skillPaths, change.Path)
				}
			}
		}
		target := byTarget[plan.Target.ID]
		toolSettings := nativeToolPoolScan{service: s, config: doc.Config, visited: map[string]bool{}, globals: map[string]bool{}, legacyCodexScopes: map[string]bool{}}
		toolSettings.inspect(ctx, target)
		result.settings = append(result.settings, toolSettings.candidates...)
		result.warnings = append(result.warnings, toolSettings.warnings...)
		scanResult := ResourceScanResult{MCPWarnings: []Issue{}, MCPImported: []MCPServer{}, MCPExisting: []MCPServer{}}
		mcpScan := mcpResourceScan{service: s, result: &scanResult, visited: map[string]bool{}}
		if err := mcpScan.inspect(ctx, target, func(string, bool) {}); err != nil {
			return result, err
		}
		result.mcp = append(result.mcp, mcpScan.servers...)
		for _, warning := range scanResult.MCPWarnings {
			warning.Blocking = true
			result.blockers = append(result.blockers, warning)
		}
	}
	result.settings = deduplicatePoolCandidates(result.settings)
	sort.Strings(result.skillPaths)
	result.skillPaths = dedupeStrings(result.skillPaths)
	active := map[string]bool{}
	ignored := map[string]bool{}
	for _, item := range doc.Config.Resources.Settings {
		active[poolItemIdentity(item, doc.Config)] = true
	}
	for _, item := range doc.Config.Resources.IgnoredSettings {
		ignored[ignoredPoolItemIdentity(item, doc.Config)] = true
	}
	for _, candidate := range result.settings {
		identity := poolIdentity(candidate.Adapter, candidate.Field, candidate.Value, doc.Config)
		if ignored[identity] && !active[identity] {
			result.blockers = append(result.blockers, Issue{Code: ErrInvalidEnvironment, Message: "native setting is ignored and cannot be cleared", Path: candidate.Source.ID, Key: candidate.Field, Blocking: true})
		}
	}
	for _, discovered := range result.mcp {
		for _, existing := range doc.Config.Resources.MCPServers {
			if existing.Name == discovered.server.Name && !sameMCPConfiguration(existing, discovered.server) {
				result.blockers = append(result.blockers, Issue{Code: ErrInvalidEnvironment, Message: "MCP name conflict prevents reclaim", Path: discovered.path, Key: discovered.server.Name, Blocking: true})
			}
		}
	}
	artifacts := NewSkillArtifactStore(s.store.paths)
	for _, path := range result.skillPaths {
		if _, err := artifacts.Inspect(ctx, path); err != nil {
			result.blockers = append(result.blockers, transactionIssue("inspect Skill before reclaim", err))
		}
	}
	return result, nil
}

func (s *Service) importReclaimResources(ctx context.Context, revision string, imports reclaimImportSet, result *RuleReclaimImported) (Document, error) {
	createdSkills := []SkillResource{}
	artifacts := NewSkillArtifactStore(s.store.paths)
	doc, err := s.store.Update(ctx, revision, func(cfg *Config) error {
		active := map[string]string{}
		for _, item := range cfg.Resources.Settings {
			active[poolItemIdentity(item, *cfg)] = item.ID
		}
		timestamp := s.now().UTC().Format(time.RFC3339Nano)
		for _, candidate := range imports.settings {
			identity := poolIdentity(candidate.Adapter, candidate.Field, candidate.Value, *cfg)
			if id := active[identity]; id != "" {
				result.SettingIDs = append(result.SettingIDs, id)
				continue
			}
			id, err := s.idGenerator("pool_")
			if err != nil {
				return err
			}
			cfg.Resources.Settings = append(cfg.Resources.Settings, PoolItem{ID: id, Adapter: candidate.Adapter, Field: candidate.Field, Value: candidate.Value, Source: candidate.Source, Name: candidate.Name, Description: candidate.Description, CreatedAt: timestamp, UpdatedAt: timestamp})
			active[identity] = id
			result.SettingIDs = append(result.SettingIDs, id)
		}
		for _, path := range imports.skillPaths {
			resource, added, err := artifacts.Import(ctx, path, cfg.Resources.Skills)
			if err != nil {
				return err
			}
			if added {
				cfg.Resources.Skills = append(cfg.Resources.Skills, resource)
				createdSkills = append(createdSkills, resource)
			}
			result.SkillIDs = append(result.SkillIDs, resource.ID)
		}
		for _, discovered := range imports.mcp {
			id := ""
			for _, existing := range cfg.Resources.MCPServers {
				if existing.Name == discovered.server.Name && sameMCPConfiguration(existing, discovered.server) {
					id = existing.ID
					break
				}
			}
			if id == "" {
				var err error
				id, err = s.idGenerator("mcp_")
				if err != nil {
					return err
				}
				server := discovered.server
				server.ID = id
				cfg.Resources.MCPServers = append(cfg.Resources.MCPServers, server)
			}
			result.MCPIDs = append(result.MCPIDs, id)
		}
		return nil
	})
	if err != nil {
		for _, resource := range createdSkills {
			if safeResourceRelativePath(resource.ID) && !filepath.IsAbs(resource.ID) {
				_ = os.RemoveAll(filepath.Join(s.store.paths.Skills, resource.ID))
			}
		}
		return Document{}, err
	}
	result.SettingIDs, result.SkillIDs, result.MCPIDs = dedupeStrings(result.SettingIDs), dedupeStrings(result.SkillIDs), dedupeStrings(result.MCPIDs)
	return doc, nil
}

func (s *Service) verifyReclaimEmpty(ctx context.Context, targetIDs []string) error {
	plans, err := s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: targetIDs})
	if err != nil {
		return err
	}
	for _, plan := range plans {
		if targetPlanHasWrites(plan) || len(plan.Blockers) > 0 {
			return fmt.Errorf("target %s still contains managed Settings or Skills", plan.Target.ID)
		}
		if plan.Target.Kind == TargetSystem {
			continue
		}
		doc, err := s.store.Load(ctx)
		if err != nil {
			return err
		}
		for _, tool := range []string{"codex", "claude", "antigravity"} {
			toolPlan, err := s.buildToolReclaimPlan(ctx, doc, plan.Target.ID, tool)
			if err != nil {
				return err
			}
			if len(toolPlan.Blockers) > 0 {
				return errors.New(toolPlan.Blockers[0].Message)
			}
			for _, file := range toolPlan.Files {
				if file.BeforeContent != file.AfterContent {
					return fmt.Errorf("target %s still contains MCP configuration", plan.Target.ID)
				}
			}
		}
	}
	return nil
}

func (s *Service) planRuleReclaimTools(ctx context.Context, targetIDs []string) ([]ToolPlan, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	result := []ToolPlan{}
	for _, targetID := range targetIDs {
		if !targetSupportsToolsInConfig(doc.Config, targetID) {
			continue
		}
		for _, tool := range []string{"codex", "claude", "antigravity"} {
			plan, err := s.buildToolReclaimPlan(ctx, doc, targetID, tool)
			if err != nil {
				return nil, err
			}
			result = append(result, plan)
		}
	}
	return result, nil
}

func targetSupportsToolsInConfig(cfg Config, targetID string) bool {
	for _, target := range cfg.Targets {
		if target.ID == targetID {
			return target.Kind != TargetSystem
		}
	}
	return false
}

func (s *Service) targetSupportsTools(ctx context.Context, targetID string) (bool, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return false, err
	}
	return targetSupportsToolsInConfig(doc.Config, targetID), nil
}

func (s *Service) restoreReclaimChildren(ctx context.Context, result *RuleReclaimResult) {
	for index := len(result.ToolResults) - 1; index >= 0; index-- {
		if entry, err := s.readToolHistory(result.ToolResults[index].ID); err == nil && entry.RolledBack {
			continue
		}
		restored, err := s.RollbackTool(ctx, result.ToolResults[index].ID)
		if err != nil || restored.Status != "success" {
			if err == nil {
				err = fmt.Errorf("tool restore returned %s", restored.Status)
			}
			result.Issues = append(result.Issues, transactionIssue("restore MCP configuration", err))
		}
	}
	state, err := s.state.Load(ctx)
	if err != nil {
		result.Issues = append(result.Issues, transactionIssue("load target recovery history", err))
		return
	}
	rolledBack := map[string]bool{}
	for _, history := range state.TargetHistory {
		for _, entry := range history {
			if entry.Status == TargetApplyRolledBack && entry.RollbackOf != "" {
				rolledBack[entry.RollbackOf] = true
			}
		}
	}
	for index := len(result.TargetResults) - 1; index >= 0; index-- {
		child := result.TargetResults[index]
		if !targetApplyNeedsRollback(child) {
			continue
		}
		if rolledBack[child.ApplyID] {
			continue
		}
		restored := s.rollbackTargetChild(ctx, child)
		if restored.Status != TargetApplyRolledBack {
			result.Issues = append(result.Issues, restored.Issues...)
		}
	}
}

func targetApplyNeedsRollback(child TargetApplyResult) bool {
	if child.Archive == "" || child.RolledBack {
		return false
	}
	if child.Status == TargetApplySuccess {
		return true
	}
	if child.Status != TargetApplyFailed {
		return false
	}
	for _, provider := range child.ProviderResults {
		if provider.PublicationStarted {
			return true
		}
	}
	return false
}

func (s *Service) updateRuleReclaimResult(ctx context.Context, result RuleReclaimResult) error {
	return s.state.Update(ctx, func(state *StateDocument) error {
		for index := range state.RuleOperations {
			if state.RuleOperations[index].ID == result.ID {
				state.RuleOperations[index] = result
				return nil
			}
		}
		return newError(ErrInvalidEnvironment, "rule reclaim history not found", result.ID)
	})
}

func ruleReclaimFingerprint(plan RuleReclaimPlan, targets []TargetPlan, tools []ToolPlan) string {
	plan.AuthorizationID, plan.Fingerprint = "", ""
	fingerprints := make([]string, 0, len(targets))
	for _, target := range targets {
		fingerprints = append(fingerprints, target.Fingerprint)
	}
	toolFingerprints := make([]string, 0, len(tools))
	for _, tool := range tools {
		tool.ID = ""
		toolFingerprints = append(toolFingerprints, toolPlanDigest(tool))
	}
	raw, _ := json.Marshal(struct {
		Plan             RuleReclaimPlan `json:"plan"`
		Fingerprints     []string        `json:"fingerprints"`
		ToolFingerprints []string        `json:"toolFingerprints"`
	}{plan, fingerprints, toolFingerprints})
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
