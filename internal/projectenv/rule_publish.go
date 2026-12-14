package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

type RulePublishPlan struct {
	AuthorizationID string                   `json:"authorizationId,omitempty"`
	RuleID          string                   `json:"ruleId"`
	Revision        string                   `json:"revision"`
	TargetIDs       []string                 `json:"targetIds"`
	Preview         RuleOperationPreviewPlan `json:"preview"`
	Fingerprint     string                   `json:"fingerprint"`
}

type RulePublishApplyRequest struct {
	AuthorizationID string `json:"authorizationId"`
	Fingerprint     string `json:"fingerprint"`
}

type preparedRulePublish struct {
	Plan        RulePublishPlan
	TargetPlans []TargetPlan
	ToolPlans   []ToolPlan
}

func (s *Service) PrepareRulePublish(ctx context.Context, request RuleOperationPreviewRequest) (RulePublishPlan, error) {
	request.Operation = RuleOperationPublish
	preview, err := s.PreviewRuleOperation(ctx, request)
	if err != nil {
		return RulePublishPlan{}, err
	}
	ids := make([]string, 0, len(preview.Targets))
	for _, target := range preview.Targets {
		ids = append(ids, target.TargetID)
	}
	targetPlans, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: request.RuleID, TargetIDs: ids})
	if err != nil {
		return RulePublishPlan{}, err
	}
	toolPlans, err := s.planRulePublishTools(ctx, request.RuleID, ids, false)
	if err != nil {
		return RulePublishPlan{}, err
	}
	for _, target := range targetPlans {
		preview.Blockers = append(preview.Blockers, target.Blockers...)
	}
	for _, tool := range toolPlans {
		preview.Blockers = append(preview.Blockers, tool.Blockers...)
	}
	plan := RulePublishPlan{RuleID: request.RuleID, Revision: request.Revision, TargetIDs: ids, Preview: preview}
	plan.Fingerprint = rulePublishFingerprint(plan, targetPlans, toolPlans)
	if len(preview.Blockers) > 0 {
		return plan, nil
	}
	plan.AuthorizationID, err = s.idGenerator("publish_")
	if err != nil {
		return RulePublishPlan{}, err
	}
	s.reclaimMu.Lock()
	if s.publishPlans == nil {
		s.publishPlans = map[string]preparedRulePublish{}
	}
	s.publishPlans[plan.AuthorizationID] = preparedRulePublish{Plan: plan, TargetPlans: targetPlans, ToolPlans: toolPlans}
	s.reclaimMu.Unlock()
	return plan, nil
}

