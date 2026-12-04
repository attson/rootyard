package projectenv

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"unicode/utf8"
)

type discoveredMCPServer struct {
	server MCPServer
	path   string
}

// Native reads share the tool adapters' bounded, link-rejecting file reader.
// Discovery collects inert resources; the resource scan publishes them once.
type mcpResourceScan struct {
	service *Service
	result  *ResourceScanResult
	visited map[string]bool
	servers []discoveredMCPServer
	paths   []string
}

func (scan *mcpResourceScan) warn(path, message, detail string) {
	scan.result.MCPWarnings = append(scan.result.MCPWarnings, Issue{Code: ErrScanWarning, Message: message, Path: path, Detail: detail})
}

func (scan *mcpResourceScan) inspect(ctx context.Context, target ManagedTarget, progress func(string, bool)) error {
	if target.Kind == TargetSystem {
		return nil
	}
	for _, tool := range []string{"codex", "claude", "antigravity"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		paths, err := scan.service.toolPaths(Config{Targets: []ManagedTarget{target}}, target.ID, tool)
		if err != nil {
			scan.warn(target.Path, "unable to inspect MCP location", tool+": "+err.Error())
			continue
		}
		if tool == "claude" && target.Kind == TargetDirectory {
			// Shared settings are an additional discovery source; publication
			// continues to own only the adapter's settings.local.json destination.
			settingsPaths := append(paths[1:], filepath.Join(target.Path, ".claude", "settings.json"))
			for _, path := range settingsPaths {
				if err := scan.inspectSettingsDirectory(ctx, target, path, tool, progress); err != nil {
					return err
				}
			}
		}
		path := paths[0]
		if scan.visited[path] {
			continue
		}
		scan.visited[path] = true
		snapshot, _, err := readNativeSettings(ctx, toolNativeTarget(path, tool))
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			scan.warn(path, "unable to read MCP configuration", err.Error())
			progress(path, false)
			continue
		}
		if !snapshot.Exists {
			continue
		}
		scan.recordDirectory(target, path, tool)
		if !utf8.Valid(snapshot.NativeContent) {
			scan.warn(path, "invalid MCP configuration", "native configuration must be UTF-8")
			continue
		}
		servers, err := decodeNativeMCP(snapshot.NativeContent, tool)
		if err != nil {
			scan.warn(path, "invalid MCP configuration", err.Error())
			progress(path, false)
			continue
		}
		for _, server := range servers {
			server.ID = "discovered"
			if err := validateMCPServer(server); err != nil {
				scan.warn(path, "invalid MCP server", server.Name+": "+err.Error())
				continue
			}
			server.ID = ""
			scan.servers = append(scan.servers, discoveredMCPServer{server: server, path: path})
		}
		progress(path, false)
	}
	return ctx.Err()
}

// Read settings only to recognize their containing directory. Native values
// never enter imported resources, result objects, or warning details.
func (scan *mcpResourceScan) inspectSettingsDirectory(ctx context.Context, target ManagedTarget, path, tool string, progress func(string, bool)) error {
	if scan.visited[path] {
		return ctx.Err()
	}
	scan.visited[path] = true
	snapshot, _, err := readNativeSettings(ctx, toolNativeTarget(path, tool))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		scan.warn(path, "unable to read native tool settings", err.Error())
		progress(path, false)
		return ctx.Err()
	}
	if snapshot.Exists {
		scan.recordDirectory(target, path, tool)
		progress(path, false)
	}
	return ctx.Err()
}

func (scan *mcpResourceScan) recordDirectory(target ManagedTarget, path, tool string) {
	if target.Kind != TargetDirectory {
		return
	}
	// Explicit traversal can overlap a built-in user's native source. Keep
	// every such location global, including the secondary settings file.
	globalPaths, err := scan.service.toolPaths(Config{Targets: []ManagedTarget{{ID: UserTargetID, Kind: TargetUser}}}, UserTargetID, tool)
	if err == nil {
		for _, globalPath := range globalPaths {
			if path == globalPath {
				return
			}
		}
	}
	scan.paths = append(scan.paths, target.Path)
}

func (scan *mcpResourceScan) publish(ctx context.Context, cfg *Config) error {
	for _, discovered := range scan.servers {
		if err := ctx.Err(); err != nil {
			return err
		}
		server := discovered.server
		exists := false
		for _, existing := range cfg.Resources.MCPServers {
			if existing.Name != server.Name {
				continue
			}
			exists = true
			if !sameMCPConfiguration(existing, server) {
				scan.warn(discovered.path, "MCP name conflict; kept existing resource", server.Name)
			}
			if !containsMCPResource(scan.result.MCPImported, existing.ID) && !containsMCPResource(scan.result.MCPExisting, existing.ID) {
				scan.result.MCPExisting = append(scan.result.MCPExisting, existing)
			}
			break
		}
		if exists {
			continue
		}
		id, err := scan.service.idGenerator("mcp_")
		if err != nil {
			return fmt.Errorf("create MCP resource ID: %w", err)
		}
		server.ID = id
		cfg.Resources.MCPServers = append(cfg.Resources.MCPServers, server)
		scan.result.MCPImported = append(scan.result.MCPImported, server)
	}
	return ctx.Err()
}

func containsMCPResource(servers []MCPServer, id string) bool {
	for _, server := range servers {
		if server.ID == id {
			return true
		}
	}
	return false
}

func sameMCPConfiguration(a, b MCPServer) bool {
	a.ID, b.ID, a.Description, b.Description = "", "", "", ""
	if len(a.Args) == 0 {
		a.Args = nil
	}
	if len(b.Args) == 0 {
		b.Args = nil
	}
	if len(a.Env) == 0 {
		a.Env = nil
	}
	if len(b.Env) == 0 {
		b.Env = nil
	}
	if len(a.Headers) == 0 {
		a.Headers = nil
	}
	if len(b.Headers) == 0 {
		b.Headers = nil
	}
	return reflect.DeepEqual(a, b)
}
