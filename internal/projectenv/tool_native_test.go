package projectenv

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func toolFixture(t *testing.T, tool string) (*Service, Document, ManagedTarget) {
	t.Helper()
	home := toolTempDir(t)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	s := NewService(filepath.Join(toolTempDir(t), "config.json"))
	doc, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.SaveMCPServer(context.Background(), SaveMCPServerRequest{Revision: doc.Revision, Server: MCPServer{Name: "sample", Transport: "stdio", Command: "never-execute", Args: []string{"--literal"}, Env: map[string]string{"TOKEN": "x=y"}}})
	if err != nil {
		t.Fatal(err)
	}
	name := "tools"
	doc, err = s.SavePreset(context.Background(), SavePresetRequest{Revision: doc.Revision, Name: &name, Tools: map[string]ToolConfiguration{tool: {MCPServerIDs: []string{doc.Config.Resources.MCPServers[0].ID}}}})
	if err != nil {
		t.Fatal(err)
	}
	var target ManagedTarget
	for _, v := range doc.Config.Targets {
		if v.ID == UserTargetID {
			target = v
		}
	}
	return s, doc, target
}
func TestToolMCPReferencesAndRevision(t *testing.T) {
	s, doc, _ := toolFixture(t, "claude")
	ctx := context.Background()
	id := doc.Config.Resources.MCPServers[0].ID
	if _, err := s.DeleteMCPServer(ctx, doc.Revision, id); err == nil {
		t.Fatal("referenced server deleted")
	}
	if _, err := s.SaveMCPServer(ctx, SaveMCPServerRequest{Revision: "stale", Server: MCPServer{Name: "bad", Transport: "stdio", Command: "x"}}); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale: %v", err)
	}
	clone, err := s.ClonePreset(ctx, ClonePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Name: "clone"})
	if err != nil {
		t.Fatal(err)
	}
	if len(clone.Config.Presets[1].Tools["claude"].MCPServerIDs) != 1 {
		t.Fatal("clone lost tools")
	}
}
func TestToolNativeExactApplyRollback(t *testing.T) {
	for _, tool := range []string{"claude", "codex", "antigravity"} {
		t.Run(tool, func(t *testing.T) {
			s, doc, target := toolFixture(t, tool)
			ctx := context.Background()
			plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: tool})
			if err != nil {
				t.Fatal(err)
			}
			if len(plan.Blockers) > 0 || len(plan.Files) == 0 {
				t.Fatalf("plan: %+v", plan)
			}
			forged := plan
			forged.Files = append([]ToolFilePlan{}, plan.Files...)
			forged.Files[0].AfterContent += " "
			if _, err := s.ApplyToolPlan(ctx, forged); err == nil {
				t.Fatal("forged plan accepted")
			}
			result, err := s.ApplyToolPlan(ctx, plan)
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != "success" {
				t.Fatalf("apply: %+v", result)
			}
			for _, f := range plan.Files {
				data, e := os.ReadFile(f.Path)
				if e != nil || string(data) != f.AfterContent {
					t.Fatalf("exact bytes %s: %v", f.Path, e)
				}
			}
			result, err = s.RollbackTool(ctx, result.ID)
			if err != nil || result.Status != "success" {
				t.Fatalf("rollback %+v %v", result, err)
			}
			for _, f := range plan.Files {
				if _, err := os.Stat(f.Path); !os.IsNotExist(err) {
					t.Fatalf("created file not removed: %v", err)
				}
			}
		})
	}
}
func TestToolPreservesUnselectedAndStale(t *testing.T) {
	s, doc, target := toolFixture(t, "claude")
	ctx := context.Background()
	path := filepath.Join(os.Getenv("HOME"), ".claude.json")
	if err := os.WriteFile(path, []byte(`{"account":"private","mcpServers":{"untouched":{"command":"keep"}}}`), 0640); err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	var native map[string]json.RawMessage
	if err := json.Unmarshal([]byte(plan.Files[0].AfterContent), &native); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(native["mcpServers"]), "untouched") || string(native["account"]) != `"private"` {
		t.Fatal("lost unrelated data")
	}
	if err := os.WriteFile(path, []byte(`{"external":true}`), 0640); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyToolPlan(ctx, plan); err == nil {
		t.Fatal("stale plan accepted")
	}
}

