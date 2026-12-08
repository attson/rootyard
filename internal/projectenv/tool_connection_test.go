package projectenv

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func saveConnectionTool(t *testing.T, s *Service, doc Document, tool string, connection map[string]string, settings map[string]json.RawMessage) Document {
	t.Helper()
	settings = cloneRawSettings(settings)
	fields := map[string]map[string]string{
		"codex":       {"apiKey": "OPENAI_API_KEY", "token": "config.experimental_bearer_token", "baseUrl": "OPENAI_BASE_URL"},
		"claude":      {"apiKey": "ANTHROPIC_API_KEY", "token": "ANTHROPIC_AUTH_TOKEN", "baseUrl": "ANTHROPIC_BASE_URL"},
		"antigravity": {"apiKey": "GEMINI_API_KEY", "baseUrl": "GOOGLE_GEMINI_BASE_URL"},
	}
	for role, value := range connection {
		field := fields[tool][role]
		if field == "" {
			field = role
		}
		settings[field], _ = json.Marshal(value)
	}
	var req SavePresetRequest
	decodeToolRequest(t, map[string]any{"revision": doc.Revision, "id": doc.Config.Presets[0].ID, "tools": map[string]any{tool: map[string]any{"settings": settings}}}, &req)
	result, err := s.SavePreset(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func cloneRawSettings(settings map[string]json.RawMessage) map[string]json.RawMessage {
	result := map[string]json.RawMessage{}
	for key, raw := range settings {
		result[key] = append(json.RawMessage(nil), raw...)
	}
	return result
}
func TestToolConnectionEnvironmentOnlyExactPlan(t *testing.T) {
	for _, tc := range []struct{ tool, field, savedField, key string }{{"codex", "apiKey", "OPENAI_API_KEY", "OPENAI_API_KEY"}, {"codex", "token", "config.experimental_bearer_token", "OPENAI_API_KEY"}, {"claude", "apiKey", "ANTHROPIC_API_KEY", "ANTHROPIC_API_KEY"}, {"claude", "token", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_AUTH_TOKEN"}} {
		t.Run(tc.tool+tc.field, func(t *testing.T) {
			s, doc, target := toolFixture(t, tc.tool)
			ctx := context.Background()
			doc = saveConnectionTool(t, s, doc, tc.tool, map[string]string{tc.field: "private-value", "baseUrl": "https://gateway.example/v1"}, nil)
			saved := toolJSON(t, doc.Config.Presets[0].Tools[tc.tool])
			if _, exists := saved["connection"]; exists || !strings.Contains(string(saved["settings"]), tc.savedField) {
				t.Fatalf("real connection field not persisted: %s", saved)
			}
			cloned, err := s.ClonePreset(ctx, ClonePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Name: "connection clone"})
			if err != nil {
				t.Fatal(err)
			}
			doc = cloned
			if string(toolJSON(t, doc.Config.Presets[1].Tools[tc.tool])["settings"]) != string(saved["settings"]) {
				t.Fatal("clone lost connection")
			}
			plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: tc.tool})
			if err != nil || len(plan.Blockers) > 0 || len(plan.Files) != 0 {
				t.Fatalf("environment-only plan: %+v %v", plan, err)
			}
			var env map[string]string
			_ = json.Unmarshal(toolJSON(t, plan)["environment"], &env)
			baseKey := "OPENAI_BASE_URL"
			if tc.tool == "claude" {
				baseKey = "ANTHROPIC_BASE_URL"
			}
			if len(env) != 2 || env[tc.key] != "private-value" || env[baseKey] != "https://gateway.example/v1" {
				t.Fatalf("wrong environment: %+v", env)
			}
			var forged ToolPlan
			decodeToolRequest(t, plan, &forged)
			decodeToolRequest(t, map[string]any{"environment": map[string]string{tc.key: "forged"}}, &forged)
			if _, err = s.ApplyToolPlan(ctx, forged); err == nil {
				t.Fatal("forged environment accepted")
			}
			applied, err := s.ApplyToolPlan(ctx, plan)
			if err != nil || applied.Status != "success" || len(applied.Files) != 0 {
				t.Fatalf("environment-only native result: %+v %v", applied, err)
			}
			if _, err = os.Stat(filepath.Join(os.Getenv("HOME"), ".claude.json")); !os.IsNotExist(err) {
				t.Fatalf("environment apply created unrelated native file: %v", err)
			}
			if _, err = s.RollbackTool(ctx, applied.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestToolConnectionValidationBeforeSaving(t *testing.T) {
	invalid := []map[string]string{{"apiKey": "key", "token": "token"}, {"apiKey": "line\nbreak"}, {"token": "tab\tvalue"}, {"baseUrl": "file:///tmp/config"}, {"baseUrl": "https://user:secret@gateway.example"}, {"baseUrl": "https://"}, {"baseUrl": "https://gateway.example/\x00"}}
	for _, connection := range invalid {
		t.Run("invalid", func(t *testing.T) {
			s, doc, _ := toolFixture(t, "claude")
			settings := map[string]json.RawMessage{}
			for role, value := range connection {
				field := map[string]string{"apiKey": "ANTHROPIC_API_KEY", "token": "ANTHROPIC_AUTH_TOKEN", "baseUrl": "ANTHROPIC_BASE_URL"}[role]
				settings[field], _ = json.Marshal(value)
			}
			req := SavePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Tools: map[string]ToolConfiguration{"claude": {Settings: settings}}}
			if _, err := s.SavePreset(context.Background(), req); err == nil {
				t.Fatal("invalid connection saved")
			}
		})
	}
	var legacy ToolConfiguration
	if err := decodeStrictJSON([]byte(`{"connection":{"apiKey":"legacy"}}`), &legacy); err == nil {
		t.Fatal("legacy connection field accepted")
	}
}
func TestAntigravityCLISettingsConnectionNativeRoundTrip(t *testing.T) {
	s, doc, target := toolFixture(t, "antigravity")
	ctx := context.Background()
	path := filepath.Join(os.Getenv("HOME"), ".gemini", "antigravity-cli", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	before := `{"unrelated":"keep","notifications":false}`
	if err := os.WriteFile(path, []byte(before), 0640); err != nil {
		t.Fatal(err)
	}
	settings := map[string]json.RawMessage{"modelProvider": json.RawMessage(`"gemini"`), "model": json.RawMessage(`"sample-model"`), "agentMode": json.RawMessage(`"accept-edits"`), "notifications": json.RawMessage(`true`)}
	doc = saveConnectionTool(t, s, doc, "antigravity", map[string]string{"apiKey": "private-key", "baseUrl": "https://gemini.example"}, settings)
	plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "antigravity"})
	if err != nil || len(plan.Blockers) > 0 || len(plan.Files) != 1 || plan.Files[0].Path != path {
		t.Fatalf("CLI settings preview: %+v %v", plan, err)
	}
	var env map[string]string
	_ = json.Unmarshal(toolJSON(t, plan)["environment"], &env)
	if env["GEMINI_API_KEY"] != "private-key" || env["GOOGLE_GEMINI_BASE_URL"] != "https://gemini.example" {
		t.Fatalf("wrong agy environment: %+v", env)
	}
	if strings.Contains(plan.Files[0].AfterContent, "private-key") || !strings.Contains(plan.Files[0].AfterContent, "keep") {
		t.Fatal("native settings leaked connection or lost unrelated key")
	}
	applied, err := s.ApplyToolPlan(ctx, plan)
	if err != nil || applied.Status != "success" {
		t.Fatalf("apply: %+v %v", applied, err)
	}
	current, err := os.ReadFile(path)
	if err != nil || string(current) != plan.Files[0].AfterContent {
		t.Fatal("native output differs from preview")
	}
	if _, err = s.RollbackTool(ctx, applied.ID); err != nil {
		t.Fatal(err)
	}
	current, err = os.ReadFile(path)
	info, _ := os.Stat(path)
	if err != nil || string(current) != before || info.Mode().Perm() != 0640 {
		t.Fatal("rollback lost original bytes/mode")
	}
	if _, err := s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Tools: map[string]ToolConfiguration{"antigravity": {Settings: map[string]json.RawMessage{"token": json.RawMessage(`"managed-token"`)}}}}); err == nil {
		t.Fatal("unsupported Antigravity token was saved")
	}
	_, err = s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Tools: map[string]ToolConfiguration{"antigravity": {Settings: map[string]json.RawMessage{"GEMINI_API_KEY": json.RawMessage(`"key"`)}}}})
	if err == nil || !strings.Contains(err.Error(), "modelProvider") {
		t.Fatalf("ignored API key was not rejected: %v", err)
	}
}
func TestAntigravityCLISettingsValidationAndDirectoryBlocker(t *testing.T) {
	for _, settings := range []map[string]json.RawMessage{{"agentMode": json.RawMessage(`"invalid"`)}, {"notifications": json.RawMessage(`null`)}, {"notifications": json.RawMessage(` null `)}, {"modelProvider": json.RawMessage(` null `)}, {"modelProvider": json.RawMessage(`"openai"`)}, {"permissions": json.RawMessage(`{"allow":[3]}`)}, {"enableTelemetry": json.RawMessage(`true`)}} {
		t.Run("invalid", func(t *testing.T) {
			if err := validateToolSettings("antigravity", settings); err == nil {
				t.Fatal("unsupported CLI settings accepted")
			}
		})
	}
	s, doc, _ := toolFixture(t, "antigravity")
	ctx := context.Background()
	root := toolTempDir(t)
	doc = saveConnectionTool(t, s, doc, "antigravity", nil, map[string]json.RawMessage{"notifications": json.RawMessage(`true`)})
	doc, err := s.AddTarget(ctx, AddTargetRequest{Revision: doc.Revision, Path: root})
	if err != nil {
		t.Fatal(err)
	}
	target := doc.Config.Targets[len(doc.Config.Targets)-1]
	blocked, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "antigravity"})
	if err != nil || len(blocked.Blockers) == 0 || !strings.Contains(blocked.Blockers[0].Message, "user") {
		t.Fatalf("directory CLI settings publication not blocked: %+v %v", blocked, err)
	}
	if _, err = os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
		t.Fatal("blocked preview wrote project config")
	}
}

