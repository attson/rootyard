package projectenv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"
)

func toolPlanDigest(plan ToolPlan) string {
	raw, _ := json.Marshal(plan)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Canonical native formats verified 2026-12-03:
// https://code.claude.com/docs/en/settings and /docs/en/mcp
// https://code.claude.com/docs/en/claude-directory (CLAUDE_CONFIG_DIR includes .claude.json)
// https://antigravity.google/docs/mcp (global ~/.gemini/config and workspace .agents)
func (s *Service) toolPaths(cfg Config, targetID, tool string) ([]string, error) {
	if !oneOf(tool, "codex", "claude", "antigravity") {
		return nil, fmt.Errorf("unsupported tool: %s", tool)
	}
	var target ManagedTarget
	for _, t := range cfg.Targets {
		if t.ID == targetID {
			target = t
		}
	}
	if target.ID == "" {
		return nil, fmt.Errorf("target not found")
	}
	if target.Kind == TargetSystem {
		return nil, fmt.Errorf("system tool publication is unsupported")
	}
	if target.Kind == TargetDirectory {
		parent, err := openTransactionDir(target.Path, false)
		if err != nil {
			return nil, fmt.Errorf("directory target is unavailable: %w", err)
		}
		parent.Close()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	base := target.Path
	if target.Kind == TargetUser {
		base = home
	}
	switch tool {
	case "codex":
		if target.Kind == TargetUser {
			if s.store.targetPaths.UserCodex == "" {
				return nil, fmt.Errorf("CODEX_HOME must be absolute")
			}
			return []string{s.store.targetPaths.UserCodex}, nil
		}
		return []string{filepath.Join(base, ".codex", "config.toml")}, nil
	case "claude":
		if target.Kind == TargetUser {
			configDir := os.Getenv("CLAUDE_CONFIG_DIR")
			if configDir != "" {
				if !filepath.IsAbs(configDir) {
					return nil, fmt.Errorf("CLAUDE_CONFIG_DIR must be absolute")
				}
				configDir = filepath.Clean(configDir)
				return []string{filepath.Join(configDir, ".claude.json"), filepath.Join(configDir, "settings.json")}, nil
			}
			return []string{filepath.Join(base, ".claude.json"), filepath.Join(base, ".claude", "settings.json")}, nil
		}
		return []string{filepath.Join(base, ".mcp.json"), filepath.Join(base, ".claude", "settings.local.json")}, nil
	default:
		if target.Kind == TargetUser {
			return []string{filepath.Join(base, ".gemini", "config", "mcp_config.json"), filepath.Join(base, ".gemini", "antigravity-cli", "settings.json")}, nil
		}
		return []string{filepath.Join(base, ".agents", "mcp_config.json")}, nil
	}
}
func toolNativeTarget(path, tool string) Target {
	return Target{Adapter: tool, ID: "tool:" + tool + ":" + path, WorktreePath: filepath.Dir(path), ConfigPath: path}
}
func (s *Service) PlanTool(ctx context.Context, req ToolPlanRequest) (ToolPlan, error) {
	return s.planTool(ctx, req, true)
}

// planTool can produce a display-only projection without registering the plan
// as an apply authorization. Unified rule previews use that read-only mode.
func (s *Service) planTool(ctx context.Context, req ToolPlanRequest, authorize bool) (ToolPlan, error) {
	s.toolMu.Lock()
	defer s.toolMu.Unlock()
	doc, err := s.store.Load(ctx)
	if err != nil {
		return ToolPlan{}, err
	}
	plan := ToolPlan{RuleID: req.RuleID, Revision: doc.Revision, TargetID: req.TargetID, PresetID: req.PresetID, Tool: req.Tool, Files: []ToolFilePlan{}, Blockers: []Issue{}}
	plan.ID, err = s.idGenerator("toolplan_")
	if err != nil {
		return plan, err
	}
	block := func(err error) (ToolPlan, error) {
		plan.Blockers = append(plan.Blockers, Issue{Code: ErrInvalidEnvironment, Message: err.Error(), Blocking: true})
		return plan, nil
	}
	paths, err := s.toolPaths(doc.Config, req.TargetID, req.Tool)
	if err != nil {
		return block(err)
	}
	config, presetID, mcpSource, err := savedToolConfigurationWithMCPSource(doc.Config, req)
	if err != nil {
		return block(err)
	}
	plan.PresetID = presetID
	plan.MCPSource = mcpSource
	plan.Environment, err = toolConnectionEnvironment(req.Tool, config)
	if err != nil {
		return block(err)
	}
	nativeSettings := nativeToolSettings(AdapterName(req.Tool), config.Settings)
	if req.Tool == "antigravity" && len(nativeSettings) > 0 && len(paths) < 2 {
		return block(fmt.Errorf("Antigravity CLI settings support only the current user scope; project settings publication is unsupported"))
	}
	if err := validateToolSettingsForConfig(doc.Config, req.Tool, config.Settings); err != nil {
		return block(err)
	}
	servers := []MCPServer{}
	for _, id := range mcpSource.ResourceIDs {
		for _, v := range doc.Config.Resources.MCPServers {
			if v.ID == id {
				servers = append(servers, v)
			}
		}
	}
	for i, path := range paths {
		settings := map[string]json.RawMessage{}
		selected := servers
		if req.Tool == "claude" || req.Tool == "antigravity" {
			if i == 0 {
				if mcpSource.Policy == MCPPolicyUnmanaged || (len(servers) == 0 && mcpSource.Policy != MCPPolicyExact) {
					continue
				}
			} else {
				selected = nil
				settings = nativeSettings
				if len(settings) == 0 {
					continue
				}
			}
		} else {
			settings = nativeSettings
			if len(settings) == 0 && (mcpSource.Policy == MCPPolicyUnmanaged || (len(servers) == 0 && mcpSource.Policy != MCPPolicyExact)) {
				continue
			}
		}
		snapshot, mode, err := readNativeSettings(ctx, toolNativeTarget(path, req.Tool))
		if err != nil {
			return block(err)
		}
		if !utf8.Valid(snapshot.NativeContent) {
			return block(fmt.Errorf("native configuration must be UTF-8"))
		}
		if mode&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
			return block(fmt.Errorf("native configuration has unsupported special permissions"))
		}
		var after []byte
		if req.Tool == "codex" {
			after, err = mergeToolTOMLPolicy(snapshot.NativeContent, selected, mcpSource.Policy)
			if err == nil {
				after, err = mergeToolTOMLSettings(after, settings)
			}
		} else {
			policy := mcpSource.Policy
			if i > 0 {
				policy = MCPPolicyUnmanaged
			}
			after, err = mergeToolJSONPolicy(snapshot.NativeContent, settings, selected, req.Tool, policy)
		}
		if err != nil {
			return block(err)
		}
		if len(after) > 1<<20 {
			return block(fmt.Errorf("proposed native configuration exceeds size limit"))
		}
		createdParents := []string{}
		for parent := filepath.Dir(path); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			_, statErr := os.Lstat(parent)
			if statErr == nil {
				break
			}
			if !errors.Is(statErr, os.ErrNotExist) {
				return block(statErr)
			}
			createdParents = append(createdParents, parent)
		}
		plan.Files = append(plan.Files, ToolFilePlan{CreatedParents: createdParents, Path: path, BeforeFingerprint: snapshot.Fingerprint, BeforeExists: snapshot.Exists, BeforeMode: uint32(mode), BeforeContent: string(snapshot.NativeContent), AfterContent: string(after)})
	}
	if authorize {
		if s.toolPlans == nil {
			s.toolPlans = map[string]string{}
		}
		s.toolPlans[plan.ID] = toolPlanDigest(plan)
	}
	return plan, nil
}