func TestToolPlanCustomEmptyCreatesExactDeletionAndRollback(t *testing.T) {
	s, doc, target := toolFixture(t, "claude")
	ctx := context.Background()
	presetID := doc.Config.Presets[0].ID
	doc, err := s.UpdateTarget(ctx, UpdateTargetRequest{
		Revision: doc.Revision,
		ID:       UserTargetID,
		PresetID: &presetID,
		MCPSources: map[string]ResourceSelection{
			"claude": {Mode: ResourceSelectionCustom, ResourceIDs: []string{}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(os.Getenv("HOME"), ".claude.json")
	before := `{"account":{"keep":true},"mcpServers":{"one":{"command":"one"},"two":{"command":"two"}}}`
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}

	plan, err := s.PlanTool(ctx, ToolPlanRequest{RuleID: UserTargetID, TargetID: target.ID, Tool: "claude"})
	if err != nil || len(plan.Blockers) > 0 || len(plan.Files) != 1 {
		t.Fatalf("deletion plan = %+v, %v", plan, err)
	}
	if plan.MCPSource.Mode != MCPSourceCustom || !plan.MCPSource.Exact || !plan.MCPSource.Managed || len(plan.MCPSource.ResourceIDs) != 0 {
		t.Fatalf("plan MCP source = %+v", plan.MCPSource)
	}
	if strings.Contains(plan.Files[0].AfterContent, "mcpServers") || !strings.Contains(plan.Files[0].AfterContent, "account") {
		t.Fatalf("deletion result = %s", plan.Files[0].AfterContent)
	}
	result, err := s.ApplyToolPlan(ctx, plan)
	if err != nil || result.Status != "success" {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	result, err = s.RollbackTool(ctx, result.ID)
	if err != nil || result.Status != "success" {
		t.Fatalf("rollback = %+v, %v", result, err)
	}
	restored, err := os.ReadFile(path)
	if err != nil || string(restored) != before {
		t.Fatalf("restored = %s, %v", restored, err)
	}
}

func TestUserMCPSourceCodexExactPlansApplyAndRollback(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run(fmt.Sprintf("empty_%t", empty), func(t *testing.T) {
			s, doc, target := toolFixture(t, "codex")
			ctx := context.Background()
			presetID := doc.Config.Presets[0].ID
			resourceIDs := []string{doc.Config.Resources.MCPServers[0].ID}
			if empty {
				resourceIDs = []string{}
			}
			doc, err := s.UpdateTarget(ctx, UpdateTargetRequest{
				Revision: doc.Revision,
				ID:       UserTargetID,
				PresetID: &presetID,
				MCPSources: map[string]ResourceSelection{
					"codex": {Mode: ResourceSelectionCustom, ResourceIDs: resourceIDs},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(os.Getenv("CODEX_HOME"), "config.toml")
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			before := "model = 'keep'\n\n[mcp_servers.sample]\ncommand = 'old'\nenabled = false\n\n[mcp_servers.remove]\ncommand = 'remove'\n\n[features]\nkeep = true\n"
			if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
				t.Fatal(err)
			}

			plan, err := s.PlanTool(ctx, ToolPlanRequest{RuleID: UserTargetID, TargetID: target.ID, Tool: "codex"})
			if err != nil || len(plan.Blockers) > 0 || len(plan.Files) != 1 {
				t.Fatalf("Codex exact plan = %+v, %v", plan, err)
			}
			if plan.MCPSource.Mode != MCPSourceCustom || !plan.MCPSource.Exact || plan.MCPSource.Policy != MCPPolicyExact {
				t.Fatalf("Codex source = %+v", plan.MCPSource)
			}
			after := plan.Files[0].AfterContent
			if strings.Contains(after, "mcp_servers.remove") || !strings.Contains(after, "model = 'keep'") || !strings.Contains(after, "[features]") {
				t.Fatalf("Codex exact result = %s", after)
			}
			if empty {
				if strings.Contains(after, "mcp_servers.") {
					t.Fatalf("Codex exact empty retained MCP = %s", after)
				}
			} else if !strings.Contains(after, "mcp_servers.sample") || !strings.Contains(after, "enabled = false") || !strings.Contains(after, "never-execute") {
				t.Fatalf("Codex exact selected result = %s", after)
			}

			result, err := s.ApplyToolPlan(ctx, plan)
			if err != nil || result.Status != "success" {
				t.Fatalf("Codex exact apply = %+v, %v", result, err)
			}
			current, err := os.ReadFile(path)
			if err != nil || string(current) != after {
				t.Fatalf("Codex exact bytes = %s, %v", current, err)
			}
			result, err = s.RollbackTool(ctx, result.ID)
			if err != nil || result.Status != "success" {
				t.Fatalf("Codex exact rollback = %+v, %v", result, err)
			}
			restored, err := os.ReadFile(path)
			if err != nil || string(restored) != before {
				t.Fatalf("Codex restored = %s, %v", restored, err)
			}
		})
	}
}

func TestUserMCPSourceAntigravityUnmanagedStillAppliesSettings(t *testing.T) {
	s, doc, target := toolFixture(t, "antigravity")
	ctx := context.Background()
	presetID := doc.Config.Presets[0].ID
	doc, err := s.UpdateTarget(ctx, UpdateTargetRequest{
		Revision: doc.Revision,
		ID:       UserTargetID,
		PresetID: &presetID,
		Tools: map[string]ToolConfiguration{
			"antigravity": {Settings: map[string]json.RawMessage{"model": json.RawMessage(`"managed-model"`)}},
		},
		MCPSources: map[string]ResourceSelection{
			"antigravity": {Mode: ResourceSelectionUnmanaged},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	mcpPath := filepath.Join(os.Getenv("HOME"), ".gemini", "config", "mcp_config.json")
	settingsPath := filepath.Join(os.Getenv("HOME"), ".gemini", "antigravity-cli", "settings.json")
	for _, path := range []string{mcpPath, settingsPath} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	mcpBefore := `{"mcpServers":{"outside":{"command":"keep"}}}`
	settingsBefore := `{"unrelated":true,"model":"old"}`
	if err := os.WriteFile(mcpPath, []byte(mcpBefore), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, []byte(settingsBefore), 0o600); err != nil {
		t.Fatal(err)
	}

	plan, err := s.PlanTool(ctx, ToolPlanRequest{RuleID: UserTargetID, TargetID: target.ID, Tool: "antigravity"})
	if err != nil || len(plan.Blockers) > 0 || len(plan.Files) != 1 {
		t.Fatalf("Antigravity unmanaged plan = %+v, %v", plan, err)
	}
	if plan.MCPSource.Mode != MCPSourceUnmanaged || plan.MCPSource.Managed || plan.Files[0].Path != settingsPath || !strings.Contains(plan.Files[0].AfterContent, "managed-model") || !strings.Contains(plan.Files[0].AfterContent, "unrelated") {
		t.Fatalf("Antigravity unmanaged plan = %+v", plan)
	}
	result, err := s.ApplyToolPlan(ctx, plan)
	if err != nil || result.Status != "success" {
		t.Fatalf("Antigravity unmanaged apply = %+v, %v", result, err)
	}
	mcpCurrent, err := os.ReadFile(mcpPath)
	if err != nil || string(mcpCurrent) != mcpBefore {
		t.Fatalf("unmanaged MCP changed = %s, %v", mcpCurrent, err)
	}
	settingsCurrent, err := os.ReadFile(settingsPath)
	if err != nil || string(settingsCurrent) != plan.Files[0].AfterContent {
		t.Fatalf("settings not applied = %s, %v", settingsCurrent, err)
	}
}

func TestUserMCPSourceLegacyAndInheritRemainIncrementalAndChangesMakePlansStale(t *testing.T) {
	s, doc, target := toolFixture(t, "claude")
	ctx := context.Background()
	presetID := doc.Config.Presets[0].ID
	doc, err := s.UpdateTarget(ctx, UpdateTargetRequest{Revision: doc.Revision, ID: UserTargetID, PresetID: &presetID})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(os.Getenv("HOME"), ".claude.json")
	before := `{"mcpServers":{"outside":{"command":"keep"}}}`
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}

	legacy, err := s.PlanTool(ctx, ToolPlanRequest{RuleID: UserTargetID, TargetID: target.ID, Tool: "claude"})
	if err != nil || len(legacy.Blockers) > 0 || legacy.MCPSource.Mode != MCPSourceLegacy || legacy.MCPSource.Policy != MCPPolicyIncremental || !strings.Contains(legacy.Files[0].AfterContent, "outside") {
		t.Fatalf("legacy incremental plan = %+v, %v", legacy, err)
	}
	doc, err = s.UpdateTarget(ctx, UpdateTargetRequest{
		Revision: doc.Revision,
		ID:       UserTargetID,
		MCPSources: map[string]ResourceSelection{
			"claude": {Mode: ResourceSelectionInherit},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	inherit, err := s.PlanTool(ctx, ToolPlanRequest{RuleID: UserTargetID, TargetID: target.ID, Tool: "claude"})
	if err != nil || len(inherit.Blockers) > 0 || inherit.MCPSource.Mode != MCPSourceInherit || inherit.MCPSource.Policy != MCPPolicyIncremental || !strings.Contains(inherit.Files[0].AfterContent, "outside") {
		t.Fatalf("inherit incremental plan = %+v, %v", inherit, err)
	}
	doc, err = s.UpdateTarget(ctx, UpdateTargetRequest{
		Revision: doc.Revision,
		ID:       UserTargetID,
		MCPSources: map[string]ResourceSelection{
			"claude": {Mode: ResourceSelectionUnmanaged},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyToolPlan(ctx, inherit); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("source-changed plan accepted: %v", err)
	}
}

func TestToolRejectsSymlinkAncestor(t *testing.T) {
	s, doc, target := toolFixture(t, "antigravity")
	if err := os.Symlink(t.TempDir(), filepath.Join(os.Getenv("HOME"), ".gemini")); err != nil {
		t.Skip(err)
	}
	plan, err := s.PlanTool(context.Background(), ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "antigravity"})
	if err == nil && len(plan.Blockers) == 0 {
		t.Fatal("symlink ancestor accepted")
	}
}

func toolTempDir(t *testing.T) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestToolRejectsChangedRevisionAndPath(t *testing.T) {
	s, doc, target := toolFixture(t, "claude")
	ctx := context.Background()
	plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	forged := plan
	forged.Files = append([]ToolFilePlan{}, plan.Files...)
	forged.Files[0].Path = filepath.Join(toolTempDir(t), "outside.json")
	if _, err = s.ApplyToolPlan(ctx, forged); err == nil {
		t.Fatal("forged path accepted")
	}
	name := "changed"
	if _, err = s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Name: &name}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ApplyToolPlan(ctx, plan); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("revision changed: %v", err)
	}
}
func TestToolRollbackPreservesExternalChangesAndModes(t *testing.T) {
	s, doc, target := toolFixture(t, "claude")
	ctx := context.Background()
	home := os.Getenv("HOME")
	path := filepath.Join(home, ".claude.json")
	before := `{"account":"keep"}`
	if err := os.WriteFile(path, []byte(before), 0640); err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.ApplyToolPlan(ctx, plan)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte(`{"outside":true}`), 0640); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RollbackTool(ctx, result.ID); !IsCode(err, ErrStalePlan) {
		t.Fatalf("outside edit not guarded: %v", err)
	}
	if err = os.WriteFile(path, []byte(plan.Files[0].AfterContent), 0640); err != nil {
		t.Fatal(err)
	}
	restarted := NewService(s.store.paths.Config)
	result, err = restarted.RollbackTool(ctx, result.ID)
	if err != nil || result.Status != "success" {
		t.Fatalf("retained rollback %+v %v", result, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != before {
		t.Fatalf("restored bytes %q %v", raw, err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0640 {
		t.Fatalf("mode changed %v", info.Mode())
	}
}
func TestToolMalformedJSONAndDuplicateResourceName(t *testing.T) {
	s, doc, target := toolFixture(t, "claude")
	ctx := context.Background()
	if _, err := s.SaveMCPServer(ctx, SaveMCPServerRequest{Revision: doc.Revision, Server: MCPServer{Name: "sample", Transport: "http", URL: "https://example.test/mcp"}}); err == nil {
		t.Fatal("duplicate name accepted")
	}
	path := filepath.Join(os.Getenv("HOME"), ".claude.json")
	if err := os.WriteFile(path, []byte(`{"mcpServers": [}`), 0600); err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blockers) == 0 {
		t.Fatal("malformed native JSON not blocked")
	}
	if _, err := s.ImportToolMCPServers(ctx, ImportToolMCPServersRequest{Revision: doc.Revision, TargetID: target.ID, Tool: "claude"}); err == nil {
		t.Fatal("malformed native import accepted")
	}
}
func TestToolNativeLiteralCodecs(t *testing.T) {
	server := MCPServer{ID: "http", Name: "remote", Transport: "http", URL: "https://example.test/mcp", Headers: map[string]string{"Authorization": "Bearer literal"}}
	for _, tool := range []string{"codex", "claude", "antigravity"} {
		t.Run(tool, func(t *testing.T) {
			var data []byte
			var err error
			if tool == "codex" {
				data, err = mergeToolTOML([]byte("# preserve this comment\nmodel = 'existing'\n\n[mcp_servers.untouched]\ncommand = 'keep'\n\n[mcp_servers.remote]\nurl = 'https://old.test'\n[mcp_servers.remote.http_headers]\nOld = 'drop'\n\n[features]\nfoo = true\n"), []MCPServer{server})
				if !strings.Contains(string(data), "# preserve this comment\nmodel = 'existing'") || !strings.Contains(string(data), "[features]\nfoo = true") {
					t.Fatal("unrelated TOML bytes lost")
				}
			} else {
				data, err = mergeToolJSON([]byte(`{"unrelated":{"x":true},"mcpServers":{"untouched":{"command":"keep"}}}`), nil, []MCPServer{server}, tool)
			}
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := decodeNativeMCP(data, tool)
			if err != nil {
				t.Fatal(err)
			}
			if len(parsed) != 2 {
				t.Fatalf("entries: %+v", parsed)
			}
			var remote MCPServer
			for _, p := range parsed {
				if p.Name == "remote" {
					remote = p
				}
			}
			if remote.URL != server.URL || remote.Headers["Authorization"] != "Bearer literal" {
				t.Fatalf("HTTP lost: %+v", remote)
			}
			if tool == "antigravity" && !strings.Contains(string(data), `"serverUrl"`) {
				t.Fatal("missing documented Antigravity serverUrl")
			}
		})
	}
}
func TestToolImportDoesNotMutateNative(t *testing.T) {
	s, doc, target := toolFixture(t, "antigravity")
	ctx := context.Background()
	path := filepath.Join(os.Getenv("HOME"), ".gemini", "config", "mcp_config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	native := `{"mcpServers":{"imported":{"serverUrl":"https://example.test/mcp","headers":{"X-Token":"literal"}}},"other":true}`
	if err := os.WriteFile(path, []byte(native), 0600); err != nil {
		t.Fatal(err)
	}
	updated, err := s.ImportToolMCPServers(ctx, ImportToolMCPServersRequest{Revision: doc.Revision, TargetID: target.ID, Tool: "antigravity"})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Config.Resources.MCPServers) != 2 {
		t.Fatal("import missing")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != native {
		t.Fatal("import changed native file")
	}
	if _, err := s.ImportToolMCPServers(ctx, ImportToolMCPServersRequest{Revision: doc.Revision, TargetID: target.ID, Tool: "antigravity"}); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale import: %v", err)
	}
}
func TestToolUnsupportedSettingsAndSystemScope(t *testing.T) {
	s, doc, _ := toolFixture(t, "codex")
	ctx := context.Background()
	for _, target := range []string{SystemTargetID, "missing"} {
		plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target, PresetID: doc.Config.Presets[0].ID, Tool: "codex"})
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Blockers) == 0 {
			t.Fatalf("unsupported scope accepted: %s", target)
		}
	}
	updated, err := s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Tools: map[string]ToolConfiguration{"codex": {Settings: map[string]json.RawMessage{"model": json.RawMessage(`"bad"`)}}}})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: UserTargetID, PresetID: updated.Config.Presets[0].ID, Tool: "codex"})
	if err != nil || len(plan.Blockers) == 0 {
		t.Fatalf("unsupported tool setting accepted %+v %v", plan, err)
	}
}

func TestToolDuplicateJSONKeysBlockPreview(t *testing.T) {
	for _, native := range []string{`{"account":1,"account":2}`, `{"mcpServers":{"dup":{"command":"one"},"dup":{"command":"two"}}}`} {
		if _, err := mergeToolJSON([]byte(native), nil, []MCPServer{{ID: "x", Name: "x", Transport: "stdio", Command: "literal"}}, "claude"); err == nil {
			t.Fatalf("ambiguous native JSON accepted: %s", native)
		}
	}
}
func TestToolDirectoryPathsAndMissingTarget(t *testing.T) {
	s, doc, _ := toolFixture(t, "antigravity")
	ctx := context.Background()
	project := toolTempDir(t)
	added, err := s.AddTarget(ctx, AddTargetRequest{Revision: doc.Revision, Path: project})
	if err != nil {
		t.Fatal(err)
	}
	var target ManagedTarget
	for _, v := range added.Config.Targets {
		if v.Kind == TargetDirectory {
			target = v
		}
	}
	plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: added.Config.Presets[0].ID, Tool: "antigravity"})
	if err != nil || len(plan.Blockers) > 0 {
		t.Fatalf("project plan: %+v %v", plan, err)
	}
	if plan.Files[0].Path != filepath.Join(project, ".agents", "mcp_config.json") {
		t.Fatal("undocumented project path")
	}
	if err := os.Remove(project); err != nil {
		t.Fatal(err)
	}
	plan, err = s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: added.Config.Presets[0].ID, Tool: "antigravity"})
	if err != nil || len(plan.Blockers) == 0 {
		t.Fatal("missing directory target must block without recreating target")
	}
}

