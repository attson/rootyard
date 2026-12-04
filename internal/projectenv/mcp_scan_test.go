package projectenv

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestResourceScanImportsMCPAcrossToolsAndScopes(t *testing.T) {
	s, doc := targetTestService(t)
	home := os.Getenv("HOME")
	paths := map[string]string{
		filepath.Join(home, ".codex", "config.toml"):                "[mcp_servers.codex_user]\ncommand = 'never-run'\nargs = ['a=b', '']\n",
		filepath.Join(home, ".claude.json"):                         `{"mcpServers":{"claude_user":{"command":"never-run"}}}`,
		filepath.Join(home, ".gemini", "config", "mcp_config.json"): `{"mcpServers":{"agy_user":{"serverUrl":"https://example.test/mcp"}}}`,
	}
	directory := targetTestDirectory(t)
	paths[filepath.Join(directory, ".mcp.json")] = `{"mcpServers":{"project":{"command":"never-run"}}}`
	paths[filepath.Join(directory, ".codex", "config.toml")] = "[mcp_servers.codex_project]\ncommand = 'never-run'\n"
	paths[filepath.Join(directory, ".agents", "mcp_config.json")] = `{"mcpServers":{"agy_project":{"serverUrl":"https://example.test/project"}}}`
	for path, content := range paths {
		artifactWrite(t, filepath.Dir(path), filepath.Base(path), content, 0600)
	}
	doc, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: directory})
	if err != nil {
		t.Fatal(err)
	}
	request := ResourceScanRequest{Revision: doc.Revision, IncludeUser: true, TargetIDs: []string{doc.Config.Targets[2].ID}, Roots: []string{directory}}
	result := scanResources(t, s, request)
	after, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Config.Resources.MCPServers) != 6 {
		t.Fatalf("MCP count = %d, want 6", len(after.Config.Resources.MCPServers))
	}
	var raw struct {
		Imported []MCPServer `json:"mcpImported"`
		Existing []MCPServer `json:"mcpExisting"`
	}
	data, _ := json.Marshal(result)
	_ = json.Unmarshal(data, &raw)
	if len(raw.Imported) != 6 || len(raw.Existing) != 0 {
		t.Fatalf("MCP results = %+v", raw)
	}
	request.Revision = after.Revision
	repeated := scanResources(t, s, request)
	data, _ = json.Marshal(repeated)
	_ = json.Unmarshal(data, &raw)
	if len(raw.Imported) != 0 || len(raw.Existing) != 6 {
		t.Fatalf("repeat = %+v", raw)
	}
	for path, content := range paths {
		bytes, err := os.ReadFile(path)
		if err != nil || string(bytes) != content {
			t.Fatalf("native file changed: %s", path)
		}
	}
}

func TestResourceScanMCPHonorsScopeDepthAndPreservesConflicts(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	artifactWrite(t, root, ".mcp.json", `{"mcpServers":{"shared":{"command":"native"}}}`, 0600)
	artifactWrite(t, filepath.Join(root, "child", ".agents"), "mcp_config.json", `{"mcpServers":{"child":{"serverUrl":"https://example.test/mcp"}}}`, 0600)
	artifactWrite(t, filepath.Join(root, "child", "deep"), ".mcp.json", `{"mcpServers":{"too_deep":{"command":"skip"}}}`, 0600)
	artifactWrite(t, os.Getenv("HOME"), ".claude.json", `{"mcpServers":{"user_excluded":{"command":"skip"}}}`, 0600)
	doc, err := s.SaveMCPServer(context.Background(), SaveMCPServerRequest{Revision: doc.Revision, Server: MCPServer{Name: "shared", Transport: "stdio", Command: "saved"}})
	if err != nil {
		t.Fatal(err)
	}
	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}, MaxDepth: 1})
	after, _ := s.GetDocument(context.Background())
	servers := after.Config.Resources.MCPServers
	if len(servers) != 2 || servers[0].Command != "saved" || servers[1].Name != "child" {
		t.Fatalf("scope/conflict = %+v", servers)
	}
	data, _ := json.Marshal(result)
	var raw struct {
		Warnings []Issue `json:"mcpWarnings"`
	}
	_ = json.Unmarshal(data, &raw)
	if len(raw.Warnings) != 1 {
		t.Fatalf("conflict warnings = %+v", raw.Warnings)
	}
	if got := directoryScanPaths(after.Config); !reflect.DeepEqual(got, []string{root, filepath.Join(root, "child")}) {
		t.Fatalf("MCP directories missing from repository status or traversal depth exceeded: %v", got)
	}
}

