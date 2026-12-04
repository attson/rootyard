package projectenv

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLaunchEnvPresetCRUDAndRevision(t *testing.T) {
	ctx := context.Background()
	service := NewService(filepath.Join(t.TempDir(), "config.json"))
	doc, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	original := doc.Revision
	env := map[string]string{"EMPTY": "", "TOKEN": "a=b", "PAD": " spaces "}
	doc, err = service.SaveLaunchEnvPreset(ctx, SaveLaunchEnvPresetRequest{Revision: doc.Revision, Name: " Local ", Env: env})
	if err != nil {
		t.Fatal(err)
	}
	preset := doc.Config.Presets[0]
	if preset.ID == "" || preset.Name != "Local" || !reflect.DeepEqual(preset.LaunchEnv, env) {
		t.Fatalf("unexpected preset: %#v", preset)
	}
	env["TOKEN"] = "mutated"
	reloaded, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Config.Presets[0].LaunchEnv["TOKEN"] != "a=b" {
		t.Fatal("request mutated persisted snapshot")
	}
	if _, err := service.SaveLaunchEnvPreset(ctx, SaveLaunchEnvPresetRequest{Revision: original, Name: "Stale"}); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale save: %v", err)
	}
	if _, err := service.DeleteLaunchEnvPreset(ctx, DeleteLaunchEnvPresetRequest{Revision: original, ID: preset.ID}); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale delete: %v", err)
	}
	doc, err = service.SaveLaunchEnvPreset(ctx, SaveLaunchEnvPresetRequest{Revision: doc.Revision, ID: preset.ID, Name: "Empty", Env: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Presets) != 1 || len(doc.Config.Presets[0].LaunchEnv) != 0 {
		t.Fatal("update did not replace env")
	}
	doc, err = service.DeleteLaunchEnvPreset(ctx, DeleteLaunchEnvPresetRequest{Revision: doc.Revision, ID: preset.ID})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.Presets[0].LaunchEnv != nil {
		t.Fatal("delete failed")
	}
	if _, err := service.DeleteLaunchEnvPreset(ctx, DeleteLaunchEnvPresetRequest{Revision: doc.Revision, ID: preset.ID}); !IsCode(err, ErrPresetNotFound) {
		t.Fatalf("unknown delete: %v", err)
	}
	if _, err := service.SaveLaunchEnvPreset(ctx, SaveLaunchEnvPresetRequest{Revision: doc.Revision, ID: "missing", Name: "Missing"}); !IsCode(err, ErrPresetNotFound) {
		t.Fatalf("unknown update: %v", err)
	}
}

func TestLaunchEnvPresetValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{"", nil}, {" \t", nil}, {"bad\x00name", nil}, {"bad\nname", nil},
		{"Valid", map[string]string{"1BAD": "x"}}, {"Valid", map[string]string{"BAD-NAME": "x"}},
		{"Valid", map[string]string{"BAD=NAME": "x"}}, {"Valid", map[string]string{"": "x"}},
		{"Valid", map[string]string{"GOOD": "x\x00y"}}, {"Valid", map[string]string{"GOOD": "x\ny"}}, {"Valid", map[string]string{"GOOD": "x\ry"}},
	} {
		t.Run(tc.name+"env", func(t *testing.T) {
			service := NewService(filepath.Join(t.TempDir(), "config.json"))
			doc, err := service.GetDocument(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.SaveLaunchEnvPreset(context.Background(), SaveLaunchEnvPresetRequest{Revision: doc.Revision, Name: tc.name, Env: tc.env}); !IsCode(err, ErrInvalidEnvironment) {
				t.Fatalf("invalid preset accepted: %v", err)
			}
		})
	}
	service := NewService(filepath.Join(t.TempDir(), "config.json"))
	ctx := context.Background()
	doc, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = service.SaveLaunchEnvPreset(ctx, SaveLaunchEnvPresetRequest{Revision: doc.Revision, Name: "Local"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveLaunchEnvPreset(ctx, SaveLaunchEnvPresetRequest{Revision: doc.Revision, Name: " Local "}); !IsCode(err, ErrInvalidEnvironment) {
		t.Fatalf("duplicate name accepted: %v", err)
	}
	cfg := doc.Config
	cfg.Presets = append(cfg.Presets, cfg.Presets[0])
	if err := ValidateConfig(cfg); !IsCode(err, ErrInvalidEnvironment) {
		t.Fatalf("duplicate ID accepted: %v", err)
	}
}