func TestToolSelectedServerRetainsNativeExtensions(t *testing.T) {
	server := MCPServer{ID: "s", Name: "sample", Transport: "stdio", Command: "new"}
	jsonData, err := mergeToolJSON([]byte(`{"mcpServers":{"sample":{"command":"old","args":["remove"],"env":{"OLD":"remove"},"disabled":true,"tools":{"test":{"eager":true,"quota":9007199254740993,"factor":1.234567890123456789}}}}}`), nil, []MCPServer{server}, "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(jsonData), `"disabled": true`) || strings.Contains(string(jsonData), `"OLD"`) {
		t.Fatal("native extension lost or old managed field preserved")
	}
	if !strings.Contains(string(jsonData), `"quota": 9007199254740993`) || !strings.Contains(string(jsonData), `"factor": 1.234567890123456789`) {
		t.Fatalf("native extension number rounded: %s", jsonData)
	}
	tomlData, err := mergeToolTOML([]byte("[mcp_servers.sample]\ncommand='old'\nargs=['remove']\nenabled=false\nstartup_timeout_sec=40\n"), []MCPServer{server})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tomlData), "enabled = false") || strings.Contains(string(tomlData), "remove") {
		t.Fatalf("native extension lost or old field preserved: %s", tomlData)
	}
}

