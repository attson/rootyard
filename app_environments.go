package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"rootyard/internal/projectenv"
	"rootyard/internal/store"
)

type EnvironmentPoolScanRoot struct {
	Path      string `json:"path"`
	Selected  bool   `json:"selected"`
	Workspace bool   `json:"workspace"`
	Available bool   `json:"available"`
}

func (a *App) GetEnvironmentPoolScanSources() ([]string, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return nil, err
	}
	return append([]string{}, cfg.EnvironmentPoolScanSources...), nil
}

func (a *App) SaveEnvironmentPoolScanSources(sources []string) error {
	return a.store.SetEnvironmentPoolScanSources(sources)
}

func (a *App) GetEnvironmentPoolScanRoots() ([]EnvironmentPoolScanRoot, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return nil, err
	}
	workspacePaths := make(map[string]struct{}, len(cfg.Workspaces))
	for _, path := range cfg.Workspaces {
		path = normalizeEnvironmentPoolScanRootPath(path)
		if path != "" {
			workspacePaths[path] = struct{}{}
		}
	}
	records := make([]store.EnvironmentPoolScanRoot, 0, len(cfg.EnvironmentPoolScanRoots)+len(workspacePaths))
	seen := make(map[string]struct{}, cap(records))
	for _, record := range cfg.EnvironmentPoolScanRoots {
		path := normalizeEnvironmentPoolScanRootPath(record.Path)
		if path == "" {
			continue
		}
		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}
		records = append(records, store.EnvironmentPoolScanRoot{Path: path, Selected: record.Selected})
	}
	for _, path := range cfg.Workspaces {
		path = normalizeEnvironmentPoolScanRootPath(path)
		if path == "" {
			continue
		}
		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}
		records = append(records, store.EnvironmentPoolScanRoot{Path: path, Selected: true})
	}
	result := make([]EnvironmentPoolScanRoot, 0, len(records))
	for _, record := range records {
		_, workspace := workspacePaths[record.Path]
		info, statErr := os.Stat(record.Path)
		result = append(result, EnvironmentPoolScanRoot{
			Path: record.Path, Selected: record.Selected, Workspace: workspace,
			Available: statErr == nil && info.IsDir(),
		})
	}
	return result, nil
}

func (a *App) SaveEnvironmentPoolScanRoots(roots []EnvironmentPoolScanRoot) error {
	records := make([]store.EnvironmentPoolScanRoot, 0, len(roots))
	seen := make(map[string]struct{}, len(roots))
	for _, root := range roots {
		path := normalizeEnvironmentPoolScanRootPath(root.Path)
		if path == "" {
			continue
		}
		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}
		records = append(records, store.EnvironmentPoolScanRoot{Path: path, Selected: root.Selected})
	}
	return a.store.SetEnvironmentPoolScanRoots(records)
}

func (a *App) DeleteEnvironmentPoolScanRoot(path string) error {
	path = normalizeEnvironmentPoolScanRootPath(path)
	if path == "" {
		return errors.New("scan root path is required")
	}
	cfg, err := a.store.Load()
	if err != nil {
		return err
	}
	for _, workspace := range cfg.Workspaces {
		if normalizeEnvironmentPoolScanRootPath(workspace) == path {
			return errors.New("workspace scan root cannot be deleted")
		}
	}
	records := make([]store.EnvironmentPoolScanRoot, 0, len(cfg.EnvironmentPoolScanRoots))
	for _, record := range cfg.EnvironmentPoolScanRoots {
		if normalizeEnvironmentPoolScanRootPath(record.Path) != path {
			records = append(records, record)
		}
	}
	return a.store.SetEnvironmentPoolScanRoots(records)
}

func normalizeEnvironmentPoolScanRootPath(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	return normalizePath(path)
}

func (a *App) GetEnvironmentDocument() (projectenv.Document, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return projectenv.Document{}, err
	}
	scopes := make([]projectenv.ProjectScope, 0, len(cfg.Projects))
	for _, project := range cfg.Projects {
		scopes = append(scopes, projectenv.ProjectScope{Name: project.Name, Path: project.Path})
	}
	return a.envService.SyncProjectScopes(a.environmentContext(), scopes)
}

func (a *App) GetEnvironmentSkillDiscoveryPaths() (projectenv.SkillDiscoveryPathsView, error) {
	return a.envService.GetSkillDiscoveryPaths(a.environmentContext())
}

func (a *App) SaveEnvironmentSkillDiscoveryPaths(request projectenv.SaveSkillDiscoveryPathsRequest) (projectenv.Document, error) {
	return a.envService.SaveSkillDiscoveryPaths(a.environmentContext(), request)
}

