package projectenv

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLaunchEnvUsesUnifiedPresetAndPreservesOtherFields(t *testing.T) {
	s := NewService(filepath.Join(t.TempDir(), "config.json"))
	ctx := context.Background()
	doc, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	name, description := "Work", "Shared settings"
	env := map[string]string{"EMPTY": "", "TOKEN": "a=b"}
	doc, err = s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, Name: &name, Description: &description, LaunchEnv: &env, Git: FieldMap{"user.name": {Mode: ModeSet, Value: "Developer"}}})
	if err != nil {
		t.Fatal(err)
	}
	p := doc.Config.Presets[0]
	if !reflect.DeepEqual(p.LaunchEnv, env) {
		t.Fatalf("ENV = %#v", p.LaunchEnv)
	}
	env["TOKEN"] = "outside mutation"
	doc, err = s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, ID: p.ID, Description: &description})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.Presets[0].LaunchEnv["TOKEN"] != "a=b" {
		t.Fatal("omitted ENV did not preserve snapshot")
	}
	doc, err = s.SaveLaunchEnvPreset(ctx, SaveLaunchEnvPresetRequest{Revision: doc.Revision, ID: p.ID, Name: name, Env: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	p = doc.Config.Presets[0]
	if p.LaunchEnv == nil || len(p.LaunchEnv) != 0 || p.Description != description || p.Git["user.name"].PoolItemID == "" || len(doc.Config.LaunchEnvPresets) != 0 {
		t.Fatalf("updated preset = %#v", p)
	}
	doc, err = s.ClonePreset(ctx, ClonePresetRequest{Revision: doc.Revision, ID: p.ID, Name: "Work copy"})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.Presets[1].LaunchEnv == nil {
		t.Fatal("clone lost explicit empty ENV")
	}
	doc, err = s.DeleteLaunchEnvPreset(ctx, DeleteLaunchEnvPresetRequest{Revision: doc.Revision, ID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Presets) != 2 || doc.Config.Presets[0].LaunchEnv != nil || doc.Config.Presets[0].Git["user.name"].PoolItemID == "" {
		t.Fatal("ENV removal changed other preset configuration")
	}
}

func TestLaunchEnvLegacyMigrationIsReadOnlyAndKeepsCollisions(t *testing.T) {
	s := NewService(filepath.Join(t.TempDir(), "config.json"))
	ctx := context.Background()
	doc, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	doc.Config.Presets = []Preset{{ID: "same", Name: "Test", Description: "Existing", SkillIDs: []string{}}}
	doc.Config.LaunchEnvPresets = []LaunchEnvPreset{{ID: "same", Name: "Test", Env: map[string]string{"APP_ENV": "test"}}, {ID: "empty", Name: "Empty", Env: map[string]string{}}}
	data, err := marshalConfig(doc.Config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.store.paths.Config, data, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Config.Presets) != 3 || len(loaded.Config.LaunchEnvPresets) != 0 {
		t.Fatalf("migration = %#v", loaded.Config)
	}
	if loaded.Config.Presets[0].Description != "Existing" || loaded.Config.Presets[1].ID == "same" || loaded.Config.Presets[1].Name == "Test" || loaded.Config.Presets[1].LaunchEnv["APP_ENV"] != "test" || loaded.Config.Presets[2].LaunchEnv == nil {
		t.Fatal("migration overwrote existing data")
	}
	after, err := os.ReadFile(s.store.paths.Config)
	if err != nil || !bytes.Equal(data, after) || loaded.Revision != revisionFor(data) {
		t.Fatal("load rewrote config or changed revision")
	}
	again, err := s.GetDocument(ctx)
	if err != nil || !reflect.DeepEqual(again.Config, loaded.Config) {
		t.Fatal("migration is not deterministic")
	}
	name := "Renamed"
	saved, err := s.SavePreset(ctx, SavePresetRequest{Revision: loaded.Revision, ID: loaded.Config.Presets[1].ID, Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	after, _ = os.ReadFile(s.store.paths.Config)
	if bytes.Contains(after, []byte("launchEnvPresets")) || len(saved.Config.Presets) != 3 {
		t.Fatal("explicit save did not persist unified presets")
	}
}

func TestUnifiedPresetRejectsInvalidLaunchEnv(t *testing.T) {
	s := NewService(filepath.Join(t.TempDir(), "config.json"))
	ctx := context.Background()
	doc, _ := s.GetDocument(ctx)
	name := "Bad"
	for _, env := range []map[string]string{{"BAD-NAME": "x"}, {"OK": "bad\nvalue"}, {"OK": "bad\x00value"}} {
		if _, err := s.SavePreset(ctx, SavePresetRequest{Revision: doc.Revision, Name: &name, LaunchEnv: &env}); !IsCode(err, ErrInvalidEnvironment) {
			t.Fatalf("accepted invalid ENV: %v", err)
		}
	}
}
