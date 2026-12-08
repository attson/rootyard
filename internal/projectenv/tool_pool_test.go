package projectenv

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestToolPoolTypedValues(t *testing.T) {
	for _, tc := range []struct {
		tool, field, value string
		valid              bool
	}{
		{"claude", "model", "sonnet", true}, {"claude", "alwaysThinkingEnabled", "true", true},
		{"claude", "alwaysThinkingEnabled", `"true"`, false}, {"claude", "env", `{"KEY":"value"}`, true},
		{"claude", "env", `[]`, false}, {"claude", "unknown", "x", false},
		{"antigravity", "modelProvider", "gemini", true}, {"antigravity", "agentMode", "invalid", false},
		{"antigravity", "permissions", `{"allow":["read_file(*)"]}`, true},
		{"codex", "OPENAI_API_KEY", "secret", true},
		{"codex", "OPENAI_API_KEY", "", false},
		{"claude", "ANTHROPIC_AUTH_TOKEN", "   ", false},
		{"antigravity", "GOOGLE_GEMINI_BASE_URL", "", false}, {"claude", "ANTHROPIC_BASE_URL", "https://api.example.com", true},
		{"antigravity", "GOOGLE_GEMINI_BASE_URL", "file:///tmp/key", false}, {"claude", "ANTHROPIC_AUTH_TOKEN", "bad\nkey", false},
	} {
		t.Run(tc.tool+"/"+tc.field+"/"+tc.value, func(t *testing.T) {
			err := validatePoolValue(AdapterName(tc.tool), tc.field, tc.value)
			if (err == nil) != tc.valid {
				t.Fatalf("validatePoolValue()=%v, valid=%v", err, tc.valid)
			}
		})
	}
}

func toolPoolFixture() Config {
	return Config{Version: CurrentConfigVersion, Resources: Resources{Settings: []PoolItem{validPoolItem("pool", AdapterName("claude"), "model", "sonnet")}}, Presets: []Preset{{ID: "preset", Name: "Preset", Tools: map[string]ToolConfiguration{"claude": {Settings: map[string]json.RawMessage{"model": json.RawMessage(`"cached"`)}}}}}}
}

