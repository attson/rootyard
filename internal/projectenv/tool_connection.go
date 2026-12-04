package projectenv

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// ToolConnection is saved configuration. Its environment snapshot is never
// written to shell profiles, project .env files, or a client's account keyring.
type ToolConnection struct {
	APIKey  string `json:"apiKey,omitempty"`
	Token   string `json:"token,omitempty"`
	BaseURL string `json:"baseUrl,omitempty"`
}

func validateToolConnection(connection *ToolConnection) error {
	if connection == nil {
		return nil
	}
	if connection.APIKey != "" && connection.Token != "" {
		return fmt.Errorf("tool connection must select either API key or token")
	}
	for _, value := range []string{connection.APIKey, connection.Token, connection.BaseURL} {
		if strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return fmt.Errorf("tool connection values must contain no control characters")
		}
	}
	if connection.BaseURL != "" {
		u, err := url.Parse(connection.BaseURL)
		if err != nil || !oneOf(u.Scheme, "http", "https") || u.Hostname() == "" || u.User != nil {
			return fmt.Errorf("tool connection base URL must be an http(s) URL without embedded credentials")
		}
	}
	return nil
}

func toolConnectionEnvironment(tool string, config ToolConfiguration) (map[string]string, error) {
	connection := config.Connection
	if err := validateToolConnection(connection); err != nil {
		return nil, err
	}
	if connection == nil {
		return nil, nil
	}
	env := map[string]string{}
	var apiKeyName, tokenName, baseURLName string
	switch tool {
	case "codex":
		apiKeyName, tokenName, baseURLName = "OPENAI_API_KEY", "OPENAI_API_KEY", "OPENAI_BASE_URL"
	case "claude":
		apiKeyName, tokenName, baseURLName = "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL"
	case "antigravity":
		if connection.Token != "" {
			return nil, fmt.Errorf("Antigravity CLI model connections do not support an arbitrary token; use a Gemini API key or the native account sign-in")
		}
		if connection.APIKey != "" {
			var provider string
			_ = json.Unmarshal(config.Settings["modelProvider"], &provider)
			if provider != "gemini" {
				return nil, fmt.Errorf("Antigravity CLI API keys require the user setting modelProvider to be gemini; the key alone is ignored")
			}
		}
		apiKeyName, baseURLName = "GEMINI_API_KEY", "GOOGLE_GEMINI_BASE_URL"
	default:
		return nil, fmt.Errorf("unsupported tool connection")
	}
	if connection.APIKey != "" {
		env[apiKeyName] = connection.APIKey
	}
	if connection.Token != "" {
		env[tokenName] = connection.Token
	}
	if connection.BaseURL != "" {
		env[baseURLName] = connection.BaseURL
	}
	if len(env) == 0 {
		return nil, nil
	}
	return env, nil
}

var antigravityPermissionRule = regexp.MustCompile(`^(command|read_file|write_file|read_url|execute_url|mcp|unsandboxed)\(.*\)$`)

// Documented CLI subset from https://antigravity.google/schemas/v1/settings.json.
// App/IDE preferences and account telemetry use different native storage.
func validateAntigravityCLISettings(settings map[string]json.RawMessage) error {
	enums := map[string][]string{
		"modelProvider":        {"", "gemini"},
		"agentMode":            {"", "accept-edits", "auto", "plan"},
		"toolPermission":       {"request-review", "proceed-in-sandbox", "always-proceed", "strict"},
		"artifactReviewPolicy": {"asks-for-review", "agent-decides", "always-proceed"},
		"verbosity":            {"high", "medium", "low"},
	}
	for key, raw := range settings {
		if options, ok := enums[key]; ok {
			var value string
			if strings.TrimSpace(string(raw)) == "null" || json.Unmarshal(raw, &value) != nil || !oneOf(value, options...) {
				return fmt.Errorf("invalid Antigravity CLI setting: %s", key)
			}
			continue
		}
		switch key {
		case "model":
			var value string
			if strings.TrimSpace(string(raw)) == "null" || json.Unmarshal(raw, &value) != nil || strings.IndexFunc(value, unicode.IsControl) >= 0 {
				return fmt.Errorf("Antigravity CLI model must be a string without control characters")
			}
		case "enableTerminalSandbox", "allowNonWorkspaceAccess", "notifications":
			var value bool
			if strings.TrimSpace(string(raw)) == "null" || json.Unmarshal(raw, &value) != nil {
				return fmt.Errorf("Antigravity CLI setting %s must be a boolean", key)
			}
		case "permissions":
			var permissions map[string]json.RawMessage
			if json.Unmarshal(raw, &permissions) != nil || permissions == nil {
				return fmt.Errorf("Antigravity CLI permissions must be an object")
			}
			for kind, entries := range permissions {
				var rules []string
				if !oneOf(kind, "allow", "ask", "deny") || json.Unmarshal(entries, &rules) != nil || rules == nil {
					return fmt.Errorf("Antigravity CLI permissions require allow, ask, or deny string arrays")
				}
				for _, rule := range rules {
					if !antigravityPermissionRule.MatchString(rule) || strings.IndexFunc(rule, unicode.IsControl) >= 0 {
						return fmt.Errorf("invalid Antigravity CLI permission rule")
					}
				}
			}
		default:
			return fmt.Errorf("unsupported Antigravity CLI setting: %s", key)
		}
	}
	return nil
}