func TestToolCodecsApplyExactAndUnmanagedMCPPolicies(t *testing.T) {
	selected := MCPServer{ID: "selected", Name: "selected", Transport: "stdio", Command: "new"}
	jsonNative := []byte(`{"account":{"keep":true},"mcpServers":{"selected":{"command":"old","disabled":true},"remove":{"command":"remove"}}}`)

	exactJSON, err := mergeToolJSONPolicy(jsonNative, nil, []MCPServer{selected}, "claude", MCPPolicyExact)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(exactJSON), `"remove"`) || !strings.Contains(string(exactJSON), `"disabled": true`) || !strings.Contains(string(exactJSON), `"account"`) {
		t.Fatalf("exact JSON result = %s", exactJSON)
	}
	emptyJSON, err := mergeToolJSONPolicy(jsonNative, nil, []MCPServer{}, "claude", MCPPolicyExact)
	if err != nil || strings.Contains(string(emptyJSON), `"mcpServers"`) || !strings.Contains(string(emptyJSON), `"account"`) {
		t.Fatalf("exact empty JSON result = %s, %v", emptyJSON, err)
	}
	unmanagedJSON, err := mergeToolJSONPolicy(jsonNative, nil, nil, "claude", MCPPolicyUnmanaged)
	if err != nil || !strings.Contains(string(unmanagedJSON), `"remove"`) || !strings.Contains(string(unmanagedJSON), `"selected"`) {
		t.Fatalf("unmanaged JSON result = %s, %v", unmanagedJSON, err)
	}

	tomlNative := []byte("model = 'keep'\n\n[mcp_servers.selected]\ncommand = 'old'\ndisabled = true\n\n[mcp_servers.remove]\ncommand = 'remove'\n\n[features]\nkeep = true\n")
	exactTOML, err := mergeToolTOMLPolicy(tomlNative, []MCPServer{selected}, MCPPolicyExact)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(exactTOML), "mcp_servers.remove") || !strings.Contains(string(exactTOML), "disabled = true") || !strings.Contains(string(exactTOML), "[features]") {
		t.Fatalf("exact TOML result = %s", exactTOML)
	}
	emptyTOML, err := mergeToolTOMLPolicy(tomlNative, []MCPServer{}, MCPPolicyExact)
	if err != nil || strings.Contains(string(emptyTOML), "mcp_servers.") || !strings.Contains(string(emptyTOML), "[features]") {
		t.Fatalf("exact empty TOML result = %s, %v", emptyTOML, err)
	}
	unmanagedTOML, err := mergeToolTOMLPolicy(tomlNative, nil, MCPPolicyUnmanaged)
	if err != nil || string(unmanagedTOML) != string(tomlNative) {
		t.Fatalf("unmanaged TOML changed = %s, %v", unmanagedTOML, err)
	}
}

