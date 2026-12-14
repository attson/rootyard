package projectenv

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestListRuleScopesNormalizesBuiltinsAndDirectoryRulesWithoutWrites(t *testing.T) {
	s, root := ruleApplicationFixture(t)
	ctx := context.Background()
	if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
		t.Fatal(err)
	}
	before, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}

	scopes, err := s.ListRuleScopes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(scopes) != 3 {
		t.Fatalf("scopes = %+v", scopes)
	}
	if scopes[0].ID != UserTargetID || scopes[0].Kind != RuleScopeUser || !scopes[0].Protected || scopes[0].AuthorizationRequired || len(scopes[0].Targets) != 1 || scopes[0].Targets[0].ID != UserTargetID {
		t.Fatalf("user scope = %+v", scopes[0])
	}
	if scopes[1].ID != SystemTargetID || scopes[1].Kind != RuleScopeSystem || !scopes[1].Protected || !scopes[1].AuthorizationRequired || len(scopes[1].Targets) != 1 || scopes[1].Targets[0].ID != SystemTargetID {
		t.Fatalf("system scope = %+v", scopes[1])
	}
	if scopes[2].ID != "company" || scopes[2].Kind != RuleScopeDirectory || scopes[2].Protected || scopes[2].Name != "Company" || len(scopes[2].Targets) != 2 {
		t.Fatalf("directory scope = %+v", scopes[2])
	}
	for _, scope := range scopes {
		if got := []RuleResourceKind{scope.Capabilities[0].ResourceKind, scope.Capabilities[1].ResourceKind, scope.Capabilities[2].ResourceKind}; !reflect.DeepEqual(got, []RuleResourceKind{RuleResourceSettings, RuleResourceSkills, RuleResourceMCP}) {
			t.Fatalf("scope %s capability shape = %+v", scope.ID, scope.Capabilities)
		}
	}
	if capabilityFor(t, scopes[0], RuleResourceMCP).Publish != true {
		t.Fatalf("user MCP capability = %+v", capabilityFor(t, scopes[0], RuleResourceMCP))
	}
	if capability := capabilityFor(t, scopes[1], RuleResourceMCP); capability.Publish || capability.Reclaim || capability.Reason == "" {
		t.Fatalf("system MCP capability = %+v", capability)
	}
	if capabilityFor(t, scopes[2], RuleResourceMCP).Publish != true {
		t.Fatalf("directory MCP capability = %+v", capabilityFor(t, scopes[2], RuleResourceMCP))
	}
	paths := []string{scopes[2].Targets[0].Path, scopes[2].Targets[1].Path}
	if want := []string{filepath.Join(root, "one"), filepath.Join(root, "two")}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("directory target order = %v", paths)
	}
	after, err := s.GetDocument(ctx)
	if err != nil || after.Revision != before.Revision {
		t.Fatalf("listing changed document: before=%s after=%s err=%v", before.Revision, after.Revision, err)
	}
}

func capabilityFor(t *testing.T, scope RuleScopeView, kind RuleResourceKind) RuleScopeCapability {
	t.Helper()
	for _, capability := range scope.Capabilities {
		if capability.ResourceKind == kind {
			return capability
		}
	}
	t.Fatalf("scope %s has no %s capability", scope.ID, kind)
	return RuleScopeCapability{}
}