func TestToolPoolReferencesValidateAndResolve(t *testing.T) {
	cfg := toolPoolFixture()
	configuration := cfg.Presets[0].Tools["claude"]
	// Exercise the persisted reference shape as well as configuration resolution.
	if err := json.Unmarshal([]byte(`{"poolItemIds":{"model":"pool"}}`), &configuration); err != nil {
		t.Fatal(err)
	}
	cfg.Presets[0].Tools["claude"] = configuration
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got, _, err := savedToolConfiguration(cfg, ToolPlanRequest{PresetID: "preset", Tool: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Settings["model"]) != `"sonnet"` {
		t.Fatalf("resolved model=%s", got.Settings["model"])
	}
	for _, ref := range []string{`{"poolItemIds":{"model":"missing"}}`, `{"poolItemIds":{"language":"pool"}}`} {
		var invalid ToolConfiguration
		_ = json.Unmarshal([]byte(ref), &invalid)
		cfg.Presets[0].Tools["claude"] = invalid
		if err := ValidateConfig(cfg); err == nil {
			t.Fatalf("accepted invalid reference %s", ref)
		}
	}
}

func TestToolPoolInlineOwnersProtectIdentityAndDeletion(t *testing.T) {
	for _, owner := range []string{"defaults", "rule", "target", "preset"} {
		t.Run(owner, func(t *testing.T) {
			service := newToolPoolTestService(t)
			ctx := context.Background()
			doc, err := service.GetDocument(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var configuration ToolConfiguration
			_ = json.Unmarshal([]byte(`{"poolItemIds":{"model":"pool"}}`), &configuration)
			tools := map[string]ToolConfiguration{"claude": configuration}
			doc, err = service.store.Update(ctx, doc.Revision, func(cfg *Config) error {
				cfg.Resources.Settings = []PoolItem{validPoolItem("pool", AdapterName("claude"), "model", "sonnet")}
				switch owner {
				case "defaults":
					cfg.Defaults.Tools = tools
				case "rule":
					cfg.Rules = []Rule{{ID: "rule", Path: t.TempDir(), Tools: tools}}
				case "target":
					for i := range cfg.Targets {
						if cfg.Targets[i].ID == UserTargetID {
							cfg.Targets[i].Tools = tools
						}
					}
				case "preset":
					cfg.Presets = []Preset{{ID: "preset", Name: "Preset", Tools: tools}}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			for action, mutate := range map[string]func() error{
				"edit": func() error {
					_, err := service.SavePoolItem(ctx, SavePoolItemRequest{Revision: doc.Revision, ID: "pool", Value: stringPointer("opus")})
					return err
				},
				"delete": func() error {
					_, err := service.DeletePoolItem(ctx, DeletePoolItemRequest{Revision: doc.Revision, ID: "pool"})
					return err
				},
				"ignore": func() error {
					_, err := service.IgnorePoolItem(ctx, IgnorePoolItemRequest{Revision: doc.Revision, ID: "pool"})
					return err
				},
			} {
				if err := mutate(); !IsCode(err, ErrPoolItemInUse) {
					t.Fatalf("%s error=%v", action, err)
				}
			}
		})
	}
}

func TestToolPoolUsageIncludesExactRefsAndSuppressesWholeClient(t *testing.T) {
	cfg := toolPoolFixture()
	var refs ToolConfiguration
	_ = json.Unmarshal([]byte(`{"poolItemIds":{"model":"pool"}}`), &refs)
	cfg.Presets[0].Tools["claude"] = refs
	cfg.Defaults = LayerConfig{PresetID: "preset", Tools: map[string]ToolConfiguration{"claude": {}}}
	cfg.Rules = []Rule{
		{ID: "inherited", PresetID: "preset"},
		{ID: "overridden", PresetID: "preset", Tools: map[string]ToolConfiguration{"claude": {}}},
		{ID: "direct", Tools: map[string]ToolConfiguration{"claude": refs}},
	}
	cfg.Targets = []ManagedTarget{{ID: "target", Tools: map[string]ToolConfiguration{"claude": refs}}}
	usage, err := PoolItemUsage(cfg, "pool")
	if err != nil {
		t.Fatal(err)
	}
	if usage.Defaults || len(usage.Presets) != 1 || len(usage.Rules) != 2 {
		t.Fatalf("usage=%+v", usage)
	}
	data, _ := json.Marshal(usage)
	var decoded struct {
		Targets []struct {
			ID string `json:"id"`
		} `json:"targets"`
	}
	_ = json.Unmarshal(data, &decoded)
	if len(decoded.Targets) != 1 || decoded.Targets[0].ID != "target" {
		t.Fatalf("targets missing: %s", data)
	}
}

func TestToolPoolReplacementMigratesPresetAndRejectsInlineSourceDelete(t *testing.T) {
	service := newToolPoolTestService(t)
	ctx := context.Background()
	doc, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var refs ToolConfiguration
	_ = json.Unmarshal([]byte(`{"settings":{"language":"en"},"poolItemIds":{"model":"pool"}}`), &refs)
	doc, err = service.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		cfg.Resources.Settings = []PoolItem{validPoolItem("pool", AdapterClaude, "model", "sonnet")}
		cfg.Presets = []Preset{{ID: "preset", Name: "Preset", Tools: map[string]ToolConfiguration{"claude": refs}}}
		cfg.Defaults.Tools = map[string]ToolConfiguration{"claude": refs}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	request := ReplacePoolItemRequest{Revision: doc.Revision, ID: "pool", Adapter: AdapterClaude, Field: "model", Value: "opus", PresetIDs: []string{"preset"}, DeleteSource: true}
	if _, err := service.ReplacePoolItem(ctx, request); !IsCode(err, ErrPoolItemInUse) {
		t.Fatalf("delete source error=%v", err)
	}
	request.DeleteSource = false
	replaced, err := service.ReplacePoolItem(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	resolved, _, err := savedToolConfiguration(replaced.Config, ToolPlanRequest{PresetID: "preset", Tool: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if string(resolved.Settings["model"]) != `"opus"` || string(resolved.Settings["language"]) != `"en"` {
		t.Fatalf("configuration=%+v", resolved)
	}
	defaults, err := resolveToolPoolConfiguration(replaced.Config, "claude", replaced.Config.Defaults.Tools["claude"])
	if err != nil {
		t.Fatal(err)
	}
	if string(defaults.Settings["model"]) != `"sonnet"` {
		t.Fatalf("inline reference migrated: %+v", defaults)
	}
}

func TestToolPoolConnectionUsesEffectiveAggregate(t *testing.T) {
	cfg := toolPoolFixture()
	cfg.Resources.Settings = []PoolItem{validPoolItem("key", AdapterClaude, "ANTHROPIC_API_KEY", "actual-key"), validPoolItem("token", AdapterClaude, "ANTHROPIC_AUTH_TOKEN", "actual-token")}
	var configuration ToolConfiguration
	_ = json.Unmarshal([]byte(`{"settings":{"ANTHROPIC_API_KEY":"cached"},"poolItemIds":{"ANTHROPIC_API_KEY":"key"}}`), &configuration)
	cfg.Presets[0].Tools["claude"] = configuration
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	resolved, _, err := savedToolConfiguration(cfg, ToolPlanRequest{PresetID: "preset", Tool: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if string(resolved.Settings["ANTHROPIC_API_KEY"]) != `"actual-key"` || string(configuration.Settings["ANTHROPIC_API_KEY"]) != `"cached"` {
		t.Fatalf("resolved=%+v original=%+v", resolved.Settings, configuration.Settings)
	}
	_ = json.Unmarshal([]byte(`{"settings":{"ANTHROPIC_API_KEY":"cached"},"poolItemIds":{"ANTHROPIC_AUTH_TOKEN":"token"}}`), &configuration)
	cfg.Presets[0].Tools["claude"] = configuration
	if err := ValidateConfig(cfg); err == nil {
		t.Fatal("API key and token refs accepted together")
	}
}

func TestToolPoolPreviewUsesReferencedSettingsAndEnvironment(t *testing.T) {
	service, doc, target := toolFixture(t, "claude")
	ctx := context.Background()
	doc, err := service.store.Update(ctx, doc.Revision, func(cfg *Config) error {
		cfg.Resources.Settings = []PoolItem{validPoolItem("model", AdapterClaude, "model", "sonnet"), validPoolItem("key", AdapterClaude, "ANTHROPIC_API_KEY", "pool-secret")}
		cfg.Presets[0].Tools["claude"] = ToolConfiguration{Settings: map[string]json.RawMessage{"model": json.RawMessage(`"cached"`), "ANTHROPIC_API_KEY": json.RawMessage(`"cached-secret"`)}, PoolItemIDs: map[string]string{"model": "model", "ANTHROPIC_API_KEY": "key"}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := service.PlanTool(ctx, ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blockers) > 0 || len(plan.Files) != 1 {
		t.Fatalf("plan=%+v", plan)
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal([]byte(plan.Files[0].AfterContent), &settings); err != nil {
		t.Fatal(err)
	}
	if string(settings["model"]) != `"sonnet"` || plan.Environment["ANTHROPIC_API_KEY"] != "pool-secret" {
		t.Fatalf("plan uses cached values: %+v", plan)
	}
}

func TestToolPoolStructuredValuesAreCanonicalAndManualSourcesRemainDistinct(t *testing.T) {
	service := newToolPoolTestService(t)
	ctx := context.Background()
	doc, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	adapter, field := AdapterClaude, "hooks"
	formatted := `{ "Stop": [{ "z": 2, "a": 1 }], "Start": [] }`
	canonical := `{"Start":[],"Stop":[{"a":1,"z":2}]}`
	doc, err = service.SavePoolItem(ctx, SavePoolItemRequest{Revision: doc.Revision, Adapter: &adapter, Field: &field, Value: &formatted})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.Resources.Settings[0].Value != canonical {
		t.Fatalf("noncanonical stored value=%s", doc.Config.Resources.Settings[0].Value)
	}
	doc, err = service.SavePoolItem(ctx, SavePoolItemRequest{Revision: doc.Revision, Adapter: &adapter, Field: &field, Value: &canonical})
	if err != nil || len(doc.Config.Resources.Settings) != 2 || doc.Config.Resources.Settings[0].Source.ID == doc.Config.Resources.Settings[1].Source.ID {
		t.Fatalf("manual sources were merged: err=%v settings=%+v", err, doc.Config.Resources.Settings)
	}
	targetID := doc.Config.Resources.Settings[0].ID
	sourceValue := `{"Stop":[]}`
	doc, err = service.SavePoolItem(ctx, SavePoolItemRequest{Revision: doc.Revision, Adapter: &adapter, Field: &field, Value: &sourceValue})
	if err != nil {
		t.Fatal(err)
	}
	sourceID := doc.Config.Resources.Settings[2].ID
	doc, err = service.ReplacePoolItem(ctx, ReplacePoolItemRequest{Revision: doc.Revision, ID: sourceID, Adapter: adapter, Field: field, Value: formatted, DeleteSource: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Resources.Settings) != 3 {
		t.Fatalf("replacement merged a distinct source: %+v", doc.Config.Resources.Settings)
	}
	doc, err = service.IgnorePoolItem(ctx, IgnorePoolItemRequest{Revision: doc.Revision, ID: targetID})
	if err != nil {
		t.Fatal(err)
	}
	ignored := doc.Config.Resources.IgnoredSettings[0]
	doc, err = service.RestoreIgnoredPoolItem(ctx, RestoreIgnoredPoolItemRequest{Revision: doc.Revision, Adapter: adapter, Field: field, Value: formatted, Source: ignored.Source})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Resources.IgnoredSettings) != 0 || len(doc.Config.Resources.Settings) != 3 {
		t.Fatalf("restore=%+v", doc.Config.Resources)
	}
}

func newToolPoolTestService(t *testing.T) *Service {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	service, _ := newTestEnvironmentService(t)
	return service
}