func TestToolRollbackRemovesOnlyCreatedEmptyParents(t *testing.T) {
	s, doc, target := toolFixture(t, "antigravity")
	ctx := context.Background()
	plan, err := s.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "antigravity"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.ApplyToolPlan(ctx, plan)
	if err != nil {
		t.Fatal(err)
	}
	result, err = s.RollbackTool(ctx, result.ID)
	if err != nil || result.Status != "success" {
		t.Fatalf("rollback %+v %v", result, err)
	}
	if _, err := os.Lstat(filepath.Join(os.Getenv("HOME"), ".gemini")); !os.IsNotExist(err) {
		t.Fatalf("created parent remains: %v", err)
	}
}

func TestToolClaudeConfigDirAndMCPValidation(t *testing.T) {
	s, doc, target := toolFixture(t, "claude")
	custom := filepath.Join(os.Getenv("HOME"), "claude-work")
	t.Setenv("CLAUDE_CONFIG_DIR", custom)
	plan, err := s.PlanTool(context.Background(), ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "claude"})
	if err != nil || len(plan.Blockers) > 0 || plan.Files[0].Path != filepath.Join(custom, ".claude.json") {
		t.Fatalf("custom Claude config path %+v %v", plan, err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "relative")
	plan, err = s.PlanTool(context.Background(), ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "claude"})
	if err != nil || len(plan.Blockers) == 0 {
		t.Fatal("relative config home must block")
	}
	for _, server := range []MCPServer{{ID: "x", Name: "x", Transport: "stdio", Command: "literal", Env: map[string]string{"BAD-KEY": "x"}}, {ID: "x", Name: "x", Transport: "stdio", Command: "literal", Env: map[string]string{"OK": "multi\nline"}}, {ID: "x", Name: "x", Transport: "http", URL: "https://example.test/mcp", Headers: map[string]string{"Bad Header": "value"}}, {ID: "x", Name: "x", Transport: "http", URL: "https://example.test/mcp", Headers: map[string]string{"X-Token": "value\r\nInjected: true"}}} {
		if validateMCPServer(server) == nil {
			t.Fatalf("invalid native resource accepted: %+v", server)
		}
	}
}

