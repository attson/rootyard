package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

const tokenEstimateMethod = "local-text-v1"
const maxTokenEstimateSkills = 256
const maxTokenEstimateBytes int64 = 64 << 20

type TokenEstimateRequest struct {
	Scope    string   `json:"scope,omitempty"`
	Revision string   `json:"revision,omitempty"`
	SkillIDs []string `json:"skillIds,omitempty"`
	TargetID string   `json:"targetId,omitempty"`
}
type SkillTokenEstimate struct {
	SkillID          string `json:"skillId"`
	Name             string `json:"name"`
	ContentHash      string `json:"contentHash"`
	EntryTokens      int    `json:"entryTokens"`
	BodyTokens       int    `json:"bodyTokens"`
	AdditionalTokens int    `json:"additionalTokens"`
	TextFiles        int    `json:"textFiles"`
	SkippedFiles     int    `json:"skippedFiles"`
	Complete         bool   `json:"complete"`
	Error            string `json:"error,omitempty"`
}
type ClientTokenEstimate struct {
	Tool         string `json:"tool"`
	ConfigTokens int    `json:"configTokens"`
}
type TargetTokenEstimate struct {
	Source           string                `json:"source,omitempty"`
	TargetID         string                `json:"targetId"`
	PresetID         string                `json:"presetId"`
	Managed          bool                  `json:"managed"`
	SkillCount       int                   `json:"skillCount"`
	EntryTokens      int                   `json:"entryTokens"`
	BodyTokens       int                   `json:"bodyTokens"`
	AdditionalTokens int                   `json:"additionalTokens"`
	ConfigTokens     int                   `json:"configTokens"`
	Complete         bool                  `json:"complete"`
	Clients          []ClientTokenEstimate `json:"clients"`
	Warnings         []string              `json:"warnings"`
}
type TokenEstimateResult struct {
	Revision        string                        `json:"revision"`
	Method          string                        `json:"method"`
	Skills          []SkillTokenEstimate          `json:"skills"`
	Target          *TargetTokenEstimate          `json:"target,omitempty"`
	AvailableSkills []AvailableSkillTokenEstimate `json:"availableSkills,omitempty"`
}

type AvailableSkillTokenEstimate struct {
	SkillTokenEstimate
	Path        string `json:"path"`
	Scope       string `json:"scope"`
	Description string `json:"description"`
}

// EstimateTextTokens is a deterministic local approximation, not a model tokenizer.
// Round once per text so mixed scripts do not accumulate per-character rounding.
func EstimateTextTokens(text string) int {
	quarterTokens := 0
	for _, r := range text {
		switch {
		case r < utf8.RuneSelf:
			quarterTokens++
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			quarterTokens += 6
		default:
			quarterTokens += utf8.RuneLen(r) * 2
		}
	}
	return int(math.Ceil(float64(quarterTokens) / 4))
}

