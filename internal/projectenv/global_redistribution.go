package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

type GlobalRedistributionPrepareRequest struct {
	Revision string `json:"revision"`
}

type GlobalRedistributionApplyRequest struct {
	AuthorizationID string `json:"authorizationId"`
	Fingerprint     string `json:"fingerprint"`
}

type GlobalRedistributionPlan struct {
	AuthorizationID string   `json:"authorizationId,omitempty"`
	Revision        string   `json:"revision"`
	RuleCount       int      `json:"ruleCount"`
	TargetIDs       []string `json:"targetIds"`
	ReclaimChanges  int      `json:"reclaimChanges"`
	PublishChanges  int      `json:"publishChanges"`
	Blockers        []Issue  `json:"blockers"`
	Fingerprint     string   `json:"fingerprint"`
}

type GlobalRedistributionPhase string

const (
	GlobalRedistributionImporting     GlobalRedistributionPhase = "importing"
	GlobalRedistributionReclaiming    GlobalRedistributionPhase = "reclaiming"
	GlobalRedistributionEmptyVerified GlobalRedistributionPhase = "empty_verified"
	GlobalRedistributionPublishing    GlobalRedistributionPhase = "publishing"
	GlobalRedistributionVerified      GlobalRedistributionPhase = "verified"
	GlobalRedistributionRecovering    GlobalRedistributionPhase = "recovering"
)

type GlobalRedistributionStatus string

const (
	GlobalRedistributionPending          GlobalRedistributionStatus = "pending"
	GlobalRedistributionSuccess          GlobalRedistributionStatus = "success"
	GlobalRedistributionFailed           GlobalRedistributionStatus = "failed"
	GlobalRedistributionRecoveryRequired GlobalRedistributionStatus = "recovery_required"
	GlobalRedistributionRestored         GlobalRedistributionStatus = "restored"
)

type GlobalRedistributionResult struct {
	ID                   string                     `json:"id"`
	Status               GlobalRedistributionStatus `json:"status"`
	Phase                GlobalRedistributionPhase  `json:"phase"`
	CreatedAt            string                     `json:"createdAt"`
	TargetIDs            []string                   `json:"targetIds"`
	Imported             RuleReclaimImported        `json:"imported"`
	ReclaimTargetResults []TargetApplyResult        `json:"reclaimTargetResults"`
	ReclaimToolResults   []ToolApplyResult          `json:"reclaimToolResults"`
	PublishTargetResults []TargetApplyResult        `json:"publishTargetResults"`
	PublishToolResults   []ToolApplyResult          `json:"publishToolResults"`
	Issues               []Issue                    `json:"issues"`
}

type preparedGlobalRedistribution struct {
	Plan GlobalRedistributionPlan
}

type globalRedistributionInputs struct {
	plan           GlobalRedistributionPlan
	reclaimTargets []TargetPlan
	reclaimTools   []ToolPlan
	publishTargets []TargetPlan
	publishTools   []ToolPlan
}

func (s *Service) PrepareGlobalRedistribution(ctx context.Context, request GlobalRedistributionPrepareRequest) (GlobalRedistributionPlan, error) {
	inputs, err := s.planGlobalRedistribution(ctx, request.Revision, true)
	if err != nil {
		return GlobalRedistributionPlan{}, err
	}
	plan := inputs.plan
	if len(plan.Blockers) > 0 {
		return plan, nil
	}
	plan.AuthorizationID, err = s.idGenerator("redistribute_")
	if err != nil {
		return GlobalRedistributionPlan{}, err
	}
	s.reclaimMu.Lock()
	if s.globalPlans == nil {
		s.globalPlans = map[string]preparedGlobalRedistribution{}
	}
	s.globalPlans[plan.AuthorizationID] = preparedGlobalRedistribution{Plan: plan}
	s.reclaimMu.Unlock()
	return plan, nil
}