func (s *Service) ApplyRulePublish(ctx context.Context, request RulePublishApplyRequest) (RuleReclaimResult, error) {
	s.reclaimMu.Lock()
	prepared, ok := s.publishPlans[request.AuthorizationID]
	if ok {
		delete(s.publishPlans, request.AuthorizationID)
	}
	s.reclaimMu.Unlock()
	if !ok || request.Fingerprint == "" || request.Fingerprint != prepared.Plan.Fingerprint {
		return RuleReclaimResult{}, newError(ErrStalePlan, "publish authorization is missing, expired, or changed", "preview again")
	}
	preview, err := s.PreviewRuleOperation(ctx, RuleOperationPreviewRequest{RuleID: prepared.Plan.RuleID, Operation: RuleOperationPublish, TargetIDs: append([]string{}, prepared.Plan.TargetIDs...), Revision: prepared.Plan.Revision})
	if err != nil {
		return RuleReclaimResult{}, err
	}
	targetPlans, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: prepared.Plan.RuleID, TargetIDs: prepared.Plan.TargetIDs})
	if err != nil {
		return RuleReclaimResult{}, err
	}
	toolPlans, err := s.planRulePublishTools(ctx, prepared.Plan.RuleID, prepared.Plan.TargetIDs, false)
	if err != nil {
		return RuleReclaimResult{}, err
	}
	fresh := RulePublishPlan{RuleID: prepared.Plan.RuleID, Revision: prepared.Plan.Revision, TargetIDs: append([]string{}, prepared.Plan.TargetIDs...), Preview: preview}
	for _, target := range targetPlans {
		fresh.Preview.Blockers = append(fresh.Preview.Blockers, target.Blockers...)
	}
	for _, tool := range toolPlans {
		fresh.Preview.Blockers = append(fresh.Preview.Blockers, tool.Blockers...)
	}
	fresh.Fingerprint = rulePublishFingerprint(fresh, targetPlans, toolPlans)
	if fresh.Fingerprint != prepared.Plan.Fingerprint || len(fresh.Preview.Blockers) > 0 {
		return RuleReclaimResult{}, newError(ErrStalePlan, "publish inputs changed after confirmation", "preview again")
	}
	result := RuleReclaimResult{RuleID: fresh.RuleID, Operation: RuleOperationPublish, Status: RuleReclaimPending, CreatedAt: s.now().UTC().Format(time.RFC3339Nano), TargetResults: []TargetApplyResult{}, ToolResults: []ToolApplyResult{}, Issues: []Issue{}, Preview: fresh.Preview}
	result.ID, err = s.idGenerator("ruleop_")
	if err != nil {
		return result, err
	}
	if err := s.state.Update(ctx, func(state *StateDocument) error {
		state.RuleOperations = append(state.RuleOperations, result)
		return nil
	}); err != nil {
		return result, err
	}
	failed := false
	for _, targetID := range fresh.TargetIDs {
		replanned, planErr := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: fresh.RuleID, TargetIDs: []string{targetID}})
		if planErr != nil || len(replanned) != 1 {
			if planErr == nil {
				planErr = fmt.Errorf("target %s publication plan was not unique", targetID)
			}
			result.Issues = append(result.Issues, transactionIssue("replan published target", planErr))
			failed = true
			break
		}
		plan := replanned[0]
		if !targetPlanHasWrites(plan) {
			continue
		}
		child := s.ApplyTargetPlans(ctx, []TargetPlan{plan})[0]
		result.TargetResults = append(result.TargetResults, child)
		if persistErr := s.updateRuleReclaimResult(context.WithoutCancel(ctx), result); persistErr != nil {
			result.Issues = append(result.Issues, transactionIssue("persist published target", persistErr))
			failed = true
			break
		}
		if child.Status != TargetApplySuccess && child.Status != TargetApplyUnchanged {
			result.Issues = append(result.Issues, child.Issues...)
			failed = true
			break
		}
	}
	if !failed {
		for _, preparedTool := range toolPlans {
			plan, planErr := s.PlanTool(ctx, ToolPlanRequest{RuleID: fresh.RuleID, TargetID: preparedTool.TargetID, Tool: preparedTool.Tool})
			if planErr != nil || len(plan.Blockers) > 0 {
				if planErr != nil {
					result.Issues = append(result.Issues, transactionIssue("replan tool publication", planErr))
				} else {
					result.Issues = append(result.Issues, plan.Blockers...)
				}
				failed = true
				break
			}
			if len(plan.Files) == 0 || toolPlanUnchanged(plan) {
				continue
			}
			child, applyErr := s.ApplyToolPlan(ctx, plan)
			if child.ID != "" {
				result.ToolResults = append(result.ToolResults, child)
				if persistErr := s.updateRuleReclaimResult(context.WithoutCancel(ctx), result); persistErr != nil {
					result.Issues = append(result.Issues, transactionIssue("persist published tool", persistErr))
					failed = true
					break
				}
			}
			if applyErr != nil || child.Status != "success" {
				if applyErr != nil {
					result.Issues = append(result.Issues, transactionIssue("publish tool configuration", applyErr))
				}
				failed = true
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
	} else {
		result.Status = RuleReclaimSuccess
	}
	if err := s.updateRuleReclaimResult(context.WithoutCancel(ctx), result); err != nil {
		result.Issues = append(result.Issues, transactionIssue("record rule publish result", err))
	}
	return result, nil
}

func (s *Service) planRulePublishTools(ctx context.Context, ruleID string, targetIDs []string, authorize bool) ([]ToolPlan, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	result := []ToolPlan{}
	for _, targetID := range targetIDs {
		for _, tool := range []string{"codex", "claude", "antigravity"} {
			request := ToolPlanRequest{RuleID: ruleID, TargetID: targetID, Tool: tool}
			if _, _, _, sourceErr := savedToolConfigurationWithMCPSource(doc.Config, request); sourceErr != nil {
				continue
			}
			var plan ToolPlan
			if authorize {
				plan, err = s.PlanTool(ctx, request)
			} else {
				plan, err = s.planTool(ctx, request, false)
			}
			if err != nil {
				return nil, err
			}
			result = append(result, plan)
		}
	}
	return result, nil
}

func toolPlanUnchanged(plan ToolPlan) bool {
	for _, file := range plan.Files {
		if file.BeforeContent != file.AfterContent {
			return false
		}
	}
	return true
}

func rulePublishFingerprint(plan RulePublishPlan, targets []TargetPlan, tools []ToolPlan) string {
	plan.AuthorizationID, plan.Fingerprint = "", ""
	targetFingerprints := make([]string, 0, len(targets))
	for _, target := range targets {
		targetFingerprints = append(targetFingerprints, target.Fingerprint)
	}
	toolFingerprints := make([]string, 0, len(tools))
	for _, tool := range tools {
		tool.ID = ""
		toolFingerprints = append(toolFingerprints, toolPlanDigest(tool))
	}
	raw, _ := json.Marshal(struct {
		Plan    RulePublishPlan `json:"plan"`
		Targets []string        `json:"targets"`
		Tools   []string        `json:"tools"`
	}{plan, targetFingerprints, toolFingerprints})
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func (s *Service) RestoreRuleOperation(ctx context.Context, id string) (RuleReclaimResult, error) {
	return s.RestoreRuleReclaim(ctx, id)
}
