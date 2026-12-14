package projectenv

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestToolReclaimClearsMCPOnlyAndRollbackRestoresNativeFile(t *testing.T) {
	s, doc := targetTestService(t)
	path := s.store.targetPaths.UserCodex
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := "model = 'keep'\n[mcp_servers.sample]\ncommand = 'remove'\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlanToolReclaim(context.Background(), UserTargetID, "codex")
	if err != nil || plan.Purpose != RuleOperationReclaim || len(plan.Files) != 1 || len(plan.Blockers) != 0 || plan.Revision != doc.Revision {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	result, err := s.ApplyToolPlan(context.Background(), plan)
	if err != nil || result.Status != "success" {
		t.Fatalf("result = %+v, %v", result, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(after), "mcp_servers") || !strings.Contains(string(after), "model = 'keep'") {
		t.Fatalf("after = %q, %v", after, err)
	}
	restored, err := s.RollbackTool(context.Background(), result.ID)
	if err != nil || restored.Status != "success" {
		t.Fatalf("rollback = %+v, %v", restored, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != original {
		t.Fatalf("restored = %q, %v", data, err)
	}
}

func TestToolReclaimClearsSupportedSettingsAndPreservesUnknownJSON(t *testing.T) {
	s, doc := targetTestService(t)
	fields := EffectiveSettingFields(doc.Config)
	for index := range fields {
		if fields[index].Adapter == AdapterClaude && fields[index].Key == "model" {
			fields[index].Enabled = true
		}
	}
	if _, err := s.SaveSettingFields(context.Background(), SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(os.Getenv("HOME"), ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := "{\n  \"model\": \"remove\",\n  \"unknown\": {\"keep\": true}\n}\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlanToolReclaim(context.Background(), UserTargetID, "claude")
	if err != nil || len(plan.Blockers) != 0 || len(plan.Files) != 1 || plan.Files[0].Path != path {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	result, err := s.ApplyToolPlan(context.Background(), plan)
	if err != nil || result.Status != "success" {
		t.Fatalf("result = %+v, %v", result, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(after), "model") || !strings.Contains(string(after), "unknown") {
		t.Fatalf("after = %q, %v", after, err)
	}
	if _, err := s.RollbackTool(context.Background(), result.ID); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != original {
		t.Fatalf("restored = %q, %v", data, err)
	}
}
