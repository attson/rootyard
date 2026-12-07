package projectenv

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var mcpNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var mcpEnvNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var mcpHeaderNamePattern = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

func validateMCPServer(server MCPServer) error {
	if strings.TrimSpace(server.ID) == "" || !mcpNamePattern.MatchString(server.Name) {
		return fmt.Errorf("MCP server ID and a portable name (letters, digits, underscore, hyphen) are required")
	}
	for _, v := range append(append([]string{server.ID, server.Name, server.Command, server.URL, server.Description}, server.Args...), mapStrings(server.Env, server.Headers)...) {
		if strings.ContainsRune(v, 0) {
			return fmt.Errorf("MCP configuration contains NUL")
		}
	}
	for key, value := range server.Env {
		if !mcpEnvNamePattern.MatchString(key) || strings.ContainsAny(value, "\x00\r\n") {
			return fmt.Errorf("MCP environment requires valid names and single-line values")
		}
	}
	for key, value := range server.Headers {
		if !mcpHeaderNamePattern.MatchString(key) || strings.ContainsAny(value, "\x00\r\n") {
			return fmt.Errorf("MCP headers require valid names and single-line values")
		}
	}
	switch server.Transport {
	case "stdio":
		if strings.TrimSpace(server.Command) == "" || server.URL != "" || len(server.Headers) > 0 {
			return fmt.Errorf("stdio MCP requires command; URL and headers are unsupported")
		}
	case "http":
		u, err := url.Parse(server.URL)
		if err != nil || u.Host == "" || !oneOf(u.Scheme, "http", "https") || u.User != nil || server.Command != "" || len(server.Args) > 0 || len(server.Env) > 0 {
			return fmt.Errorf("HTTP MCP requires an http(s) URL and no stdio fields")
		}
	default:
		return fmt.Errorf("unsupported MCP transport")
	}
	return nil
}
func mapStrings(maps ...map[string]string) []string {
	var out []string
	for _, m := range maps {
		for k, v := range m {
			out = append(out, k, v)
		}
	}
	return out
}
func validateToolResources(cfg Config) error {
	ids := map[string]MCPServer{}
	names := map[string]bool{}
	for _, server := range cfg.Resources.MCPServers {
		if err := validateMCPServer(server); err != nil {
			return newError(ErrInvalidEnvironment, "invalid MCP server", err.Error())
		}
		if _, ok := ids[server.ID]; ok || names[server.Name] {
			return newError(ErrInvalidEnvironment, "duplicate MCP server ID or name", server.Name)
		}
		ids[server.ID] = server
		names[server.Name] = true
	}
	for _, owner := range toolConfigurationOwners(cfg) {
		for tool, config := range owner.tools {
			resolved, err := resolveToolPoolConfiguration(cfg, tool, config)
			if err != nil {
				return err
			}
			if !oneOf(tool, "codex", "claude", "antigravity") {
				return newError(ErrInvalidEnvironment, "unsupported tool", tool)
			}
			seen := map[string]bool{}
			for _, id := range config.MCPServerIDs {
				if _, ok := ids[id]; !ok || seen[id] {
					return newError(ErrInvalidEnvironment, "missing or duplicate MCP resource", id)
				}
				seen[id] = true
			}
			settings := resolved.Settings
			// Older documents can retain legacy Codex fields here, but native preview
			// still requires those built-ins to use FieldIntents.
			if tool == "codex" {
				settings = map[string]json.RawMessage{}
				for key, raw := range resolved.Settings {
					if field, ok := SettingFieldFor(cfg, AdapterCodex, key); !ok || field.Custom {
						settings[key] = raw
					}
				}
			}
			if err := validateToolSettingsForConfig(cfg, tool, settings); err != nil {
				return newError(ErrInvalidEnvironment, "invalid tool settings", err.Error())
			}
			for k, v := range config.Settings {
				if strings.TrimSpace(k) == "" || !json.Valid(v) {
					return newError(ErrInvalidEnvironment, "invalid tool settings JSON", k)
				}
			}
		}
	}
	return nil
}
func (s *Service) SaveMCPServer(ctx context.Context, req SaveMCPServerRequest) (Document, error) {
	return s.store.Update(ctx, req.Revision, func(cfg *Config) error {
		server := req.Server
		if server.ID == "" {
			var err error
			server.ID, err = s.idGenerator("mcp_")
			if err != nil {
				return err
			}
			cfg.Resources.MCPServers = append(cfg.Resources.MCPServers, server)
			return nil
		}
		for i, v := range cfg.Resources.MCPServers {
			if v.ID == server.ID {
				cfg.Resources.MCPServers[i] = server
				return nil
			}
		}
		return newError(ErrResourceNotFound, "MCP resource not found", server.ID)
	})
}
func (s *Service) DeleteMCPServer(ctx context.Context, revision, id string) (Document, error) {
	return s.store.Update(ctx, revision, func(cfg *Config) error {
		for _, owner := range toolConfigurationOwners(*cfg) {
			if toolsReferenceMCP(owner.tools, id) {
				return newError(ErrMCPInUse, "MCP resource is referenced by saved tool configuration", owner.id)
			}
		}
		for _, target := range cfg.Targets {
			if target.ID != UserTargetID || target.Kind != TargetUser {
				continue
			}
			for _, tool := range []string{"codex", "claude", "antigravity"} {
				_, source, err := resolveTargetToolSource(*cfg, target, tool)
				if err != nil {
					return err
				}
				if source.Managed && stringSliceContains(source.ResourceIDs, id) {
					return newError(ErrMCPInUse, "MCP resource is referenced by a target", target.ID)
				}
			}
		}
		for i, v := range cfg.Resources.MCPServers {
			if v.ID == id {
				cfg.Resources.MCPServers = append(cfg.Resources.MCPServers[:i], cfg.Resources.MCPServers[i+1:]...)
				return nil
			}
		}
		return newError(ErrResourceNotFound, "MCP resource not found", id)
	})
}

// Include each persisted owner even when its configuration is currently overridden.
type toolConfigurationOwner struct {
	id    string
	tools map[string]ToolConfiguration
}

func toolConfigurationOwners(cfg Config) []toolConfigurationOwner {
	owners := []toolConfigurationOwner{{id: "defaults", tools: cfg.Defaults.Tools}}
	for _, p := range cfg.Presets {
		owners = append(owners, toolConfigurationOwner{id: p.ID, tools: p.Tools})
	}
	for _, r := range cfg.Rules {
		owners = append(owners, toolConfigurationOwner{id: r.ID, tools: r.Tools})
	}
	for _, t := range cfg.Targets {
		owners = append(owners, toolConfigurationOwner{id: t.ID, tools: t.Tools})
	}
	return owners
}
func toolsReferenceMCP(tools map[string]ToolConfiguration, id string) bool {
	for _, config := range tools {
		for _, selected := range config.MCPServerIDs {
			if selected == id {
				return true
			}
		}
	}
	return false
}
