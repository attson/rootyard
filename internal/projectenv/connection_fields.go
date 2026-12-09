package projectenv

import "strings"

type connectionFieldRole string

const (
	connectionRoleAPIKey  connectionFieldRole = "apiKey"
	connectionRoleToken   connectionFieldRole = "token"
	connectionRoleBaseURL connectionFieldRole = "baseUrl"
)

func toolConnectionFieldRole(adapter AdapterName, field string) (connectionFieldRole, bool) {
	switch adapter {
	case AdapterCodex:
		switch field {
		case "OPENAI_API_KEY", "auth.OPENAI_API_KEY":
			return connectionRoleAPIKey, true
		case "config.experimental_bearer_token":
			return connectionRoleToken, true
		case "OPENAI_BASE_URL", "config.base_url":
			return connectionRoleBaseURL, true
		}
		parts := strings.Split(field, ".")
		if len(parts) == 4 && parts[0] == "config" && parts[1] == "model_providers" && parts[2] != "" {
			switch parts[3] {
			case "experimental_bearer_token":
				return connectionRoleToken, true
			case "base_url":
				return connectionRoleBaseURL, true
			}
		}
	case AdapterClaude:
		switch field {
		case "ANTHROPIC_API_KEY", "env.ANTHROPIC_API_KEY":
			return connectionRoleAPIKey, true
		case "ANTHROPIC_AUTH_TOKEN", "env.ANTHROPIC_AUTH_TOKEN":
			return connectionRoleToken, true
		case "ANTHROPIC_BASE_URL", "env.ANTHROPIC_BASE_URL":
			return connectionRoleBaseURL, true
		}
	case AdapterAntigravity:
		switch field {
		case "GEMINI_API_KEY", "env.GEMINI_API_KEY":
			return connectionRoleAPIKey, true
		case "GOOGLE_GEMINI_BASE_URL", "env.GOOGLE_GEMINI_BASE_URL":
			return connectionRoleBaseURL, true
		}
	}
	return "", false
}

func toolConnectionTargetField(adapter AdapterName, field string) (string, bool) {
	role, ok := toolConnectionFieldRole(adapter, field)
	if !ok {
		return "", false
	}
	return toolConnectionRoleTargetField(adapter, role)
}

func toolConnectionRoleTargetField(adapter AdapterName, role connectionFieldRole) (string, bool) {
	switch adapter {
	case AdapterCodex:
		if role == connectionRoleBaseURL {
			return "OPENAI_BASE_URL", true
		}
		return "OPENAI_API_KEY", true
	case AdapterClaude:
		switch role {
		case connectionRoleAPIKey:
			return "ANTHROPIC_API_KEY", true
		case connectionRoleToken:
			return "ANTHROPIC_AUTH_TOKEN", true
		case connectionRoleBaseURL:
			return "ANTHROPIC_BASE_URL", true
		}
	case AdapterAntigravity:
		if role == connectionRoleBaseURL {
			return "GOOGLE_GEMINI_BASE_URL", true
		}
		if role == connectionRoleAPIKey {
			return "GEMINI_API_KEY", true
		}
	}
	return "", false
}