func (a *App) SaveEnvironmentDefaults(request projectenv.SaveDefaultsRequest) (projectenv.Document, error) {
	return a.envService.SaveDefaults(a.environmentContext(), request)
}

func (a *App) SaveEnvironmentPreset(request projectenv.SavePresetRequest) (projectenv.Document, error) {
	return a.envService.SavePreset(a.environmentContext(), request)
}

func (a *App) CloneEnvironmentPreset(request projectenv.ClonePresetRequest) (projectenv.Document, error) {
	return a.envService.ClonePreset(a.environmentContext(), request)
}

func (a *App) DeleteEnvironmentPreset(request projectenv.DeletePresetRequest) (projectenv.Document, error) {
	return a.envService.DeletePreset(a.environmentContext(), request)
}

func (a *App) SaveEnvironmentRule(request projectenv.SaveRuleRequest) (projectenv.Document, error) {
	return a.envService.SaveRule(a.environmentContext(), request)
}

func (a *App) DeleteEnvironmentRule(request projectenv.DeleteRuleRequest) (projectenv.Document, error) {
	return a.envService.DeleteRule(a.environmentContext(), request)
}

func (a *App) SaveEnvironmentPoolItem(request projectenv.SavePoolItemRequest) (projectenv.Document, error) {
	return a.envService.SavePoolItem(a.environmentContext(), request)
}

func (a *App) ReplaceEnvironmentPoolItem(request projectenv.ReplacePoolItemRequest) (projectenv.Document, error) {
	return a.envService.ReplacePoolItem(a.environmentContext(), request)
}

func (a *App) DeleteEnvironmentPoolItem(request projectenv.DeletePoolItemRequest) (projectenv.Document, error) {
	return a.envService.DeletePoolItem(a.environmentContext(), request)
}

func (a *App) IgnoreEnvironmentPoolItem(request projectenv.IgnorePoolItemRequest) (projectenv.Document, error) {
	return a.envService.IgnorePoolItem(a.environmentContext(), request)
}

func (a *App) RestoreIgnoredEnvironmentPoolItem(request projectenv.RestoreIgnoredPoolItemRequest) (projectenv.Document, error) {
	return a.envService.RestoreIgnoredPoolItem(a.environmentContext(), request)
}

func (a *App) GetEnvironmentState() (projectenv.StateDocument, error) {
	return a.envService.State(a.environmentContext())
}

func (a *App) ResolveEnvironment(request projectenv.ResolveRequest) (projectenv.ResolvedEnvironment, error) {
	return a.envService.Resolve(a.environmentContext(), request)
}

func (a *App) PlanEnvironmentRepositories(request projectenv.PlanRequest) ([]projectenv.ChangePlan, error) {
	return a.envService.Plan(a.environmentContext(), request)
}

func (a *App) ApplyEnvironmentPlans(plans []projectenv.ChangePlan) []projectenv.ApplyResult {
	return a.envService.Apply(a.environmentContext(), plans)
}

func (a *App) DoctorEnvironments(request projectenv.DoctorRequest) ([]projectenv.Issue, error) {
	return a.envService.Doctor(a.environmentContext(), request)
}

func (a *App) StartEnvironmentScan(ruleIDs []string) (string, error) {
	return a.startEnvironmentScan(projectenv.ScanRequest{RuleIDs: ruleIDs})
}

func (a *App) StartEnvironmentPoolScan(request projectenv.PoolScanRequest) (string, error) {
	return a.startEnvironmentScan(projectenv.ScanRequest{
		RepositoryRoots: request.Roots,
		CollectPool:     true,
		Revision:        request.Revision,
		Sources:         request.Sources,
	})
}

