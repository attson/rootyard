package projectenv

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

func nativeMCPEntry(server MCPServer, tool string) map[string]any {
	v := map[string]any{}
	if server.Transport == "stdio" {
		v["command"] = server.Command
		if len(server.Args) > 0 {
			v["args"] = server.Args
		}
		if len(server.Env) > 0 {
			v["env"] = server.Env
		}
		if tool == "claude" {
			v["type"] = "stdio"
		}
	} else {
		key := "url"
		if tool == "antigravity" {
			key = "serverUrl"
		}
		v[key] = server.URL
		if len(server.Headers) > 0 {
			headerKey := "headers"
			if tool == "codex" {
				headerKey = "http_headers"
			}
			v[headerKey] = server.Headers
		}
		if tool == "claude" {
			v["type"] = "http"
		}
	}
	return v
}

// Native JSON duplicates are ambiguous: rewriting one would silently discard data.
func rejectToolJSONDuplicates(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var value func() error
	value = func() error {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		delimiter, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delimiter {
		case '{':
			seen := map[string]bool{}
			for decoder.More() {
				token, err := decoder.Token()
				if err != nil {
					return err
				}
				key, ok := token.(string)
				if !ok || seen[key] {
					return fmt.Errorf("duplicate native JSON key: %v", token)
				}
				seen[key] = true
				if err := value(); err != nil {
					return err
				}
			}
		case '[':
			for decoder.More() {
				if err := value(); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("unexpected native JSON delimiter")
		}
		_, err = decoder.Token()
		return err
	}
	return value()
}
func mergeNativeMCPEntry(existing map[string]any, server MCPServer, tool string) map[string]any {
	for _, key := range []string{"type", "command", "args", "env", "url", "serverUrl", "headers", "http_headers"} {
		delete(existing, key)
	}
	for key, value := range nativeMCPEntry(server, tool) {
		existing[key] = value
	}
	return existing
}
func parseToolJSON(data []byte) (map[string]json.RawMessage, error) {
	root := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(data)) == 0 {
		return root, nil
	}
	if err := rejectToolJSONDuplicates(data); err != nil {
		return nil, err
	}
	if err := decodeStrictJSON(data, &root); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("native configuration must be a JSON object")
	}
	return root, nil
}
func mergeToolJSON(data []byte, settings map[string]json.RawMessage, servers []MCPServer, tool string) ([]byte, error) {
	return mergeToolJSONPolicy(data, settings, servers, tool, MCPPolicyIncremental)
}

func mergeToolJSONPolicy(data []byte, settings map[string]json.RawMessage, servers []MCPServer, tool string, policy MCPPolicy) ([]byte, error) {
	root, err := parseToolJSON(data)
	if err != nil {
		return nil, err
	}
	for k, v := range settings {
		if err := setToolJSONPath(root, strings.Split(k, "."), v); err != nil {
			return nil, err
		}
	}
	if policy != MCPPolicyUnmanaged && (len(servers) > 0 || policy == MCPPolicyExact) {
		existing := map[string]json.RawMessage{}
		if raw, ok := root["mcpServers"]; ok {
			if err := json.Unmarshal(raw, &existing); err != nil || existing == nil {
				return nil, fmt.Errorf("mcpServers must be an object")
			}
		}
		updated := existing
		if policy == MCPPolicyExact {
			updated = map[string]json.RawMessage{}
		}
		for _, server := range servers {
			entry := map[string]any{}
			if old, ok := existing[server.Name]; ok {
				decoder := json.NewDecoder(bytes.NewReader(old))
				decoder.UseNumber()
				if err := decoder.Decode(&entry); err != nil || entry == nil {
					return nil, fmt.Errorf("selected MCP server must be an object: %s", server.Name)
				}
			}
			entry = mergeNativeMCPEntry(entry, server, tool)
			raw, _ := json.Marshal(entry)
			updated[server.Name] = raw
		}
		if policy == MCPPolicyExact && len(updated) == 0 {
			delete(root, "mcpServers")
		} else {
			raw, _ := json.Marshal(updated)
			root["mcpServers"] = raw
		}
	}
	out, err := json.MarshalIndent(root, "", "  ")
	return append(out, '\n'), err
}

