package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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
	if doc.Config.Version != 3 || doc.Revision == "" {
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
	if doc.Config.Version != 3 || len(doc.Config.Resources.Settings) != 1 {
		t.Fatalf("config = %+v", doc.Config)
	}
	item := doc.Config.Resources.Settings[0]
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

// This catches lost setting IDs/references, mutation of inline intents, and intermediate migration writes.
func TestStoreMigratesV2ToV3WithoutChangingSettingReferences(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	path := PathsForConfig(configPath).Config
	input := []byte(`{"version":2,"pool":{"items":[{"id":"pool_model","adapter":"codex","field":"model","value":"gpt-5","name":"Primary","description":"Stable metadata","createdAt":"2026-11-28T09:00:00Z","updatedAt":"2026-11-28T09:00:00Z"}],"ignored":[{"adapter":"git","field":"user.name","value":"Ignored","ignoredAt":"2026-11-28T09:00:00Z"}]},"defaults":{"presetId":"preset_work","git":{"user.name":{"mode":"set","value":"Ada"}}},"presets":[{"id":"preset_work","name":"Work","codex":{"model":{"mode":"set","poolItemId":"pool_model"}}}],"rules":[{"id":"rule_work","name":"Work","path":"/work","recursive":true,"autoDiscover":true,"presetId":"preset_work"}]}`)
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(configPath)
	roots := TargetPaths{UserSkills: filepath.Join(t.TempDir(), "user", ".agents", "skills"), SystemSkills: filepath.Join(t.TempDir(), "system", "skills")}
	store.targetPaths = roots
	store.now = func() time.Time { return time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC) }
	store.idGenerator = func(string) (string, error) { t.Fatal("v2 migration generated a new setting ID"); return "", nil }
	writes := 0
	store.writeFile = func(path string, data []byte, mode os.FileMode) error {
		writes++
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Fatal(err)
		}
		if string(raw["version"]) != "3" || raw["pool"] != nil {
			t.Fatalf("intermediate or legacy write: %s", data)
		}
		return atomicWriteFile(path, data, mode)
	}
	doc, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if writes != 1 || doc.Config.Version != 3 {
		t.Fatalf("writes=%d config=%+v", writes, doc.Config)
	}

	var legacy configV2
	if err := json.Unmarshal(input, &legacy); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(doc.Config.Resources.Settings, legacy.Pool.Items) || !reflect.DeepEqual(doc.Config.Resources.IgnoredSettings, legacy.Pool.Ignored) || !reflect.DeepEqual(doc.Config.Defaults, legacy.Defaults) || !reflect.DeepEqual(doc.Config.Rules, legacy.Rules) {
		t.Fatal("migration changed legacy setting metadata or inline layers")
	}
	for _, target := range doc.Config.Targets {
		if target.CreatedAt != "2026-11-30T09:00:00Z" {
			t.Fatalf("migration timestamp=%q", target.CreatedAt)
		}
	}
	if got := doc.Config.Resources.Settings; len(got) != 1 || got[0].ID != "pool_model" || got[0].Value != "gpt-5" || got[0].CreatedAt != "2026-11-28T09:00:00Z" {
		t.Fatalf("settings=%+v", got)
	}
	if got := doc.Config.Resources.IgnoredSettings; len(got) != 1 || got[0].Value != "Ignored" {
		t.Fatalf("ignored=%+v", got)
	}
	if got := doc.Config.Presets[0]; got.Codex["model"].PoolItemID != "pool_model" || got.SkillIDs == nil {
		t.Fatalf("preset=%+v", got)
	}
	if doc.Config.Defaults.Git["user.name"].Value != "Ada" || doc.Config.Rules[0].PresetID != "preset_work" {
		t.Fatalf("lost layers: %+v", doc.Config)
	}
	if got := doc.Config.Targets; len(got) != 2 || got[0].ID != "target_user" || got[0].Path != roots.UserSkills || got[1].ID != "target_system" || got[1].Path != roots.SystemSkills {
		t.Fatalf("targets=%+v", got)
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if revisionFor(written) != doc.Revision {
		t.Fatal("revision differs from final persisted bytes")
	}
	reloaded, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if writes != 1 || !reflect.DeepEqual(reloaded, doc) {
		t.Fatalf("reload changed migration: writes=%d", writes)
	}
}

