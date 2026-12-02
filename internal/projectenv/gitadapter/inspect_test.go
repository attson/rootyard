package gitadapter

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"rootyard/internal/projectenv"
)

func TestInspectCurrentIncludesGlobalValuesAndLocalOverrides(t *testing.T) {
	repo := newGitRepository(t)
	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte("[user]\nname = Global\nemail = global@example.com\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	runGit(t, repo, "config", "--local", "user.name", "Local\nUser")
	adapter := New()
	snapshot, err := adapter.InspectCurrent(context.Background(), identifyTarget(t, adapter, repo))
	if err != nil {
		t.Fatal(err)
	}
	names := snapshot.Values["user.name"]
	if len(names) < 2 || names[len(names)-1].Value != "Local\nUser" {
		t.Fatalf("names = %+v", names)
	}
	emails := snapshot.Values["user.email"]
	if len(emails) != 1 || emails[0].Value != "global@example.com" || emails[0].Origin != canonicalOriginPath(repo, global) {
		t.Fatalf("emails = %+v", emails)
	}
}

func TestInspectRecordsAbsentSingleRepeatedAndConflictingValues(t *testing.T) {
	repo := newGitRepository(t)
	runGit(t, repo, "config", "--local", "user.name", "Ada")
	runGit(t, repo, "config", "--local", "--add", "user.email", "one@example.com")
	runGit(t, repo, "config", "--local", "--add", "user.email", "one@example.com")
	runGit(t, repo, "config", "--local", "--add", "user.signingKey", "first")
	runGit(t, repo, "config", "--local", "--add", "user.signingKey", "second")
	adapter := New()
	target := identifyTarget(t, adapter, repo)

	snapshot, err := adapter.Inspect(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Fingerprint == "" {
		t.Fatal("missing fingerprint")
	}
	if len(snapshot.Values["commit.gpgSign"]) != 0 {
		t.Fatalf("absent values = %+v", snapshot.Values["commit.gpgSign"])
	}
	if got := snapshot.Values["user.name"]; len(got) != 1 || got[0].Value != "Ada" || !got[0].MainConfig {
		t.Fatalf("single value = %+v", got)
	}
	if got := snapshot.Values["user.email"]; len(got) != 2 || got[0].Value != got[1].Value {
		t.Fatalf("repeated values = %+v", got)
	}
	if got := snapshot.Values["user.signingKey"]; len(got) != 2 || got[0].Value == got[1].Value {
		t.Fatalf("conflicting values = %+v", got)
	}
}

func TestInspectFingerprintTracksMainConfigBytes(t *testing.T) {
	repo := newGitRepository(t)
	adapter := New()
	target := identifyTarget(t, adapter, repo)
	before, err := adapter.Inspect(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "config", "--local", "user.name", "Changed")
	after, err := adapter.Inspect(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	if before.Fingerprint == after.Fingerprint {
		t.Fatal("fingerprint did not change with config bytes")
	}
}

func TestInspectBlocksManagedValuesFromIncludedLocalConfig(t *testing.T) {
	repo := newGitRepository(t)
	adapter := New()
	target := identifyTarget(t, adapter, repo)
	included := filepath.Join(filepath.Dir(target.ConfigPath), "identity.inc")
	if err := os.WriteFile(included, []byte("[user]\n\temail = included@example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "config", "--local", "include.path", "identity.inc")

	snapshot, err := adapter.Inspect(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	values := snapshot.Values["user.email"]
	if len(values) != 1 || values[0].MainConfig {
		t.Fatalf("included values = %+v", values)
	}
	found := false
	for _, issue := range snapshot.Issues {
		if issue.Code == projectenv.ErrExternalLocalOrigin && issue.Key == "user.email" && issue.Blocking {
			found = true
		}
	}
	if !found {
		t.Fatalf("issues = %+v", snapshot.Issues)
	}
}

func TestInspectPoolDefaultsReadsSupportedGlobalValuesAndIncludes(t *testing.T) {
	home := t.TempDir()
	globalConfig := filepath.Join(home, ".gitconfig")
	includedConfig := filepath.Join(home, "identity.gitconfig")
	if err := os.WriteFile(includedConfig, []byte("[user]\n\temail = global@example.com\n[core]\n\teditor = vim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := "[user]\n\tname = Global\\nUser\n[include]\n\tpath = " + includedConfig + "\n"
	if err := os.WriteFile(globalConfig, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	adapter := New()

	snapshot, err := adapter.InspectPoolDefaults(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot.Values["user.name"]; len(got) != 1 || got[0].Value != "Global\nUser" || !got[0].MainConfig {
		t.Fatalf("global user.name = %+v", got)
	}
	if got := snapshot.Values["user.email"]; len(got) != 1 || got[0].Value != "global@example.com" || !got[0].MainConfig {
		t.Fatalf("included global user.email = %+v", got)
	}
	if _, ok := snapshot.Values["core.editor"]; ok {
		t.Fatalf("unsupported core.editor was inspected: %+v", snapshot.Values)
	}
}

func TestInspectPoolRepositoryIgnoresMalformedGlobalConfig(t *testing.T) {
	repo := newGitRepository(t)
	runGit(t, repo, "config", "--local", "user.email", "local@example.com")
	malformedGlobal := filepath.Join(t.TempDir(), "broken.gitconfig")
	if err := os.WriteFile(malformedGlobal, []byte("[broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", malformedGlobal)
	adapter := New()

	if _, err := adapter.InspectPoolDefaults(context.Background()); err == nil {
		t.Fatal("global inspection unexpectedly succeeded")
	}
	snapshot, err := adapter.InspectPoolRepository(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot.Values["user.email"]; len(got) != 1 || got[0].Value != "local@example.com" || !got[0].MainConfig {
		t.Fatalf("local user.email = %+v", got)
	}
}

func TestInspectPoolRepositoryPreservesGlobalSafeDirectory(t *testing.T) {
	repo := newGitRepository(t)
	runGit(t, repo, "config", "--local", "user.email", "safe@example.com")
	globalConfig := filepath.Join(t.TempDir(), "global.gitconfig")
	config := "[safe]\n\tdirectory = " + repo + "\n"
	if err := os.WriteFile(globalConfig, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
	adapter := New()

	snapshot, err := adapter.InspectPoolRepository(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot.Values["user.email"]; len(got) != 1 || got[0].Value != "safe@example.com" {
		t.Fatalf("local user.email = %+v", got)
	}
}