func (s *Service) planGlobalRedistribution(ctx context.Context, revision string, discover bool) (globalRedistributionInputs, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return globalRedistributionInputs{}, err
	}
	if revision == "" || doc.Revision != revision {
		return globalRedistributionInputs{}, newError(ErrEnvironmentStale, "environment changed before global redistribution preview", "refresh and preview again")
	}
	if discover {
		ruleIDs := make([]string, 0, len(doc.Config.Rules))
		for _, rule := range doc.Config.Rules {
			ruleIDs = append(ruleIDs, rule.ID)
		}
		for _, ruleID := range ruleIDs {
			if _, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: ruleID}); err != nil {
				return globalRedistributionInputs{}, err
			}
		}
		doc, err = s.store.Load(ctx)
		if err != nil {
			return globalRedistributionInputs{}, err
		}
		if doc.Revision != revision {
			return globalRedistributionInputs{}, newError(ErrEnvironmentStale, "global target discovery changed the environment", "refresh and preview again")
		}
	}
	targetIDs := make([]string, 0, len(doc.Config.Targets))
	for _, target := range doc.Config.Targets {
		targetIDs = append(targetIDs, target.ID)
	}
	targetIDs = dedupeStrings(targetIDs)
	reclaimTargets, err := s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: targetIDs})
	if err != nil {
		return globalRedistributionInputs{}, err
	}
	reclaimTools, err := s.planRuleReclaimTools(ctx, targetIDs)
	if err != nil {
		return globalRedistributionInputs{}, err
	}
	imports, err := s.collectReclaimImports(ctx, reclaimTargets)
	if err != nil {
		return globalRedistributionInputs{}, err
	}
	publishTargets, err := s.PlanTargets(ctx, TargetPlanRequest{TargetIDs: targetIDs})
	if err != nil {
		return globalRedistributionInputs{}, err
	}
	publishTools, err := s.planGlobalPublishTools(ctx, targetIDs, false)
	if err != nil {
		return globalRedistributionInputs{}, err
	}
	plan := GlobalRedistributionPlan{
		Revision: doc.Revision, RuleCount: len(doc.Config.Rules) + 3, TargetIDs: targetIDs,
		Blockers: []Issue{},
	}
	plan.Blockers = append(plan.Blockers, imports.blockers...)
	for _, target := range reclaimTargets {
		plan.Blockers = append(plan.Blockers, target.Blockers...)
		if targetPlanHasWrites(target) {
			plan.ReclaimChanges++
		}
	}
	for _, tool := range reclaimTools {
		plan.Blockers = append(plan.Blockers, tool.Blockers...)
		if toolPlanHasWrites(tool) {
			plan.ReclaimChanges++
		}
	}
	for _, target := range publishTargets {
		plan.Blockers = append(plan.Blockers, target.Blockers...)
		if targetPlanHasWrites(target) {
			plan.PublishChanges++
		}
	}
	for _, tool := range publishTools {
		plan.Blockers = append(plan.Blockers, tool.Blockers...)
		if toolPlanHasWrites(tool) {
			plan.PublishChanges++
		}
	}
	inputs := globalRedistributionInputs{plan: plan, reclaimTargets: reclaimTargets, reclaimTools: reclaimTools, publishTargets: publishTargets, publishTools: publishTools}
	inputs.plan.Fingerprint = globalRedistributionFingerprint(inputs)
	return inputs, nil
}

