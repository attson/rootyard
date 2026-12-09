package projectenv

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func writeCCSwitchFixture(t *testing.T, version int, providers [][3]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cc-switch.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE providers (
		id TEXT PRIMARY KEY NOT NULL,
		app_type TEXT NOT NULL,
		name TEXT NOT NULL,
		settings_config TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = " + strconv.Itoa(version)); err != nil {
		t.Fatal(err)
	}
	for index, provider := range providers {
		if _, err := db.Exec(`INSERT INTO providers(id, app_type, name, settings_config) VALUES(?, ?, ?, ?)`, index, provider[0], provider[1], provider[2]); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestSettingsScanCCSwitchIsOptInAndImportsSupportedProviders(t *testing.T) {
	providers := [][3]string{
		{"claude", "Work Claude", `{"env":{"ANTHROPIC_API_KEY":"claude-key","ANTHROPIC_AUTH_TOKEN":"claude-token","ANTHROPIC_BASE_URL":"https://claude.example.test"}}`},
		{"codex", "Work Codex", `{"auth":{"OPENAI_API_KEY":"codex-key"},"config":"model_provider = 'custom'\nexperimental_bearer_token = 'codex-token'\n[model_providers.custom]\nbase_url = 'https://codex.example.test'\n[model_providers.unselected]\nbase_url = 'https://ignored.example.test'\nexperimental_bearer_token = 'ignored-token'\n"}`},
		{"gemini", "Work Gemini", `{"env":{"GEMINI_API_KEY":"gemini-key","GOOGLE_GEMINI_BASE_URL":"https://gemini.example.test"},"config":{}}`},
		{"grokbuild", "Unsupported", `{"config":"secret-unsupported"}`},
	}
	path := writeCCSwitchFixture(t, 20, providers)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, doc := targetTestService(t)
	pathCalls := 0
	s.ccSwitchDBPaths = func() []string { pathCalls++; return []string{path} }

	if _, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true}, nil); err != nil {
		t.Fatal(err)
	}
	if pathCalls != 0 {
		t.Fatalf("disabled CC Switch resolved database paths %d times", pathCalls)
	}
	after, _ := s.GetDocument(context.Background())
	result, err := s.Scan(context.Background(), ScanRequest{Revision: after.Revision, CollectPool: true, Sources: []string{PoolScanSourceCCSwitch}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pathCalls != 1 {
		t.Fatalf("enabled CC Switch path calls = %d", pathCalls)
	}
	after, _ = s.GetDocument(context.Background())
	got := map[string]string{}
	for _, item := range after.Config.Resources.Settings {
		got[string(item.Adapter)+":"+item.Field+":"+item.Value] = item.Name
		if item.Source.Kind != ResourceSourceCCSwitch || item.Source.ID == "" || !strings.Contains(item.Source.Label, "Work") {
			t.Fatalf("unexpected CC Switch source: %+v", item.Source)
		}
	}
	want := map[string]string{
		"claude:ANTHROPIC_API_KEY:claude-key":                            "CC Switch / Work Claude / env.ANTHROPIC_API_KEY",
		"claude:ANTHROPIC_AUTH_TOKEN:claude-token":                       "CC Switch / Work Claude / env.ANTHROPIC_AUTH_TOKEN",
		"claude:ANTHROPIC_BASE_URL:https://claude.example.test":          "CC Switch / Work Claude / env.ANTHROPIC_BASE_URL",
		"codex:OPENAI_API_KEY:codex-key":                                 "CC Switch / Work Codex / auth.OPENAI_API_KEY",
		"codex:OPENAI_API_KEY:codex-token":                               "CC Switch / Work Codex / config.experimental_bearer_token",
		"codex:OPENAI_BASE_URL:https://codex.example.test":               "CC Switch / Work Codex / config.model_providers.custom.base_url",
		"antigravity:GEMINI_API_KEY:gemini-key":                          "CC Switch / Work Gemini / env.GEMINI_API_KEY",
		"antigravity:GOOGLE_GEMINI_BASE_URL:https://gemini.example.test": "CC Switch / Work Gemini / env.GOOGLE_GEMINI_BASE_URL",
	}
	if !reflect.DeepEqual(got, want) || len(result.PoolImport.AddedItemIDs) != len(want) {
		t.Fatalf("CC Switch imports = %#v, want %#v; result=%+v warnings=%+v", got, want, result.PoolImport, result.Warnings)
	}
	afterBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, afterBytes) {
		t.Fatal("CC Switch scan modified the database")
	}
}

func TestSettingsScanCCSwitchDeduplicatesEqualValuesFromDifferentProviders(t *testing.T) {
	path := writeCCSwitchFixture(t, 20, [][3]string{
		{"claude", "Provider A", `{"env":{"ANTHROPIC_API_KEY":"same-key"}}`},
		{"claude", "Provider B", `{"env":{"ANTHROPIC_API_KEY":"same-key"}}`},
	})
	s, doc := targetTestService(t)
	s.ccSwitchDBPaths = func() []string { return []string{path} }
	result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true, Sources: []string{PoolScanSourceCCSwitch}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.GetDocument(context.Background())
	if len(after.Config.Resources.Settings) != 1 || len(result.PoolImport.AddedItemIDs) != 1 {
		t.Fatalf("equal provider values were not deduplicated: result=%+v settings=%+v", result.PoolImport, after.Config.Resources.Settings)
	}
	if after.Config.Resources.Settings[0].Source.Label != "CC Switch / Provider A" {
		t.Fatalf("first discovered source was not retained: %+v", after.Config.Resources.Settings[0].Source)
	}
}

func TestSettingsScanNormalizesConnectionFieldsByLaunchTarget(t *testing.T) {
	path := writeCCSwitchFixture(t, 20, [][3]string{
		{"codex", "Provider", `{"auth":{"OPENAI_API_KEY":"same-key"}}`},
	})
	s, doc := targetTestService(t)
	s.ccSwitchDBPaths = func() []string { return []string{path} }
	fields := EffectiveSettingFields(doc.Config)
	for index := range fields {
		if fields[index].Adapter != AdapterCodex || fields[index].Key == "OPENAI_API_KEY" || fields[index].Key == "OPENAI_BASE_URL" {
			continue
		}
		if _, connection := toolConnectionTargetField(AdapterCodex, fields[index].Key); connection {
			fields[index].Enabled = false
		}
	}
	var err error
	doc, err = s.SaveSettingFields(context.Background(), SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	artifactWrite(t, filepath.Join(os.Getenv("HOME"), ".codex"), "config.toml", "model_provider = 'custom'\n[model_providers.custom]\nexperimental_bearer_token = 'same-key'\n", 0600)

	result, err := s.Scan(context.Background(), ScanRequest{
		Revision: doc.Revision, CollectPool: true, Sources: []string{PoolScanSourceCCSwitch},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := nativePoolValues(after.Config); !reflect.DeepEqual(got, map[string][]string{
		"codex:OPENAI_API_KEY": {"same-key"},
	}) {
		t.Fatalf("normalized connection settings = %#v; result=%+v", got, result.PoolImport)
	}
	if len(result.PoolImport.AddedItemIDs) != 1 {
		t.Fatalf("normalized duplicate import = %+v", result.PoolImport)
	}
	item := after.Config.Resources.Settings[0]
	if item.Source.Kind != ResourceSourceNative || !strings.HasSuffix(item.Name, " / config.model_providers.custom.experimental_bearer_token") {
		t.Fatalf("source field provenance was not retained: %+v", item)
	}
}

func TestSettingsScanDoesNotRewriteLegacyConnectionFields(t *testing.T) {
	path := writeCCSwitchFixture(t, 20, [][3]string{
		{"codex", "Provider", `{"auth":{"OPENAI_API_KEY":"same-key"}}`},
	})
	s, doc := targetTestService(t)
	s.ccSwitchDBPaths = func() []string { return []string{path} }
	adapter, field, value := AdapterCodex, "auth.OPENAI_API_KEY", "same-key"
	var err error
	doc, err = s.SavePoolItem(context.Background(), SavePoolItemRequest{
		Revision: doc.Revision, Adapter: &adapter, Field: &field, Value: &value,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := s.Scan(context.Background(), ScanRequest{
		Revision: doc.Revision, CollectPool: true, Sources: []string{PoolScanSourceCCSwitch},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := nativePoolValues(after.Config); !reflect.DeepEqual(got, map[string][]string{
		"codex:OPENAI_API_KEY":      {"same-key"},
		"codex:auth.OPENAI_API_KEY": {"same-key"},
	}) {
		t.Fatalf("legacy fields were rewritten: %#v", got)
	}
	if len(result.PoolImport.AddedItemIDs) != 1 {
		t.Fatalf("normalized import beside legacy item = %+v", result.PoolImport)
	}
	restarted := NewService(s.store.paths.Config)
	reloaded, err := restarted.GetDocument(context.Background())
	if err != nil || len(reloaded.Config.Resources.Settings) != 2 {
		t.Fatalf("legacy document reload = %+v, %v", reloaded.Config.Resources.Settings, err)
	}
}

func TestSettingsScanCCSwitchMalformedProviderDoesNotLeakOrBlockOtherSources(t *testing.T) {
	path := writeCCSwitchFixture(t, 20, [][3]string{
		{"claude", "Broken", `{"env":{"ANTHROPIC_API_KEY":{"secret":"must-not-leak"}}}`},
		{"claude", "Oversized", strings.Repeat("x", ccSwitchMaxConfigBytes+1)},
		{"gemini", "Valid", `{"env":{"GEMINI_API_KEY":"gemini-key"}}`},
	})
	s, doc := targetTestService(t)
	s.ccSwitchDBPaths = func() []string { return []string{path} }
	s.lookupEnv = func(name string) (string, bool) {
		if name == "OPENAI_API_KEY" {
			return "env-key", true
		}
		return "", false
	}
	result, err := s.Scan(context.Background(), ScanRequest{
		Revision: doc.Revision, CollectPool: true,
		Sources: []string{PoolScanSourceCCSwitch, PoolScanSourceProcessEnv},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.GetDocument(context.Background())
	values := nativePoolValues(after.Config)
	if !reflect.DeepEqual(values, map[string][]string{
		"antigravity:GEMINI_API_KEY": {"gemini-key"},
		"codex:OPENAI_API_KEY":       {"env-key"},
	}) {
		t.Fatalf("valid sibling sources = %#v", values)
	}
	raw, _ := json.Marshal(result.Warnings)
	if strings.Contains(string(raw), "must-not-leak") || result.PoolImport.Invalid != 2 {
		t.Fatalf("unsafe CC Switch warning: %s result=%+v", raw, result.PoolImport)
	}
}

func TestSettingsScanCCSwitchNullProviderRecordDoesNotBlockValidProviders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cc-switch.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE providers (
		id TEXT PRIMARY KEY NOT NULL,
		app_type TEXT,
		name TEXT,
		settings_config TEXT
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = 20"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO providers(id, app_type, name, settings_config) VALUES
		('broken', 'claude', 'Broken', NULL),
		('valid', 'gemini', 'Valid', '{"env":{"GEMINI_API_KEY":"gemini-key"}}')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, doc := targetTestService(t)
	s.ccSwitchDBPaths = func() []string { return []string{path} }
	result, err := s.Scan(context.Background(), ScanRequest{
		Revision: doc.Revision, CollectPool: true, Sources: []string{PoolScanSourceCCSwitch},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := nativePoolValues(after.Config); !reflect.DeepEqual(got, map[string][]string{
		"antigravity:GEMINI_API_KEY": {"gemini-key"},
	}) {
		t.Fatalf("valid providers = %#v", got)
	}
	if len(result.Warnings) != 1 {
		t.Fatalf("warnings = %+v, want one invalid-record warning", result.Warnings)
	}
}

func TestSettingsScanCCSwitchRejectsOldSchemaAndSymlinkWithoutReadingValues(t *testing.T) {
	for _, mode := range []string{"old-version", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			path := writeCCSwitchFixture(t, 19, [][3]string{{"claude", "Secret", `{"env":{"ANTHROPIC_API_KEY":"must-not-leak"}}`}})
			if mode == "symlink" {
				link := filepath.Join(t.TempDir(), "cc-switch.db")
				if err := os.Symlink(path, link); err != nil {
					t.Skip(err)
				}
				path = link
			}
			s, doc := targetTestService(t)
			s.ccSwitchDBPaths = func() []string { return []string{path} }
			result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true, Sources: []string{PoolScanSourceCCSwitch}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			after, _ := s.GetDocument(context.Background())
			if len(after.Config.Resources.Settings) != 0 || len(result.Warnings) != 1 {
				t.Fatalf("unsupported database result=%+v settings=%+v", result, after.Config.Resources.Settings)
			}
			raw, _ := json.Marshal(result.Warnings)
			if strings.Contains(string(raw), "must-not-leak") {
				t.Fatalf("warning leaked database value: %s", raw)
			}
		})
	}
}

func TestCCSwitchDefaultDBPathsArePlatformSpecificAndStable(t *testing.T) {
	tests := []struct {
		goos, home, appData, localAppData string
		want                              []string
	}{
		{"linux", "/home/me", "", "", []string{"/home/me/.cc-switch/cc-switch.db"}},
		{"darwin", "/Users/me", "", "", []string{"/Users/me/.cc-switch/cc-switch.db", "/Users/me/Library/Application Support/cc-switch/cc-switch.db"}},
		{"windows", `C:\Users\me`, `C:\Users\me\AppData\Roaming`, `C:\Users\me\AppData\Local`, []string{
			filepath.Join(`C:\Users\me`, ".cc-switch", "cc-switch.db"),
			filepath.Join(`C:\Users\me\AppData\Roaming`, "cc-switch", "cc-switch.db"),
			filepath.Join(`C:\Users\me\AppData\Local`, "cc-switch", "cc-switch.db"),
		}},
	}
	for _, test := range tests {
		if got := ccSwitchDefaultDBPaths(test.goos, test.home, test.appData, test.localAppData); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s paths = %#v, want %#v", test.goos, got, test.want)
		}
	}
}
