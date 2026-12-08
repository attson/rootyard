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
		"claude:env.ANTHROPIC_API_KEY:claude-key":                                 "CC Switch / Work Claude / env.ANTHROPIC_API_KEY",
		"claude:env.ANTHROPIC_AUTH_TOKEN:claude-token":                            "CC Switch / Work Claude / env.ANTHROPIC_AUTH_TOKEN",
		"claude:env.ANTHROPIC_BASE_URL:https://claude.example.test":               "CC Switch / Work Claude / env.ANTHROPIC_BASE_URL",
		"codex:auth.OPENAI_API_KEY:codex-key":                                     "CC Switch / Work Codex / auth.OPENAI_API_KEY",
		"codex:config.experimental_bearer_token:codex-token":                      "CC Switch / Work Codex / config.experimental_bearer_token",
		"codex:config.model_providers.custom.base_url:https://codex.example.test": "CC Switch / Work Codex / config.model_providers.custom.base_url",
		"antigravity:env.GEMINI_API_KEY:gemini-key":                               "CC Switch / Work Gemini / env.GEMINI_API_KEY",
		"antigravity:env.GOOGLE_GEMINI_BASE_URL:https://gemini.example.test":      "CC Switch / Work Gemini / env.GOOGLE_GEMINI_BASE_URL",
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
		"antigravity:env.GEMINI_API_KEY": {"gemini-key"},
		"codex:OPENAI_API_KEY":           {"env-key"},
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
		"antigravity:env.GEMINI_API_KEY": {"gemini-key"},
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
