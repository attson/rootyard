package projectenv

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestResolveTargetToolSourceSeparatesSettingsFromMCPPolicy(t *testing.T) {
	config := Config{
		Version: CurrentConfigVersion,
		Presets: []Preset{{
			ID: "work",
			Tools: map[string]ToolConfiguration{
				"claude": {
					Settings:     map[string]json.RawMessage{"model": json.RawMessage(`"preset"`)},
					MCPServerIDs: []string{"mcp_preset"},
				},
			},
		}},
	}
	target := ManagedTarget{
		ID: UserTargetID, Kind: TargetUser, PresetID: "work",
		Tools: map[string]ToolConfiguration{
			"claude": {
				Settings:     map[string]json.RawMessage{"model": json.RawMessage(`"inline"`)},
				MCPServerIDs: []string{"mcp_legacy"},
			},
		},
	}

	tests := []struct {
		name    string
		source  *ResourceSelection
		want    ResolvedMCPSource
		wantMCP []string
	}{
		{name: "legacy", want: ResolvedMCPSource{Mode: MCPSourceLegacy, Managed: true, Policy: MCPPolicyIncremental}, wantMCP: []string{"mcp_legacy"}},
		{name: "inherit", source: &ResourceSelection{Mode: ResourceSelectionInherit}, want: ResolvedMCPSource{Mode: MCPSourceInherit, Managed: true, Policy: MCPPolicyIncremental}, wantMCP: []string{"mcp_preset"}},
		{name: "custom empty", source: &ResourceSelection{Mode: ResourceSelectionCustom, ResourceIDs: []string{}}, want: ResolvedMCPSource{Mode: MCPSourceCustom, Managed: true, Exact: true, Policy: MCPPolicyExact}, wantMCP: []string{}},
		{name: "unmanaged", source: &ResourceSelection{Mode: ResourceSelectionUnmanaged}, want: ResolvedMCPSource{Mode: MCPSourceUnmanaged, Managed: false, Policy: MCPPolicyUnmanaged}, wantMCP: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			candidate := target
			if tt.source != nil {
				candidate.MCPSources = map[string]ResourceSelection{"claude": *tt.source}
			}
			settings, source, err := resolveTargetToolSource(config, candidate, "claude")
			if err != nil {
				t.Fatal(err)
			}
			if len(settings.MCPServerIDs) != 0 || string(settings.Settings["model"]) != `"inline"` {
				t.Fatalf("settings source = %+v", settings)
			}
			if source.Mode != tt.want.Mode || source.Managed != tt.want.Managed || source.Exact != tt.want.Exact || source.Policy != tt.want.Policy || !reflect.DeepEqual(source.ResourceIDs, tt.wantMCP) {
				t.Fatalf("MCP source = %+v, want %+v with IDs %v", source, tt.want, tt.wantMCP)
			}
		})
	}
}

func TestResolveTargetToolSourceAllowsExplicitSourceWithoutToolConfiguration(t *testing.T) {
	config := Config{Version: CurrentConfigVersion}
	target := ManagedTarget{
		ID: UserTargetID, Kind: TargetUser,
		MCPSources: map[string]ResourceSelection{
			"codex": {Mode: ResourceSelectionCustom, ResourceIDs: []string{}},
		},
	}
	settings, source, err := resolveTargetToolSource(config, target, "codex")
	if err != nil {
		t.Fatal(err)
	}
	if len(settings.Settings) != 0 || source.Mode != MCPSourceCustom || !source.Exact || !source.Managed {
		t.Fatalf("resolved empty custom source = %+v, %+v", settings, source)
	}
}
