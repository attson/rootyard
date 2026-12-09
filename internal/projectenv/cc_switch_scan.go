package projectenv

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/pelletier/go-toml/v2"
	_ "modernc.org/sqlite"
)

const (
	ccSwitchMinSchemaVersion = 20
	ccSwitchMaxProviders     = 4096
	ccSwitchMaxConfigBytes   = 1 << 20
	ccSwitchInspectMessage   = "inspect CC Switch configuration"
)

type ccSwitchProvider struct {
	ID        string
	AppType   string
	Name      string
	Settings  string
	Oversized bool
	Invalid   bool
}

type ccSwitchFieldMapping struct {
	key     string
	adapter AdapterName
	field   string
}

var ccSwitchEnvMappings = map[string][]ccSwitchFieldMapping{
	"claude": {
		{key: "ANTHROPIC_API_KEY", adapter: AdapterClaude, field: "env.ANTHROPIC_API_KEY"},
		{key: "ANTHROPIC_AUTH_TOKEN", adapter: AdapterClaude, field: "env.ANTHROPIC_AUTH_TOKEN"},
		{key: "ANTHROPIC_BASE_URL", adapter: AdapterClaude, field: "env.ANTHROPIC_BASE_URL"},
	},
	"gemini": {
		{key: "GEMINI_API_KEY", adapter: AdapterAntigravity, field: "env.GEMINI_API_KEY"},
		{key: "GOOGLE_GEMINI_BASE_URL", adapter: AdapterAntigravity, field: "env.GOOGLE_GEMINI_BASE_URL"},
	},
}

func defaultCCSwitchDBPaths() []string {
	home, _ := os.UserHomeDir()
	return ccSwitchDefaultDBPaths(runtime.GOOS, home, os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA"))
}

func ccSwitchDefaultDBPaths(goos, home, appData, localAppData string) []string {
	paths := []string{}
	if home != "" {
		paths = append(paths, filepath.Join(home, ".cc-switch", "cc-switch.db"))
	}
	switch goos {
	case "darwin":
		if home != "" {
			paths = append(paths, filepath.Join(home, "Library", "Application Support", "cc-switch", "cc-switch.db"))
		}
	case "windows":
		if appData != "" {
			paths = append(paths, filepath.Join(appData, "cc-switch", "cc-switch.db"))
		}
		if localAppData != "" {
			paths = append(paths, filepath.Join(localAppData, "cc-switch", "cc-switch.db"))
		}
	}
	unique := paths[:0]
	seen := map[string]struct{}{}
	for _, path := range paths {
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		unique = append(unique, path)
	}
	return unique
}

func (s *Service) collectCCSwitchPoolCandidates(ctx context.Context, cfg Config) ([]poolCandidate, []Issue) {
	path, issue := firstCCSwitchDatabase(s.ccSwitchDBPaths())
	if issue != nil {
		return nil, []Issue{*issue}
	}
	if path == "" {
		return nil, nil
	}
	providers, err := readCCSwitchProviders(ctx, path)
	if err != nil {
		return nil, []Issue{ccSwitchDatabaseIssue(path, err)}
	}
	candidates := []poolCandidate{}
	warnings := []Issue{}
	canonicalPath, err := filepath.Abs(path)
	if err != nil {
		return nil, []Issue{ccSwitchDatabaseIssue(path, errors.New("invalid database path"))}
	}
	canonicalPath = filepath.Clean(canonicalPath)
	for _, provider := range providers {
		if ctx.Err() != nil {
			return candidates, warnings
		}
		if provider.Invalid {
			warnings = append(warnings, ccSwitchProviderIssue(AdapterName("cc-switch"), provider.Name, "record"))
			continue
		}
		var extracted []poolCandidate
		var issues []Issue
		source := ResourceSource{
			Kind:  ResourceSourceCCSwitch,
			ID:    stableResourceSourceID(ResourceSourceCCSwitch, canonicalPath, provider.ID),
			Label: "CC Switch / " + normalizedCCSwitchProviderName(provider.Name, ccSwitchAdapter(provider.AppType)),
		}
		switch provider.AppType {
		case "claude", "gemini":
			extracted, issues = ccSwitchEnvProviderCandidates(cfg, source, provider)
		case "codex":
			extracted, issues = ccSwitchCodexProviderCandidates(cfg, source, provider)
		default:
			continue
		}
		candidates = append(candidates, extracted...)
		warnings = append(warnings, issues...)
	}
	return candidates, warnings
}

func firstCCSwitchDatabase(paths []string) (string, *Issue) {
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			continue
		}
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			issue := ccSwitchDatabaseIssue(path, errors.New("database metadata is unavailable"))
			return "", &issue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			issue := ccSwitchDatabaseIssue(path, errors.New("database path is a symbolic link"))
			return "", &issue
		}
		if !info.Mode().IsRegular() {
			issue := ccSwitchDatabaseIssue(path, errors.New("database path is not a regular file"))
			return "", &issue
		}
		return path, nil
	}
	return "", nil
}