func savedToolConfigurationWithMCPSource(cfg Config, req ToolPlanRequest) (ToolConfiguration, string, ResolvedMCPSource, error) {
	if req.RuleID != "" && req.RuleID == req.TargetID {
		if req.PresetID != "" {
			return ToolConfiguration{}, "", ResolvedMCPSource{}, fmt.Errorf("target tool preview cannot select a client-supplied preset")
		}
		for _, target := range cfg.Targets {
			if target.ID != req.TargetID || target.Kind == TargetSystem {
				continue
			}
			configuration, source, err := resolveTargetToolSource(cfg, target, req.Tool)
			if err != nil {
				return ToolConfiguration{}, target.PresetID, ResolvedMCPSource{}, err
			}
			return configuration, target.PresetID, source, nil
		}
		return ToolConfiguration{}, "", ResolvedMCPSource{}, fmt.Errorf("target tool source not found")
	}
	if req.RuleID == UserTargetID {
		if req.PresetID != "" {
			return ToolConfiguration{}, "", ResolvedMCPSource{}, fmt.Errorf("rule tool preview cannot select a client-supplied preset")
		}
		ids, err := ruleApplicationTargets(cfg, req.RuleID)
		if err != nil {
			return ToolConfiguration{}, "", ResolvedMCPSource{}, err
		}
		allowed := false
		for _, id := range ids {
			if id == req.TargetID {
				allowed = true
				break
			}
		}
		if !allowed {
			return ToolConfiguration{}, "", ResolvedMCPSource{}, fmt.Errorf("tool target does not match this rule")
		}
		for _, target := range cfg.Targets {
			if target.ID != UserTargetID {
				continue
			}
			configuration, source, err := resolveTargetToolSource(cfg, target, req.Tool)
			if err != nil {
				return ToolConfiguration{}, target.PresetID, ResolvedMCPSource{}, err
			}
			configured := len(configuration.Settings) > 0 || len(configuration.PoolItemIDs) > 0
			if source.Mode == MCPSourceLegacy && !configured && len(source.ResourceIDs) == 0 {
				return ToolConfiguration{}, target.PresetID, ResolvedMCPSource{}, fmt.Errorf("saved source has no configuration for this tool")
			}
			return configuration, target.PresetID, source, nil
		}
		return ToolConfiguration{}, "", ResolvedMCPSource{}, fmt.Errorf("target not found")
	}

	configuration, presetID, err := savedToolConfiguration(cfg, req)
	if err != nil {
		return ToolConfiguration{}, presetID, ResolvedMCPSource{}, err
	}
	ids := append([]string{}, configuration.MCPServerIDs...)
	configuration.MCPServerIDs = nil
	return configuration, presetID, ResolvedMCPSource{
		Mode: MCPSourceLegacy, ResourceIDs: ids, Managed: len(ids) > 0,
		Policy: MCPPolicyIncremental,
	}, nil
}

