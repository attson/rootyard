package projectenv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type SettingField struct {
	Adapter   AdapterName `json:"adapter"`
	Key       string      `json:"key"`
	Type      string      `json:"type"`
	Enabled   bool        `json:"enabled"`
	Sensitive bool        `json:"sensitive"`
	Custom    bool        `json:"custom"`
}
type SaveSettingFieldsRequest struct {
	Revision string         `json:"revision"`
	Fields   []SettingField `json:"fields"`
}

func builtinSettingFields() []SettingField {
	fields := []SettingField{}
	add := func(adapter AdapterName, typ string, sensitive bool, keys ...string) {
		for _, key := range keys {
			_, connection := toolConnectionFieldRole(adapter, key)
			enabled := adapter == AdapterGit && (key == "user.name" || key == "user.email") || connection
			fields = append(fields, SettingField{Adapter: adapter, Key: key, Type: typ, Enabled: enabled, Sensitive: sensitive})
		}
	}
	add(AdapterGit, "string", false, "user.name", "user.email", "user.signingKey", "gpg.format")
	add(AdapterGit, "boolean", false, "commit.gpgSign", "tag.gpgSign")
	add(AdapterCodex, "string", false, SupportedCodexKeys...)
	add(AdapterClaude, "string", false, "model", "language", "effortLevel")
	add(AdapterClaude, "boolean", false, "alwaysThinkingEnabled")
	add(AdapterClaude, "json", true, "env", "permissions", "hooks")
	add(AdapterAntigravity, "string", false, "model", "modelProvider", "agentMode", "toolPermission", "artifactReviewPolicy", "verbosity")
	add(AdapterAntigravity, "boolean", false, "enableTerminalSandbox", "allowNonWorkspaceAccess", "notifications")
	add(AdapterAntigravity, "json", true, "permissions")
	add(AdapterCodex, "string", true, "OPENAI_API_KEY", "OPENAI_BASE_URL", "auth.OPENAI_API_KEY", "config.base_url", "config.experimental_bearer_token")
	add(AdapterClaude, "string", true, "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "env.ANTHROPIC_API_KEY", "env.ANTHROPIC_AUTH_TOKEN", "env.ANTHROPIC_BASE_URL")
	add(AdapterAntigravity, "string", true, "GEMINI_API_KEY", "GOOGLE_GEMINI_BASE_URL", "env.GEMINI_API_KEY", "env.GOOGLE_GEMINI_BASE_URL")
	return fields
}

// Absent registries select Git identity and AI connection fields by default.
// Saved selections override defaults. Returned slices are independent.
func EffectiveSettingFields(cfg Config) []SettingField {
	defaults := builtinSettingFields()
	if cfg.SettingFields == nil {
		return defaults
	}
	selected := map[string]SettingField{}
	for _, field := range cfg.SettingFields {
		selected[string(field.Adapter)+"\x00"+field.Key] = field
	}
	for i, field := range defaults {
		if saved, ok := selected[string(field.Adapter)+"\x00"+field.Key]; ok {
			defaults[i] = saved
			delete(selected, string(field.Adapter)+"\x00"+field.Key)
		}
	}
	for _, field := range cfg.SettingFields {
		if _, ok := selected[string(field.Adapter)+"\x00"+field.Key]; ok {
			defaults = append(defaults, field)
		}
	}
	return defaults
}
func SettingFieldFor(cfg Config, adapter AdapterName, key string) (SettingField, bool) {
	for _, field := range EffectiveSettingFields(cfg) {
		if field.Adapter == adapter && field.Key == key {
			return field, true
		}
	}
	if _, ok := toolConnectionFieldRole(adapter, key); ok {
		return SettingField{Adapter: adapter, Key: key, Type: "string", Enabled: true, Sensitive: true}, true
	}
	return SettingField{}, false
}

func scanSettingFieldFor(cfg Config, adapter AdapterName, sourceKey string) (SettingField, bool) {
	if targetKey, ok := toolConnectionTargetField(adapter, sourceKey); ok {
		return SettingFieldFor(cfg, adapter, targetKey)
	}
	return SettingFieldFor(cfg, adapter, sourceKey)
}

var settingPathSegment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

func validateSettingFields(cfg Config) error {
	builtins := map[string]SettingField{}
	for _, field := range builtinSettingFields() {
		builtins[string(field.Adapter)+"\x00"+field.Key] = field
	}
	seen := map[string]bool{}
	for _, field := range cfg.SettingFields {
		id := string(field.Adapter) + "\x00" + field.Key
		if seen[id] {
			return fmt.Errorf("duplicate setting field: %s", field.Key)
		}
		seen[id] = true
		if !oneOf(string(field.Adapter), "git", "codex", "claude", "antigravity") || !oneOf(field.Type, "string", "boolean", "number", "json") {
			return fmt.Errorf("invalid setting field adapter or type: %s", field.Key)
		}
		if builtin, ok := builtins[id]; ok {
			if field.Custom || field.Type != builtin.Type || field.Sensitive != builtin.Sensitive {
				return fmt.Errorf("built-in setting metadata is immutable: %s", field.Key)
			}
			continue
		}
		if !field.Custom {
			return fmt.Errorf("unknown setting must be custom: %s", field.Key)
		}
		if field.Adapter == AdapterGit {
			if err := ValidateGitSettingKey(field.Key); err != nil {
				return err
			}
		} else {
			for _, segment := range strings.Split(field.Key, ".") {
				if !settingPathSegment.MatchString(segment) || oneOf(segment, "__proto__", "prototype", "constructor") {
					return fmt.Errorf("invalid native object path: %s", field.Key)
				}
			}
			for _, reserved := range []string{"connection", "mcpServers", "mcp_servers"} {
				if pathsOverlap(field.Key, reserved) {
					return fmt.Errorf("reserved native setting path: %s", field.Key)
				}
			}
		}
	}
	effective := EffectiveSettingFields(cfg)
	for i, a := range effective {
		for _, b := range effective[i+1:] {
			if _, connection := toolConnectionFieldRole(a.Adapter, a.Key); connection {
				continue
			}
			if _, connection := toolConnectionFieldRole(b.Adapter, b.Key); connection {
				continue
			}
			if a.Adapter == b.Adapter && pathsOverlap(settingFieldPathIdentity(a), settingFieldPathIdentity(b)) {
				return fmt.Errorf("overlapping native setting paths: %s and %s", a.Key, b.Key)
			}
		}
	}
	return nil
}
func pathsOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+".")
}
func canonicalSettingNumber(value string) (string, error) {
	if !json.Valid([]byte(value)) {
		return "", fmt.Errorf("invalid JSON number")
	}
	var n json.Number
	d := json.NewDecoder(strings.NewReader(value))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return "", fmt.Errorf("invalid number")
	}
	var ok bool
	n, ok = v.(json.Number)
	if !ok {
		return "", fmt.Errorf("number required")
	}
	s := string(n)
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign = "-"
		s = s[1:]
	}
	exp := 0
	if p := strings.IndexAny(s, "eE"); p >= 0 {
		var err error
		exp, err = strconv.Atoi(s[p+1:])
		if err != nil || exp > 10000 || exp < -10000 {
			return "", fmt.Errorf("number exponent out of range")
		}
		s = s[:p]
	}
	if p := strings.IndexByte(s, '.'); p >= 0 {
		exp -= len(s) - p - 1
		s = s[:p] + s[p+1:]
	}
	s = strings.TrimLeft(s, "0")
	if s == "" {
		return "0", nil
	}
	for strings.HasSuffix(s, "0") {
		s = s[:len(s)-1]
		exp++
	}
	if exp >= 0 {
		return sign + s + strings.Repeat("0", exp), nil
	}
	point := len(s) + exp
	if point > 0 {
		return sign + s[:point] + "." + s[point:], nil
	}
	return sign + "0." + strings.Repeat("0", -point) + s, nil
}
func normalizeSettingJSON(value any) (any, error) {
	switch v := value.(type) {
	case json.Number:
		s, err := canonicalSettingNumber(string(v))
		return json.Number(s), err
	case []any:
		for i, x := range v {
			n, err := normalizeSettingJSON(x)
			if err != nil {
				return nil, err
			}
			v[i] = n
		}
	case map[string]any:
		for key, x := range v {
			n, err := normalizeSettingJSON(x)
			if err != nil {
				return nil, err
			}
			v[key] = n
		}
	}
	return value, nil
}
func ValidateSettingFieldValue(field SettingField, value string) (string, error) {
	if !field.Custom {
		if err := validatePoolValue(field.Adapter, field.Key, value); err != nil {
			return "", err
		}
		return canonicalToolPoolValue(field.Adapter, field.Key, value)
	}
	if strings.ContainsRune(value, 0) {
		return "", fmt.Errorf("setting value contains NUL")
	}
	switch field.Type {
	case "string":
		return value, nil
	case "boolean":
		if oneOf(value, "true", "false") {
			return value, nil
		}
		return "", fmt.Errorf("boolean must be true or false")
	case "number":
		return canonicalSettingNumber(value)
	case "json":
		if !json.Valid([]byte(value)) {
			return "", fmt.Errorf("invalid JSON setting")
		}
		if err := rejectToolJSONDuplicates([]byte(value)); err != nil {
			return "", err
		}
		decoder := json.NewDecoder(bytes.NewBufferString(value))
		decoder.UseNumber()
		var decoded any
		if err := decoder.Decode(&decoded); err != nil {
			return "", err
		}
		normalized, err := normalizeSettingJSON(decoded)
		if err != nil {
			return "", err
		}
		raw, err := json.Marshal(normalized)
		return string(raw), err
	default:
		return "", fmt.Errorf("unknown setting type")
	}
}
func settingFieldUsed(cfg Config, field SettingField) bool {
	for _, item := range cfg.Resources.Settings {
		if item.Adapter == field.Adapter && item.Field == field.Key {
			return true
		}
	}
	for _, item := range cfg.Resources.IgnoredSettings {
		if item.Adapter == field.Adapter && item.Field == field.Key {
			return true
		}
	}
	for _, owner := range toolConfigurationOwners(cfg) {
		if tool, ok := owner.tools[string(field.Adapter)]; ok {
			if _, ok := tool.Settings[field.Key]; ok {
				return true
			}
			if _, ok := tool.PoolItemIDs[field.Key]; ok {
				return true
			}
		}
	}
	if field.Adapter == AdapterGit || field.Adapter == AdapterCodex {
		maps := []FieldMap{cfg.Defaults.Git}
		if field.Adapter == AdapterCodex {
			maps = []FieldMap{cfg.Defaults.Codex}
		}
		for _, p := range cfg.Presets {
			if field.Adapter == AdapterGit {
				maps = append(maps, p.Git)
			} else {
				maps = append(maps, p.Codex)
			}
		}
		for _, r := range cfg.Rules {
			if field.Adapter == AdapterGit {
				maps = append(maps, r.Git)
			} else {
				maps = append(maps, r.Codex)
			}
		}
		for _, t := range cfg.Targets {
			if field.Adapter == AdapterGit {
				maps = append(maps, t.Git)
			} else {
				maps = append(maps, t.Codex)
			}
		}
		for _, m := range maps {
			if _, ok := m[field.Key]; ok {
				return true
			}
		}
	}
	return false
}
func (s *Service) SaveSettingFields(ctx context.Context, req SaveSettingFieldsRequest) (Document, error) {
	return s.store.Update(ctx, req.Revision, func(cfg *Config) error {
		next := *cfg
		next.SettingFields = append([]SettingField{}, req.Fields...)
		if err := validateSettingFields(next); err != nil {
			return err
		}
		for _, old := range EffectiveSettingFields(*cfg) {
			if !old.Custom || !settingFieldUsed(*cfg, old) {
				continue
			}
			field, ok := SettingFieldFor(next, old.Adapter, old.Key)
			if !ok || field.Type != old.Type || field.Sensitive != old.Sensitive || field.Custom != old.Custom {
				return fmt.Errorf("setting field has saved values or references: %s", old.Key)
			}
		}
		cfg.SettingFields = EffectiveSettingFields(next)
		return nil
	})
}