func TestAntigravityCLISettingsAndMCPRemainSeparateFiles(t *testing.T) {
	s, doc, target := toolFixture(t, "antigravity")
	ctx := context.Background()
	tools := doc.Config.Presets[0].Tools
	config := tools["antigravity"]
	config.Settings = map[string]json.RawMessage{"verbosity": json.RawMessage(`"low"`), "permissions": json.RawMessage(`{"allow":["command(git status)"],"deny":["write_file(.env)"]}`), "enableTerminalSandbox": json.RawMessage(`true`)}
	tools["antigravity"] = config
	doc, err := s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Tools: tools})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "antigravity"})
	if err != nil || len(plan.Blockers) > 0 || len(plan.Files) != 2 {
		t.Fatalf("combined preview: %+v %v", plan, err)
	}
	if !strings.Contains(plan.Files[0].AfterContent, "mcpServers") || strings.Contains(plan.Files[0].AfterContent, "verbosity") || !strings.Contains(plan.Files[1].AfterContent, "verbosity") || strings.Contains(plan.Files[1].AfterContent, "mcpServers") {
		t.Fatal("MCP and common settings mixed")
	}
	applied, err := s.ApplyToolPlan(ctx, plan)
	if err != nil || applied.Status != "success" || len(applied.Files) != 2 {
		t.Fatalf("combined apply: %+v %v", applied, err)
	}
	if _, err = s.RollbackTool(ctx, applied.ID); err != nil {
		t.Fatal(err)
	}
	for _, file := range plan.Files {
		if _, err = os.Stat(file.Path); !os.IsNotExist(err) {
			t.Fatalf("rollback retained %s", file.Path)
		}
	}
}
