package projectenv

type MCPSourceMode string

const (
	MCPSourceLegacy    MCPSourceMode = "legacy"
	MCPSourceInherit   MCPSourceMode = "inherit"
	MCPSourceCustom    MCPSourceMode = "custom"
	MCPSourceUnmanaged MCPSourceMode = "unmanaged"
)

type MCPPolicy string

const (
	MCPPolicyIncremental MCPPolicy = "incremental"
	MCPPolicyExact       MCPPolicy = "exact"
	MCPPolicyUnmanaged   MCPPolicy = "unmanaged"
)

type ResolvedMCPSource struct {
	Mode        MCPSourceMode `json:"mode"`
	ResourceIDs []string      `json:"resourceIds"`
	Managed     bool          `json:"managed"`
	Exact       bool          `json:"exact"`
	Policy      MCPPolicy     `json:"policy"`
	Source      Source        `json:"source"`
}

func resolveTargetToolSource(cfg Config, target ManagedTarget, tool string) (ToolConfiguration, ResolvedMCPSource, error) {
	var presetConfiguration ToolConfiguration
	var presetFound bool
	var presetName string
	for _, preset := range cfg.Presets {
		if preset.ID != target.PresetID {
			continue
		}
		presetName = preset.Name
		presetConfiguration, presetFound = preset.Tools[tool]
		break
	}
	if presetFound {
		resolved, err := resolveToolPoolConfiguration(cfg, tool, presetConfiguration)
		if err != nil {
			return ToolConfiguration{}, ResolvedMCPSource{}, err
		}
		presetConfiguration = resolved
	}

	effective := presetConfiguration
	effectiveFound := presetFound
	effectiveSource := Source{Kind: SourcePreset, ID: target.PresetID, Name: presetName}
	if inline, ok := target.Tools[tool]; ok {
		resolved, err := resolveToolPoolConfiguration(cfg, tool, inline)
		if err != nil {
			return ToolConfiguration{}, ResolvedMCPSource{}, err
		}
		effective = resolved
		effectiveFound = true
		effectiveSource = Source{Kind: SourceTarget, ID: target.ID, Name: target.Name}
	}

	settings := effective
	settings.MCPServerIDs = nil
	selection, explicit := target.MCPSources[tool]
	if !explicit {
		ids := append([]string{}, effective.MCPServerIDs...)
		return settings, ResolvedMCPSource{
			Mode: MCPSourceLegacy, ResourceIDs: ids, Managed: effectiveFound && len(ids) > 0,
			Policy: MCPPolicyIncremental, Source: effectiveSource,
		}, nil
	}

	targetSource := Source{Kind: SourceTarget, ID: target.ID, Name: target.Name}
	switch selection.Mode {
	case ResourceSelectionInherit:
		return settings, ResolvedMCPSource{
			Mode: MCPSourceInherit, ResourceIDs: append([]string{}, presetConfiguration.MCPServerIDs...),
			Managed: true, Policy: MCPPolicyIncremental,
			Source: Source{Kind: SourcePreset, ID: target.PresetID, Name: presetName},
		}, nil
	case ResourceSelectionCustom:
		return settings, ResolvedMCPSource{
			Mode: MCPSourceCustom, ResourceIDs: append([]string{}, selection.ResourceIDs...),
			Managed: true, Exact: true, Policy: MCPPolicyExact, Source: targetSource,
		}, nil
	case ResourceSelectionUnmanaged:
		return settings, ResolvedMCPSource{
			Mode: MCPSourceUnmanaged, ResourceIDs: []string{}, Managed: false,
			Policy: MCPPolicyUnmanaged, Source: targetSource,
		}, nil
	default:
		return ToolConfiguration{}, ResolvedMCPSource{}, newError(ErrInvalidEnvironment, "invalid MCP source mode", string(selection.Mode))
	}
}
