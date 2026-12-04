package projectenv_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"rootyard/internal/projectenv"
	"rootyard/internal/projectenv/codexadapter"
)

func TestSettingsScanRejectsUnsafeLegacyCodexUserSources(t *testing.T) {
	for _, kind := range []string{"linked-file", "linked-directory", "oversized"} {
		t.Run(kind, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			home := filepath.Join(root, "home")
			configHome := filepath.Join(home, ".codex")
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("CODEX_HOME", configHome)
			t.Setenv("CLAUDE_CONFIG_DIR", "")
			outside := filepath.Join(root, "outside")
			if err := os.MkdirAll(outside, 0700); err != nil {
				t.Fatal(err)
			}
			content := "model = 'gpt-test-static'\n"
			if kind == "oversized" {
				content += "#" + strings.Repeat("padding", (1<<20)/7+1) + "\n"
			}
			path := filepath.Join(outside, "config.toml")
			if err := os.WriteFile(path, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			if kind == "linked-directory" {
				if err := os.MkdirAll(home, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, configHome); err != nil {
					t.Skip(err)
				}
			} else {
				if err := os.MkdirAll(configHome, 0700); err != nil {
					t.Fatal(err)
				}
				destination := filepath.Join(configHome, "config.toml")
				if kind == "linked-file" {
					if err := os.Symlink(path, destination); err != nil {
						t.Skip(err)
					}
				} else {
					if err := os.WriteFile(destination, []byte(content), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			service := projectenv.NewService(filepath.Join(root, "config.json"), codexadapter.New())
			doc, err := service.GetDocument(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			result, err := service.Scan(context.Background(), projectenv.ScanRequest{Revision: doc.Revision, CollectPool: true}, nil)
			if err != nil {
				t.Fatal(err)
			}
			after, err := service.GetDocument(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if len(after.Config.Resources.Settings) != 0 {
				t.Fatalf("unsafe legacy Codex source imported %d settings", len(after.Config.Resources.Settings))
			}
			if len(result.Warnings) == 0 {
				t.Fatal("unsafe legacy Codex source warning missing")
			}
		})
	}
}

func TestSettingsScanRejectsOversizedLegacyCodexRepositorySource(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repository := filepath.Join(root, "repository")
	if output, err := exec.Command("git", "init", repository).CombinedOutput(); err != nil {
		t.Fatalf("init repository: %v %s", err, output)
	}
	nativeDir := filepath.Join(repository, ".codex")
	if err := os.MkdirAll(nativeDir, 0700); err != nil {
		t.Fatal(err)
	}
	content := "model = 'gpt-test-static'\n#" + strings.Repeat("padding", (1<<20)/7+1) + "\n"
	if err := os.WriteFile(filepath.Join(nativeDir, "config.toml"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	service := projectenv.NewService(filepath.Join(root, "config.json"), codexadapter.New())
	doc, err := service.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Scan(context.Background(), projectenv.ScanRequest{Revision: doc.Revision, CollectPool: true, RepositoryRoots: []string{repository}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := service.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Config.Resources.Settings) != 0 {
		t.Fatalf("oversized repository source imported %d settings", len(after.Config.Resources.Settings))
	}
	if len(result.Warnings) == 0 {
		t.Fatal("oversized repository source warning missing")
	}
}

func TestSettingsScanPreservesLegacyCodexFieldCodecAtUserAndRepositoryScopes(t *testing.T) {
	for _, scope := range []string{"user", "repository"} {
		t.Run(scope, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			home := filepath.Join(root, "home")
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
			t.Setenv("CLAUDE_CONFIG_DIR", "")
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			directory := home
			roots := []string{}
			if scope == "repository" {
				directory = filepath.Join(root, "repository")
				if output, err := exec.Command("git", "init", directory).CombinedOutput(); err != nil {
					t.Fatalf("init repository: %v %s", err, output)
				}
				roots = append(roots, directory)
			}
			nativeDir := filepath.Join(directory, ".codex")
			if err := os.MkdirAll(nativeDir, 0700); err != nil {
				t.Fatal(err)
			}
			content := "model = 'gpt-test-static'\nmodel_reasoning_effort = 'high'\nsandbox_mode = 'read-only'\napproval_policy = 'on-request'\nweb_search = 'cached'\n"
			if err := os.WriteFile(filepath.Join(nativeDir, "config.toml"), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			service := projectenv.NewService(filepath.Join(root, "config.json"), codexadapter.New())
			doc, err := service.GetDocument(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			fields := projectenv.EffectiveSettingFields(doc.Config)
			for i := range fields {
				fields[i].Enabled = true
			}
			doc, err = service.SaveSettingFields(context.Background(), projectenv.SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
			if err != nil {
				t.Fatal(err)
			}
			result, err := service.Scan(context.Background(), projectenv.ScanRequest{Revision: doc.Revision, CollectPool: true, RepositoryRoots: roots}, nil)
			if err != nil {
				t.Fatal(err)
			}
			after, err := service.GetDocument(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"model": "gpt-test-static", "model_reasoning_effort": "high", "sandbox_mode": "read-only", "approval_policy": "on-request", "web_search": "cached"}
			if len(after.Config.Resources.Settings) != len(want) {
				t.Fatalf("native Codex fields=%d want5; warnings=%+v", len(after.Config.Resources.Settings), result.Warnings)
			}
			for _, item := range after.Config.Resources.Settings {
				if item.Adapter != projectenv.AdapterCodex || want[item.Field] != item.Value {
					t.Fatalf("unexpected native Codex field: %s", item.Field)
				}
			}
		})
	}
}