func TestInspectRuleScopeRestrictsTargetsAndDoesNotDiscoverOrWrite(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	ctx := context.Background()
	before, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}

	result, err := s.InspectRuleScope(ctx, RuleScopeInspectRequest{RuleID: "company", Revision: before.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if result.Scope.ID != "company" || len(result.Targets) != 0 || result.Revision != before.Revision || result.Fingerprint == "" {
		t.Fatalf("inspection = %+v", result)
	}
	after, err := s.GetDocument(ctx)
	if err != nil || after.Revision != before.Revision {
		t.Fatalf("inspection changed document: before=%s after=%s err=%v", before.Revision, after.Revision, err)
	}

	user, err := s.InspectRuleScope(ctx, RuleScopeInspectRequest{RuleID: UserTargetID, TargetIDs: []string{UserTargetID}, Revision: before.Revision})
	if err != nil || len(user.Targets) != 1 || user.Targets[0].TargetID != UserTargetID {
		t.Fatalf("user inspection = %+v, %v", user, err)
	}
	for _, request := range []RuleScopeInspectRequest{
		{RuleID: "company", TargetIDs: []string{UserTargetID}, Revision: before.Revision},
		{RuleID: UserTargetID, TargetIDs: []string{UserTargetID, UserTargetID}, Revision: before.Revision},
		{RuleID: UserTargetID, Revision: "stale"},
	} {
		if _, err := s.InspectRuleScope(ctx, request); err == nil {
			t.Fatalf("invalid inspection accepted: %+v", request)
		}
	}
}

func TestPreviewRuleOperationUsesCommonReadOnlyShapeAndStableFingerprint(t *testing.T) {
	s, _ := ruleApplicationFixture(t)
	ctx := context.Background()
	if _, err := s.Scan(ctx, ScanRequest{RuleIDs: []string{"company"}}, nil); err != nil {
		t.Fatal(err)
	}
	doc, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(s.store.targetPaths.UserCodex), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.store.targetPaths.UserCodex, []byte("[mcp_servers.private]\ncommand = 'secret-command'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	scopes, err := s.ListRuleScopes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	directory, err := selectRuleScope(scopes, "company")
	if err != nil || len(directory.Targets) != 2 {
		t.Fatalf("directory scope = %+v, %v", directory, err)
	}
	request := RuleOperationPreviewRequest{
		RuleID: "company", Operation: RuleOperationPublish,
		TargetIDs: []string{directory.Targets[0].ID}, Revision: doc.Revision,
	}
	first, err := s.PreviewRuleOperation(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.PreviewRuleOperation(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if first.Operation != RuleOperationPublish || first.Executable || first.Fingerprint == "" || first.Fingerprint != second.Fingerprint || len(first.Targets) != 1 {
		t.Fatalf("publish preview = %+v", first)
	}
	resources := first.Targets[0].Resources
	if got := []RuleResourceKind{resources[0].ResourceKind, resources[1].ResourceKind, resources[2].ResourceKind}; !reflect.DeepEqual(got, []RuleResourceKind{RuleResourceSettings, RuleResourceSkills, RuleResourceMCP}) {
		t.Fatalf("resource plan shape = %+v", resources)
	}

	reclaim, err := s.PreviewRuleOperation(ctx, RuleOperationPreviewRequest{RuleID: UserTargetID, Operation: RuleOperationReclaim, Revision: doc.Revision})
	if err != nil || reclaim.Operation != RuleOperationReclaim || reclaim.Executable || len(reclaim.Targets) != 1 || len(reclaim.Targets[0].Resources) != 3 {
		t.Fatalf("reclaim preview = %+v, %v", reclaim, err)
	}
	if reclaim.Targets[0].Resources[2].CurrentCount != 1 || reclaim.Targets[0].Resources[2].Items[0].Name != "private" {
		t.Fatalf("MCP reclaim inventory = %+v", reclaim.Targets[0].Resources[2])
	}
	raw, err := json.Marshal(reclaim)
	if err != nil || string(raw) == "" || strings.Contains(string(raw), "secret-command") {
		t.Fatalf("public preview leaked native secret: %s, %v", raw, err)
	}
	if len(s.toolPlans) != 0 {
		t.Fatalf("read-only preview registered tool authorization: %+v", s.toolPlans)
	}
	after, err := s.GetDocument(ctx)
	if err != nil || after.Revision != doc.Revision {
		t.Fatalf("preview changed document: before=%s after=%s err=%v", doc.Revision, after.Revision, err)
	}

	for _, invalid := range []RuleOperationPreviewRequest{
		{RuleID: "company", Operation: RuleOperation("unknown"), Revision: doc.Revision},
		{RuleID: "company", Operation: RuleOperationPublish, Revision: ""},
		{RuleID: "company", Operation: RuleOperationPublish, Revision: "stale"},
		{RuleID: "company", Operation: RuleOperationPublish, TargetIDs: []string{UserTargetID}, Revision: doc.Revision},
	} {
		if _, err := s.PreviewRuleOperation(ctx, invalid); err == nil {
			t.Fatalf("invalid preview accepted: %+v", invalid)
		}
	}
}