// EstimateTokens projects saved managed context or explicitly observes available
// native Skills. It never reads repository source outside native Skill locations,
// registers an apply plan, or runs a tool.
func (s *Service) EstimateTokens(ctx context.Context, req TokenEstimateRequest) (TokenEstimateResult, error) {
	result, err := s.estimateTokens(ctx, req)
	if err == nil {
		return result, nil
	}
	if errors.Is(err, context.Canceled) {
		return TokenEstimateResult{}, context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return TokenEstimateResult{}, context.DeadlineExceeded
	}
	// Validation and filesystem errors may contain configuration values or paths.
	var coded *Error
	if errors.As(err, &coded) {
		return TokenEstimateResult{}, newError(coded.Code, "context estimate unavailable", "")
	}
	return TokenEstimateResult{}, newError(ErrInvalidEnvironment, "context estimate unavailable", "")
}
func (s *Service) estimateTokens(ctx context.Context, req TokenEstimateRequest) (TokenEstimateResult, error) {
	if err := ctx.Err(); err != nil {
		return TokenEstimateResult{}, err
	}
	if req.Scope != "" && req.Scope != "available" || req.Scope == "available" && (req.TargetID == "" || len(req.SkillIDs) != 0) {
		return TokenEstimateResult{}, newError(ErrInvalidEnvironment, "invalid estimate scope", "")
	}
	if len(req.SkillIDs) > maxTokenEstimateSkills {
		return TokenEstimateResult{}, newError(ErrInvalidEnvironment, "too many Skills selected", "")
	}
	doc, err := s.loadTokenEstimateDocument(ctx)
	if err != nil {
		return TokenEstimateResult{}, err
	}
	if req.Revision != "" && req.Revision != doc.Revision {
		return TokenEstimateResult{}, newError(ErrEnvironmentStale, "environment changed", "")
	}
	result := TokenEstimateResult{Revision: doc.Revision, Method: tokenEstimateMethod, Skills: []SkillTokenEstimate{}}
	ids := append([]string{}, req.SkillIDs...)
	selected := []string{}
	if req.TargetID != "" {
		var target ManagedTarget
		found := false
		for _, candidate := range doc.Config.Targets {
			if candidate.ID == req.TargetID {
				target = candidate
				found = true
				break
			}
		}
		if !found {
			return TokenEstimateResult{}, newError(ErrTargetNotFound, "managed target not found", "")
		}
		if req.Scope == "available" {
			return s.estimateAvailableTokens(ctx, doc, target)
		}
		estimate, skillIDs, err := estimateTargetConfiguration(doc.Config, target)
		if err != nil {
			return TokenEstimateResult{}, err
		}
		result.Target = &estimate
		selected = dedupeStrings(skillIDs)
		ids = append(ids, selected...)
	} else if req.SkillIDs == nil {
		for _, skill := range doc.Config.Resources.Skills {
			ids = append(ids, skill.ID)
		}
	}
	ids = dedupeStrings(ids)
	if len(ids) > maxTokenEstimateSkills {
		return TokenEstimateResult{}, newError(ErrInvalidEnvironment, "too many Skills selected", "")
	}
	resources := map[string]SkillResource{}
	for _, resource := range doc.Config.Resources.Skills {
		resources[resource.ID] = resource
	}
	for _, id := range ids {
		if _, ok := resources[id]; !ok {
			return TokenEstimateResult{}, newError(ErrSkillNotFound, "Skill not found", "")
		}
	}
	remaining := maxTokenEstimateBytes
	byID := map[string]SkillTokenEstimate{}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return TokenEstimateResult{}, err
		}
		estimate := estimateSkillTokens(ctx, s.store.paths, resources[id], &remaining)
		if err := ctx.Err(); err != nil {
			return TokenEstimateResult{}, err
		}
		byID[id] = estimate
		result.Skills = append(result.Skills, estimate)
	}
	if result.Target != nil {
		for _, id := range selected {
			skill := byID[id]
			result.Target.EntryTokens += skill.EntryTokens
			result.Target.BodyTokens += skill.BodyTokens
			result.Target.AdditionalTokens += skill.AdditionalTokens
			if !skill.Complete {
				result.Target.Complete = false
			}
		}
		if !result.Target.Complete {
			result.Target.Warnings = append(result.Target.Warnings, "One or more Skill artifacts could not be fully estimated.")
		}
	}
	// A result cannot silently cross a saved policy update during artifact reads.
	latest, err := s.loadTokenEstimateDocument(ctx)
	if err != nil {
		return TokenEstimateResult{}, err
	}
	if latest.Revision != doc.Revision {
		return TokenEstimateResult{}, newError(ErrEnvironmentStale, "environment changed", "")
	}
	return result, nil
}

