package projectenv

import (
	"context"
	"encoding/json"
	"github.com/pelletier/go-toml/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingFieldsDefaultsAndExplicitChoices(t *testing.T) {
	fields := EffectiveSettingFields(Config{})
	enabled := 0
	for _, field := range fields {
		_, connection := toolConnectionFieldRole(field.Adapter, field.Key)
		want := field.Adapter == AdapterGit && (field.Key == "user.name" || field.Key == "user.email") || connection
		if field.Enabled != want {
			t.Errorf("%s:%s enabled=%v, want %v", field.Adapter, field.Key, field.Enabled, want)
		}
		if field.Enabled {
			enabled++
		}
	}
	if enabled != 17 {
		t.Fatalf("enabled defaults=%d, want 17", enabled)
	}
	for i := range fields {
		if fields[i].Adapter == AdapterCodex && fields[i].Key == "model" {
			fields[i].Enabled = true
		}
		if fields[i].Adapter == AdapterGit && fields[i].Key == "user.name" {
			fields[i].Enabled = false
		}
	}
	cfg := Config{SettingFields: fields}
	model, _ := SettingFieldFor(cfg, AdapterCodex, "model")
	identity, _ := SettingFieldFor(cfg, AdapterGit, "user.name")
	if !model.Enabled || identity.Enabled {
		t.Fatal("defaults replaced explicit saved choices")
	}
}

func TestSettingFieldsTypedCanonicalValues(t *testing.T) {
	for _, tc := range []struct {
		typ, value, want string
		invalid          bool
	}{
		{"string", "literal", "literal", false}, {"boolean", "true", "true", false},
		{"number", "1.00e2", "100", false}, {"json", `{ "b": 1.0, "a": [true] }`, `{"a":[true],"b":1}`, false},
		{"boolean", "null", "", true}, {"number", "NaN", "", true}, {"json", `{"a":1,"a":2}`, "", true},
	} {
		got, err := ValidateSettingFieldValue(SettingField{Adapter: AdapterClaude, Key: "custom", Type: tc.typ, Custom: true}, tc.value)
		if (err != nil) != tc.invalid || err == nil && got != tc.want {
			t.Errorf("%s: got %q err=%v", tc.typ, got, err)
		}
	}
}
func TestSettingFieldsSaveProtectsSavedCustomValues(t *testing.T) {
	s, _ := newTestEnvironmentService(t)
	ctx := context.Background()
	doc, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	fields := EffectiveSettingFields(doc.Config)
	fields = append(fields, SettingField{Adapter: AdapterClaude, Key: "custom.threshold", Type: "number", Custom: true, Enabled: true})
	doc, err = s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	adapter, key, value := AdapterClaude, "custom.threshold", "1.0"
	doc, err = s.SavePoolItem(ctx, SavePoolItemRequest{Revision: doc.Revision, Adapter: &adapter, Field: &key, Value: &value})
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.Config.Resources.Settings[0].Value; got != "1" {
		t.Fatalf("not canonical: %q", got)
	}
	if _, err = s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields[:len(fields)-1]}); err == nil {
		t.Fatal("removed used field")
	}
	fields[len(fields)-1].Enabled = false
	if _, err = s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields}); err != nil {
		t.Fatal(err)
	}
}
func TestSettingFieldsRejectReservedAndOverlappingKeys(t *testing.T) {
	for _, key := range []string{"connection.foo", "mcpServers.foo", "env.foo", "items.0.value", "bad..key"} {
		cfg := Config{SettingFields: append(EffectiveSettingFields(Config{}), SettingField{Adapter: AdapterClaude, Key: key, Type: "string", Enabled: true, Custom: true})}
		if err := validateSettingFields(cfg); err == nil {
			t.Errorf("accepted %s", key)
		}
	}
}
func TestCustomToolJSONNestedAndCodexMinimalTOML(t *testing.T) {
	out, err := mergeToolJSON([]byte(`{"custom":{"sibling":true,"threshold":1}}`), map[string]json.RawMessage{"custom.threshold": json.RawMessage("2")}, nil, "claude")
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	json.Unmarshal(out, &root)
	custom := root["custom"].(map[string]any)
	if custom["sibling"] != true || custom["threshold"] != float64(2) || root["custom.threshold"] != nil {
		t.Fatalf("bad output %s", out)
	}
	input := []byte("# keep\nroot = 'untouched'\n[custom]\nthreshold = 1 # comment\nsibling = true\n")
	out, err = mergeToolTOMLSettings(input, map[string]json.RawMessage{"custom.threshold": json.RawMessage("2")})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "# keep\nroot = 'untouched'\n[custom]\nthreshold = 2 # comment\nsibling = true\n" {
		t.Fatalf("lost native bytes: %s", out)
	}
	if _, err = mergeToolTOMLSettings([]byte("custom = { threshold = 1 }\n"), map[string]json.RawMessage{"custom.threshold": json.RawMessage("2")}); err == nil {
		t.Fatal("accepted ambiguous inline layout")
	}
	if strings.Contains(string(out), "custom.threshold") {
		t.Fatal("wrote literal dotted key")
	}
}

