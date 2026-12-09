package projectenv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
)

// Settings discovery reads static native configuration only. In particular it
// never resolves environment-variable references or inspects account OAuth data.
type nativeToolPoolScan struct {
	service           *Service
	config            Config
	candidates        []poolCandidate
	warnings          []Issue
	paths             []string
	visited           map[string]bool
	globals           map[string]bool
	legacyCodexScopes map[string]bool
}

func (s *Service) collectNativeToolPoolCandidates(ctx context.Context, cfg Config, repos []RepositoryCandidate, roots []string) ([]poolCandidate, []Issue, []string) {
	scan := nativeToolPoolScan{service: s, config: cfg, visited: map[string]bool{}, globals: map[string]bool{}, legacyCodexScopes: map[string]bool{}}
	user := ManagedTarget{ID: UserTargetID, Kind: TargetUser}
	// Legacy adapters already inspect user defaults and selected repositories.
	// Native codecs fill in the new non-repository directory scopes only.
	for _, repo := range repos {
		scan.legacyCodexScopes[repo.Path] = true
	}
	for _, tool := range []string{"codex", "claude", "antigravity"} {
		paths, err := s.toolPaths(Config{Targets: []ManagedTarget{user}}, user.ID, tool)
		if err != nil {
			continue
		}
		for _, path := range paths {
			scan.globals[path] = true
		}
		if tool == "codex" {
			scan.globals[filepath.Join(filepath.Dir(paths[0]), "auth.json")] = true
		}
	}
	scan.inspect(ctx, user)
	for _, target := range cfg.Targets {
		if ctx.Err() != nil {
			break
		}
		if target.Kind == TargetDirectory {
			scan.inspect(ctx, target)
		}
	}
	for _, repo := range repos {
		if ctx.Err() != nil {
			break
		}
		scan.inspect(ctx, ManagedTarget{ID: "scan", Kind: TargetDirectory, Path: repo.Path})
	}
	for _, raw := range roots {
		if ctx.Err() != nil {
			break
		}
		root, err := CanonicalRulePath(raw)
		if err != nil {
			scan.warn(raw, "", "unable to inspect native settings location")
			continue
		}
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if walkErr != nil {
				scan.warn(path, "", "unable to inspect native settings location")
				if entry != nil && entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !entry.IsDir() {
				return nil
			} // Descendant directory links are never followed.
			if path != root && ignoredSkillScanDirectory(entry.Name()) {
				return filepath.SkipDir
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			depth := 0
			if relative != "." {
				depth = len(strings.Split(relative, string(filepath.Separator)))
			}
			if depth > 3 {
				return filepath.SkipDir
			}
			scan.inspect(ctx, ManagedTarget{ID: "scan", Kind: TargetDirectory, Path: path})
			if depth == 3 {
				return filepath.SkipDir
			}
			return ctx.Err()
		})
	}
	sort.Strings(scan.paths)
	return deduplicatePoolCandidates(scan.candidates), scan.warnings, scan.paths
}

func (scan *nativeToolPoolScan) warn(path string, adapter AdapterName, message string) {
	scan.warnings = append(scan.warnings, poolScanIssue(path, adapter, message, "", nil))
}

func (scan *nativeToolPoolScan) invalid(path string, adapter AdapterName, key string) {
	// Parser/validator errors can quote native content. Keep values out of results.
	scan.warnings = append(scan.warnings, poolScanIssue(path, adapter, poolCandidateValidationMessage, key, fmt.Errorf("invalid native setting")))
}

func (scan *nativeToolPoolScan) add(path string, adapter AdapterName, key, value string) {
	field, selected := scanSettingFieldFor(scan.config, adapter, key)
	if !selected || !field.Enabled {
		return
	}
	value, err := ValidateSettingFieldValue(field, value)
	if err != nil {
		scan.invalid(path, adapter, key)
		return
	}
	if err := validatePoolValue(adapter, key, value, scan.config); err != nil {
		scan.invalid(path, adapter, key)
		return
	}
	scan.candidates = append(scan.candidates, poolCandidate{Adapter: adapter, Field: key, Value: value, Source: nativeResourceSource(path, adapter)})
}

