package projectenv

import "testing"

func TestPoolItemUsageExcludesSameFieldInlineOverrides(t *testing.T) {
	cfg := configWithPoolReference(AdapterGit, "user.email", "dev@example.com")
	cfg.Rules = []Rule{
		{ID: "uses", Name: "Uses", Path: "/work/uses", PresetID: "preset"},
		{ID: "overrides", Name: "Overrides", Path: "/work/overrides", PresetID: "preset", Git: FieldMap{
			"user.email": {Mode: ModeClear},
		}},
	}

	usage, err := PoolItemUsage(cfg, "pool")
	if err != nil {
		t.Fatal(err)
	}
	if len(usage.Presets) != 1 || usage.Presets[0].ID != "preset" {
		t.Fatalf("presets = %+v", usage.Presets)
	}
	if !usage.Defaults {
		t.Fatal("global defaults usage was not detected")
	}
	if len(usage.Rules) != 1 || usage.Rules[0].ID != "uses" || usage.Rules[0].Path != "/work/uses" {
		t.Fatalf("rules = %+v", usage.Rules)
	}
}

func TestPoolItemUsageExcludesSameFieldDefaultOverride(t *testing.T) {
	cfg := configWithPoolReference(AdapterCodex, "model", "gpt-6")
	cfg.Defaults.Codex = FieldMap{"model": {Mode: ModeSet, Value: "gpt-6-mini"}}

	usage, err := PoolItemUsage(cfg, "pool")
	if err != nil {
		t.Fatal(err)
	}
	if usage.Defaults {
		t.Fatal("overridden default reported pool usage")
	}
}

func TestPoolItemUsageRejectsMissingItem(t *testing.T) {
	cfg := configWithPoolReference(AdapterGit, "user.email", "dev@example.com")
	if _, err := PoolItemUsage(cfg, "missing"); !IsCode(err, ErrPoolItemNotFound) {
		t.Fatalf("err = %v", err)
	}
}
