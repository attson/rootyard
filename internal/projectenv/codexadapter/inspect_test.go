package codexadapter

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"rootyard/internal/projectenv"
)

func TestInspectTreatsMissingProjectConfigAsDistinctEmptySnapshot(t *testing.T) {
	repo := makeRepository(t)
	adapter := New()
	target, err := adapter.Identify(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := adapter.Inspect(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Exists || snapshot.Fingerprint == "" || len(snapshot.Values) != 0 || snapshot.NativeContent != nil {
		t.Fatalf("snapshot = %+v", snapshot)
	}
}

func TestInspectPoolRepositoryIgnoresMalformedGlobalGitConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "codex"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "empty.gitconfig"))
	repo := makeRepository(t)
	writeCodexConfig(t, repo, "model = \"local-model\"\n")
	malformedGlobal := filepath.Join(t.TempDir(), "broken.gitconfig")
	if err := os.WriteFile(malformedGlobal, []byte("[broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", malformedGlobal)
	adapter := New()
	inspector, ok := any(adapter).(projectenv.PoolRepositoryInspector)
	if !ok {
		t.Fatal("Codex adapter does not isolate pool repository inspection")
	}

	snapshot, err := inspector.InspectPoolRepository(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot.Values["model"]; len(got) != 1 || got[0].Value != "local-model" || !got[0].MainConfig {
		t.Fatalf("local model = %+v", got)
	}
}

// The malformed-global fixture must isolate Git before its repository helper commits.
func TestMalformedGlobalInspectionFixtureDoesNotRunInheritedHooksOrSigning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hostile executable fixtures use POSIX shell scripts")
	}
	requireGit(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"hook", "signing"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			marker := filepath.Join(home, "inherited-program-ran")
			program := filepath.Join(home, "hostile-program")
			if mode == "hook" {
				program = filepath.Join(home, "pre-commit")
			}
			if err := os.WriteFile(program, []byte("#!/bin/sh\n: > \"$ROOTYARD_TEST_HOSTILE_MARKER\"\nexit 1\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			config := fmt.Sprintf("[core]\n\thooksPath = %q\n", home)
			if mode == "signing" {
				config = fmt.Sprintf("[commit]\n\tgpgsign = true\n[gpg]\n\tprogram = %q\n", program)
			}
			globalConfig := filepath.Join(home, ".gitconfig")
			if err := os.WriteFile(globalConfig, []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(executable, "-test.run=^TestInspectPoolRepositoryIgnoresMalformedGlobalGitConfig$", "-test.count=1")
			cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home,
				"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+globalConfig,
				"CODEX_HOME="+filepath.Join(home, "codex"), "ROOTYARD_TEST_HOSTILE_MARKER="+marker)
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("inspection fixture inherited hostile %s configuration: %v\n%s", mode, err, output)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("inherited %s program ran; marker stat: %v", mode, err)
			}
		})
	}
}

func TestInspectReadsOnlyManagedRootStringsAndRetainsExactBytes(t *testing.T) {
	repo := makeRepository(t)
	fixture := "# keep heading\nmodel   = \"old-model\" # keep inline\ncustom = { token = \"secret\" }\n\n[features]\nmulti_agent = true # keep table comment\n"
	writeCodexConfig(t, repo, fixture)
	adapter := New()
	target, _ := adapter.Identify(context.Background(), repo)
	snapshot, err := adapter.Inspect(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Exists || !bytes.Equal(snapshot.NativeContent, []byte(fixture)) {
		t.Fatalf("snapshot did not retain native bytes: %+v", snapshot)
	}
	values := snapshot.Values["model"]
	if len(values) != 1 || values[0].Value != "old-model" || values[0].Origin != target.ConfigPath || !values[0].MainConfig {
		t.Fatalf("model values = %+v", values)
	}
	if _, exists := snapshot.Values["custom"]; exists {
		t.Fatalf("unmanaged value leaked into snapshot: %+v", snapshot.Values)
	}
}

func TestInspectRejectsInvalidOrUnsafeCodexConfiguration(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    projectenv.ErrorCode
	}{
		{name: "syntax", content: "model = [\n", want: projectenv.ErrInvalidCodexConfig},
		{name: "duplicate", content: "model = \"one\"\nmodel = \"two\"\n", want: projectenv.ErrInvalidCodexConfig},
		{name: "wrong managed type", content: "web_search = true\n", want: projectenv.ErrInvalidCodexConfig},
		{name: "invalid sandbox", content: "sandbox_mode = \"full\"\n", want: projectenv.ErrInvalidCodexConfig},
		{name: "invalid approval", content: "approval_policy = \"always\"\n", want: projectenv.ErrInvalidCodexConfig},
		{name: "invalid web search", content: "web_search = \"enabled\"\n", want: projectenv.ErrInvalidCodexConfig},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := makeRepository(t)
			writeCodexConfig(t, repo, tt.content)
			adapter := New()
			target, _ := adapter.Identify(context.Background(), repo)
			_, err := adapter.Inspect(context.Background(), target)
			if !projectenv.IsCode(err, tt.want) {
				t.Fatalf("err = %v", err)
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatalf("error exposed unmanaged value: %v", err)
			}
		})
	}
}