// Keep every unselected TOML byte. Selected server tables are replaced together
// with their nested tables; unsupported inline/dotted layouts fail closed.
func mergeToolTOML(data []byte, servers []MCPServer) ([]byte, error) {
	return mergeToolTOMLPolicy(data, servers, MCPPolicyIncremental)
}

func mergeToolTOMLPolicy(data []byte, servers []MCPServer, policy MCPPolicy) ([]byte, error) {
	if policy == MCPPolicyUnmanaged {
		return append([]byte{}, data...), nil
	}
	var root map[string]any
	if err := toml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	selected := map[string]MCPServer{}
	for _, v := range servers {
		selected[v.Name] = v
	}
	type section struct {
		start, end int
		name       string
	}
	var sections []section
	parser := unstable.Parser{}
	parser.Reset(data)
	for parser.NextExpression() {
		e := parser.Expression()
		if e.Kind != unstable.Table && e.Kind != unstable.ArrayTable {
			continue
		}
		it := e.Key()
		keys := []string{}
		offset := 0
		for it.Next() {
			if len(keys) == 0 {
				offset = int(it.Node().Raw.Offset)
			}
			keys = append(keys, string(it.Node().Data))
		}
		start := bytes.LastIndexByte(data[:offset], '\n') + 1
		if len(sections) > 0 {
			sections[len(sections)-1].end = start
		}
		name := ""
		if len(keys) > 1 && keys[0] == "mcp_servers" {
			name = keys[1]
		}
		sections = append(sections, section{start: start, end: len(data), name: name})
	}
	if err := parser.Error(); err != nil {
		return nil, err
	}
	if existing, ok := root["mcp_servers"]; ok {
		table, ok := existing.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("mcp_servers must be a table")
		}
		mustLocate := selected
		if policy == MCPPolicyExact {
			mustLocate = map[string]MCPServer{}
			for name := range table {
				mustLocate[name] = MCPServer{Name: name}
			}
		}
		for name := range mustLocate {
			if _, exists := table[name]; !exists {
				continue
			}
			found := false
			for _, s := range sections {
				if s.name == name {
					found = true
				}
			}
			if !found {
				return nil, fmt.Errorf("selected MCP uses inline or dotted TOML; edit it manually before applying")
			}
		}
	}
	out := append([]byte{}, data...)
	for i := len(sections) - 1; i >= 0; i-- {
		sec := sections[i]
		_, chosen := selected[sec.name]
		if chosen || (policy == MCPPolicyExact && sec.name != "") {
			out = append(out[:sec.start], out[sec.end:]...)
		}
	}
	for _, server := range servers {
		entry := map[string]any{}
		if nativeServers, ok := root["mcp_servers"].(map[string]any); ok {
			if old, exists := nativeServers[server.Name]; exists {
				var valid bool
				entry, valid = old.(map[string]any)
				if !valid {
					return nil, fmt.Errorf("selected MCP server must be a table: %s", server.Name)
				}
			}
		}
		entry = mergeNativeMCPEntry(entry, server, "codex")
		encoded, err := toml.Marshal(map[string]any{"mcp_servers": map[string]any{server.Name: entry}})
		if err != nil {
			return nil, err
		}
		// A named server table creates its parent implicitly. Emitting the
		// marshaler's empty parent header makes a later exact replan redefine
		// [mcp_servers], which TOML correctly rejects as a duplicate table.
		encoded = bytes.Replace(encoded, []byte("[mcp_servers]\n"), nil, 1)
		if len(out) > 0 {
			if out[len(out)-1] != '\n' {
				out = append(out, '\n')
			}
			if !bytes.HasSuffix(out, []byte("\n\n")) {
				out = append(out, '\n')
			}
		}
		out = append(out, encoded...)
	}
	var verified map[string]any
	if err := toml.Unmarshal(out, &verified); err != nil {
		return nil, err
	}
	return out, nil
}
func decodeNativeMCP(data []byte, tool string) ([]MCPServer, error) {
	var entries map[string]json.RawMessage
	if tool == "codex" {
		var root struct {
			MCP map[string]map[string]any `toml:"mcp_servers"`
		}
		if err := toml.Unmarshal(data, &root); err != nil {
			return nil, err
		}
		entries = map[string]json.RawMessage{}
		for k, v := range root.MCP {
			raw, _ := json.Marshal(v)
			entries[k] = raw
		}
	} else {
		root, err := parseToolJSON(data)
		if err != nil {
			return nil, err
		}
		if raw, ok := root["mcpServers"]; ok {
			if err := json.Unmarshal(raw, &entries); err != nil || entries == nil {
				return nil, fmt.Errorf("mcpServers must be an object")
			}
		}
	}
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	out := []MCPServer{}
	for _, name := range names {
		var v struct {
			Type        string            `json:"type"`
			Command     string            `json:"command"`
			Args        []string          `json:"args"`
			Env         map[string]string `json:"env"`
			URL         string            `json:"url"`
			ServerURL   string            `json:"serverUrl"`
			Headers     map[string]string `json:"headers"`
			HTTPHeaders map[string]string `json:"http_headers"`
		}
		if err := json.Unmarshal(entries[name], &v); err != nil {
			return nil, err
		}
		if v.Type != "" && !oneOf(v.Type, "stdio", "http") {
			return nil, fmt.Errorf("unsupported MCP transport for %s", name)
		}
		server := MCPServer{Name: name, Transport: "stdio", Command: v.Command, Args: v.Args, Env: v.Env, URL: v.URL, Headers: v.Headers}
		if tool == "antigravity" && v.ServerURL != "" {
			server.URL = v.ServerURL
		}
		if tool == "codex" {
			server.Headers = v.HTTPHeaders
		}
		if server.URL != "" {
			server.Transport = "http"
		}
		out = append(out, server)
	}
	return out, nil
}
func validateToolSettings(tool string, settings map[string]json.RawMessage) error {
	if len(settings) == 0 {
		return nil
	}
	if tool == "antigravity" {
		return validateAntigravityCLISettings(settings)
	}
	if tool != "claude" {
		return fmt.Errorf("%s tool settings are unsupported here; use the existing Codex fields editor for Codex settings", tool)
	}
	for k, raw := range settings {
		if !oneOf(k, "model", "env", "permissions", "hooks", "language", "alwaysThinkingEnabled", "effortLevel") {
			return fmt.Errorf("unsupported Claude setting: %s", k)
		}
		if strings.ContainsRune(k, 0) {
			return fmt.Errorf("invalid setting name")
		}
		switch k {
		case "model", "language", "effortLevel":
			var value string
			if err := json.Unmarshal(raw, &value); err != nil || strings.TrimSpace(value) == "" {
				return fmt.Errorf("Claude setting %s must be a non-empty string", k)
			}
		case "alwaysThinkingEnabled":
			var value bool
			if string(raw) == "null" {
				return fmt.Errorf("Claude setting %s must be a boolean", k)
			}
			if err := json.Unmarshal(raw, &value); err != nil {
				return fmt.Errorf("Claude setting %s must be a boolean", k)
			}
		case "env":
			var value map[string]string
			if err := json.Unmarshal(raw, &value); err != nil || value == nil {
				return fmt.Errorf("Claude env must be a string map")
			}
			for key, value := range value {
				if !mcpEnvNamePattern.MatchString(key) || strings.ContainsAny(value, "\x00\r\n") {
					return fmt.Errorf("Claude env contains invalid variables")
				}
			}
		default:
			var value map[string]json.RawMessage
			if err := json.Unmarshal(raw, &value); err != nil || value == nil {
				return fmt.Errorf("Claude setting %s must be an object", k)
			}
		}
	}
	return nil
}
