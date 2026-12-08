package projectenv

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestSettingsScanProcessEnvIsOptInAndUsesExactWhitelist(t *testing.T) {
	s, doc := targetTestService(t)
	lookups := []string{}
	values := map[string]string{
		"OPENAI_API_KEY":         "openai-key",
		"OPENAI_BASE_URL":        "https://openai.example.test",
		"ANTHROPIC_API_KEY":      "anthropic-key",
		"ANTHROPIC_AUTH_TOKEN":   "anthropic-token",
		"ANTHROPIC_BASE_URL":     "https://anthropic.example.test",
		"GEMINI_API_KEY":         "gemini-key",
		"GOOGLE_GEMINI_BASE_URL": "https://gemini.example.test",
	}
	s.lookupEnv = func(name string) (string, bool) {
		lookups = append(lookups, name)
		value, ok := values[name]
		return value, ok
	}

	result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(lookups) != 0 {
		t.Fatalf("disabled process ENV performed lookups: %v", lookups)
	}
	after, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Config.Resources.Settings) != 0 || len(result.PoolImport.AddedItemIDs) != 0 {
		t.Fatalf("disabled process ENV imported settings: %+v", after.Config.Resources.Settings)
	}

	result, err = s.Scan(context.Background(), ScanRequest{Revision: after.Revision, CollectPool: true, Sources: []string{PoolScanSourceProcessEnv, PoolScanSourceProcessEnv}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantLookups := []string{
		"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "GEMINI_API_KEY",
		"GOOGLE_GEMINI_BASE_URL", "OPENAI_API_KEY", "OPENAI_BASE_URL",
	}
	sort.Strings(lookups)
	if !reflect.DeepEqual(lookups, wantLookups) {
		t.Fatalf("lookups = %v, want %v", lookups, wantLookups)
	}
	after, err = s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, item := range after.Config.Resources.Settings {
		got[string(item.Adapter)+":"+item.Field] = item.Name
		if item.Source.Kind != ResourceSourceProcessEnv || item.Source.ID == "" || !strings.Contains(item.Source.Label, item.Field) {
			t.Fatalf("unexpected source for %s: %+v", item.Field, item.Source)
		}
	}
	want := map[string]string{
		"codex:OPENAI_API_KEY":               "Process ENV / OPENAI_API_KEY",
		"codex:OPENAI_BASE_URL":              "Process ENV / OPENAI_BASE_URL",
		"claude:ANTHROPIC_API_KEY":           "Process ENV / ANTHROPIC_API_KEY",
		"claude:ANTHROPIC_AUTH_TOKEN":        "Process ENV / ANTHROPIC_AUTH_TOKEN",
		"claude:ANTHROPIC_BASE_URL":          "Process ENV / ANTHROPIC_BASE_URL",
		"antigravity:GEMINI_API_KEY":         "Process ENV / GEMINI_API_KEY",
		"antigravity:GOOGLE_GEMINI_BASE_URL": "Process ENV / GOOGLE_GEMINI_BASE_URL",
	}
	if !reflect.DeepEqual(got, want) || len(result.PoolImport.AddedItemIDs) != len(want) {
		t.Fatalf("imported = %#v, want %#v; result=%+v", got, want, result.PoolImport)
	}

	result, err = s.Scan(context.Background(), ScanRequest{Revision: after.Revision, CollectPool: true, Sources: []string{PoolScanSourceProcessEnv}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.PoolImport.Existing != len(want) || len(result.PoolImport.AddedItemIDs) != 0 {
		t.Fatalf("repeat scan = %+v, want all existing", result.PoolImport)
	}
}

func TestSettingsScanProcessEnvRejectsUnknownSourceBeforeLookup(t *testing.T) {
	s, doc := targetTestService(t)
	lookups := 0
	s.lookupEnv = func(string) (string, bool) { lookups++; return "secret", true }
	_, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true, Sources: []string{"unknown"}}, nil)
	if !IsCode(err, ErrInvalidEnvironment) {
		t.Fatalf("unknown source error = %v", err)
	}
	if lookups != 0 {
		t.Fatalf("unknown source performed %d lookups", lookups)
	}
}

func TestSettingsScanProcessEnvWarningsDoNotLeakValues(t *testing.T) {
	s, doc := targetTestService(t)
	s.lookupEnv = func(name string) (string, bool) {
		if name == "OPENAI_BASE_URL" {
			return "invalid-secret-url", true
		}
		if name == "ANTHROPIC_API_KEY" {
			return "", true
		}
		return "", false
	}
	result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true, Sources: []string{PoolScanSourceProcessEnv}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result.Warnings)
	if strings.Contains(string(raw), "invalid-secret-url") {
		t.Fatalf("warning leaked ENV value: %s", raw)
	}
	if result.PoolImport.Invalid != 1 || len(result.PoolImport.AddedItemIDs) != 0 {
		t.Fatalf("unexpected process ENV result: %+v warnings=%s", result.PoolImport, raw)
	}
}