func (s *Service) ApplyGlobalRedistribution(ctx context.Context, request GlobalRedistributionApplyRequest) (GlobalRedistributionResult, error) {
	s.reclaimMu.Lock()
	prepared, ok := s.globalPlans[request.AuthorizationID]
	if ok {
		delete(s.globalPlans, request.AuthorizationID)
	}
	s.reclaimMu.Unlock()
	if !ok || request.Fingerprint == "" || request.Fingerprint != prepared.Plan.Fingerprint {
		return GlobalRedistributionResult{}, newError(ErrStalePlan, "global redistribution authorization is missing, expired, or changed", "preview again")
	}
	inputs, err := s.planGlobalRedistribution(ctx, prepared.Plan.Revision, false)
	if err != nil {
		return GlobalRedistributionResult{}, err
	}
	if inputs.plan.Fingerprint != prepared.Plan.Fingerprint || len(inputs.plan.Blockers) > 0 {
		return GlobalRedistributionResult{}, newError(ErrStalePlan, "global redistribution inputs changed after confirmation", "preview again")
	}

	result := GlobalRedistributionResult{
		Status: GlobalRedistributionPending, Phase: GlobalRedistributionImporting,
		CreatedAt: s.now().UTC().Format(time.RFC3339Nano), TargetIDs: append([]string{}, inputs.plan.TargetIDs...),
		ReclaimTargetResults: []TargetApplyResult{}, ReclaimToolResults: []ToolApplyResult{},
		PublishTargetResults: []TargetApplyResult{}, PublishToolResults: []ToolApplyResult{}, Issues: []Issue{},
	}
	result.ID, err = s.idGenerator("redistribution_")
	if err != nil {
		return result, err
	}
	if err := s.state.Update(ctx, func(state *StateDocument) error {
		state.GlobalRedistributions = append(state.GlobalRedistributions, result)
		return nil
	}); err != nil {
		return result, err
	}

	imports, err := s.collectReclaimImports(ctx, inputs.reclaimTargets)
	if err == nil && len(imports.blockers) > 0 {
		err = fmt.Errorf("reclaim import became blocked: %s", imports.blockers[0].Message)
	}
	if err == nil {
		_, err = s.importReclaimResources(ctx, inputs.plan.Revision, imports, &result.Imported)
	}
	if err != nil {
		result.Issues = append(result.Issues, transactionIssue("import native resources", err))
		result.Status = GlobalRedistributionFailed
		_ = s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result)
		return result, nil
	}
	result.Phase = GlobalRedistributionReclaiming
	if err := s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result); err != nil {
		return result, err
	}

	for _, targetID := range result.TargetIDs {
		reclaimTargets, planErr := s.PlanReclaimTargets(ctx, TargetPlanRequest{TargetIDs: []string{targetID}})
		if planErr != nil || len(reclaimTargets) != 1 {
			if planErr == nil {
				planErr = fmt.Errorf("target %s reclaim plan was not unique", targetID)
			}
			return s.failGlobalRedistribution(ctx, result, "replan native reclaim", planErr)
		}
		plan := reclaimTargets[0]
		if !targetPlanHasWrites(plan) {
			continue
		}
		child := s.ApplyTargetPlans(ctx, []TargetPlan{plan})[0]
		result.ReclaimTargetResults = append(result.ReclaimTargetResults, child)
		if persistErr := s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result); persistErr != nil {
			return s.failGlobalRedistribution(ctx, result, "persist reclaimed target", persistErr)
		}
		if child.Status != TargetApplySuccess && child.Status != TargetApplyUnchanged {
			result.Issues = append(result.Issues, child.Issues...)
			return s.failGlobalRedistribution(ctx, result, "reclaim native target", fmt.Errorf("target %s returned %s", child.TargetID, child.Status))
		}
	}
	for _, targetID := range result.TargetIDs {
		supportsTools, supportErr := s.targetSupportsTools(ctx, targetID)
		if supportErr != nil {
			return s.failGlobalRedistribution(ctx, result, "load reclaim target tool support", supportErr)
		}
		if !supportsTools {
			continue
		}
		for _, tool := range []string{"codex", "claude", "antigravity"} {
			plan, planErr := s.PlanToolReclaim(ctx, targetID, tool)
			if planErr != nil || len(plan.Blockers) > 0 {
				if planErr == nil {
					planErr = fmt.Errorf("%s", plan.Blockers[0].Message)
				}
				return s.failGlobalRedistribution(ctx, result, "plan tool reclaim", planErr)
			}
			if !toolPlanHasWrites(plan) {
				continue
			}
			child, applyErr := s.ApplyToolPlan(ctx, plan)
			if child.ID != "" {
				result.ReclaimToolResults = append(result.ReclaimToolResults, child)
				if persistErr := s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result); persistErr != nil {
					return s.failGlobalRedistribution(ctx, result, "persist reclaimed tool", persistErr)
				}
			}
			if applyErr != nil || child.Status != "success" {
				if applyErr == nil {
					applyErr = fmt.Errorf("tool %s returned %s", tool, child.Status)
				}
				return s.failGlobalRedistribution(ctx, result, "reclaim tool configuration", applyErr)
			}
		}
	}
	if err := s.verifyReclaimEmpty(ctx, result.TargetIDs); err != nil {
		return s.failGlobalRedistribution(ctx, result, "verify global empty-state barrier", err)
	}
	result.Phase = GlobalRedistributionEmptyVerified
	if err := s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result); err != nil {
		return s.failGlobalRedistribution(ctx, result, "persist global empty-state barrier", err)
	}

	result.Phase = GlobalRedistributionPublishing
	if err := s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result); err != nil {
		return s.failGlobalRedistribution(ctx, result, "persist global publishing phase", err)
	}
	for _, targetID := range result.TargetIDs {
		publishTargets, planErr := s.PlanTargets(ctx, TargetPlanRequest{TargetIDs: []string{targetID}})
		if planErr != nil || len(publishTargets) != 1 {
			if planErr == nil {
				planErr = fmt.Errorf("target %s publication plan was not unique", targetID)
			}
			return s.failGlobalRedistribution(ctx, result, "plan global publication", planErr)
		}
		plan := publishTargets[0]
		if !targetPlanHasWrites(plan) {
			continue
		}
		child := s.ApplyTargetPlans(ctx, []TargetPlan{plan})[0]
		result.PublishTargetResults = append(result.PublishTargetResults, child)
		if persistErr := s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result); persistErr != nil {
			return s.failGlobalRedistribution(ctx, result, "persist published target", persistErr)
		}
		if child.Status != TargetApplySuccess && child.Status != TargetApplyUnchanged {
			result.Issues = append(result.Issues, child.Issues...)
			return s.failGlobalRedistribution(ctx, result, "publish native target", fmt.Errorf("target %s returned %s", child.TargetID, child.Status))
		}
	}
	for _, targetID := range result.TargetIDs {
		supportsTools, supportErr := s.targetSupportsTools(ctx, targetID)
		if supportErr != nil {
			return s.failGlobalRedistribution(ctx, result, "load publish target tool support", supportErr)
		}
		if !supportsTools {
			continue
		}
		for _, tool := range []string{"codex", "claude", "antigravity"} {
			plan, found, planErr := s.planEffectiveTargetTool(ctx, targetID, tool, true)
			if planErr != nil {
				return s.failGlobalRedistribution(ctx, result, "plan effective tool publication", planErr)
			}
			if !found || !toolPlanHasWrites(plan) {
				continue
			}
			if len(plan.Blockers) > 0 {
				return s.failGlobalRedistribution(ctx, result, "plan effective tool publication", fmt.Errorf("%s", plan.Blockers[0].Message))
			}
			child, applyErr := s.ApplyToolPlan(ctx, plan)
			if child.ID != "" {
				result.PublishToolResults = append(result.PublishToolResults, child)
				if persistErr := s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result); persistErr != nil {
					return s.failGlobalRedistribution(ctx, result, "persist published tool", persistErr)
				}
			}
			if applyErr != nil || child.Status != "success" {
				if applyErr == nil {
					applyErr = fmt.Errorf("tool %s returned %s", tool, child.Status)
				}
				return s.failGlobalRedistribution(ctx, result, "publish effective tool configuration", applyErr)
			}
		}
	}
	if err := s.verifyGlobalPublication(ctx, result.TargetIDs); err != nil {
		return s.failGlobalRedistribution(ctx, result, "verify global publication", err)
	}
	result.Phase = GlobalRedistributionVerified
	result.Status = GlobalRedistributionSuccess
	if err := s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result); err != nil {
		result.Issues = append(result.Issues, transactionIssue("record global redistribution result", err))
	}
	return result, nil
}