func TestCustomToolSettingsExactReferencedApply(t *testing.T) {
	for _, tool := range []string{"codex", "claude", "antigravity"} {
		t.Run(tool, func(t *testing.T) {
			s, doc, target := toolFixture(t, tool)
			ctx := context.Background()
			fields := append(EffectiveSettingFields(doc.Config), SettingField{Adapter: AdapterName(tool), Key: "custom.threshold", Type: "number", Enabled: true, Custom: true})
			doc, err := s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
			if err != nil {
				t.Fatal(err)
			}
			adapter, key, value := AdapterName(tool), "custom.threshold", "2.00"
			doc, err = s.SavePoolItem(ctx, SavePoolItemRequest{Revision: doc.Revision, Adapter: &adapter, Field: &key, Value: &value})
			if err != nil {
				t.Fatal(err)
			}
			id := doc.Config.Resources.Settings[0].ID
			doc, err = s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Tools: map[string]ToolConfiguration{tool: {Settings: map[string]json.RawMessage{key: json.RawMessage("999")}, PoolItemIDs: map[string]string{key: id}}}})
			if err != nil {
				t.Fatal(err)
			}
			paths, err := s.toolPaths(doc.Config, target.ID, tool)
			if err != nil {
				t.Fatal(err)
			}
			path := paths[len(paths)-1]
			native := "{\"custom\":{\"threshold\":1,\"sibling\":true}}\n"
			if tool == "codex" {
				native = "# keep\n[custom]\nthreshold = 1 # comment\nsibling = true\n"
			}
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(native), 0600); err != nil {
				t.Fatal(err)
			}
			fields[len(fields)-1].Enabled = false
			doc, err = s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
			if err != nil {
				t.Fatal(err)
			}
			if raw, _ := os.ReadFile(path); string(raw) != native {
				t.Fatal("registry save wrote native configuration")
			}
			request := ToolPlanRequest{TargetID: target.ID, PresetID: doc.Config.Presets[0].ID, Tool: tool}
			plan, err := s.PlanTool(ctx, request)
			if err != nil || len(plan.Blockers) > 0 || len(plan.Files) != 1 {
				t.Fatalf("plan files=%d blockers=%v err=%v", len(plan.Files), plan.Blockers, err)
			}
			after := plan.Files[0].AfterContent
			if strings.Contains(after, "999") || !strings.Contains(after, "sibling") {
				t.Fatal("exact reference or sibling lost")
			}
			if tool == "codex" && after != "# keep\n[custom]\nthreshold = 2 # comment\nsibling = true\n" {
				t.Fatal("TOML changed unrelated bytes")
			}
			forged := plan
			forged.Files = append([]ToolFilePlan{}, plan.Files...)
			forged.Files[0].AfterContent += " "
			if _, err := s.ApplyToolPlan(ctx, forged); err == nil {
				t.Fatal("forged custom plan accepted")
			}
			result, err := s.ApplyToolPlan(ctx, plan)
			if err != nil || result.Status != "success" {
				t.Fatalf("apply status=%s err=%v", result.Status, err)
			}
			raw, err := os.ReadFile(path)
			if err != nil || string(raw) != after {
				t.Fatal("native does not match exact plan")
			}
		})
	}
}
func TestCustomTOMLInsertionsAndCompoundValues(t *testing.T) {
	tests := []struct{ native, key, value string }{
		{"root = true\n[other]\nkeep = 1\n", "count", "2"},
		{"[custom]\nsibling = true\n[other]\nkeep = 1\n", "custom.value", `[1,{"a":true}]`},
		{"[custom]\nsibling = true\n", "custom.nested.count", "2"},
		{"[custom]\nvalue = [\n 1, # old\n 2\n] # retain\nsibling = true\n", "custom.value", `[3,4]`},
		{"custom.value = 1 # retain\nother = true\n", "custom.value", "2"},
	}
	for _, tc := range tests {
		out, err := mergeToolTOMLSettings([]byte(tc.native), map[string]json.RawMessage{tc.key: json.RawMessage(tc.value)})
		if err != nil {
			t.Errorf("%s: %v", tc.key, err)
			continue
		}
		var root map[string]any
		if err := toml.Unmarshal(out, &root); err != nil {
			t.Fatal(err)
		}
		if _, exists := nativeObjectPath(root, strings.Split(tc.key, ".")); !exists {
			t.Fatalf("missing %s", tc.key)
		}
	}
}