// Rule previews bind a saved layer to its own authorized destinations. Inline
// configuration replaces one complete tool; other clients fall back to its Preset.
func savedToolConfiguration(cfg Config, req ToolPlanRequest) (ToolConfiguration, string, error) {
	presetID := req.PresetID
	var inline map[string]ToolConfiguration
	if req.RuleID != "" {
		if req.PresetID != "" {
			return ToolConfiguration{}, "", fmt.Errorf("rule tool preview cannot select a client-supplied preset")
		}
		ids, err := ruleApplicationTargets(cfg, req.RuleID)
		if err != nil {
			return ToolConfiguration{}, "", err
		}
		allowed := false
		for _, id := range ids {
			if id == req.TargetID {
				allowed = true
				break
			}
		}
		if !allowed {
			return ToolConfiguration{}, "", fmt.Errorf("tool target does not match this rule")
		}
		switch req.RuleID {
		case "defaults":
			presetID, inline = cfg.Defaults.PresetID, cfg.Defaults.Tools
		case UserTargetID, SystemTargetID:
			for _, target := range cfg.Targets {
				if target.ID == req.RuleID {
					presetID, inline = target.PresetID, target.Tools
					break
				}
			}
		default:
			for _, rule := range cfg.Rules {
				if rule.ID == req.RuleID {
					presetID, inline = rule.PresetID, rule.Tools
					break
				}
			}
		}
		if config, ok := inline[req.Tool]; ok {
			resolved, err := resolveToolPoolConfiguration(cfg, req.Tool, config)
			return resolved, presetID, err
		}
	}
	for _, preset := range cfg.Presets {
		if preset.ID == presetID {
			if config, ok := preset.Tools[req.Tool]; ok {
				resolved, err := resolveToolPoolConfiguration(cfg, req.Tool, config)
				return resolved, presetID, err
			}
		}
	}
	return ToolConfiguration{}, presetID, fmt.Errorf("saved source has no configuration for this tool")
}

func (s *Service) ImportToolMCPServers(ctx context.Context, req ImportToolMCPServersRequest) (Document, error) {
	doc, err := s.store.Load(ctx)
	if err != nil {
		return Document{}, err
	}
	paths, err := s.toolPaths(doc.Config, req.TargetID, req.Tool)
	if err != nil {
		return Document{}, err
	}
	snapshot, _, err := readNativeSettings(ctx, toolNativeTarget(paths[0], req.Tool))
	if err != nil {
		return Document{}, err
	}
	servers, err := decodeNativeMCP(snapshot.NativeContent, req.Tool)
	if err != nil {
		return Document{}, err
	}
	return s.store.Update(ctx, req.Revision, func(cfg *Config) error {
		for _, server := range servers {
			server.ID, err = s.idGenerator("mcp_")
			if err != nil {
				return err
			}
			existing := false
			for _, v := range cfg.Resources.MCPServers {
				if v.Name == server.Name {
					existing = true
					break
				}
			}
			if !existing {
				cfg.Resources.MCPServers = append(cfg.Resources.MCPServers, server)
			}
		}
		return nil
	})
}
