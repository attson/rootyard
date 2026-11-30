package projectenv

import (
	"path/filepath"
	"testing"
)

func configWithPoolReference(adapter AdapterName, field, value string) Config {
	item := validPoolItem("pool", adapter, field, value)
	preset := Preset{ID: "preset", Name: "Preset", Git: FieldMap{}, Codex: FieldMap{}}
	if adapter == AdapterGit {
		preset.Git[field] = FieldIntent{Mode: ModeSet, PoolItemID: item.ID}
	} else {
		preset.Codex[field] = FieldIntent{Mode: ModeSet, PoolItemID: item.ID}
	}
	return Config{
		Version: 3,
		Resources: Resources{
			Settings:        []PoolItem{item},
			IgnoredSettings: []IgnoredPoolItem{},
		},
		Defaults: LayerConfig{PresetID: preset.ID},
		Presets:  []Preset{preset},
		Rules:    []Rule{},
	}
}

func TestResolveExpandsPresetPoolReferenceWithPresetSource(t *testing.T) {
	cfg := configWithPoolReference(AdapterGit, "user.email", "dev@example.com")
	resolved, err := Resolve(cfg, t.TempDir(), EnvironmentFields{})
	if err != nil {
		t.Fatal(err)
	}
	field := resolved.Git["user.email"]
	if field.Intent != (FieldIntent{Mode: ModeSet, Value: "dev@example.com"}) {
		t.Fatalf("intent = %+v", field.Intent)
	}
	if field.Source.Kind != SourcePreset || field.Source.ID != "preset" {
		t.Fatalf("source = %+v", field.Source)
	}
}