func validateGitFieldsForConfig(cfg Config, fields FieldMap) error {
	for key, intent := range fields {
		field, ok := SettingFieldFor(cfg, AdapterGit, key)
		if !ok {
			return newError(ErrInvalidEnvironment, "unregistered Git setting", key)
		}
		if field.Custom && intent.Mode == ModeSet {
			if _, err := ValidateSettingFieldValue(field, intent.Value); err != nil {
				return err
			}
		}
	}
	return validateFields(fields)
}
func ValidateEnvironmentFieldsForConfig(cfg Config, fields EnvironmentFields) error {
	if err := validateGitFieldsForConfig(cfg, fields.Git); err != nil {
		return err
	}
	return validateCodexFields(fields.Codex)
}
func validateToolSettingsForConfig(cfg Config, tool string, settings map[string]json.RawMessage) error {
	if _, err := toolConnectionEnvironment(tool, ToolConfiguration{Settings: settings}); err != nil {
		return err
	}
	for key, raw := range settings {
		field, ok := SettingFieldFor(cfg, AdapterName(tool), key)
		if !ok {
			return fmt.Errorf("unregistered tool setting: %s", key)
		}
		if _, connection := toolConnectionFieldRole(AdapterName(tool), key); connection {
			continue
		}
		if !field.Custom {
			if tool == "codex" {
				return fmt.Errorf("Codex built-in settings use field intents: %s", key)
			}
			if err := validateToolSettings(tool, map[string]json.RawMessage{key: raw}); err != nil {
				return err
			}
			continue
		}
		value := string(raw)
		if field.Type == "string" {
			var decoded string
			if err := json.Unmarshal(raw, &decoded); err != nil || strings.TrimSpace(string(raw)) == "null" {
				return fmt.Errorf("setting %s requires a string", key)
			}
			value = decoded
		}
		if _, err := ValidateSettingFieldValue(field, value); err != nil {
			return fmt.Errorf("invalid setting %s: %w", key, err)
		}
	}
	return nil
}

func settingFieldPathIdentity(field SettingField) string {
	if field.Adapter != AdapterGit {
		return field.Key
	}
	parts := strings.Split(field.Key, ".")
	parts[0] = strings.ToLower(parts[0])
	parts[len(parts)-1] = strings.ToLower(parts[len(parts)-1])
	return strings.Join(parts, ".")
}