func (scan *nativeToolPoolScan) read(ctx context.Context, target ManagedTarget, path string, adapter AdapterName) ([]byte, bool) {
	if ctx.Err() != nil || scan.visited[path] {
		return nil, false
	}
	scan.visited[path] = true
	snapshot, _, err := readNativeSettings(ctx, toolNativeTarget(path, string(adapter)))
	if err != nil {
		if ctx.Err() == nil {
			scan.warn(path, adapter, "unable to read native tool settings")
		}
		return nil, false
	}
	if !snapshot.Exists {
		return nil, false
	}
	if target.Kind == TargetDirectory && !scan.globals[path] {
		scan.paths = append(scan.paths, target.Path)
	}
	if !utf8.Valid(snapshot.NativeContent) {
		scan.warn(path, adapter, "invalid native tool settings")
		return nil, false
	}
	return snapshot.NativeContent, true
}

func (scan *nativeToolPoolScan) inspect(ctx context.Context, target ManagedTarget) {
	scan.customGit(ctx, target)
	for _, tool := range []string{"codex", "claude", "antigravity"} {
		if ctx.Err() != nil {
			return
		}
		adapter := AdapterName(tool)
		paths, err := scan.service.toolPaths(Config{Targets: []ManagedTarget{target}}, target.ID, tool)
		if err != nil {
			scan.warn(target.Path, adapter, "unable to locate native tool settings")
			continue
		}
		switch tool {
		case "codex":
			if data, ok := scan.read(ctx, target, paths[0], adapter); ok {
				scan.codex(ctx, paths[0], data, target.Kind == TargetDirectory && !scan.legacyCodexScopes[target.Path])
			}
			if target.Kind == TargetUser {
				path := filepath.Join(filepath.Dir(paths[0]), "auth.json")
				if data, ok := scan.read(ctx, target, path, adapter); ok {
					scan.codexAPIKey(path, data)
				}
			}
		case "claude":
			settings := append([]string(nil), paths[1:]...)
			if target.Kind == TargetDirectory {
				settings = append(settings, filepath.Join(target.Path, ".claude", "settings.json"))
			}
			for _, path := range settings {
				if data, ok := scan.read(ctx, target, path, adapter); ok {
					scan.jsonSettings(path, adapter, data)
				}
			}
		case "antigravity":
			// Only the CLI's user settings are documented; IDE/account stores are separate.
			if target.Kind == TargetUser {
				if data, ok := scan.read(ctx, target, paths[1], adapter); ok {
					scan.jsonSettings(paths[1], adapter, data)
				}
			}
		}
	}
}

func nativePoolSettingSupported(adapter AdapterName, key string) bool {
	if adapter == AdapterClaude {
		return oneOf(key, "model", "env", "permissions", "hooks", "language", "alwaysThinkingEnabled", "effortLevel")
	}
	return oneOf(key, "model", "modelProvider", "agentMode", "toolPermission", "artifactReviewPolicy", "enableTerminalSandbox", "allowNonWorkspaceAccess", "notifications", "verbosity", "permissions")
}

func (scan *nativeToolPoolScan) jsonSettings(path string, adapter AdapterName, data []byte) {
	root, err := parseToolJSON(data)
	if err != nil {
		scan.warn(path, adapter, "invalid native tool settings")
		return
	}
	scan.customJSONSettings(path, adapter, root)
	if adapter == AdapterClaude {
		if raw, exists := root["env"]; exists {
			selected := false
			for _, key := range []string{"env", "env.ANTHROPIC_API_KEY", "env.ANTHROPIC_AUTH_TOKEN", "env.ANTHROPIC_BASE_URL"} {
				if field, ok := scanSettingFieldFor(scan.config, adapter, key); ok && field.Enabled {
					selected = true
				}
			}
			if selected {
				root["env"] = scan.claudeEnvironment(path, raw)
			}
		}
	}
	keys := make([]string, 0, len(root))
	for key := range root {
		field, selected := SettingFieldFor(scan.config, adapter, key)
		if nativePoolSettingSupported(adapter, key) && selected && field.Enabled {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		raw := root[key]
		if raw == nil {
			continue
		}
		if err := validateToolSettings(string(adapter), map[string]json.RawMessage{key: raw}); err != nil {
			scan.invalid(path, adapter, key)
			continue
		}
		value, err := nativePoolValue(raw)
		if err != nil {
			scan.invalid(path, adapter, key)
			continue
		}
		scan.add(path, adapter, key, value)
	}
}

func nativePoolValue(raw json.RawMessage) (string, error) {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return "", err
	}
	if value == nil {
		return "", fmt.Errorf("null setting")
	}
	if text, ok := value.(string); ok {
		return text, nil
	}
	canonical, err := json.Marshal(value)
	return string(canonical), err
}