func TestResolveLayersPresetRuleAndSession(t *testing.T) {
	cfg := Config{
		Version: 3,
		Resources: Resources{Settings: []PoolItem{
			validPoolItem("pool_company_email", AdapterGit, "user.email", "company@example.com"),
		}},
		Defaults: LayerConfig{Git: FieldMap{
			"user.name": {Mode: ModeSet, Value: "Default Name"},
		}},
		Presets: []Preset{{ID: "company", Name: "Company", Git: FieldMap{
			"user.email": {Mode: ModeSet, PoolItemID: "pool_company_email"},
		}}},
		Rules: []Rule{
			{ID: "outer", Path: "/work", Recursive: true, PresetID: "company"},
			{ID: "exact", Path: "/work/api", Git: FieldMap{
				"user.email": {Mode: ModeSet, Value: "api@example.com"},
			}},
		},
	}
	got, err := Resolve(cfg, "/work/api", EnvironmentFields{Git: FieldMap{
		"commit.gpgSign": {Mode: ModeSet, Value: "true"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Git["user.name"].Intent.Value != "Default Name" {
		t.Fatal(got)
	}
	if got.Git["user.email"].Intent.Value != "api@example.com" {
		t.Fatal(got)
	}
	if got.Git["user.email"].Source.ID != "exact" {
		t.Fatal(got)
	}
	if got.Git["commit.gpgSign"].Source.Kind != SourceSession {
		t.Fatal(got)
	}
}

func TestResolveAppliesDefaultsPresetBeforeInlineAndTracksSource(t *testing.T) {
	cfg := Config{
		Version: 3,
		Resources: Resources{Settings: []PoolItem{
			validPoolItem("pool_name", AdapterGit, "user.name", "Preset Name"),
			validPoolItem("pool_email", AdapterGit, "user.email", "preset@example.com"),
		}},
		Presets: []Preset{{ID: "base", Name: "Base", Git: FieldMap{
			"user.name":  {Mode: ModeSet, PoolItemID: "pool_name"},
			"user.email": {Mode: ModeSet, PoolItemID: "pool_email"},
		}}},
		Defaults: LayerConfig{PresetID: "base", Git: FieldMap{
			"user.name": {Mode: ModeSet, Value: "Inline Name"},
		}},
	}

	got, err := Resolve(cfg, t.TempDir(), EnvironmentFields{})
	if err != nil {
		t.Fatal(err)
	}
	if field := got.Git["user.name"]; field.Intent.Value != "Inline Name" || field.Source.Kind != SourceDefault {
		t.Fatalf("user.name = %+v", field)
	}
	if field := got.Git["user.email"]; field.Intent.Value != "preset@example.com" || field.Source.Kind != SourcePreset || field.Source.ID != "base" {
		t.Fatalf("user.email = %+v", field)
	}
}

func TestResolveOrdersMatchingRulesOuterToInner(t *testing.T) {
	root := t.TempDir()
	inner := filepath.Join(root, "team", "api")
	cfg := Config{Version: 3, Rules: []Rule{
		{ID: "inner", Name: "Inner", Path: filepath.Join(root, "team"), Recursive: true, Git: FieldMap{
			"user.email": {Mode: ModeSet, Value: "inner@example.com"},
		}},
		{ID: "outer", Name: "Outer", Path: root, Recursive: true, Git: FieldMap{
			"user.email": {Mode: ModeSet, Value: "outer@example.com"},
		}},
	}}

	got, err := Resolve(cfg, inner, EnvironmentFields{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Git["user.email"].Intent.Value != "inner@example.com" {
		t.Fatalf("got %+v", got.Git["user.email"])
	}
	if len(got.MatchingRuleIDs) != 2 || got.MatchingRuleIDs[0] != "outer" || got.MatchingRuleIDs[1] != "inner" {
		t.Fatalf("matching rules = %#v", got.MatchingRuleIDs)
	}
}

func TestResolveExactRuleDoesNotMatchDescendant(t *testing.T) {
	root := t.TempDir()
	cfg := Config{Version: 3, Rules: []Rule{{
		ID: "exact", Path: root, Recursive: false,
		Git: FieldMap{"user.name": {Mode: ModeSet, Value: "Exact"}},
	}}}

	exact, err := Resolve(cfg, root, EnvironmentFields{})
	if err != nil {
		t.Fatal(err)
	}
	if exact.Git["user.name"].Intent.Value != "Exact" {
		t.Fatalf("exact result = %+v", exact)
	}
	descendant, err := Resolve(cfg, filepath.Join(root, "child"), EnvironmentFields{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := descendant.Git["user.name"]; ok {
		t.Fatalf("exact rule matched descendant: %+v", descendant)
	}
}

func TestResolveInheritLeavesPriorValueAndClearReplacesIt(t *testing.T) {
	root := t.TempDir()
	cfg := Config{
		Version: 3,
		Defaults: LayerConfig{Git: FieldMap{
			"user.name":  {Mode: ModeSet, Value: "Default"},
			"user.email": {Mode: ModeSet, Value: "default@example.com"},
		}},
		Rules: []Rule{{ID: "rule", Path: root, Git: FieldMap{
			"user.name":  {Mode: ModeInherit},
			"user.email": {Mode: ModeClear},
		}}},
	}

	got, err := Resolve(cfg, root, EnvironmentFields{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Git["user.name"].Intent.Value != "Default" {
		t.Fatalf("inherit changed value: %+v", got.Git["user.name"])
	}
	if field := got.Git["user.email"]; field.Intent.Mode != ModeClear || field.Source.ID != "rule" {
		t.Fatalf("clear result = %+v", field)
	}
}

func TestResolveRejectsMissingPreset(t *testing.T) {
	cfg := Config{Version: 3, Defaults: LayerConfig{PresetID: "missing"}}
	if _, err := Resolve(cfg, t.TempDir(), EnvironmentFields{}); !IsCode(err, ErrPresetNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveLayersGitAndCodexIndependently(t *testing.T) {
	root := t.TempDir()
	cfg := Config{
		Version: 3,
		Resources: Resources{Settings: []PoolItem{
			validPoolItem("pool_email", AdapterGit, "user.email", "dev@example.com"),
			validPoolItem("pool_model", AdapterCodex, "model", "company-model"),
		}},
		Presets: []Preset{{
			ID: "company", Name: "Company",
			Git:   FieldMap{"user.email": {Mode: ModeSet, PoolItemID: "pool_email"}},
			Codex: FieldMap{"model": {Mode: ModeSet, PoolItemID: "pool_model"}},
		}},
		Rules: []Rule{{
			ID: "rule", Name: "Company", Path: root, Recursive: true, PresetID: "company",
			Codex: FieldMap{"sandbox_mode": {Mode: ModeSet, Value: "workspace-write"}},
		}},
	}

	resolved, err := Resolve(cfg, root, EnvironmentFields{Codex: FieldMap{
		"approval_policy": {Mode: ModeSet, Value: "on-request"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if field := resolved.Git["user.email"]; field.Intent.Value != "dev@example.com" || field.Source.Kind != SourcePreset {
		t.Fatalf("user.email = %+v", field)
	}
	if field := resolved.Codex["model"]; field.Intent.Value != "company-model" || field.Source.Kind != SourcePreset {
		t.Fatalf("model = %+v", field)
	}
	if field := resolved.Codex["sandbox_mode"]; field.Intent.Value != "workspace-write" || field.Source.Kind != SourceRule {
		t.Fatalf("sandbox_mode = %+v", field)
	}
	if field := resolved.Codex["approval_policy"]; field.Intent.Value != "on-request" || field.Source.Kind != SourceSession {
		t.Fatalf("approval_policy = %+v", field)
	}
}
