package projectenv

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func decodeToolRequest(t *testing.T, value any, out any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
}
func toolJSON(t *testing.T, value any) map[string]json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]json.RawMessage
	if err = json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func TestInlineToolSavesPreserveOmissionAndProtectReferences(t *testing.T) {
	for _, layer := range []string{"defaults", "rule", "target"} {
		t.Run(layer, func(t *testing.T) {
			s, doc, _ := toolFixture(t, "claude")
			ctx := context.Background()
			// Remove the preset reference so only this layer protects the MCP server.
			var err error
			doc, err = s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Tools: map[string]ToolConfiguration{}})
			if err != nil {
				t.Fatal(err)
			}
			root := toolTempDir(t)
			name := "inline"
			var id string
			if layer == "rule" {
				doc, err = s.SaveRule(ctx, SaveRuleRequest{Revision: doc.Revision, Path: &root, Name: &name})
				if err != nil {
					t.Fatal(err)
				}
				id = doc.Config.Rules[0].ID
			} else {
				id = UserTargetID
			}
			tools := map[string]ToolConfiguration{"claude": {MCPServerIDs: []string{doc.Config.Resources.MCPServers[0].ID}, Settings: map[string]json.RawMessage{"model": json.RawMessage(`"inline-model"`)}}}
			save := func(extra map[string]any) Document {
				t.Helper()
				request := map[string]any{"revision": doc.Revision, "id": id}
				for k, v := range extra {
					request[k] = v
				}
				var next Document
				var e error
				switch layer {
				case "defaults":
					var r SaveDefaultsRequest
					decodeToolRequest(t, request, &r)
					next, e = s.SaveDefaults(ctx, r)
				case "rule":
					var r SaveRuleRequest
					decodeToolRequest(t, request, &r)
					next, e = s.SaveRule(ctx, r)
				case "target":
					var r UpdateTargetRequest
					decodeToolRequest(t, request, &r)
					next, e = s.UpdateTarget(ctx, r)
				}
				if e != nil {
					t.Fatal(e)
				}
				return next
			}
			doc = save(map[string]any{"tools": tools})
			doc = save(nil)
			var saved map[string]json.RawMessage
			switch layer {
			case "defaults":
				saved = toolJSON(t, doc.Config.Defaults)
			case "rule":
				saved = toolJSON(t, doc.Config.Rules[0])
			case "target":
				for _, v := range doc.Config.Targets {
					if v.ID == id {
						saved = toolJSON(t, v)
					}
				}
			}
			var restored map[string]ToolConfiguration
			_ = json.Unmarshal(saved["tools"], &restored)
			if string(restored["claude"].Settings["model"]) != `"inline-model"` {
				t.Fatalf("inline tool lost after compatibility save: %s", saved["tools"])
			}
			if _, e := s.DeleteMCPServer(ctx, doc.Revision, doc.Config.Resources.MCPServers[0].ID); e == nil {
				t.Fatal("inline MCP reference did not block deletion")
			}
			doc = save(map[string]any{"tools": map[string]ToolConfiguration{}})
			if _, e := s.DeleteMCPServer(ctx, doc.Revision, doc.Config.Resources.MCPServers[0].ID); e != nil {
				t.Fatalf("cleared reference still blocks: %v", e)
			}
		})
	}
}