func (scan *nativeToolPoolScan) claudeEnvironment(path string, raw json.RawMessage) json.RawMessage {
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil || entries == nil {
		scan.invalid(path, AdapterClaude, "env")
		return nil
	}
	originalCount := len(entries)
	for _, mapping := range [][2]string{{"ANTHROPIC_API_KEY", "env.ANTHROPIC_API_KEY"}, {"ANTHROPIC_AUTH_TOKEN", "env.ANTHROPIC_AUTH_TOKEN"}, {"ANTHROPIC_BASE_URL", "env.ANTHROPIC_BASE_URL"}} {
		native, key := mapping[0], mapping[1]
		raw, ok := entries[native]
		if !ok {
			continue
		}
		delete(entries, native)
		var value string
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &value) != nil {
			scan.invalid(path, AdapterClaude, key)
			continue
		}
		scan.add(path, AdapterClaude, key, value)
	}
	if len(entries) == 0 && originalCount > 0 {
		return nil
	}
	result, _ := json.Marshal(entries)
	return result
}

func (scan *nativeToolPoolScan) codex(ctx context.Context, path string, data []byte, collectSettings bool) {
	var root map[string]any
	if err := toml.Unmarshal(data, &root); err != nil {
		scan.warn(path, AdapterCodex, "invalid native tool settings")
		return
	}
	// Retain the existing five field parsers, including directory scopes without
	// Git metadata; these codec reads are independent of repository identification.
	if codec, ok := scan.service.adapterByName["codex"].(NativeSettingsCodec); ok && collectSettings {
		snapshot, err := codec.InspectNativeSettings(ctx, toolNativeTarget(path, "codex"), data, true)
		if err != nil {
			if ctx.Err() == nil {
				scan.warn(path, AdapterCodex, "invalid native Codex settings")
			}
		} else {
			candidates, warnings := snapshotPoolCandidates(AdapterCodex, snapshot, scan.config)
			for i := range candidates {
				candidates[i].Source = nativeResourceSource(path, AdapterCodex)
			}
			scan.candidates = append(scan.candidates, candidates...)
			for _, warning := range warnings {
				scan.invalid(path, AdapterCodex, warning.Key)
			}
		}
	}
	scan.customSettings(path, AdapterCodex, root)
	scan.codexConnection(path, "config", root)
	selected, ok := root["model_provider"].(string)
	if !ok || selected == "" {
		return
	}
	providers, ok := root["model_providers"].(map[string]any)
	if !ok {
		return
	}
	provider, exists := providers[selected]
	if !exists {
		return
	}
	table, ok := provider.(map[string]any)
	if !ok {
		scan.invalid(path, AdapterCodex, "config.model_providers."+selected)
		return
	}
	scan.codexConnection(path, "config.model_providers."+selected, table)
}

func (scan *nativeToolPoolScan) codexConnection(path, prefix string, table map[string]any) {
	for _, mapping := range [][2]string{{"base_url", prefix + ".base_url"}, {"experimental_bearer_token", prefix + ".experimental_bearer_token"}} {
		native, key := mapping[0], mapping[1]
		raw, exists := table[native]
		if !exists {
			continue
		}
		value, ok := raw.(string)
		if !ok {
			scan.invalid(path, AdapterCodex, key)
			continue
		}
		scan.add(path, AdapterCodex, key, value)
	}
}

func (scan *nativeToolPoolScan) codexAPIKey(path string, data []byte) {
	root, err := parseToolJSON(data)
	if err != nil {
		scan.warn(path, AdapterCodex, "invalid native API key configuration")
		return
	}
	raw, ok := root["OPENAI_API_KEY"]
	if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		scan.invalid(path, AdapterCodex, "auth.OPENAI_API_KEY")
		return
	}
	scan.add(path, AdapterCodex, "auth.OPENAI_API_KEY", value)
}