// This is a managed-configuration projection, independent of native publication.
// Explicit target bindings isolate Defaults and rules. Otherwise tools layer
// shallow-to-deep, with each inline client replacing that client's whole config.
func estimateTargetConfiguration(cfg Config, target ManagedTarget) (TargetTokenEstimate, []string, error) {
	skillSource, err := resolveTargetSkillSource(cfg, target)
	preset, managed := skillSource.Preset, skillSource.PresetFound
	estimate := TargetTokenEstimate{TargetID: target.ID, PresetID: preset.ID, Managed: managed || skillSource.Managed, Complete: true, Clients: []ClientTokenEstimate{}, Warnings: []string{}}
	if err != nil {
		return estimate, nil, err
	}
	tools := map[string]ToolConfiguration{}
	applyTools := func(presetID string, inline map[string]ToolConfiguration) {
		for _, candidate := range cfg.Presets {
			if candidate.ID == presetID {
				for tool, config := range candidate.Tools {
					tools[tool] = config
				}
				break
			}
		}
		for tool, config := range inline {
			tools[tool] = config
		}
	}
	legacy := map[string]ResolvedField{}
	if target.PresetID != "" {
		applyTools(target.PresetID, target.Tools)
		for key, intent := range expandPresetFields(preset.Codex, poolItemsByID(cfg)) {
			legacy[key] = ResolvedField{Intent: intent}
		}
	} else if target.Kind == TargetDirectory {
		applyTools(cfg.Defaults.PresetID, cfg.Defaults.Tools)
		path, err := canonicalResolutionPath(target.Path)
		if err != nil {
			return estimate, nil, err
		}
		rules, err := matchingDirectoryRules(cfg.Rules, path)
		if err != nil {
			return estimate, nil, err
		}
		for _, rule := range rules {
			applyTools(rule.PresetID, rule.Tools)
		}
		for tool, config := range target.Tools {
			tools[tool] = config
		}
		// Saved Codex-only Defaults/rules also describe managed context without
		// selecting Skills. This projection does not change native apply gating.
		resolved, err := Resolve(cfg, target.Path, EnvironmentFields{})
		if err != nil {
			return estimate, nil, err
		}
		legacy = resolved.Codex
	} else {
		for tool, config := range target.Tools {
			tools[tool] = config
		}
	}
	if target.Kind != TargetDirectory {
		for key, intent := range target.Codex {
			if intent.Mode != ModeInherit {
				legacy[key] = ResolvedField{Intent: intent}
				estimate.Managed = true
			}
		}

	}
	for _, field := range legacy {
		if field.Intent.Mode != ModeInherit {
			estimate.Managed = true
		}
	}
	servers := map[string]MCPServer{}
	for _, server := range cfg.Resources.MCPServers {
		servers[server.ID] = server
	}
	for _, tool := range []string{"codex", "claude", "antigravity"} {
		configuration, configured := tools[tool]
		mcpIDs := append([]string{}, configuration.MCPServerIDs...)
		if target.Kind == TargetUser && target.ID == UserTargetID {
			resolvedSettings, source, err := resolveTargetToolSource(cfg, target, tool)
			if err != nil {
				return estimate, nil, err
			}
			configuration = resolvedSettings
			configured = len(configuration.Settings) > 0 || configuration.Connection != nil || len(configuration.PoolItemIDs) > 0
			mcpIDs = nil
			if source.Managed {
				mcpIDs = append(mcpIDs, source.ResourceIDs...)
				estimate.Managed = true
			}
		}
		settings := map[string]json.RawMessage{}
		if tool == "codex" {
			for key, field := range legacy {
				if field.Intent.Mode == ModeSet && tokenSettingAllowed(cfg, tool, key) {
					value, _ := json.Marshal(field.Intent.Value)
					settings[key] = value
				}
			}
		}
		mcp := map[string]any{}
		if configured {
			estimate.Managed = true
			resolved, err := resolveToolPoolConfiguration(cfg, tool, configuration)
			if err != nil {
				return estimate, nil, err
			}
			for key, value := range resolved.Settings {
				if tokenSettingAllowed(cfg, tool, key) {
					settings[key] = value
				}
			}
			if target.Kind != TargetUser || target.ID != UserTargetID {
				mcpIDs = resolved.MCPServerIDs
			}
		}
		for _, id := range dedupeStrings(mcpIDs) {
			server, ok := servers[id]
			if !ok {
				return estimate, nil, newError(ErrResourceNotFound, "MCP resource not found", "")
			}
			safe := map[string]any{"transport": server.Transport}
			if server.Description != "" {
				safe["description"] = server.Description
			}
			if server.Transport == "http" {
				parsed, err := url.Parse(server.URL)
				if err != nil {
					return estimate, nil, newError(ErrInvalidEnvironment, "invalid MCP URL", "")
				}
				parsed.User = nil
				parsed.RawQuery = ""
				parsed.ForceQuery = false
				parsed.Fragment = ""
				parsed.RawFragment = ""
				safe["url"] = parsed.String()
			} else {
				safe["command"] = server.Command
				if len(server.Args) > 0 {
					safe["args"] = server.Args
				}
			}
			mcp[server.Name] = safe
		}
		if !configured && len(settings) == 0 && len(mcp) == 0 {
			continue
		}
		document := map[string]any{}
		if len(settings) > 0 {
			document["settings"] = settings
		}
		if len(mcp) > 0 {
			document["mcpServers"] = mcp
		}
		count := 0
		if len(document) > 0 {
			text, err := json.Marshal(document)
			if err != nil {
				return estimate, nil, err
			}
			count = EstimateTextTokens(string(text))
		}
		estimate.Clients = append(estimate.Clients, ClientTokenEstimate{Tool: tool, ConfigTokens: count})
		estimate.ConfigTokens += count
	}
	skillIDs := []string{}
	if skillSource.Managed {
		skillIDs = dedupeStrings(skillSource.ResourceIDs)
	}
	estimate.SkillCount = len(skillIDs)
	if !estimate.Managed {
		estimate.Warnings = append(estimate.Warnings, "This scope has no managed AI context.")
	}
	return estimate, skillIDs, nil
}
func tokenSettingAllowed(cfg Config, tool, key string) bool {
	if key == "env" || strings.HasPrefix(key, "env.") || key == "connection" || strings.HasPrefix(key, "connection.") {
		return false
	}
	definition, found := SettingFieldFor(cfg, AdapterName(tool), key)
	return !found || !definition.Sensitive
}

// The normal Store.Load may persist a legacy migration. The estimator reuses its
// validation and absent-document behavior with all configuration writes disabled.
func (s *Service) loadTokenEstimateDocument(ctx context.Context) (Document, error) {
	readonly := *s.store
	readonly.writeFile = func(string, []byte, os.FileMode) error {
		return newError(ErrUnsupportedVersion, "reload environment configuration before estimating", "")
	}
	var document Document
	err := withFileLock(ctx, readonly.paths.ConfigLock, func() error {
		var err error
		document, err = readonly.loadUnlocked()
		return err
	})
	return document, err
}