func TestCustomTOMLLiteralDottedKeysStayIndependent(t *testing.T) {
	for _, native := range []string{`"custom.threshold" = 99` + "\n", `["custom.nested"]` + "\nthreshold = 99\n"} {
		key := "custom.threshold"
		if strings.HasPrefix(native, "[") {
			key = "custom.nested.threshold"
		}
		out, err := mergeToolTOMLSettings([]byte(native), map[string]json.RawMessage{key: json.RawMessage("2")})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(out), native) {
			t.Fatal("literal dotted native key changed")
		}
		var root map[string]any
		toml.Unmarshal(out, &root)
		value, ok := nativeObjectPath(root, strings.Split(key, "."))
		if !ok || value != int64(2) {
			t.Fatal("nested path missing")
		}
	}
}

func TestSettingFieldsProtectsInlineMetadataAndRejectsStaleSave(t *testing.T) {
	s, doc, _ := toolFixture(t, "claude")
	ctx := context.Background()
	fields := append(EffectiveSettingFields(doc.Config), SettingField{Adapter: AdapterClaude, Key: "custom.level", Type: "string", Custom: true, Enabled: true})
	doc, err := s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: "stale", Fields: fields}); !IsCode(err, ErrEnvironmentStale) {
		t.Fatal("stale registry save accepted")
	}
	doc, err = s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Tools: map[string]ToolConfiguration{"claude": {Settings: map[string]json.RawMessage{"custom.level": json.RawMessage(`"safe"`)}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*SettingField){func(f *SettingField) { f.Type = "json" }, func(f *SettingField) { f.Sensitive = true }, func(f *SettingField) { f.Key = "custom.renamed" }} {
		changed := append([]SettingField{}, fields...)
		mutate(&changed[len(changed)-1])
		if _, err := s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: doc.Revision, Fields: changed}); err == nil {
			t.Fatal("changed saved inline field identity")
		}
	}
	doc, err = s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Tools: map[string]ToolConfiguration{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields[:len(fields)-1]}); err != nil {
		t.Fatal(err)
	}
}
func TestSettingFieldsRejectsGitCaseAliasesAndPrototypePaths(t *testing.T) {
	for _, field := range []SettingField{
		{Adapter: AdapterGit, Key: "User.Name", Type: "string", Custom: true},
		{Adapter: AdapterClaude, Key: "custom.__proto__.value", Type: "string", Custom: true},
		{Adapter: AdapterCodex, Key: "constructor", Type: "string", Custom: true},
	} {
		if err := validateSettingFields(Config{SettingFields: []SettingField{field}}); err == nil {
			t.Fatalf("accepted unsafe or alias key %s", field.Key)
		}
	}
}

func TestSettingFieldsAllowsExplicitCodexNativeConnectionKeys(t *testing.T) {
	for _, key := range []string{"model_provider", "model_providers.custom.base_url", "api_key", "token", "base_url"} {
		field := SettingField{Adapter: AdapterCodex, Key: key, Type: "string", Custom: true, Enabled: true}
		if err := validateSettingFields(Config{SettingFields: []SettingField{field}}); err != nil {
			t.Errorf("explicit native key %s: %v", key, err)
		}
	}
}
func TestCustomTOMLRejectsArrayTableAncestor(t *testing.T) {
	for _, native := range []string{"[[custom]]\n[custom.child]\nvalue = 1\n", "[[custom]]\n[custom.child]\nsibling = true\n"} {
		if _, err := mergeToolTOMLSettings([]byte(native), map[string]json.RawMessage{"custom.child.value": json.RawMessage("2")}); err == nil {
			t.Fatal("object path traversed an array table")
		}
	}
}
