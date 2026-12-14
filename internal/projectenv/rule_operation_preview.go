package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

type RuleOperation string

const (
	RuleOperationReclaim RuleOperation = "reclaim"
	RuleOperationPublish RuleOperation = "publish"
)

type RuleOperationPreviewRequest struct {
	RuleID    string        `json:"ruleId"`
	Operation RuleOperation `json:"operation"`
	TargetIDs []string      `json:"targetIds,omitempty"`
	Revision  string        `json:"revision"`
}

type RuleOperationItem struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Provider    string `json:"provider,omitempty"`
	Key         string `json:"key,omitempty"`
	Operation   string `json:"operation"`
	Source      string `json:"source,omitempty"`
	Destination string `json:"destination,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

type RuleOperationResourcePlan struct {
	ResourceKind RuleResourceKind    `json:"resourceKind"`
	Supported    bool                `json:"supported"`
	Reason       string              `json:"reason,omitempty"`
	CurrentCount int                 `json:"currentCount"`
	ChangeCount  int                 `json:"changeCount"`
	Items        []RuleOperationItem `json:"items"`
	Warnings     []Issue             `json:"warnings"`
	Blockers     []Issue             `json:"blockers"`
}

type RuleOperationTargetPlan struct {
	TargetID              string                      `json:"targetId"`
	Path                  string                      `json:"path"`
	AuthorizationRequired bool                        `json:"authorizationRequired"`
	Resources             []RuleOperationResourcePlan `json:"resources"`
	NativeFingerprints    map[string]string           `json:"nativeFingerprints"`
	Warnings              []Issue                     `json:"warnings"`
	Blockers              []Issue                     `json:"blockers"`
}

type RuleOperationPreviewPlan struct {
	Revision    string                    `json:"revision"`
	Operation   RuleOperation             `json:"operation"`
	Scope       RuleScopeView             `json:"scope"`
	Targets     []RuleOperationTargetPlan `json:"targets"`
	Warnings    []Issue                   `json:"warnings"`
	Blockers    []Issue                   `json:"blockers"`
	Fingerprint string                    `json:"fingerprint"`
	Executable  bool                      `json:"executable"`
}

func (s *Service) PreviewRuleOperation(ctx context.Context, request RuleOperationPreviewRequest) (RuleOperationPreviewPlan, error) {
	if request.Operation != RuleOperationReclaim && request.Operation != RuleOperationPublish {
		return RuleOperationPreviewPlan{}, newError(ErrInvalidEnvironment, "invalid rule operation", string(request.Operation))
	}
	if request.Revision == "" {
		return RuleOperationPreviewPlan{}, newError(ErrEnvironmentStale, "rule operation preview requires a revision", "")
	}
	doc, err := s.store.Load(ctx)
	if err != nil {
		return RuleOperationPreviewPlan{}, err
	}
	if request.Revision != doc.Revision {
		return RuleOperationPreviewPlan{}, newError(ErrEnvironmentStale, "environment configuration changed", request.Revision)
	}
	views, err := s.ListTargets(ctx)
	if err != nil {
		return RuleOperationPreviewPlan{}, err
	}
	scopes, err := ruleScopesFromDocument(doc.Config, views)
	if err != nil {
		return RuleOperationPreviewPlan{}, err
	}
	scope, err := selectRuleScope(scopes, request.RuleID)
	if err != nil {
		return RuleOperationPreviewPlan{}, err
	}
	ids, err := selectRuleScopeTargets(scope, request.TargetIDs)
	if err != nil {
		return RuleOperationPreviewPlan{}, err
	}
	plan := RuleOperationPreviewPlan{
		Revision: request.Revision, Operation: request.Operation, Scope: scope,
		Targets: []RuleOperationTargetPlan{}, Warnings: []Issue{}, Blockers: []Issue{}, Executable: false,
	}
	if request.Operation == RuleOperationReclaim {
		plan.Targets, err = s.previewRuleReclaim(ctx, scope, ids)
	} else {
		publishIDs := ids
		if request.TargetIDs == nil {
			publishIDs = nil
		}
		plan.Targets, err = s.previewRulePublish(ctx, doc.Config, scope, publishIDs, request.Revision)
	}
	if err != nil {
		return RuleOperationPreviewPlan{}, err
	}
	for _, target := range plan.Targets {
		plan.Warnings = append(plan.Warnings, target.Warnings...)
		plan.Blockers = append(plan.Blockers, target.Blockers...)
	}
	plan.Fingerprint = ruleOperationPreviewFingerprint(plan)
	return plan, nil
}

func emptyRuleResourcePlans(scope RuleScopeView, operation RuleOperation) []RuleOperationResourcePlan {
	result := make([]RuleOperationResourcePlan, 0, len(scope.Capabilities))
	for _, capability := range scope.Capabilities {
		supported := capability.Reclaim
		if operation == RuleOperationPublish {
			supported = capability.Publish
		}
		result = append(result, RuleOperationResourcePlan{
			ResourceKind: capability.ResourceKind, Supported: supported, Reason: capability.Reason,
			Items: []RuleOperationItem{}, Warnings: []Issue{}, Blockers: []Issue{},
		})
	}
	return result
}

func (s *Service) previewRuleReclaim(ctx context.Context, scope RuleScopeView, ids []string) ([]RuleOperationTargetPlan, error) {
	if len(ids) == 0 {
		return []RuleOperationTargetPlan{}, nil
	}
	inspections, err := s.InspectTargets(ctx, TargetInspectionRequest{TargetIDs: ids})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]TargetInspection, len(inspections))
	for _, inspection := range inspections {
		byID[inspection.TargetID] = inspection
	}
	result := make([]RuleOperationTargetPlan, 0, len(ids))
	for _, target := range scope.Targets {
		if !containsString(ids, target.ID) {
			continue
		}
		inspection := byID[target.ID]
		resources := emptyRuleResourcePlans(scope, RuleOperationReclaim)
		item := RuleOperationTargetPlan{TargetID: target.ID, Path: target.Path, AuthorizationRequired: scope.AuthorizationRequired, Resources: resources, NativeFingerprints: map[string]string{}, Warnings: []Issue{}, Blockers: []Issue{}}
		settings := &item.Resources[0]
		for _, snapshot := range inspection.Settings {
			item.NativeFingerprints["settings:"+snapshot.Target.Adapter] = snapshot.Fingerprint
			keys := make([]string, 0, len(snapshot.Values))
			for key := range snapshot.Values {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				settings.Items = append(settings.Items, RuleOperationItem{Provider: snapshot.Target.Adapter, Key: key, Operation: "import_and_clear", Source: snapshot.Target.ConfigPath, Destination: "resource_pool"})
			}
		}
		settings.CurrentCount, settings.ChangeCount = len(settings.Items), len(settings.Items)
		skills := &item.Resources[1]
		for _, skill := range inspection.Skills {
			skills.Items = append(skills.Items, RuleOperationItem{ID: skill.PackageID, Name: skill.Name, Provider: "skills", Operation: "import_and_clear", Source: skill.Path, Destination: "resource_pool"})
		}
		skills.CurrentCount, skills.ChangeCount = len(skills.Items), len(skills.Items)
		mcp := &item.Resources[2]
		if mcp.Supported {
			managed := ManagedTarget{ID: target.ID, Kind: target.Kind, Path: target.Path, Name: target.Name}
			for _, tool := range []string{"codex", "claude", "antigravity"} {
				paths, pathErr := s.toolPaths(Config{Targets: []ManagedTarget{managed}}, managed.ID, tool)
				if pathErr != nil {
					mcp.Blockers = append(mcp.Blockers, Issue{Code: ErrInvalidEnvironment, Message: "unable to inspect native MCP location", Detail: tool, Blocking: true})
					continue
				}
				if len(paths) == 0 {
					continue
				}
				snapshot, _, readErr := readNativeSettings(ctx, toolNativeTarget(paths[0], tool))
				if readErr != nil {
					mcp.Blockers = append(mcp.Blockers, Issue{Code: ErrInvalidEnvironment, Message: "unable to read native MCP configuration", Path: paths[0], Blocking: true})
					continue
				}
				item.NativeFingerprints["mcp:"+tool+":"+paths[0]] = snapshot.Fingerprint
				if !snapshot.Exists {
					continue
				}
				servers, decodeErr := decodeNativeMCP(snapshot.NativeContent, tool)
				if decodeErr != nil {
					mcp.Blockers = append(mcp.Blockers, Issue{Code: ErrInvalidEnvironment, Message: "invalid native MCP configuration", Path: paths[0], Blocking: true})
					continue
				}
				for _, server := range servers {
					mcp.Items = append(mcp.Items, RuleOperationItem{Name: server.Name, Provider: tool, Operation: "import_and_clear", Source: paths[0], Destination: "resource_pool"})
				}
			}
			mcp.CurrentCount, mcp.ChangeCount = len(mcp.Items), len(mcp.Items)
		}
		settings.Blockers = append(settings.Blockers, inspection.Issues...)
		for _, issue := range inspection.Issues {
			if issue.Blocking {
				item.Blockers = append(item.Blockers, issue)
			} else {
				item.Warnings = append(item.Warnings, issue)
			}
		}
		result = append(result, item)
	}
	return result, nil
}

func (s *Service) previewRulePublish(ctx context.Context, cfg Config, scope RuleScopeView, ids []string, revision string) ([]RuleOperationTargetPlan, error) {
	targetPlans, err := s.PlanRuleTargets(ctx, RulePlanRequest{RuleID: scope.ID, TargetIDs: ids})
	if err != nil {
		return nil, err
	}
	result := make([]RuleOperationTargetPlan, 0, len(targetPlans))
	for _, native := range targetPlans {
		if native.Revision != revision {
			return nil, newError(ErrEnvironmentStale, "rule preview discovered new targets; refresh and preview again", native.Revision)
		}
		item := RuleOperationTargetPlan{TargetID: native.Target.ID, Path: native.Target.Path, AuthorizationRequired: native.AuthorizationRequired, Resources: emptyRuleResourcePlans(scope, RuleOperationPublish), NativeFingerprints: map[string]string{}, Warnings: append([]Issue{}, native.Warnings...), Blockers: append([]Issue{}, native.Blockers...)}
		settings := &item.Resources[0]
		for _, provider := range native.SettingPlans {
			item.NativeFingerprints["settings:"+provider.Adapter] = provider.Snapshot.Fingerprint
			settings.CurrentCount += len(provider.Snapshot.Values)
			for _, change := range provider.Changes {
				settings.Items = append(settings.Items, RuleOperationItem{Provider: provider.Adapter, Key: change.Key, Operation: string(change.Operation), Source: change.Source.ID, Destination: provider.Target.ConfigPath})
				if change.Operation != OperationUnchanged && change.Operation != OperationUnmanaged {
					settings.ChangeCount++
				}
			}
			settings.Warnings = append(settings.Warnings, provider.Warnings...)
			settings.Blockers = append(settings.Blockers, provider.Blockers...)
		}
		skills := &item.Resources[1]
		item.NativeFingerprints["skills"] = native.Skills.Fingerprint
		for _, change := range native.Skills.Changes {
			skills.Items = append(skills.Items, RuleOperationItem{ID: change.ResourceID, Name: change.Name, Provider: "skills", Operation: string(change.Operation), Source: change.LinkTarget, Destination: change.Path})
			if change.Operation != SkillUnchanged {
				skills.ChangeCount++
			}
		}
		skills.CurrentCount = len(native.Skills.Changes)
		skills.Warnings = append(skills.Warnings, native.Skills.Warnings...)
		skills.Blockers = append(skills.Blockers, native.Skills.Blockers...)
		mcp := &item.Resources[2]
		if mcp.Supported {
			for _, tool := range []string{"codex", "claude", "antigravity"} {
				if _, _, _, sourceErr := savedToolConfigurationWithMCPSource(cfg, ToolPlanRequest{RuleID: scope.ID, TargetID: native.Target.ID, Tool: tool}); sourceErr != nil {
					continue
				}
				toolPlan, planErr := s.planTool(ctx, ToolPlanRequest{RuleID: scope.ID, TargetID: native.Target.ID, Tool: tool}, false)
				if planErr != nil {
					return nil, planErr
				}
				for _, file := range toolPlan.Files {
					operation := "unchanged"
					if file.BeforeContent != file.AfterContent {
						operation = "publish"
						mcp.ChangeCount++
					}
					mcp.Items = append(mcp.Items, RuleOperationItem{Provider: tool, Operation: operation, Destination: file.Path})
					item.NativeFingerprints["mcp:"+tool+":"+file.Path] = file.BeforeFingerprint
				}
				mcp.Blockers = append(mcp.Blockers, toolPlan.Blockers...)
			}
			mcp.CurrentCount = len(mcp.Items)
		}
		result = append(result, item)
	}
	return result, nil
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func ruleOperationPreviewFingerprint(plan RuleOperationPreviewPlan) string {
	plan.Fingerprint = ""
	raw, err := json.Marshal(plan)
	if err != nil {
		panic(fmt.Sprintf("marshal rule operation preview: %v", err))
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