func TestInspectRejectsCodexDirectoryAndConfigSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink behavior differs on Windows")
	}
	t.Run("directory", func(t *testing.T) {
		repo := makeRepository(t)
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(repo, ".codex")); err != nil {
			t.Fatal(err)
		}
		adapter := New()
		target, _ := adapter.Identify(context.Background(), repo)
		_, err := adapter.Inspect(context.Background(), target)
		if !projectenv.IsCode(err, projectenv.ErrUnsafeCodexConfigPath) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("config", func(t *testing.T) {
		repo := makeRepository(t)
		dir := filepath.Join(repo, ".codex")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(outside, []byte("model = \"outside\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "config.toml")); err != nil {
			t.Fatal(err)
		}
		adapter := New()
		target, _ := adapter.Identify(context.Background(), repo)
		_, err := adapter.Inspect(context.Background(), target)
		if !projectenv.IsCode(err, projectenv.ErrUnsafeCodexConfigPath) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestInspectPoolDefaultsReadsSupportedUserConfigValues(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	configPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		t.Fatal(err)
	}
	fixture := "model = \"gpt-test\"\nmodel_reasoning_effort = \"high\"\napproval_policy = \"never\"\nsandbox_mode = \"workspace-write\"\nweb_search = \"live\"\ncustom = \"ignore\"\n\n[features]\nmulti_agent = true\n"
	if err := os.WriteFile(configPath, []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}
	adapter := New()

	snapshot, err := adapter.InspectPoolDefaults(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Exists || snapshot.Target.ConfigPath != configPath || len(snapshot.Values) != len(projectenv.SupportedCodexKeys) {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	for key, want := range map[string]string{
		"model": "gpt-test", "model_reasoning_effort": "high", "approval_policy": "never",
		"sandbox_mode": "workspace-write", "web_search": "live",
	} {
		got := snapshot.Values[key]
		if len(got) != 1 || got[0].Value != want || got[0].Origin != configPath || !got[0].MainConfig {
			t.Fatalf("%s = %+v", key, got)
		}
	}
	if _, exists := snapshot.Values["custom"]; exists {
		t.Fatalf("unmanaged value leaked into snapshot: %+v", snapshot.Values)
	}
}

func TestInspectPoolDefaultsPreservesWhitespaceInCodexHome(t *testing.T) {
	codexHome := filepath.Join(t.TempDir(), " codex-home ")
	t.Setenv("CODEX_HOME", codexHome)
	if err := os.MkdirAll(codexHome, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codexHome, "config.toml"), []byte("model = \"spaced-home-model\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	snapshot, err := New().InspectPoolDefaults(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot.Values["model"]; len(got) != 1 || got[0].Value != "spaced-home-model" {
		t.Fatalf("snapshot = %+v", snapshot)
	}
}

func TestInspectPoolDefaultsHonorsCodexHome(t *testing.T) {
	home := t.TempDir()
	codexHome := filepath.Join(t.TempDir(), "custom-codex-home")
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", codexHome)
	if err := os.MkdirAll(codexHome, 0o700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(codexHome, "config.toml")
	if err := os.WriteFile(configPath, []byte("model = \"custom-home-model\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	adapter := New()

	snapshot, err := adapter.InspectPoolDefaults(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot.Values["model"]; snapshot.Target.ConfigPath != configPath || len(got) != 1 || got[0].Value != "custom-home-model" {
		t.Fatalf("snapshot = %+v", snapshot)
	}
}

func TestInspectPoolDefaultsHandlesMissingAndInvalidUserConfig(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		codexHome := t.TempDir()
		t.Setenv("CODEX_HOME", codexHome)
		snapshot, err := New().InspectPoolDefaults(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.Exists || len(snapshot.Values) != 0 || snapshot.Target.ConfigPath != filepath.Join(codexHome, "config.toml") {
			t.Fatalf("snapshot = %+v", snapshot)
		}
	})
	t.Run("invalid", func(t *testing.T) {
		codexHome := t.TempDir()
		t.Setenv("CODEX_HOME", codexHome)
		if err := os.WriteFile(filepath.Join(codexHome, "config.toml"), []byte("model = [\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := New().InspectPoolDefaults(context.Background()); !projectenv.IsCode(err, projectenv.ErrInvalidCodexConfig) {
			t.Fatalf("err = %v", err)
		}
	})
}
