package projectenv

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSettingFieldScanSelectionCustomTypesAndPreservation(t *testing.T) {
	s, doc := targetTestService(t)
	ctx := context.Background()
	fields := EffectiveSettingFields(doc.Config)
	for i := range fields {
		fields[i].Enabled = false
	}
	custom := []SettingField{
		{Adapter: AdapterClaude, Key: "statusLine.command", Type: "string", Enabled: true, Custom: true, Sensitive: true},
		{Adapter: AdapterClaude, Key: "custom.disabled", Type: "boolean", Enabled: true, Custom: true},
		{Adapter: AdapterClaude, Key: "custom.limit", Type: "number", Enabled: true, Custom: true},
		{Adapter: AdapterClaude, Key: "custom.rules", Type: "json", Enabled: true, Custom: true, Sensitive: true},
		{Adapter: AdapterCodex, Key: "features.extra", Type: "boolean", Enabled: true, Custom: true},
		{Adapter: AdapterAntigravity, Key: "custom.limit", Type: "number", Enabled: true, Custom: true},
	}
	fields = append(fields, custom...)
	var err error
	doc, err = s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	home := os.Getenv("HOME")
	files := map[string]string{
		filepath.Join(home, ".claude", "settings.json"):                    `{"model":"unselected-model","hooks":{"Stop":[]},"statusLine":{"command":"synthetic-status"},"custom":{"disabled":false,"limit":1.20e2,"rules":["a",{"z":false,"a":1}]}}`,
		filepath.Join(home, ".codex", "config.toml"):                       "model='unselected-codex'\n[features]\nextra=false\n",
		filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"): `{"model":"unselected-agy","custom":{"limit":0}}`,
	}
	for p, c := range files {
		artifactWrite(t, filepath.Dir(p), filepath.Base(p), c, 0600)
	}
	result, err := s.Scan(ctx, ScanRequest{Revision: doc.Revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"claude:statusLine.command": {"synthetic-status"}, "claude:custom.disabled": {"false"}, "claude:custom.limit": {"120"}, "claude:custom.rules": {`["a",{"a":1,"z":false}]`}, "codex:features.extra": {"false"}, "antigravity:custom.limit": {"0"}}
	if got := nativePoolValues(after.Config); !reflect.DeepEqual(got, want) {
		t.Fatalf("custom scan values=%#v want=%#v", got, want)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("unexpected scan warning count=%d", len(result.Warnings))
	}
	fields = EffectiveSettingFields(after.Config)
	for i := range fields {
		fields[i].Enabled = false
	}
	disabled, err := s.SaveSettingFields(ctx, SaveSettingFieldsRequest{Revision: after.Revision, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := s.Scan(ctx, ScanRequest{Revision: disabled.Revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(repeated.PoolImport.AddedItemIDs) != 0 || repeated.PoolImport.Existing != 0 {
		t.Fatal("disabled fields were collected")
	}
	retained, _ := s.GetDocument(ctx)
	if !reflect.DeepEqual(nativePoolValues(retained.Config), want) {
		t.Fatal("disabling removed saved values")
	}
	for p, c := range files {
		b, _ := os.ReadFile(p)
		if string(b) != c {
			t.Fatal("scan modified native file")
		}
	}
}

func TestSettingFieldScanCustomInvalidTypeNeverIncludesNativeValue(t *testing.T) {
	s, doc := targetTestService(t)
	fields := EffectiveSettingFields(doc.Config)
	fields = append(fields, SettingField{Adapter: AdapterClaude, Key: "custom.flag", Type: "boolean", Enabled: true, Custom: true, Sensitive: true})
	var err error
	doc, err = s.SaveSettingFields(context.Background(), SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	artifactWrite(t, filepath.Join(os.Getenv("HOME"), ".claude"), "settings.json", `{"custom":{"flag":"synthetic-private-invalid"}}`, 0600)
	result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(result.Warnings)
	if strings.Contains(string(b), "synthetic-private-invalid") || result.PoolImport.Invalid != 1 {
		t.Fatal("custom type warning invalid or leaked source")
	}
}

func TestSettingFieldScanClaudeConnectionsIndependentOfEnvSelection(t *testing.T) {
	s, doc := targetTestService(t)
	fields := EffectiveSettingFields(doc.Config)
	for i := range fields {
		if fields[i].Adapter == AdapterClaude && (fields[i].Key == "env" || strings.HasPrefix(fields[i].Key, "env.ANTHROPIC_")) {
			fields[i].Enabled = false
		}
	}
	var err error
	doc, err = s.SaveSettingFields(context.Background(), SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	artifactWrite(t, filepath.Join(os.Getenv("HOME"), ".claude"), "settings.json", `{"env":{"ANTHROPIC_API_KEY":"synthetic-key","ANTHROPIC_BASE_URL":"https://example.test","IGNORED_ENV":"value"}}`, 0600)
	_, err = s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.GetDocument(context.Background())
	values := nativePoolValues(after.Config)
	if !reflect.DeepEqual(values, map[string][]string{"claude:ANTHROPIC_API_KEY": {"synthetic-key"}, "claude:ANTHROPIC_BASE_URL": {"https://example.test"}}) {
		t.Fatalf("selected connection fields not scanned independently: %v", values)
	}
}
