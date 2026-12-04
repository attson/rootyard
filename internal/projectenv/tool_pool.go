package projectenv

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Pool values use plain strings, literal booleans and JSON objects. Type checks
// stay shared with native preview validation so a referenced value cannot bypass it.
func toolPoolValue(tool, field, value string, configs ...Config) (json.RawMessage, error) {
	if len(configs) > 0 {
		if definition, ok := SettingFieldFor(configs[0], AdapterName(tool), field); ok && definition.Custom {
			canonical, err := ValidateSettingFieldValue(definition, value)
			if err != nil {
				return nil, err
			}
			if definition.Type == "string" {
				raw, _ := json.Marshal(canonical)
				return raw, nil
			}
			return json.RawMessage(canonical), nil
		}
	}
	invalid := func(err error) (json.RawMessage, error) {
		return nil, newError(ErrInvalidEnvironment, "invalid tool pool value", err.Error())
	}
	if !oneOf(tool, "codex", "claude", "antigravity") {
		return invalid(fmt.Errorf("unsupported tool: %s", tool))
	}
	if strings.HasPrefix(field, "connection.") {
		if strings.TrimSpace(value) == "" {
			return invalid(fmt.Errorf("tool connection pool values must not be empty"))
		}
		connection := &ToolConnection{}
		if err := setToolPoolConnection(connection, field, value); err != nil {
			return invalid(err)
		}
		if err := validateToolConnection(connection); err != nil {
			return invalid(err)
		}
		raw, _ := json.Marshal(value)
		return raw, nil
	}
	if tool == "codex" {
		return invalid(fmt.Errorf("Codex tool settings use legacy field intents"))
	}
	var raw json.RawMessage
	switch field {
	case "alwaysThinkingEnabled", "enableTerminalSandbox", "allowNonWorkspaceAccess", "notifications":
		if !oneOf(value, "true", "false") {
			return invalid(fmt.Errorf("%s must be a boolean", field))
		}
		raw = json.RawMessage(value)
	case "env", "permissions", "hooks":
		var object map[string]any
		decoder := json.NewDecoder(strings.NewReader(value))
		decoder.UseNumber()
		if !json.Valid([]byte(value)) {
			return invalid(fmt.Errorf("%s must be a JSON object", field))
		}
		if err := decoder.Decode(&object); err != nil || object == nil {
			return invalid(fmt.Errorf("%s must be a JSON object", field))
		}
		raw, _ = json.Marshal(object)
	default:
		raw, _ = json.Marshal(value)
	}
	if err := validateToolSettings(tool, map[string]json.RawMessage{field: raw}); err != nil {
		return invalid(err)
	}
	return raw, nil
}

func setToolPoolConnection(connection *ToolConnection, field, value string) error {
	switch field {
	case "connection.apiKey":
		connection.APIKey = value
	case "connection.token":
		connection.Token = value
	case "connection.baseUrl":
		connection.BaseURL = value
	default:
		return fmt.Errorf("unsupported tool connection field: %s", field)
	}
	return nil
}

// Resolve into an independent copy: exact pool references override cached direct
// values, while the persisted snapshots remain intact for backwards compatibility.
func resolveToolPoolConfiguration(cfg Config, tool string, configuration ToolConfiguration) (ToolConfiguration, error) {
	resolved := cloneToolConfigurations(map[string]ToolConfiguration{tool: configuration})[tool]
	items := poolItemsByID(cfg)
	for field, id := range configuration.PoolItemIDs {
		item, ok := items[id]
		if !ok {
			return ToolConfiguration{}, newError(ErrPoolItemNotFound, "configuration pool item not found", id)
		}
		if string(item.Adapter) != tool || item.Field != field {
			return ToolConfiguration{}, newError(ErrPoolReferenceMismatch, "configuration pool reference does not match tool field", id)
		}
		raw, err := toolPoolValue(tool, field, item.Value, cfg)
		if err != nil {
			return ToolConfiguration{}, err
		}
		if strings.HasPrefix(field, "connection.") {
			if resolved.Connection == nil {
				resolved.Connection = &ToolConnection{}
			}
			if err := setToolPoolConnection(resolved.Connection, field, item.Value); err != nil {
				return ToolConfiguration{}, err
			}
		} else {
			if resolved.Settings == nil {
				resolved.Settings = map[string]json.RawMessage{}
			}
			resolved.Settings[field] = raw
		}
	}
	if err := validateToolConnection(resolved.Connection); err != nil {
		return ToolConfiguration{}, newError(ErrInvalidEnvironment, "invalid tool connection", err.Error())
	}
	return resolved, nil
}

func toolsReferencePool(tools map[string]ToolConfiguration, id string) bool {
	for _, configuration := range tools {
		for _, selected := range configuration.PoolItemIDs {
			if selected == id {
				return true
			}
		}
	}
	return false
}

func inlineToolsReferencePool(cfg Config, id string) bool {
	if toolsReferencePool(cfg.Defaults.Tools, id) {
		return true
	}
	for _, rule := range cfg.Rules {
		if toolsReferencePool(rule.Tools, id) {
			return true
		}
	}
	for _, target := range cfg.Targets {
		if toolsReferencePool(target.Tools, id) {
			return true
		}
	}
	return false
}

// Keep legacy field values byte-for-byte; only new structured tool values need
// canonical JSON so whitespace and object key ordering cannot create identities.
func canonicalToolPoolValue(adapter AdapterName, field, value string, configs ...Config) (string, error) {
	if len(configs) > 0 {
		definition, ok := SettingFieldFor(configs[0], adapter, field)
		if !ok {
			return "", newError(ErrInvalidEnvironment, "unregistered setting field", field)
		}
		if definition.Custom {
			return ValidateSettingFieldValue(definition, value)
		}
	}
	if (adapter == AdapterClaude || adapter == AdapterAntigravity) && oneOf(field, "env", "permissions", "hooks") {
		raw, err := toolPoolValue(string(adapter), field, value)
		if err != nil {
			return "", err
		}
		return string(raw), nil
	}
	return value, validatePoolValue(adapter, field, value)
}
