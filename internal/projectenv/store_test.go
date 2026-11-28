package projectenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreLoadAbsentReturnsRevisionWithoutCreatingFile(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	store := NewStore(configPath)
	doc, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.Version != 2 || doc.Revision == "" {
		t.Fatalf("document = %+v", doc)
	}
	if _, err := os.Stat(PathsForConfig(configPath).Config); !os.IsNotExist(err) {
		t.Fatalf("absent load created file or returned unexpected stat error: %v", err)
	}
}

func TestStoreMigratesV1PresetValuesIntoDeduplicatedPool(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	path := PathsForConfig(configPath).Config
	input := []byte(`{
  "version": 1,
  "defaults": {"git": {"user.name": {"mode": "set", "value": "Default"}}},
  "presets": [
    {"id": "one", "name": "One", "git": {"user.email": {"mode": "set", "value": "same@example.com"}}},
    {"id": "two", "name": "Two", "git": {"user.email": {"mode": "set", "value": "same@example.com"}}}
  ],
  "rules": [
    {"id": "rule", "name": "Rule", "path": "/work", "recursive": true, "git": {"user.email": {"mode": "set", "value": "rule@example.com"}}}
  ]
}`)
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(configPath)
	ids := []string{"pool_one"}
	store.idGenerator = func(string) (string, error) {
		id := ids[0]
		ids = ids[1:]
		return id, nil
	}
	store.now = func() time.Time {
		return time.Date(2026, 11, 28, 9, 0, 0, 123, time.UTC)
	}

	doc, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.Version != 2 || len(doc.Config.Pool.Items) != 1 {
		t.Fatalf("config = %+v", doc.Config)
	}
	item := doc.Config.Pool.Items[0]
	if item.ID != "pool_one" || item.Adapter != AdapterGit || item.Field != "user.email" || item.Value != "same@example.com" {
		t.Fatalf("pool item = %+v", item)
	}
	if item.CreatedAt != "2026-11-28T09:00:00.000000123Z" || item.UpdatedAt != item.CreatedAt {
		t.Fatalf("timestamps = %q %q", item.CreatedAt, item.UpdatedAt)
	}
	for _, preset := range doc.Config.Presets {
		intent := preset.Git["user.email"]
		if intent != (FieldIntent{Mode: ModeSet, PoolItemID: item.ID}) {
			t.Fatalf("preset %s intent = %+v", preset.ID, intent)
		}
	}
	if got := doc.Config.Defaults.Git["user.name"]; got.Value != "Default" || got.PoolItemID != "" {
		t.Fatalf("default intent = %+v", got)
	}
	if got := doc.Config.Rules[0].Git["user.email"]; got.Value != "rule@example.com" || got.PoolItemID != "" {
		t.Fatalf("rule intent = %+v", got)
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if revisionFor(written) != doc.Revision {
		t.Fatalf("revision %q does not match migrated bytes", doc.Revision)
	}
}

func TestStoreMigrationFailurePreservesV1File(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	path := PathsForConfig(configPath).Config
	input := []byte(`{"version":1,"defaults":{},"presets":[],"rules":[]}`)
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(configPath)
	store.writeFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
	if _, err := store.Load(context.Background()); !IsCode(err, ErrInvalidEnvironment) {
		t.Fatalf("err = %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(input) {
		t.Fatalf("migration failure changed v1 file: %s", after)
	}
}

func TestStoreRejectsUnknownFieldsAndPreservesAuthoritativeFile(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	path := PathsForConfig(configPath).Config
	input := []byte(`{"version":1,"defaults":{},"presets":[],"rules":[],"future":true}`)
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(configPath)
	if _, err := store.Load(context.Background()); !IsCode(err, ErrInvalidEnvironment) {
		t.Fatalf("err = %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(input) {
		t.Fatal("invalid authoritative file was modified")
	}
}

func TestStoreRejectsTrailingJSON(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	path := PathsForConfig(configPath).Config
	if err := os.WriteFile(path, []byte(`{"version":1,"defaults":{},"presets":[],"rules":[]} {}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(configPath).Load(context.Background()); !IsCode(err, ErrInvalidEnvironment) {
		t.Fatalf("err = %v", err)
	}
}

func TestStoreUpdateIsAtomicAndReloads(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	store := NewStore(configPath)
	first, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	updated, err := store.Update(context.Background(), first.Revision, func(cfg *Config) error {
		cfg.Presets = append(cfg.Presets, Preset{ID: "personal", Name: "Personal"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision == first.Revision {
		t.Fatal("revision did not change")
	}
	reloaded, err := NewStore(configPath).Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Config.Presets) != 1 || reloaded.Config.Presets[0].ID != "personal" {
		t.Fatalf("reloaded = %+v", reloaded)
	}
	if _, err := os.Stat(PathsForConfig(configPath).Config + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temporary file remains: %v", err)
	}
}

func TestStoreUpdateRejectsStaleRevision(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	store := NewStore(configPath)
	first, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(context.Background(), first.Revision, func(cfg *Config) error {
		cfg.Presets = append(cfg.Presets, Preset{ID: "current", Name: "Current"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, err = store.Update(context.Background(), first.Revision, func(cfg *Config) error {
		cfg.Presets = append(cfg.Presets, Preset{ID: "stale", Name: "Stale"})
		return nil
	})
	if !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("err = %v", err)
	}
	doc, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Presets) != 1 || doc.Config.Presets[0].ID != "current" {
		t.Fatalf("stale update changed config: %+v", doc.Config.Presets)
	}
}

func TestStoreUpdateRejectsEmptyRevisionWithoutMutation(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	store := NewStore(configPath)
	mutated := false

	_, err := store.Update(context.Background(), "", func(cfg *Config) error {
		mutated = true
		cfg.Presets = append(cfg.Presets, Preset{ID: "unexpected", Name: "Unexpected"})
		return nil
	})
	if !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("err = %v", err)
	}
	if mutated {
		t.Fatal("empty revision executed mutation")
	}
	if _, err := os.Stat(PathsForConfig(configPath).Config); !os.IsNotExist(err) {
		t.Fatalf("empty revision wrote config: %v", err)
	}
}

func TestStoreFirstUpdateDetectsConcurrentFileCreation(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	store := NewStore(configPath)
	absent, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	path := PathsForConfig(configPath).Config
	if err := os.WriteFile(path, []byte("{\n  \"version\": 1,\n  \"defaults\": {},\n  \"presets\": [],\n  \"rules\": []\n}"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = store.Update(context.Background(), absent.Revision, func(cfg *Config) error { return nil })
	if !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("err = %v", err)
	}
}