func (a *App) CancelEnvironmentScan(scanID string) bool {
	a.environmentScanMu.Lock()
	cancel := a.environmentScans[scanID]
	a.environmentScanMu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

func (a *App) startAutomaticEnvironmentScan() {
	_, _ = a.startEnvironmentScan(projectenv.ScanRequest{AutoOnly: true})
}

func (a *App) StartEnvironmentResourceScan(request projectenv.ResourceScanRequest) (string, error) {
	return a.startEnvironmentScanJob(func(ctx context.Context, emit func(projectenv.ScanProgress)) (any, error) {
		return a.envService.ScanResources(ctx, request, emit)
	})
}

func (a *App) startEnvironmentScan(request projectenv.ScanRequest) (string, error) {
	return a.startEnvironmentScanJob(func(ctx context.Context, emit func(projectenv.ScanProgress)) (any, error) {
		return a.environmentScan(ctx, request, emit)
	})
}

func (a *App) startEnvironmentScanJob(scan func(context.Context, func(projectenv.ScanProgress)) (any, error)) (string, error) {
	scanID, err := a.environmentScanID()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(a.environmentContext())
	a.environmentScanMu.Lock()
	if a.factoryResetting {
		a.environmentScanMu.Unlock()
		cancel()
		return "", errors.New("factory reset is in progress")
	}
	a.environmentScans[scanID] = cancel
	a.environmentScanWG.Add(1)
	a.environmentScanMu.Unlock()

	go func() {
		defer cancel()
		defer a.environmentScanWG.Done()
		result, scanErr := scan(ctx, func(progress projectenv.ScanProgress) {
			a.environmentEmit("projectenv:scan-progress", map[string]any{
				"scanId":   scanID,
				"progress": progress,
			})
		})
		a.environmentScanMu.Lock()
		delete(a.environmentScans, scanID)
		a.environmentScanMu.Unlock()
		payload := map[string]any{"scanId": scanID, "result": result}
		if scanErr != nil {
			payload["error"] = scanErr.Error()
		}
		a.environmentEmit("projectenv:scan-complete", payload)
	}()
	return scanID, nil
}

func (a *App) beginEnvironmentReset(timeout time.Duration) error {
	a.environmentScanMu.Lock()
	if a.factoryResetting {
		a.environmentScanMu.Unlock()
		return errors.New("factory reset is already in progress")
	}
	a.factoryResetting = true
	cancels := make([]context.CancelFunc, 0, len(a.environmentScans))
	for _, cancel := range a.environmentScans {
		cancels = append(cancels, cancel)
	}
	a.environmentScanMu.Unlock()

	for _, cancel := range cancels {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		a.environmentScanWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-time.After(timeout):
		a.finishEnvironmentReset()
		return errors.New("cancel environment scans: timed out")
	}
}

func (a *App) finishEnvironmentReset() {
	a.environmentScanMu.Lock()
	a.factoryResetting = false
	a.environmentScanMu.Unlock()
}

func (a *App) cancelEnvironmentScans() {
	a.environmentScanMu.Lock()
	cancels := make([]context.CancelFunc, 0, len(a.environmentScans))
	for _, cancel := range a.environmentScans {
		cancels = append(cancels, cancel)
	}
	a.environmentScans = make(map[string]context.CancelFunc)
	a.environmentScanMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (a *App) environmentContext() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func newEnvironmentScanID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return "scan_" + hex.EncodeToString(value), nil
}

type EnvironmentTargetHistoryRequest struct {
	TargetID string `json:"targetId"`
}

func (a *App) GetEnvironmentTargets() ([]projectenv.TargetView, error) {
	return a.envService.ListTargets(a.environmentContext())
}

func (a *App) InspectEnvironmentTargets(request projectenv.TargetInspectionRequest) ([]projectenv.TargetInspection, error) {
	return a.envService.InspectTargets(a.environmentContext(), request)
}

func (a *App) GetEnvironmentRuleScopes() ([]projectenv.RuleScopeView, error) {
	return a.envService.ListRuleScopes(a.environmentContext())
}

func (a *App) InspectEnvironmentRuleScope(request projectenv.RuleScopeInspectRequest) (projectenv.RuleScopeInspectResult, error) {
	return a.envService.InspectRuleScope(a.environmentContext(), request)
}

func (a *App) PreviewEnvironmentRuleOperation(request projectenv.RuleOperationPreviewRequest) (projectenv.RuleOperationPreviewPlan, error) {
	return a.envService.PreviewRuleOperation(a.environmentContext(), request)
}

func (a *App) PrepareEnvironmentRuleReclaim(request projectenv.RuleOperationPreviewRequest) (projectenv.RuleReclaimPlan, error) {
	return a.envService.PrepareRuleReclaim(a.environmentContext(), request)
}

func (a *App) ApplyEnvironmentRuleReclaim(request projectenv.RuleReclaimApplyRequest) (projectenv.RuleReclaimResult, error) {
	return a.envService.ApplyRuleReclaim(a.environmentContext(), request)
}

func (a *App) GetEnvironmentRuleOperationHistory(ruleID string) ([]projectenv.RuleReclaimResult, error) {
	return a.envService.RuleOperationHistory(a.environmentContext(), ruleID)
}

func (a *App) RestoreEnvironmentRuleReclaim(id string) (projectenv.RuleReclaimResult, error) {
	return a.envService.RestoreRuleReclaim(a.environmentContext(), id)
}

func (a *App) PrepareEnvironmentRulePublish(request projectenv.RuleOperationPreviewRequest) (projectenv.RulePublishPlan, error) {
	return a.envService.PrepareRulePublish(a.environmentContext(), request)
}

func (a *App) ApplyEnvironmentRulePublish(request projectenv.RulePublishApplyRequest) (projectenv.RuleReclaimResult, error) {
	return a.envService.ApplyRulePublish(a.environmentContext(), request)
}

func (a *App) RestoreEnvironmentRuleOperation(id string) (projectenv.RuleReclaimResult, error) {
	return a.envService.RestoreRuleOperation(a.environmentContext(), id)
}

func (a *App) PrepareEnvironmentGlobalRedistribution(request projectenv.GlobalRedistributionPrepareRequest) (projectenv.GlobalRedistributionPlan, error) {
	return a.envService.PrepareGlobalRedistribution(a.environmentContext(), request)
}

func (a *App) ApplyEnvironmentGlobalRedistribution(request projectenv.GlobalRedistributionApplyRequest) (projectenv.GlobalRedistributionResult, error) {
	return a.envService.ApplyGlobalRedistribution(a.environmentContext(), request)
}

func (a *App) GetEnvironmentGlobalRedistributionHistory() ([]projectenv.GlobalRedistributionResult, error) {
	return a.envService.GlobalRedistributionHistory(a.environmentContext())
}

func (a *App) RecoverEnvironmentGlobalRedistribution(id string) (projectenv.GlobalRedistributionResult, error) {
	return a.envService.RecoverGlobalRedistribution(a.environmentContext(), id)
}

func (a *App) AddEnvironmentTarget(request projectenv.AddTargetRequest) (projectenv.Document, error) {
	return a.envService.AddTarget(a.environmentContext(), request)
}

func (a *App) UpdateEnvironmentTarget(request projectenv.UpdateTargetRequest) (projectenv.Document, error) {
	return a.envService.UpdateTarget(a.environmentContext(), request)
}

func (a *App) DeleteEnvironmentTarget(request projectenv.DeleteTargetRequest) (projectenv.Document, error) {
	return a.envService.DeleteTarget(a.environmentContext(), request)
}

func (a *App) AcceptEnvironmentTargetCandidate(request projectenv.AcceptTargetCandidateRequest) (projectenv.Document, error) {
	return a.envService.AcceptTargetCandidate(a.environmentContext(), request)
}

func (a *App) PlanEnvironmentTargets(request projectenv.TargetPlanRequest) ([]projectenv.TargetPlan, error) {
	return a.envService.PlanTargets(a.environmentContext(), request)
}

func (a *App) PlanEnvironmentRule(request projectenv.RulePlanRequest) ([]projectenv.TargetPlan, error) {
	return a.envService.PlanRuleTargets(a.environmentContext(), request)
}

func (a *App) ApplyEnvironmentRulePlans(request projectenv.RuleApplyRequest) ([]projectenv.TargetApplyResult, error) {
	return a.envService.ApplyRulePlans(a.environmentContext(), request)
}

func (a *App) ApplyEnvironmentTargetPlans(plans []projectenv.TargetPlan) []projectenv.TargetApplyResult {
	return a.envService.ApplyTargetPlans(a.environmentContext(), plans)
}

func (a *App) GetEnvironmentTargetHistory(request EnvironmentTargetHistoryRequest) ([]projectenv.TargetApplyResult, error) {
	return a.envService.TargetHistory(a.environmentContext(), request.TargetID)
}

func (a *App) RollbackEnvironmentTarget(request projectenv.RollbackTargetRequest) projectenv.TargetApplyResult {
	return a.envService.RollbackTarget(a.environmentContext(), request)
}

type EnvironmentSkillFileRequest struct {
	SkillID string `json:"skillId"`
	Path    string `json:"path"`
}

type EnvironmentSkillArtifactRequest struct {
	SkillID string `json:"skillId"`
}

func (a *App) ReadEnvironmentSkillFile(request EnvironmentSkillFileRequest) (string, error) {
	resource, err := a.envService.SkillResource(a.environmentContext(), request.SkillID)
	if err != nil {
		return "", err
	}
	data, err := projectenv.NewSkillArtifactStore(projectenv.PathsForConfig(a.configPath)).ReadFile(resource, request.Path)
	return string(data), err
}

func (a *App) OpenEnvironmentSkillArtifact(request EnvironmentSkillArtifactRequest) error {
	ctx := a.environmentContext()
	resource, err := a.envService.SkillResource(ctx, request.SkillID)
	if err != nil {
		return err
	}
	path, err := projectenv.NewSkillArtifactStore(projectenv.PathsForConfig(a.configPath)).ArtifactPath(ctx, resource)
	if err != nil {
		return err
	}
	return a.environmentOpen(path)
}

func (a *App) PickEnvironmentTargetDirectory(locale string) (string, error) {
	title := "Select target directory"
	if locale == "zh-CN" {
		title = "选择目标目录"
	}
	return a.environmentDirectoryDialog(a.environmentContext(), runtime.OpenDialogOptions{Title: title})
}