func TestRuleToolPlanUsesSavedSourceAndExactScope(t *testing.T) {
	s, doc, _ := toolFixture(t, "claude")
	ctx := context.Background()
	root := toolTempDir(t)
	outside := toolTempDir(t)
	doc, err := s.AddTarget(ctx, AddTargetRequest{Revision: doc.Revision, Path: root})
	if err != nil {
		t.Fatal(err)
	}
	targetID := doc.Config.Targets[len(doc.Config.Targets)-1].ID
	doc, err = s.AddTarget(ctx, AddTargetRequest{Revision: doc.Revision, Path: outside})
	if err != nil {
		t.Fatal(err)
	}
	outsideID := doc.Config.Targets[len(doc.Config.Targets)-1].ID
	var req SaveRuleRequest
	decodeToolRequest(t, map[string]any{"revision": doc.Revision, "path": root, "presetId": doc.Config.Presets[0].ID, "tools": map[string]ToolConfiguration{"claude": {Settings: map[string]json.RawMessage{"model": json.RawMessage(`"rule-only"`)}}}}, &req)
	doc, err = s.SaveRule(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	ruleID := doc.Config.Rules[0].ID
	planReq := func(rule, target, preset string) ToolPlanRequest {
		var r ToolPlanRequest
		decodeToolRequest(t, map[string]any{"ruleId": rule, "targetId": target, "presetId": preset, "tool": "claude"}, &r)
		return r
	}
	for _, bad := range []ToolPlanRequest{planReq(ruleID, outsideID, ""), planReq(ruleID, UserTargetID, ""), planReq("missing", targetID, ""), planReq(ruleID, targetID, doc.Config.Presets[0].ID)} {
		plan, e := s.PlanTool(ctx, bad)
		if e == nil && len(plan.Blockers) == 0 {
			t.Fatalf("invalid source/destination accepted: %+v", bad)
		}
	}
	plan, err := s.PlanTool(ctx, planReq(ruleID, targetID, ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blockers) > 0 || len(plan.Files) != 1 || plan.Files[0].Path != filepath.Join(root, ".claude", "settings.local.json") {
		t.Fatalf("whole-tool inline override did not replace preset: %+v", plan)
	}
	if _, err = os.Stat(plan.Files[0].Path); !os.IsNotExist(err) {
		t.Fatalf("preview wrote native file: %v", err)
	}
	forged := plan
	decodeToolRequest(t, map[string]any{"ruleId": "defaults"}, &forged)
	if _, err = s.ApplyToolPlan(ctx, forged); err == nil {
		t.Fatal("forged rule source accepted")
	}
	result, err := s.ApplyToolPlan(ctx, plan)
	if err != nil || result.Status != "success" {
		t.Fatalf("apply: %+v %v", result, err)
	}
	bytes, err := os.ReadFile(plan.Files[0].Path)
	if err != nil || string(bytes) != plan.Files[0].AfterContent {
		t.Fatalf("not exact native output: %s %v", bytes, err)
	}
	history, err := s.ToolHistory(ctx, targetID, "claude")
	if err != nil || len(history) != 1 {
		t.Fatalf("history %+v %v", history, err)
	}
	if string(toolJSON(t, history[0].Plan)["ruleId"]) != `"`+ruleID+`"` {
		t.Fatalf("history lost rule context: %+v", history)
	}
	if _, err = s.RollbackTool(ctx, result.ID); err != nil {
		t.Fatal(err)
	}
}

func TestInlineToolValidationOnEveryLayer(t *testing.T) {
	for _, layer := range []string{"defaults", "rule", "target"} {
		for _, invalid := range []ToolConfiguration{{MCPServerIDs: []string{"missing"}}, {Settings: map[string]json.RawMessage{"": json.RawMessage(`true`)}}} {
			t.Run(layer, func(t *testing.T) {
				s, doc, _ := toolFixture(t, "claude")
				ctx := context.Background()
				root := toolTempDir(t)
				data := map[string]any{"revision": doc.Revision, "id": UserTargetID, "path": root, "tools": map[string]ToolConfiguration{"claude": invalid}}
				var err error
				switch layer {
				case "defaults":
					var r SaveDefaultsRequest
					decodeToolRequest(t, data, &r)
					_, err = s.SaveDefaults(ctx, r)
				case "rule":
					delete(data, "id")
					var r SaveRuleRequest
					decodeToolRequest(t, data, &r)
					_, err = s.SaveRule(ctx, r)
				case "target":
					var r UpdateTargetRequest
					decodeToolRequest(t, data, &r)
					_, err = s.UpdateTarget(ctx, r)
				}
				if err == nil {
					t.Fatal("invalid inline configuration saved")
				}
			})
		}
	}
}

func TestRuleToolPlanPresetFallbackAndStaleSavedSource(t *testing.T) {
	s, doc, _ := toolFixture(t, "antigravity")
	ctx := context.Background()
	root := toolTempDir(t)
	doc, err := s.AddTarget(ctx, AddTargetRequest{Revision: doc.Revision, Path: root})
	if err != nil {
		t.Fatal(err)
	}
	target := doc.Config.Targets[len(doc.Config.Targets)-1]
	presetID := doc.Config.Presets[0].ID
	doc, err = s.SaveDefaults(ctx, SaveDefaultsRequest{Revision: doc.Revision, PresetID: &presetID})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlanTool(ctx, ToolPlanRequest{RuleID: "defaults", TargetID: target.ID, Tool: "antigravity"})
	if err != nil || len(plan.Blockers) > 0 || len(plan.Files) != 1 {
		t.Fatalf("defaults fallback: %+v %v", plan, err)
	}
	if plan.PresetID != presetID || plan.Files[0].Path != filepath.Join(root, ".agents", "mcp_config.json") {
		t.Fatalf("wrong fallback destination: %+v", plan)
	}
	doc, err = s.SaveDefaults(ctx, SaveDefaultsRequest{Revision: doc.Revision, Tools: map[string]ToolConfiguration{"antigravity": {}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ApplyToolPlan(ctx, plan); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale saved source accepted: %v", err)
	}
	empty, err := s.PlanTool(ctx, ToolPlanRequest{RuleID: "defaults", TargetID: target.ID, Tool: "antigravity"})
	if err != nil || len(empty.Blockers) > 0 || len(empty.Files) != 0 {
		t.Fatalf("explicit empty override lost: %+v %v", empty, err)
	}
	if _, err = os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
		t.Fatalf("save/preview wrote native directories: %v", err)
	}
}

func TestBuiltinToolPlanInlineWithoutPreset(t *testing.T) {
	for _, tool := range []string{"claude", "antigravity"} {
		t.Run(tool, func(t *testing.T) {
			s, doc, _ := toolFixture(t, tool)
			ctx := context.Background()
			tools := map[string]ToolConfiguration{tool: {MCPServerIDs: []string{doc.Config.Resources.MCPServers[0].ID}}}
			doc, err := s.UpdateTarget(ctx, UpdateTargetRequest{Revision: doc.Revision, ID: UserTargetID, Tools: tools})
			if err != nil {
				t.Fatal(err)
			}
			tools[tool] = ToolConfiguration{}
			plan, err := s.PlanTool(ctx, ToolPlanRequest{RuleID: UserTargetID, TargetID: UserTargetID, Tool: tool})
			if err != nil || len(plan.Blockers) > 0 || len(plan.Files) != 1 || plan.PresetID != "" {
				t.Fatalf("inline-only builtin: %+v %v", plan, err)
			}
			result, err := s.ApplyToolPlan(ctx, plan)
			if err != nil || result.Status != "success" {
				t.Fatalf("inline builtin apply: %+v %v", result, err)
			}
			history, err := s.ToolHistory(ctx, UserTargetID, tool)
			if err != nil || len(history) != 1 || history[0].RuleID != UserTargetID {
				t.Fatalf("builtin source history: %+v %v", history, err)
			}
			if _, err = s.RollbackTool(ctx, result.ID); err != nil {
				t.Fatal(err)
			}
			doc, err = s.UpdateTarget(ctx, UpdateTargetRequest{Revision: doc.Revision, ID: SystemTargetID, Tools: map[string]ToolConfiguration{tool: {}}})
			if err != nil {
				t.Fatal(err)
			}
			blocked, err := s.PlanTool(ctx, ToolPlanRequest{RuleID: SystemTargetID, TargetID: SystemTargetID, Tool: tool})
			if err != nil || len(blocked.Blockers) == 0 {
				t.Fatalf("system tool preview should be blocked: %+v %v", blocked, err)
			}
		})
	}
}