func readCCSwitchProviders(ctx context.Context, path string) ([]ccSwitchProvider, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, errors.New("invalid database path")
	}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}
	query := dsn.Query()
	query.Set("mode", "ro")
	dsn.RawQuery = query.Encode()
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, errors.New("open read-only database")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		return nil, errors.New("open read-only database")
	}
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return nil, errors.New("read database version")
	}
	if version < ccSwitchMinSchemaVersion {
		return nil, fmt.Errorf("unsupported database schema version %d", version)
	}
	if err := validateCCSwitchProviderSchema(ctx, db); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT id, app_type, name,
		CASE WHEN length(CAST(settings_config AS BLOB)) <= ? THEN settings_config ELSE '' END,
		length(CAST(settings_config AS BLOB))
		FROM providers ORDER BY app_type, name, id LIMIT ?`, ccSwitchMaxConfigBytes, ccSwitchMaxProviders+1)
	if err != nil {
		return nil, errors.New("read providers")
	}
	defer rows.Close()
	providers := make([]ccSwitchProvider, 0)
	for rows.Next() {
		var id, appType, name, settings sql.NullString
		var size sql.NullInt64
		if err := rows.Scan(&id, &appType, &name, &settings, &size); err != nil {
			return nil, errors.New("read provider record")
		}
		if len(providers) == ccSwitchMaxProviders {
			return nil, errors.New("provider count exceeds safety limit")
		}
		provider := ccSwitchProvider{
			ID:       id.String,
			AppType:  appType.String,
			Name:     name.String,
			Settings: settings.String,
			Invalid:  !id.Valid || strings.TrimSpace(id.String) == "" || !appType.Valid || !name.Valid || !settings.Valid || !size.Valid,
		}
		provider.Oversized = size.Valid && size.Int64 > ccSwitchMaxConfigBytes
		providers = append(providers, provider)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.New("read providers")
	}
	return providers, nil
}

func validateCCSwitchProviderSchema(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, "PRAGMA table_info(providers)")
	if err != nil {
		return errors.New("read provider schema")
	}
	defer rows.Close()
	columns := map[string]bool{}
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, dataType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primaryKey); err != nil {
			return errors.New("read provider schema")
		}
		columns[name] = true
	}
	for _, required := range []string{"id", "app_type", "name", "settings_config"} {
		if !columns[required] {
			return errors.New("unsupported provider schema")
		}
	}
	return rows.Err()
}

func ccSwitchEnvProviderCandidates(cfg Config, source ResourceSource, provider ccSwitchProvider) ([]poolCandidate, []Issue) {
	adapter := ccSwitchAdapter(provider.AppType)
	if provider.Oversized {
		return nil, []Issue{ccSwitchProviderIssue(adapter, provider.Name, "settings_config")}
	}
	var outer map[string]json.RawMessage
	if err := json.Unmarshal([]byte(provider.Settings), &outer); err != nil {
		return nil, []Issue{ccSwitchProviderIssue(adapter, provider.Name, "settings_config")}
	}
	var env map[string]json.RawMessage
	if raw, ok := outer["env"]; ok {
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, []Issue{ccSwitchProviderIssue(adapter, provider.Name, "env")}
		}
	}
	return ccSwitchMappedCandidates(cfg, source, provider.Name, env, ccSwitchEnvMappings[provider.AppType])
}

func ccSwitchCodexProviderCandidates(cfg Config, source ResourceSource, provider ccSwitchProvider) ([]poolCandidate, []Issue) {
	if provider.Oversized {
		return nil, []Issue{ccSwitchProviderIssue(AdapterCodex, provider.Name, "settings_config")}
	}
	var outer map[string]json.RawMessage
	if err := json.Unmarshal([]byte(provider.Settings), &outer); err != nil {
		return nil, []Issue{ccSwitchProviderIssue(AdapterCodex, provider.Name, "settings_config")}
	}
	candidates := []poolCandidate{}
	warnings := []Issue{}
	var auth map[string]json.RawMessage
	if raw, ok := outer["auth"]; ok {
		if err := json.Unmarshal(raw, &auth); err != nil {
			warnings = append(warnings, ccSwitchProviderIssue(AdapterCodex, provider.Name, "auth"))
		} else {
			extracted, issues := ccSwitchMappedCandidates(cfg, source, provider.Name, auth, []ccSwitchFieldMapping{{key: "OPENAI_API_KEY", adapter: AdapterCodex, field: "auth.OPENAI_API_KEY"}})
			candidates = append(candidates, extracted...)
			warnings = append(warnings, issues...)
		}
	}
	configText, exists, err := ccSwitchJSONString(outer, "config")
	if err != nil {
		warnings = append(warnings, ccSwitchProviderIssue(AdapterCodex, provider.Name, "config"))
		return candidates, warnings
	}
	if !exists || strings.TrimSpace(configText) == "" {
		return candidates, warnings
	}
	var config struct {
		BaseURL                 string `toml:"base_url"`
		ExperimentalBearerToken string `toml:"experimental_bearer_token"`
		ModelProvider           string `toml:"model_provider"`
		ModelProviders          map[string]struct {
			BaseURL                 string `toml:"base_url"`
			ExperimentalBearerToken string `toml:"experimental_bearer_token"`
		} `toml:"model_providers"`
	}
	if err := toml.Unmarshal([]byte(configText), &config); err != nil {
		warnings = append(warnings, ccSwitchProviderIssue(AdapterCodex, provider.Name, "config"))
		return candidates, warnings
	}
	values := map[string]json.RawMessage{}
	if config.BaseURL != "" {
		values["base_url"], _ = json.Marshal(config.BaseURL)
	}
	if config.ExperimentalBearerToken != "" {
		values["token"], _ = json.Marshal(config.ExperimentalBearerToken)
	}
	extracted, issues := ccSwitchMappedCandidates(cfg, source, provider.Name, values, []ccSwitchFieldMapping{
		{key: "base_url", adapter: AdapterCodex, field: "config.base_url"},
		{key: "token", adapter: AdapterCodex, field: "config.experimental_bearer_token"},
	})
	candidates = append(candidates, extracted...)
	warnings = append(warnings, issues...)
	if config.ModelProvider == "" {
		return candidates, warnings
	}
	providerConfig, exists := config.ModelProviders[config.ModelProvider]
	if !exists {
		return candidates, warnings
	}
	providerValues := map[string]json.RawMessage{}
	if providerConfig.BaseURL != "" {
		providerValues["base_url"], _ = json.Marshal(providerConfig.BaseURL)
	}
	if providerConfig.ExperimentalBearerToken != "" {
		providerValues["token"], _ = json.Marshal(providerConfig.ExperimentalBearerToken)
	}
	extracted, providerIssues := ccSwitchMappedCandidates(cfg, source, provider.Name, providerValues, []ccSwitchFieldMapping{
		{key: "base_url", adapter: AdapterCodex, field: "config.model_providers." + config.ModelProvider + ".base_url"},
		{key: "token", adapter: AdapterCodex, field: "config.model_providers." + config.ModelProvider + ".experimental_bearer_token"},
	})
	candidates = append(candidates, extracted...)
	warnings = append(warnings, providerIssues...)
	return candidates, warnings
}

func ccSwitchMappedCandidates(cfg Config, source ResourceSource, providerName string, values map[string]json.RawMessage, mappings []ccSwitchFieldMapping) ([]poolCandidate, []Issue) {
	candidates := []poolCandidate{}
	warnings := []Issue{}
	for _, mapping := range mappings {
		field, ok := scanSettingFieldFor(cfg, mapping.adapter, mapping.field)
		if !ok || !field.Enabled {
			continue
		}
		value, exists, err := ccSwitchJSONString(values, mapping.key)
		if err != nil {
			warnings = append(warnings, ccSwitchProviderIssue(mapping.adapter, providerName, mapping.field))
			continue
		}
		if !exists || strings.TrimSpace(value) == "" {
			continue
		}
		if err := validatePoolValue(mapping.adapter, mapping.field, value, cfg); err != nil {
			warnings = append(warnings, ccSwitchProviderIssue(mapping.adapter, providerName, mapping.field))
			continue
		}
		name := normalizedCCSwitchProviderName(providerName, mapping.adapter)
		candidates = append(candidates, poolCandidate{
			Adapter: mapping.adapter,
			Field:   mapping.field,
			Value:   value,
			Source:  source,
			Name:    "CC Switch / " + name + " / " + mapping.field,
		})
	}
	return candidates, warnings
}

func ccSwitchJSONString(values map[string]json.RawMessage, key string) (string, bool, error) {
	raw, ok := values[key]
	if !ok || string(raw) == "null" {
		return "", false, nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", true, errors.New("value is not a string")
	}
	return value, true, nil
}

func ccSwitchAdapter(appType string) AdapterName {
	switch appType {
	case "claude":
		return AdapterClaude
	case "gemini":
		return AdapterAntigravity
	default:
		return AdapterName(appType)
	}
}

func normalizedCCSwitchProviderName(name string, adapter AdapterName) string {
	name = strings.Map(func(value rune) rune {
		if unicode.IsControl(value) {
			return -1
		}
		return value
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		name = string(adapter) + " provider"
	}
	runes := []rune(name)
	if len(runes) > 120 {
		name = string(runes[:120])
	}
	return name
}

func ccSwitchProviderIssue(adapter AdapterName, providerName, field string) Issue {
	name := normalizedCCSwitchProviderName(providerName, adapter)
	return poolScanIssue("", adapter, poolCandidateValidationMessage, name+" / "+field, errors.New("invalid CC Switch provider value"))
}

func ccSwitchDatabaseIssue(path string, err error) Issue {
	detail := "CC Switch database is unavailable"
	if err != nil {
		detail = err.Error()
	}
	return Issue{Code: ErrScanWarning, Message: ccSwitchInspectMessage, Detail: detail, Path: path}
}
