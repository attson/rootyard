package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEstimateTextTokensMultilingual(t *testing.T) {
	for _, tc := range []struct {
		text string
		want int
	}{{"", 0}, {"abcd", 1}, {"abcde", 2}, {"中文", 3}, {"a中", 2}, {"🙂", 2}, {"é", 1}, {"日本語", 5}} {
		if got := EstimateTextTokens(tc.text); got != tc.want {
			t.Errorf("%q = %d, want %d", tc.text, got, tc.want)
		}
	}
}

func tokenTestSkill(t *testing.T, s *Service) SkillResource {
	t.Helper()
	source := artifactFixture(t)
	artifactWrite(t, source, "reference.txt", "中文 additional", 0644)
	artifactWrite(t, source, "image.bin", string([]byte{0, 1, 0xff}), 0644)
	resource, _, err := NewSkillArtifactStore(s.store.paths).Import(context.Background(), source, nil)
	if err != nil {
		t.Fatal(err)
	}
	return resource
}
func tokenSave(t *testing.T, s *Service, doc Document, fn func(*Config)) Document {
	t.Helper()
	next, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error { fn(cfg); return nil })
	if err != nil {
		t.Fatal(err)
	}
	return next
}

func TestEstimateTokensSkillSplitBinaryAndReadOnly(t *testing.T) {
	s, doc := targetTestService(t)
	resource := tokenTestSkill(t, s)
	doc = tokenSave(t, s, doc, func(cfg *Config) { cfg.Resources.Skills = []SkillResource{resource} })
	before, _ := os.ReadFile(s.store.paths.Config)
	got, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{Revision: doc.Revision, SkillIDs: []string{resource.ID, resource.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != doc.Revision || got.Method != "local-text-v1" || len(got.Skills) != 1 {
		t.Fatalf("result %+v", got)
	}
	skill := got.Skills[0]
	if !skill.Complete || skill.EntryTokens != 7 || skill.BodyTokens != 3 || skill.AdditionalTokens != 6 || skill.TextFiles != 2 || skill.SkippedFiles != 1 {
		t.Fatalf("split %+v", skill)
	}
	after, _ := os.ReadFile(s.store.paths.Config)
	if string(before) != string(after) {
		t.Fatal("estimate changed configuration")
	}
	if _, err := os.Stat(s.store.targetPaths.UserSkills); !os.IsNotExist(err) {
		t.Fatalf("native directory changed: %v", err)
	}
	if len(s.toolPlans) != 0 {
		t.Fatal("estimate registered native authorization")
	}
}

func TestEstimateTokensUnavailableStaleCancelAndUnknown(t *testing.T) {
	s, doc := targetTestService(t)
	resource := tokenTestSkill(t, s)
	doc = tokenSave(t, s, doc, func(cfg *Config) { cfg.Resources.Skills = []SkillResource{resource} })
	for _, kind := range []string{"tampered", "missing", "link"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(s.store.paths.Skills, resource.ID, "reference.txt")
			original, _ := os.ReadFile(path)
			defer os.WriteFile(path, original, 0644)
			switch kind {
			case "tampered":
				os.WriteFile(path, []byte("secret changed"), 0644)
			case "missing":
				os.Remove(path)
			case "link":
				os.Remove(path)
				os.Symlink(filepath.Join(t.TempDir(), "secret"), path)
				defer os.Remove(path)
			}
			got, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{SkillIDs: []string{resource.ID}})
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Skills) != 1 || got.Skills[0].Complete || got.Skills[0].Error == "" || strings.Contains(got.Skills[0].Error, "secret") {
				t.Fatalf("unavailable %+v", got)
			}
		})
	}
	if _, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{Revision: "stale"}); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.EstimateTokens(ctx, TokenEstimateRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{TargetID: "missing"}); !IsCode(err, ErrTargetNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{SkillIDs: []string{"missing"}}); !IsCode(err, ErrSkillNotFound) {
		t.Fatalf("unknown Skill: %v", err)
	}
	ids := make([]string, 257)
	if _, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{SkillIDs: ids}); err == nil {
		t.Fatal("unbounded selection")
	}
	_ = doc
}