// Inject at the context cancellation boundary already used by native reads.
// This places an outside edit after rollback preflight and before its fresh read.
type toolRollbackInterleavingContext struct {
	context.Context
	reads       int
	triggerRead int
	edit        func()
}

func (c *toolRollbackInterleavingContext) Err() error {
	pc, _, _, _ := runtime.Caller(1)
	if function := runtime.FuncForPC(pc); function != nil && strings.HasSuffix(function.Name(), ".readNativeSettings") {
		c.reads++
		trigger := c.triggerRead
		if trigger == 0 {
			trigger = 3
		}
		if c.reads == trigger {
			c.edit()
		}
	}
	return c.Context.Err()
}
func TestToolRollbackRejectsOutsideEditAfterPreflight(t *testing.T) {
	for _, existed := range []bool{false, true} {
		t.Run(fmt.Sprint(existed), func(t *testing.T) {
			s, doc, target := toolFixture(t, "claude")
			path := filepath.Join(os.Getenv("HOME"), ".claude.json")
			if existed {
				if err := os.WriteFile(path, []byte(`{"account":"original"}`), 0600); err != nil {
					t.Fatal(err)
				}
			}
			plan, err := s.PlanTool(context.Background(), ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "claude"})
			if err != nil {
				t.Fatal(err)
			}
			result, err := s.ApplyToolPlan(context.Background(), plan)
			if err != nil {
				t.Fatal(err)
			}
			outside := `{"outside":"must survive rollback"}`
			var editErr error
			ctx := &toolRollbackInterleavingContext{Context: context.Background(), edit: func() { editErr = os.WriteFile(path, []byte(outside), 0600) }}
			_, err = s.RollbackTool(ctx, result.ID)
			if editErr != nil {
				t.Fatal(editErr)
			}
			if ctx.reads < 3 {
				t.Fatal("interleaving edit did not run")
			}
			if !IsCode(err, ErrStalePlan) {
				t.Fatalf("outside edit accepted: %v", err)
			}
			actual, readErr := os.ReadFile(path)
			if readErr != nil || string(actual) != outside {
				t.Fatalf("outside edit overwritten: %q %v", actual, readErr)
			}
		})
	}
}

