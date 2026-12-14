package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

type RuleScopeInspectRequest struct {
	RuleID    string   `json:"ruleId"`
	TargetIDs []string `json:"targetIds,omitempty"`
	Revision  string   `json:"revision,omitempty"`
}

type RuleScopeInspectResult struct {
	Revision    string             `json:"revision"`
	Scope       RuleScopeView      `json:"scope"`
	Targets     []TargetInspection `json:"targets"`
	Fingerprint string             `json:"fingerprint"`
}

func (s *Service) InspectRuleScope(ctx context.Context, request RuleScopeInspectRequest) (RuleScopeInspectResult, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return RuleScopeInspectResult{}, err
	}
	if request.Revision != "" && request.Revision != doc.Revision {
		return RuleScopeInspectResult{}, newError(ErrEnvironmentStale, "environment configuration changed", request.Revision)
	}
	views, err := s.ListTargets(ctx)
	if err != nil {
		return RuleScopeInspectResult{}, err
	}
	scopes, err := ruleScopesFromDocument(doc.Config, views)
	if err != nil {
		return RuleScopeInspectResult{}, err
	}
	scope, err := selectRuleScope(scopes, request.RuleID)
	if err != nil {
		return RuleScopeInspectResult{}, err
	}
	ids, err := selectRuleScopeTargets(scope, request.TargetIDs)
	if err != nil {
		return RuleScopeInspectResult{}, err
	}
	inspections := []TargetInspection{}
	if len(ids) > 0 {
		inspections, err = s.InspectTargets(ctx, TargetInspectionRequest{TargetIDs: ids})
		if err != nil {
			return RuleScopeInspectResult{}, err
		}
	}
	result := RuleScopeInspectResult{Revision: doc.Revision, Scope: scope, Targets: inspections}
	result.Fingerprint = ruleScopeInspectFingerprint(result)
	return result, nil
}

func selectRuleScope(scopes []RuleScopeView, id string) (RuleScopeView, error) {
	for _, scope := range scopes {
		if scope.ID == id {
			return scope, nil
		}
	}
	return RuleScopeView{}, newError(ErrRuleNotFound, "rule scope not found", id)
}

// A nil selection means every registered target in the scope. An explicit
// empty selection means no targets.
func selectRuleScopeTargets(scope RuleScopeView, selected []string) ([]string, error) {
	allowed := make(map[string]bool, len(scope.Targets))
	all := make([]string, 0, len(scope.Targets))
	for _, target := range scope.Targets {
		allowed[target.ID] = true
		all = append(all, target.ID)
	}
	if selected == nil {
		return all, nil
	}
	seen := make(map[string]bool, len(selected))
	result := make([]string, 0, len(selected))
	for _, id := range selected {
		if seen[id] {
			return nil, newError(ErrInvalidEnvironment, "duplicate rule scope target", id)
		}
		if !allowed[id] {
			return nil, newError(ErrTargetNotFound, "target does not belong to rule scope", id)
		}
		seen[id] = true
		result = append(result, id)
	}
	return result, nil
}

func ruleScopeInspectFingerprint(result RuleScopeInspectResult) string {
	result.Fingerprint = ""
	raw, _ := json.Marshal(result)
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