func TestStoreMigratesV1DirectlyToV3(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	input := []byte(`{"version":1,"defaults":{},"presets":[{"id":"work","name":"Work","codex":{"model":{"mode":"set","value":"gpt-5"}}}],"rules":[]}`)
	if err := os.WriteFile(PathsForConfig(configPath).Config, input, 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(configPath)
	store.targetPaths = TargetPaths{UserSkills: filepath.Join(t.TempDir(), "user"), SystemSkills: filepath.Join(t.TempDir(), "system")}
	store.idGenerator = func(string) (string, error) { return "pool_model", nil }
	writes := 0
	store.writeFile = func(path string, data []byte, mode os.FileMode) error {
		writes++
		var cfg Config
		if err := decodeStrictJSON(data, &cfg); err != nil {
			t.Fatal(err)
		}
		if cfg.Version != 3 {
			t.Fatalf("intermediate version %d", cfg.Version)
		}
		return atomicWriteFile(path, data, mode)
	}
	doc, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if writes != 1 || doc.Config.Version != 3 || len(doc.Config.Resources.Settings) != 1 || doc.Config.Presets[0].Codex["model"].PoolItemID != "pool_model" {
		t.Fatalf("writes=%d config=%+v", writes, doc.Config)
	}
}

func TestMarshalConfigAlwaysSerializesCollections(t *testing.T) {
	for _, cfg := range []Config{{Version: 3}, {Version: 3, Presets: []Preset{{ID: "work", Name: "Work"}}, Resources: Resources{Skills: []SkillResource{{ID: "skill"}}}}} {
		data, err := marshalConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
		// An unconfigured ENV snapshot is nullable; required collections are not.
		collections := strings.ReplaceAll(string(data), `"launchEnv": null`, `"launchEnv": {}`)
		if strings.Contains(collections, "null") {
			t.Fatalf("null collection: %s", data)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"resources", "presets", "rules", "targets"} {
			if raw[key] == nil {
				t.Fatalf("missing %s: %s", key, data)
			}
		}
		if raw["pool"] != nil {
			t.Fatalf("legacy pool persisted: %s", data)
		}

		var resources map[string]json.RawMessage
		if err := json.Unmarshal(raw["resources"], &resources); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"settings", "ignoredSettings", "skills", "skillPackages"} {
			if len(resources[key]) == 0 || resources[key][0] != '[' {
				t.Fatalf("resource collection %s missing or not array: %s", key, data)
			}
		}
		var presets []map[string]json.RawMessage
		if err := json.Unmarshal(raw["presets"], &presets); err != nil {
			t.Fatal(err)
		}
		for _, preset := range presets {
			if string(preset["skillIds"]) != "[]" {
				t.Fatalf("missing empty skillIds: %s", data)
			}
		}
		var skills []map[string]json.RawMessage
		if err := json.Unmarshal(resources["skills"], &skills); err != nil {
			t.Fatal(err)
		}
		for _, skill := range skills {
			if string(skill["files"]) != "[]" {
				t.Fatalf("missing empty files: %s", data)
			}
		}
	}
}