func TestResourceScanMCPContinuesAfterMalformedOrLinkedConfiguration(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	artifactWrite(t, root, ".mcp.json", `{"mcpServers":`, 0600)
	artifactWrite(t, filepath.Join(root, ".agents"), "mcp_config.json", `{"mcpServers":{"valid":{"command":"never-run"},"invalid":{"command":""}}}`, 0600)
	external := targetTestDirectory(t)
	artifactWrite(t, external, "config.toml", "[mcp_servers.linked]\ncommand='skip'\n", 0600)
	if err := os.Symlink(external, filepath.Join(root, ".codex")); err != nil {
		t.Skip(err)
	}
	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}, MaxDepth: 1})
	after, _ := s.GetDocument(context.Background())
	if len(after.Config.Resources.MCPServers) != 1 || after.Config.Resources.MCPServers[0].Name != "valid" {
		t.Fatalf("valid sibling lost: %+v", after.Config.Resources.MCPServers)
	}
	data, _ := json.Marshal(result)
	var raw struct {
		Warnings []Issue `json:"mcpWarnings"`
	}
	_ = json.Unmarshal(data, &raw)
	if len(raw.Warnings) < 3 {
		t.Fatalf("warnings = %+v", raw.Warnings)
	}
}

func TestResourceScanMCPStaleAndCancellationPublishNothing(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	artifactWrite(t, root, ".mcp.json", `{"mcpServers":{"valid":{"command":"never-run"}}}`, 0600)
	_, err := s.ScanResources(context.Background(), ResourceScanRequest{Revision: "stale", Roots: []string{root}}, nil)
	if !IsCode(err, ErrEnvironmentStale) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	_, err = s.ScanResources(ctx, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}, func(ScanProgress) { cancel() })
	if err == nil {
		t.Fatal("cancellation ignored")
	}
	after, _ := s.GetDocument(context.Background())
	if !reflect.DeepEqual(after.Config.Resources.MCPServers, doc.Config.Resources.MCPServers) {
		t.Fatal("canceled scan published MCP")
	}
	if len(directoryScanPaths(after.Config)) != 0 {
		t.Fatal("canceled scan registered a directory")
	}
}

func TestResourceScanMCPRejectsRevisionChangedDuringDiscovery(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	artifactWrite(t, root, ".mcp.json", `{"mcpServers":{"valid":{"command":"never-run"}}}`, 0600)
	changed := false
	_, err := s.ScanResources(context.Background(), ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}, func(progress ScanProgress) {
		if changed || progress.Path != filepath.Join(root, ".mcp.json") {
			return
		}
		changed = true
		name := "Concurrent edit"
		if _, err := s.SavePreset(context.Background(), SavePresetRequest{Revision: doc.Revision, Name: &name}); err != nil {
			t.Fatal(err)
		}
	})
	if !changed || !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	after, _ := s.GetDocument(context.Background())
	if len(after.Config.Resources.MCPServers) != 0 || len(after.Config.Presets) != 1 {
		t.Fatal("stale scan changed environment")
	}
	if len(directoryScanPaths(after.Config)) != 0 {
		t.Fatal("stale scan registered a directory")
	}
}

func TestResourceScanMCPHonorsCustomClaudeDirectory(t *testing.T) {
	s, doc := targetTestService(t)
	custom := targetTestDirectory(t)
	t.Setenv("CLAUDE_CONFIG_DIR", custom)
	artifactWrite(t, custom, ".claude.json", `{"mcpServers":{"custom":{"command":"never-run"}}}`, 0600)
	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, IncludeUser: true})
	if len(result.MCPImported) != 1 || result.MCPImported[0].Name != "custom" {
		t.Fatalf("custom source = %+v", result.MCPImported)
	}
}
