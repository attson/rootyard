package codexadapter

import (
	"context"
	"rootyard/internal/projectenv"
	"strings"
	"testing"
)

// Break: native scopes cannot reuse minimal TOML edits while preserving unrelated fields.
func TestNativeSettingsPreserveUnmanagedTOML(t *testing.T) {
	a := New()
	target := projectenv.Target{Adapter: "codex", ConfigPath: "/fixture/config.toml"}
	data := []byte("# keep\nmodel = \"old\"\n[projects.\"/workspace\"]\ntrust_level = \"trusted\"\n")
	snapshot, err := a.InspectNativeSettings(context.Background(), target, data, true)
	if err != nil {
		t.Fatal(err)
	}
	resolved := projectenv.ResolvedEnvironment{Codex: map[string]projectenv.ResolvedField{"model": {Intent: projectenv.FieldIntent{Mode: projectenv.ModeSet, Value: "new"}}}}
	plan := a.Plan(resolved, snapshot)
	output, err := a.BuildNativeSettings(context.Background(), plan, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), "model = \"new\"") || !strings.Contains(string(output), "[projects.\"/workspace\"]\ntrust_level = \"trusted\"") || !strings.HasPrefix(string(output), "# keep\n") {
		t.Fatalf("output: %s", output)
	}
}