func TestEstimateTargetResolutionExactReferencesAndCredentials(t *testing.T) {
	s, doc := targetTestService(t)
	resource := tokenTestSkill(t, s)
	root := targetTestDirectory(t)
	path := filepath.Join(root, "repo")
	if err := os.Mkdir(path, 0755); err != nil {
		t.Fatal(err)
	}
	poolModel := PoolItem{ID: "pool_model", Adapter: AdapterCodex, Field: "model", Value: "exact-model", CreatedAt: "2026-12-03T00:00:00Z", UpdatedAt: "2026-12-03T00:00:00Z"}
	tool := func(model string) ToolConfiguration {
		return ToolConfiguration{Settings: map[string]json.RawMessage{"model": json.RawMessage(`"` + model + `"`)}}
	}
	doc = tokenSave(t, s, doc, func(cfg *Config) {
		cfg.Resources.Skills = []SkillResource{resource}
		cfg.Resources.Settings = []PoolItem{poolModel}
		cfg.Resources.MCPServers = []MCPServer{{ID: "mcp_http", Name: "remote", Transport: "http", URL: "https://example.com/service?secret=hidden", Headers: map[string]string{"Authorization": "secret"}}}
		cfg.Presets = []Preset{{ID: "preset_outer", Name: "Outer", SkillIDs: []string{resource.ID}, Codex: FieldMap{"model": {Mode: ModeSet, PoolItemID: poolModel.ID}}, Tools: map[string]ToolConfiguration{"claude": tool("outer")}}, {ID: "preset_explicit", Name: "Explicit", Tools: map[string]ToolConfiguration{"claude": tool("explicit")}}}
		cfg.Defaults = LayerConfig{Codex: FieldMap{"web_search": {Mode: ModeSet, Value: "live"}}, Tools: map[string]ToolConfiguration{"antigravity": tool("gemini")}}
		cfg.Rules = []Rule{{ID: "rule_outer", Name: "Outer", Path: root, Recursive: true, PresetID: "preset_outer"}, {ID: "rule_inner", Name: "Inner", Path: path, Tools: map[string]ToolConfiguration{"claude": {Settings: map[string]json.RawMessage{"model": json.RawMessage(`"inner"`), "ANTHROPIC_API_KEY": json.RawMessage(`"secret"`)}, MCPServerIDs: []string{"mcp_http"}}}}}
		cfg.Targets = append(cfg.Targets, ManagedTarget{ID: "target_repo", Kind: TargetDirectory, Path: path, CreatedAt: "2026-12-03T00:00:00Z"})
	})
	got, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{TargetID: "target_repo"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Target == nil || !got.Target.Managed || got.Target.PresetID != "preset_outer" || got.Target.SkillCount != 1 || !got.Target.Complete || len(got.Target.Clients) != 3 {
		t.Fatalf("effective %+v", got)
	}
	original := got.Target.ConfigTokens
	// Secret-only changes must leave every count unchanged; pool cache cannot override exact IDs.
	doc = tokenSave(t, s, doc, func(cfg *Config) {
		cfg.Resources.MCPServers[0].URL = "https://example.com/service?entirely=different"
		cfg.Resources.MCPServers[0].Headers["Authorization"] = strings.Repeat("credential", 1000)
		cfg.Rules[1].Tools["claude"].Settings["ANTHROPIC_API_KEY"] = json.RawMessage(`"` + strings.Repeat("secret", 1000) + `"`)
		cfg.Presets[0].Codex["model"] = FieldIntent{Mode: ModeSet, PoolItemID: poolModel.ID}
		cfg.Presets[0].LaunchEnv = map[string]string{"TOKEN": strings.Repeat("secret", 1000)}
	})
	got, err = s.EstimateTokens(context.Background(), TokenEstimateRequest{TargetID: "target_repo"})
	if err != nil || got.Target.ConfigTokens != original {
		t.Fatalf("credentials/cache affected result %+v %v", got, err)
	}
	doc = tokenSave(t, s, doc, func(cfg *Config) { cfg.Targets[len(cfg.Targets)-1].PresetID = "preset_explicit" })
	got, err = s.EstimateTokens(context.Background(), TokenEstimateRequest{TargetID: "target_repo"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Target.PresetID != "preset_explicit" || got.Target.SkillCount != 0 || len(got.Target.Clients) != 1 || got.Target.Clients[0].Tool != "claude" {
		t.Fatalf("explicit binding leaked layers %+v", got)
	}
	got, err = s.EstimateTokens(context.Background(), TokenEstimateRequest{TargetID: SystemTargetID})
	if err != nil || got.Target.Managed {
		t.Fatalf("unmanaged %+v %v", got, err)
	}
}

func TestEstimateTargetUsesUserSkillSourceIndependentlyFromPreset(t *testing.T) {
	s, doc := targetTestService(t)
	resource := tokenTestSkill(t, s)
	doc = tokenSave(t, s, doc, func(cfg *Config) {
		cfg.Resources.Skills = []SkillResource{resource}
		cfg.Presets = []Preset{{ID: "preset_tools", Name: "Tools", SkillIDs: []string{}, Tools: map[string]ToolConfiguration{
			"claude": {Settings: map[string]json.RawMessage{"model": json.RawMessage(`"sonnet"`)}},
		}}}
		cfg.Targets[0].PresetID = "preset_tools"
		cfg.Targets[0].SkillSource = &ResourceSelection{Mode: ResourceSelectionCustom, ResourceIDs: []string{resource.ID}}
	})

	custom, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{TargetID: UserTargetID})
	if err != nil {
		t.Fatal(err)
	}
	if custom.Target == nil || custom.Target.PresetID != "preset_tools" || custom.Target.SkillCount != 1 || len(custom.Skills) != 1 || custom.Skills[0].SkillID != resource.ID || len(custom.Target.Clients) != 1 {
		t.Fatalf("custom Skill estimate = %+v", custom)
	}

	doc, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{
		Revision: doc.Revision, ID: UserTargetID,
		SkillSource: &ResourceSelection{Mode: ResourceSelectionUnmanaged, ResourceIDs: []string{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	unmanaged, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{Revision: doc.Revision, TargetID: UserTargetID})
	if err != nil {
		t.Fatal(err)
	}
	if unmanaged.Target == nil || unmanaged.Target.PresetID != "preset_tools" || unmanaged.Target.SkillCount != 0 || len(unmanaged.Skills) != 0 || len(unmanaged.Target.Clients) != 1 {
		t.Fatalf("unmanaged Skill estimate = %+v", unmanaged)
	}
}

func TestEstimateTargetUsesResolvedUserMCPSource(t *testing.T) {
	config := Config{
		Version: CurrentConfigVersion,
		Resources: Resources{MCPServers: []MCPServer{
			{ID: "mcp_custom", Name: "custom", Transport: "stdio", Command: "custom", Description: "short"},
			{ID: "mcp_inherited", Name: "inherited", Transport: "stdio", Command: "inherited", Description: strings.Repeat("inherited description ", 40)},
		}},
		Presets: []Preset{{
			ID: "work", Name: "Work",
			Tools: map[string]ToolConfiguration{"claude": {MCPServerIDs: []string{"mcp_inherited"}}},
		}},
	}
	target := ManagedTarget{ID: UserTargetID, Kind: TargetUser, PresetID: "work"}

	target.MCPSources = map[string]ResourceSelection{"claude": {Mode: ResourceSelectionCustom, ResourceIDs: []string{"mcp_custom"}}}
	custom, _, err := estimateTargetConfiguration(config, target)
	if err != nil {
		t.Fatal(err)
	}
	target.MCPSources["claude"] = ResourceSelection{Mode: ResourceSelectionInherit}
	inherited, _, err := estimateTargetConfiguration(config, target)
	if err != nil {
		t.Fatal(err)
	}
	target.MCPSources["claude"] = ResourceSelection{Mode: ResourceSelectionUnmanaged}
	unmanaged, _, err := estimateTargetConfiguration(config, target)
	if err != nil {
		t.Fatal(err)
	}
	if custom.ConfigTokens <= 0 || inherited.ConfigTokens <= custom.ConfigTokens {
		t.Fatalf("custom/inherited MCP estimates = %d/%d", custom.ConfigTokens, inherited.ConfigTokens)
	}
	if unmanaged.ConfigTokens != 0 {
		t.Fatalf("unmanaged MCP contributed tokens: %+v", unmanaged)
	}
}

func TestEstimateTokensDoesNotMigrateSavedConfiguration(t *testing.T) {
	s, _ := targetTestService(t)
	data := []byte(`{"version":2,"defaults":{},"presets":[],"rules":[]}`)
	if err := os.MkdirAll(filepath.Dir(s.store.paths.Config), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.store.paths.Config, data, 0600); err != nil {
		t.Fatal(err)
	}
	_, _ = s.EstimateTokens(context.Background(), TokenEstimateRequest{})
	after, err := os.ReadFile(s.store.paths.Config)
	if err != nil || string(after) != string(data) {
		t.Fatalf("read-only estimate migrated configuration: %s %v", after, err)
	}
}

func TestEstimateTokenTreeBudgetsAndCancellation(t *testing.T) {
	s, _ := targetTestService(t)
	resource := tokenTestSkill(t, s)
	open := func() *os.File {
		t.Helper()
		root, err := openSkillReadRoot(s.store.paths)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		artifact, err := openSkillChild(root, resource.ID, true)
		if err != nil {
			t.Fatal(err)
		}
		return artifact
	}
	t.Run("request budget", func(t *testing.T) {
		artifact := open()
		defer artifact.Close()
		remaining := int64(8)
		if _, err := readTokenEstimateTree(context.Background(), artifact, &remaining); err == nil {
			t.Fatal("accepted a request over its remaining budget")
		}
		if remaining < 0 {
			t.Fatalf("budget exceeded: %d", remaining)
		}
	})
	t.Run("artifact budget", func(t *testing.T) {
		path := filepath.Join(s.store.paths.Skills, resource.ID, "too-large.txt")
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = file.Truncate(maxSkillArtifactBytes + 1); err != nil {
			t.Fatal(err)
		}
		file.Close()
		defer os.Remove(path)
		artifact := open()
		defer artifact.Close()
		remaining := maxTokenEstimateBytes
		if _, err := readTokenEstimateTree(context.Background(), artifact, &remaining); err == nil {
			t.Fatal("accepted oversized artifact")
		}
	})
	t.Run("cancel during traversal", func(t *testing.T) {
		artifact := open()
		defer artifact.Close()
		remaining := maxTokenEstimateBytes
		ctx := &tokenCancelContext{Context: context.Background(), after: 5}
		if _, err := readTokenEstimateTree(ctx, artifact, &remaining); !errors.Is(err, context.Canceled) {
			t.Fatalf("mid-read cancellation: %v", err)
		}
		if ctx.calls < 5 {
			t.Fatal("cancellation did not occur during traversal")
		}
	})
}

type tokenCancelContext struct {
	context.Context
	calls, after int
}

func (c *tokenCancelContext) Err() error {
	c.calls++
	if c.calls >= c.after {
		return context.Canceled
	}
	return nil
}

func TestEstimateTokensToolPoolAndWholeClientOverride(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	pool := PoolItem{ID: "pool_claude_model", Adapter: AdapterClaude, Field: "model", Value: "exact-model", CreatedAt: "2026-12-03T00:00:00Z", UpdatedAt: "2026-12-03T00:00:00Z"}
	doc = tokenSave(t, s, doc, func(cfg *Config) {
		cfg.Resources.Settings = []PoolItem{pool}
		cfg.Presets = []Preset{{ID: "preset_tokens", Name: "Tokens", Tools: map[string]ToolConfiguration{"claude": {Settings: map[string]json.RawMessage{"model": json.RawMessage(`"old cached value"`), "language": json.RawMessage(`"long inherited language"`)}, PoolItemIDs: map[string]string{"model": pool.ID}}}}}
		cfg.Rules = []Rule{{ID: "rule_tokens", Name: "Tokens", Path: root, PresetID: "preset_tokens"}}
		cfg.Targets = append(cfg.Targets, ManagedTarget{ID: "target_tokens", Kind: TargetDirectory, Path: root, CreatedAt: "2026-12-03T00:00:00Z"})
	})
	request := TokenEstimateRequest{TargetID: "target_tokens"}
	original, err := s.EstimateTokens(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	doc = tokenSave(t, s, doc, func(cfg *Config) {
		cfg.Presets[0].Tools["claude"].Settings["model"] = json.RawMessage(`"` + strings.Repeat("ignored cache", 500) + `"`)
	})
	same, err := s.EstimateTokens(context.Background(), request)
	if err != nil || same.Target.ConfigTokens != original.Target.ConfigTokens {
		t.Fatalf("cached value overrode exact reference: %+v %v", same, err)
	}
	doc = tokenSave(t, s, doc, func(cfg *Config) {
		cfg.Rules[0].Tools = map[string]ToolConfiguration{"claude": {Settings: map[string]json.RawMessage{"model": json.RawMessage(`"inline"`)}}}
	})
	inline, err := s.EstimateTokens(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	want := 8 // 31 ASCII characters, rounded once.
	if inline.Target.ConfigTokens != want {
		t.Fatalf("whole-client override leaked pool or settings: %d want %d", inline.Target.ConfigTokens, want)
	}
}

func TestEstimateTokensCancellationDoesNotExposeLockPath(t *testing.T) {
	s, _ := targetTestService(t)
	ctx := &tokenCancelContext{Context: context.Background(), after: 2}
	_, err := s.EstimateTokens(ctx, TokenEstimateRequest{})
	if err != context.Canceled {
		t.Fatalf("expected generic cancellation, got %v", err)
	}
}

func TestEstimateTargetCodexRulesWithoutPreset(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	doc = tokenSave(t, s, doc, func(cfg *Config) {
		cfg.Defaults.Codex = FieldMap{"model": {Mode: ModeSet, Value: "default"}}
		cfg.Targets = append(cfg.Targets, ManagedTarget{ID: "target_codex", Kind: TargetDirectory, Path: root, CreatedAt: "2026-12-03T00:00:00Z"})
	})
	result, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{TargetID: "target_codex"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Target.Managed || result.Target.ConfigTokens != 8 || result.Target.PresetID != "" || result.Target.SkillCount != 0 {
		t.Fatalf("default Codex intent omitted: %+v", result.Target)
	}
	tokenSave(t, s, doc, func(cfg *Config) {
		cfg.Rules = []Rule{{ID: "rule_clear", Name: "Clear", Path: root, Codex: FieldMap{"model": {Mode: ModeClear}}}}
	})
	result, err = s.EstimateTokens(context.Background(), TokenEstimateRequest{TargetID: "target_codex"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Target.Managed || result.Target.ConfigTokens != 0 || !result.Target.Complete {
		t.Fatalf("clear-only policy is a managed empty context: %+v", result.Target)
	}
}

func TestEstimateTokensExcludesSensitiveSettingsAndMCPEnvironment(t *testing.T) {
	s, doc := targetTestService(t)
	doc = tokenSave(t, s, doc, func(cfg *Config) {
		cfg.SettingFields = []SettingField{{Adapter: AdapterClaude, Key: "privateSetting", Type: "string", Sensitive: true, Custom: true, Enabled: true}}
		cfg.Resources.MCPServers = []MCPServer{{ID: "mcp_stdio", Name: "local", Transport: "stdio", Command: "does-not-exist-do-not-run", Args: []string{"server.js"}, Env: map[string]string{"PRIVATE_TOKEN": "short"}}}
		cfg.Presets = []Preset{{ID: "preset_private", Name: "Private", LaunchEnv: map[string]string{"PASSWORD": "short"}, Tools: map[string]ToolConfiguration{"claude": {Settings: map[string]json.RawMessage{"model": json.RawMessage(`"claude"`), "env": json.RawMessage(`{"PRIVATE_TOKEN":"short"}`), "privateSetting": json.RawMessage(`"short"`)}, MCPServerIDs: []string{"mcp_stdio"}}}}}
		cfg.Targets[0].PresetID = "preset_private"
		cfg.Targets[0].Git = FieldMap{"user.name": {Mode: ModeSet, Value: "private identity"}}
	})
	first, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{TargetID: UserTargetID})
	if err != nil {
		t.Fatal(err)
	}
	marker := strings.Repeat("NEVER_COUNT_OR_RETURN_THIS_CREDENTIAL", 500)
	tokenSave(t, s, doc, func(cfg *Config) {
		cfg.Presets[0].Tools["claude"].Settings["env"] = json.RawMessage(`{"PRIVATE_TOKEN":"` + marker + `"}`)
		cfg.Presets[0].Tools["claude"].Settings["privateSetting"] = json.RawMessage(`"` + marker + `"`)
		cfg.Resources.MCPServers[0].Env["PRIVATE_TOKEN"] = marker
		cfg.Presets[0].LaunchEnv["PASSWORD"] = marker
		cfg.Targets[0].Git["user.name"] = FieldIntent{Mode: ModeSet, Value: marker}
	})
	second, err := s.EstimateTokens(context.Background(), TokenEstimateRequest{TargetID: UserTargetID})
	if err != nil {
		t.Fatal(err)
	}
	if first.Target.ConfigTokens != second.Target.ConfigTokens {
		t.Fatalf("excluded credential text changed counts: %d => %d", first.Target.ConfigTokens, second.Target.ConfigTokens)
	}
	encoded, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "NEVER_COUNT_OR_RETURN") {
		t.Fatal("credential source returned")
	}
}