// Break: additive schema collections that remain nil serialize as null and
// force older version-3 documents to behave differently after loading.
func TestStoreNormalizesMissingSkillPackageCollections(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	path := PathsForConfig(configPath).Config
	input := []byte(`{
  "version": 3,
  "resources": {"settings": [], "ignoredSettings": [], "skills": []},
  "defaults": {},
  "presets": [],
  "rules": [],
  "targets": []
}`)
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}

	doc, err := NewStore(configPath).Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.Resources.SkillPackages == nil {
		t.Fatal("missing skillPackages did not normalize to an empty collection")
	}

	data, err := marshalConfig(Config{
		Version: CurrentConfigVersion,
		Resources: Resources{SkillPackages: []SkillPackage{{
			ID:      "skill_package_empty",
			Name:    "Empty",
			Source:  "test:empty",
			Members: nil,
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"skillPackages": null`) || strings.Contains(string(data), `"members": null`) {
		t.Fatalf("nil Skill Package collection persisted: %s", data)
	}
}

// Break: package/member ordering or omitted empty member IDs can drift between
// loads, changing revisions even when the relationship graph is unchanged.
func TestSkillPackageDeterministicJSONRoundTrip(t *testing.T) {
	cfg := skillPackageValidationFixture()
	first, err := marshalConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	second, err := marshalConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("repeated marshal changed bytes:\nfirst=%s\nsecond=%s", first, second)
	}

	configPath := filepath.Join(t.TempDir(), "config.json")
	path := PathsForConfig(configPath).Config
	if err := os.WriteFile(path, first, 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := NewStore(configPath).Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(doc.Config.Resources.SkillPackages, cfg.Resources.SkillPackages) {
		t.Fatalf("Skill Packages changed after load: got=%+v want=%+v", doc.Config.Resources.SkillPackages, cfg.Resources.SkillPackages)
	}
	roundTrip, err := marshalConfig(doc.Config)
	if err != nil {
		t.Fatal(err)
	}
	if string(roundTrip) != string(first) {
		t.Fatalf("Skill Package JSON changed after round trip:\nfirst=%s\nroundTrip=%s", first, roundTrip)
	}
}

func TestStoreAbsentBuiltinsHaveStableRevisionAcrossStores(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	roots := TargetPaths{UserSkills: filepath.Join(t.TempDir(), "user"), SystemSkills: filepath.Join(t.TempDir(), "system")}
	first := NewStore(configPath, roots)
	first.now = func() time.Time { return time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC) }
	second := NewStore(configPath, roots)
	second.now = func() time.Time { return time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC) }
	initial, err := first.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	current, err := second.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if current.Revision != initial.Revision {
		t.Fatal("absent revision depends on clock or store instance")
	}
	if len(initial.Config.Targets) != 2 {
		t.Fatalf("targets=%+v", initial.Config.Targets)
	}
	for _, target := range initial.Config.Targets {
		if target.CreatedAt != "1970-01-01T00:00:00Z" {
			t.Fatalf("initial timestamp=%q", target.CreatedAt)
		}
		if _, err := os.Stat(target.Path); !os.IsNotExist(err) {
			t.Fatalf("virtual target created a native root: %v", err)
		}
	}
	updated, err := second.Update(context.Background(), initial.Revision, func(cfg *Config) error {
		cfg.Presets = append(cfg.Presets, Preset{ID: "work", Name: "Work"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Config.Targets) != 2 {
		t.Fatalf("targets=%+v", updated.Config.Targets)
	}
}

func TestStoreRejectsStrictLegacyAndV3ErrorsWithoutWriting(t *testing.T) {
	for _, tc := range []struct{ name, input string }{
		{"v2 unknown root", `{"version":2,"pool":{},"defaults":{},"presets":[],"rules":[],"future":true}`},
		{"v2 future preset", `{"version":2,"pool":{},"defaults":{},"presets":[{"id":"work","name":"Work","skillIds":[]}],"rules":[]}`},
		{"v2 invalid reference", `{"version":2,"pool":{},"defaults":{},"presets":[{"id":"work","name":"Work","codex":{"model":{"mode":"set","poolItemId":"missing"}}}],"rules":[]}`},
		{"v2 trailing JSON", `{"version":2,"pool":{},"defaults":{},"presets":[],"rules":[]} {}`},
		{"v3 legacy pool", `{"version":3,"pool":{},"defaults":{},"presets":[],"rules":[]}`},
		{"v3 unknown nested", `{"version":3,"resources":{"future":[]},"defaults":{},"presets":[],"rules":[],"targets":[]}`},
		{"v3 trailing JSON", `{"version":3,"resources":{},"defaults":{},"presets":[],"rules":[],"targets":[]} {}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.json")
			path := PathsForConfig(configPath).Config
			if err := os.WriteFile(path, []byte(tc.input), 0o600); err != nil {
				t.Fatal(err)
			}
			store := NewStore(configPath, TargetPaths{UserSkills: filepath.Join(t.TempDir(), "user"), SystemSkills: filepath.Join(t.TempDir(), "system")})
			store.writeFile = func(string, []byte, os.FileMode) error { t.Fatal("invalid config reached writer"); return nil }
			if _, err := store.Load(context.Background()); !IsCode(err, ErrInvalidEnvironment) {
				t.Fatalf("err=%v", err)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != tc.input {
				t.Fatal("invalid input changed")
			}
		})
	}
}

func TestStoreV2MigrationWriteFailurePreservesOriginal(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	path := PathsForConfig(configPath).Config
	input := []byte(`{"version":2,"pool":{"items":[],"ignored":[]},"defaults":{},"presets":[],"rules":[]}`)
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(configPath, TargetPaths{UserSkills: filepath.Join(t.TempDir(), "user"), SystemSkills: filepath.Join(t.TempDir(), "system")})
	store.writeFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
	if _, err := store.Load(context.Background()); !IsCode(err, ErrInvalidEnvironment) {
		t.Fatalf("err=%v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(input) {
		t.Fatal("write failure changed original")
	}
}

func TestStoreV3TargetPathsRequireCanonicalPersistedRoundTrip(t *testing.T) {
	canonical := normalizePath(filepath.Join(t.TempDir(), "directory"))
	separator := string(filepath.Separator)
	for _, tc := range []struct {
		name, path string
		valid      bool
	}{
		{"canonical", canonical, true},
		{"dot component", canonical + separator + ".", false},
		{"parent component", canonical + separator + "child" + separator + "..", false},
		{"trailing separator", canonical + separator, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.json")
			path := PathsForConfig(configPath).Config
			cfg := Config{Version: 3, Targets: []ManagedTarget{{ID: "target_directory", Kind: TargetDirectory, Path: tc.path, CreatedAt: poolTestTimestamp}}}
			input, err := marshalConfig(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, input, 0o600); err != nil {
				t.Fatal(err)
			}
			store := NewStore(configPath)
			loaded, err := store.Load(context.Background())
			after, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(after) != string(input) {
				t.Fatal("strict load changed persisted input")
			}
			if !tc.valid {
				if !IsCode(err, ErrInvalidEnvironment) {
					t.Fatalf("noncanonical path accepted: path=%q err=%v", tc.path, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if loaded.Config.Targets[0].Path != canonical {
				t.Fatalf("loaded path=%q want=%q", loaded.Config.Targets[0].Path, canonical)
			}
			updated, err := store.Update(context.Background(), loaded.Revision, func(cfg *Config) error { cfg.Targets[0].Name = "Directory"; return nil })
			if err != nil {
				t.Fatal(err)
			}
			reloaded, err := store.Load(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if reloaded.Config.Targets[0].Path != canonical || !reflect.DeepEqual(reloaded, updated) {
				t.Fatalf("round trip changed canonical target: %+v", reloaded)
			}
			persisted, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var saved Config
			if err := decodeStrictJSON(persisted, &saved); err != nil {
				t.Fatal(err)
			}
			if saved.Targets[0].Path != canonical {
				t.Fatalf("persisted path=%q", saved.Targets[0].Path)
			}
		})
	}
}

func TestStoreUpdateRejectsNoncanonicalTargetPaths(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	roots := TargetPaths{UserSkills: filepath.Join(t.TempDir(), "user"), SystemSkills: filepath.Join(t.TempDir(), "system")}
	store := NewStore(configPath, roots)
	initial, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	store.writeFile = func(string, []byte, os.FileMode) error { t.Fatal("noncanonical target reached writer"); return nil }
	_, err = store.Update(context.Background(), initial.Revision, func(cfg *Config) error {
		cfg.Targets = append(cfg.Targets, ManagedTarget{ID: "target_directory", Kind: TargetDirectory, Path: normalizePath(t.TempDir()) + string(filepath.Separator) + ".", CreatedAt: poolTestTimestamp})
		return nil
	})
	if !IsCode(err, ErrInvalidEnvironment) {
		t.Fatalf("err=%v", err)
	}
	if _, err := os.Stat(PathsForConfig(configPath).Config); !os.IsNotExist(err) {
		t.Fatalf("invalid mutation created config: %v", err)
	}
}