func (s *Service) GlobalRedistributionHistory(ctx context.Context) ([]GlobalRedistributionResult, error) {
	state, err := s.state.Load(ctx)
	if err != nil {
		return nil, err
	}
	return state.GlobalRedistributions, nil
}

func (s *Service) RecoverGlobalRedistribution(ctx context.Context, id string) (GlobalRedistributionResult, error) {
	state, err := s.state.Load(ctx)
	if err != nil {
		return GlobalRedistributionResult{}, err
	}
	var result GlobalRedistributionResult
	for _, entry := range state.GlobalRedistributions {
		if entry.ID == id {
			result = entry
			break
		}
	}
	if result.ID == "" {
		return result, newError(ErrInvalidEnvironment, "global redistribution history not found", id)
	}
	if result.Status != GlobalRedistributionPending && result.Status != GlobalRedistributionSuccess && result.Status != GlobalRedistributionRecoveryRequired {
		return result, newError(ErrInvalidEnvironment, "global redistribution is not recoverable", string(result.Status))
	}
	result.Phase = GlobalRedistributionRecovering
	before := len(result.Issues)
	s.restoreGlobalRedistributionChildren(ctx, &result)
	if len(result.Issues) == before {
		result.Status = GlobalRedistributionRestored
	} else {
		result.Status = GlobalRedistributionRecoveryRequired
	}
	return result, s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result)
}