func TestToolRollbackSnapshotUsesCanonicalMode(t *testing.T) {
	file := ToolFilePlan{Path: "native", BeforeMode: 0600, BeforeFingerprint: NativeFileStateFingerprint(false, 0, nil), AfterContent: "published"}
	for _, mode := range []os.FileMode{0600, 0666, 0400} {
		actual := NativeFileStateFingerprint(true, mode, []byte(file.AfterContent))
		snapshot := Snapshot{Fingerprint: actual}
		err := validateToolRollbackSnapshot(file, snapshot)
		wantAccepted := actual == NativeFileStateFingerprint(true, 0600, []byte(file.AfterContent))
		if (err == nil) != wantAccepted {
			t.Fatalf("mode %o canonical acceptance: %v", mode, err)
		}
		if runtime.GOOS == "windows" && mode == 0666 && err != nil {
			t.Fatalf("Windows writable mode must match requested 0600: %v", err)
		}
	}
}

type toolNativeLockAttemptContext struct {
	context.Context
	once      sync.Once
	attempted chan struct{}
}

func (c *toolNativeLockAttemptContext) Done() <-chan struct{} {
	c.observeNativeAttempt()
	return c.Context.Done()
}
func (c *toolNativeLockAttemptContext) Err() error { c.observeNativeAttempt(); return c.Context.Err() }
func (c *toolNativeLockAttemptContext) observeNativeAttempt() {
	pcs := make([]uintptr, 24)
	n := runtime.Callers(1, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		if strings.HasSuffix(frame.Function, ".lockTransactionFiles") {
			c.once.Do(func() { close(c.attempted) })
			break
		}
		if !more {
			break
		}
	}
}
func toolApplyWaitingOnNative(t *testing.T, s *Service, plan ToolPlan) (func(), <-chan error) {
	t.Helper()
	_, unlock, err := AcquireAdapterTransaction(context.Background(), []Target{{Adapter: "codex", ID: "native:user:codex", ConfigPath: plan.Files[0].Path}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	observed := &toolNativeLockAttemptContext{Context: ctx, attempted: make(chan struct{})}
	done := make(chan error, 1)
	go func() { _, err := s.ApplyToolPlan(observed, plan); done <- err }()
	select {
	case <-observed.attempted:
	case <-time.After(time.Second):
		cancel()
		unlock()
		<-done
		t.Fatal("tool apply did not attempt native lock")
	}
	return func() { cancel(); unlock() }, done
}
func TestToolNativeLockWaitDoesNotHoldConfigLock(t *testing.T) {
	s, doc, target := toolFixture(t, "codex")
	plan, err := s.PlanTool(context.Background(), ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	release, done := toolApplyWaitingOnNative(t, s, plan)
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	if _, err := s.store.Load(ctx); err != nil {
		t.Fatalf("native lock wait held config lock: %v", err)
	}
	release()
	<-done
}
func TestToolParentAppearingWhileWaitingMakesPlanStale(t *testing.T) {
	s, doc, target := toolFixture(t, "codex")
	plan, err := s.PlanTool(context.Background(), ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	_, unlock, err := AcquireAdapterTransaction(context.Background(), []Target{{Adapter: "codex", ID: "native:user:codex", ConfigPath: plan.Files[0].Path}})
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx := &toolNativeLockAttemptContext{Context: context.Background(), attempted: make(chan struct{})}
	done := make(chan error, 1)
	go func() { _, err := s.ApplyToolPlan(ctx, plan); done <- err }()
	select {
	case <-ctx.attempted:
	case <-time.After(time.Second):
		t.Fatal("tool apply did not attempt native lock")
	}
	if err := os.Mkdir(filepath.Dir(plan.Files[0].Path), 0700); err != nil {
		t.Fatal(err)
	}
	unlock()
	if err := <-done; !IsCode(err, ErrStalePlan) {
		t.Fatalf("parent appeared during native lock wait: %v", err)
	}
	if _, err := os.Lstat(plan.Files[0].Path); !os.IsNotExist(err) {
		t.Fatalf("native file was published after parent changed: %v", err)
	}
}

func TestToolClaudeFilesShareCreatedConfigParent(t *testing.T) {
	s, doc, target := toolFixture(t, "claude")
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(os.Getenv("HOME"), "claude-work"))
	updated, err := s.SavePreset(context.Background(), SavePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Tools: map[string]ToolConfiguration{"claude": {Settings: map[string]json.RawMessage{"model": json.RawMessage(`"claude-test"`)}, MCPServerIDs: doc.Config.Presets[0].Tools["claude"].MCPServerIDs}}})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlanTool(context.Background(), ToolPlanRequest{TargetID: target.ID, PresetID: updated.Config.Presets[0].ID, Tool: "claude"})
	if err != nil || len(plan.Files) != 2 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	result, err := s.ApplyToolPlan(context.Background(), plan)
	if err != nil || result.Status != "success" {
		t.Fatalf("shared parent publication %+v %v", result, err)
	}
	result, err = s.RollbackTool(context.Background(), result.ID)
	if err != nil || result.Status != "success" {
		t.Fatalf("shared parent rollback %+v %v", result, err)
	}
}

func TestToolParentAppearingAfterPreflightBlocksPublication(t *testing.T) {
	s, doc, target := toolFixture(t, "codex")
	plan, err := s.PlanTool(context.Background(), ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	var editErr error
	parent := filepath.Dir(plan.Files[0].Path)
	ctx := &toolRollbackInterleavingContext{Context: context.Background(), triggerRead: 2, edit: func() { editErr = os.Mkdir(parent, 0700) }}
	result, err := s.ApplyToolPlan(ctx, plan)
	if editErr != nil || err != nil {
		t.Fatalf("publication errors %v %v", editErr, err)
	}
	if result.Status != "partial" || len(result.Files) != 1 || !strings.Contains(result.Files[0].Error, "native parent changed") {
		t.Fatalf("outside parent creation accepted %+v", result)
	}
	if _, err := os.Lstat(plan.Files[0].Path); !os.IsNotExist(err) {
		t.Fatalf("native file appeared: %v", err)
	}
	if _, err := s.RollbackTool(context.Background(), result.ID); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		t.Fatalf("rollback removed outside parent: %v", err)
	}
}