func (s *Service) failGlobalRedistribution(ctx context.Context, result GlobalRedistributionResult, action string, err error) (GlobalRedistributionResult, error) {
	if err != nil {
		result.Issues = append(result.Issues, transactionIssue(action, err))
	}
	result.Phase = GlobalRedistributionRecovering
	before := len(result.Issues)
	_ = s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result)
	s.restoreGlobalRedistributionChildren(context.WithoutCancel(ctx), &result)
	result.Status = GlobalRedistributionFailed
	if len(result.Issues) != before {
		result.Status = GlobalRedistributionRecoveryRequired
	}
	if updateErr := s.updateGlobalRedistributionResult(context.WithoutCancel(ctx), result); updateErr != nil {
		result.Issues = append(result.Issues, transactionIssue("record failed global redistribution", updateErr))
	}
	return result, nil
}

func (s *Service) restoreGlobalRedistributionChildren(ctx context.Context, result *GlobalRedistributionResult) {
	restoreTools := func(children []ToolApplyResult) {
		for index := len(children) - 1; index >= 0; index-- {
			if children[index].ID == "" {
				continue
			}
			if entry, err := s.readToolHistory(children[index].ID); err == nil && entry.RolledBack {
				continue
			}
			restored, err := s.RollbackTool(ctx, children[index].ID)
			if err != nil || restored.Status != "success" {
				if err == nil {
					err = fmt.Errorf("tool restore returned %s", restored.Status)
				}
				result.Issues = append(result.Issues, transactionIssue("restore global tool child", err))
			}
		}
	}
	restoreTargets := func(children []TargetApplyResult) {
		state, err := s.state.Load(ctx)
		if err != nil {
			result.Issues = append(result.Issues, transactionIssue("load global target recovery history", err))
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
		for index := len(children) - 1; index >= 0; index-- {
			child := children[index]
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
	restoreTools(result.PublishToolResults)
	restoreTargets(result.PublishTargetResults)
	restoreTools(result.ReclaimToolResults)
	restoreTargets(result.ReclaimTargetResults)
}

func (s *Service) updateGlobalRedistributionResult(ctx context.Context, result GlobalRedistributionResult) error {
	return s.state.Update(ctx, func(state *StateDocument) error {
		for index := range state.GlobalRedistributions {
			if state.GlobalRedistributions[index].ID == result.ID {
				state.GlobalRedistributions[index] = result
				return nil
			}
		}
		return newError(ErrInvalidEnvironment, "global redistribution history not found", result.ID)
	})
}

func (s *Service) verifyGlobalPublication(ctx context.Context, targetIDs []string) error {
	plans, err := s.PlanTargets(ctx, TargetPlanRequest{TargetIDs: targetIDs})
	if err != nil {
		return err
	}
	for _, plan := range plans {
		if len(plan.Blockers) > 0 || targetPlanHasWrites(plan) {
			return fmt.Errorf("target %s still differs from effective rules", plan.Target.ID)
		}
	}
	tools, err := s.planGlobalPublishTools(ctx, targetIDs, false)
	if err != nil {
		return err
	}
	for _, plan := range tools {
		if len(plan.Blockers) > 0 {
			return fmt.Errorf("target %s tool %s verification blocked: %s", plan.TargetID, plan.Tool, plan.Blockers[0].Message)
		}
		if toolPlanHasWrites(plan) {
			return fmt.Errorf("target %s tool %s still differs from effective rules", plan.TargetID, plan.Tool)
		}
	}
	return nil
}

func toolPlanHasWrites(plan ToolPlan) bool {
	for _, file := range plan.Files {
		if file.BeforeContent != file.AfterContent {
			return true
		}
	}
	return false
}

func globalRedistributionFingerprint(inputs globalRedistributionInputs) string {
	plan := inputs.plan
	plan.AuthorizationID, plan.Fingerprint = "", ""
	targets := func(plans []TargetPlan) []string {
		result := make([]string, 0, len(plans))
		for _, plan := range plans {
			result = append(result, plan.Fingerprint)
		}
		return result
	}
	tools := func(plans []ToolPlan) []string {
		result := make([]string, 0, len(plans))
		for _, plan := range plans {
			plan.ID = ""
			result = append(result, toolPlanDigest(plan))
		}
		return result
	}
	raw, _ := json.Marshal(struct {
		Plan          GlobalRedistributionPlan `json:"plan"`
		ReclaimTarget []string                 `json:"reclaimTarget"`
		ReclaimTool   []string                 `json:"reclaimTool"`
		PublishTarget []string                 `json:"publishTarget"`
		PublishTool   []string                 `json:"publishTool"`
	}{plan, targets(inputs.reclaimTargets), tools(inputs.reclaimTools), targets(inputs.publishTargets), tools(inputs.publishTools)})
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
