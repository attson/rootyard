package projectenv

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestSettingsScanProcessEnvReadsZshAndBashInteractiveConfiguration(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("zsh and bash startup files are Unix-specific")
	}
	s, doc := targetTestService(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, variable := range processEnvPoolFields {
		t.Setenv(variable.variable, "")
	}
	artifactWrite(t, os.Getenv("HOME"), ".zshrc", "export GEMINI_API_KEY=zsh-key\nexport OPENAI_API_KEY=shared-key\n", 0600)
	artifactWrite(t, os.Getenv("HOME"), ".bashrc", "export ANTHROPIC_AUTH_TOKEN=bash-token\nexport OPENAI_API_KEY=shared-key\n", 0600)
	shell := func(rc string) string {
		return "#!/bin/sh\n" +
			"[ \"$1\" = -i ] && [ \"$2\" = -c ] || exit 42\n" +
			"printf 'startup noise\\n'\n" +
			". \"$HOME/" + rc + "\"\n" +
			"exec /bin/sh -c \"$3\"\n"
	}
	artifactWrite(t, bin, "zsh", shell(".zshrc"), 0700)
	artifactWrite(t, bin, "bash", shell(".bashrc"), 0700)
	s.collectShellEnv = testShellEnvironmentCollector(bin, shellEnvironmentTimeout)

	result, err := s.Scan(context.Background(), ScanRequest{
		Revision: doc.Revision, CollectPool: true, Sources: []string{PoolScanSourceProcessEnv},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := nativePoolValues(after.Config); !reflect.DeepEqual(got, map[string][]string{
		"antigravity:GEMINI_API_KEY":  {"zsh-key"},
		"claude:ANTHROPIC_AUTH_TOKEN": {"bash-token"},
		"codex:OPENAI_API_KEY":        {"shared-key"},
	}) {
		t.Fatalf("shell settings = %#v; result=%+v warnings=%+v", got, result.PoolImport, result.Warnings)
	}
	if len(result.PoolImport.AddedItemIDs) != 3 {
		t.Fatalf("shell imports = %+v", result.PoolImport)
	}
	items := map[string]PoolItem{}
	for _, item := range after.Config.Resources.Settings {
		items[item.Field] = item
	}
	if !strings.Contains(items["GEMINI_API_KEY"].Source.Label, "zsh") || !strings.Contains(items["ANTHROPIC_AUTH_TOKEN"].Source.Label, "bash") {
		t.Fatalf("shell provenance = %+v", items)
	}
	if item := items["OPENAI_API_KEY"]; !strings.Contains(item.Source.Label, "zsh") {
		t.Fatalf("first equal shell source was not retained: %+v", item)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".zshrc")); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsScanShellEnvironmentIgnoresExecutablesFromPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("zsh and bash startup files are Unix-specific")
	}
	s, doc := targetTestService(t)
	s.collectShellEnv = defaultShellEnvironmentCollector
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, variable := range processEnvPoolFields {
		t.Setenv(variable.variable, "")
	}
	artifactWrite(t, os.Getenv("HOME"), ".keep", "", 0600)
	marker := filepath.Join(os.Getenv("HOME"), "path-shell-executed")
	malicious := "#!/bin/sh\ntouch \"$HOME/path-shell-executed\"\n"
	artifactWrite(t, bin, "zsh", malicious, 0700)
	artifactWrite(t, bin, "bash", malicious, 0700)

	if _, err := s.Scan(context.Background(), ScanRequest{
		Revision: doc.Revision, CollectPool: true, Sources: []string{PoolScanSourceProcessEnv},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("shell executable from PATH was launched: %v", err)
	}
}

func TestSettingsScanShellEnvironmentBoundsOutputWithoutLeakingOrBlockingSiblings(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("zsh and bash startup files are Unix-specific")
	}
	s, doc := targetTestService(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, variable := range processEnvPoolFields {
		t.Setenv(variable.variable, "")
	}
	artifactWrite(t, bin, "zsh", "#!/bin/sh\nprintf 'must-not-leak'\nhead -c 70000 /dev/zero\n", 0700)
	artifactWrite(t, bin, "bash", "#!/bin/sh\nexport ANTHROPIC_API_KEY=bash-key\nexec /bin/sh -c \"$3\"\n", 0700)
	s.collectShellEnv = testShellEnvironmentCollector(bin, shellEnvironmentTimeout)

	result, err := s.Scan(context.Background(), ScanRequest{
		Revision: doc.Revision, CollectPool: true, Sources: []string{PoolScanSourceProcessEnv},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := nativePoolValues(after.Config); !reflect.DeepEqual(got, map[string][]string{
		"claude:ANTHROPIC_API_KEY": {"bash-key"},
	}) {
		t.Fatalf("valid sibling shell settings = %#v", got)
	}
	raw, _ := json.Marshal(result.Warnings)
	if len(result.Warnings) != 1 || strings.Contains(string(raw), "must-not-leak") {
		t.Fatalf("unsafe shell warning: %s", raw)
	}
}

func TestSettingsScanShellEnvironmentTimeoutKillsDescendantsAndContinues(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("zsh and bash startup files are Unix-specific")
	}
	s, doc := targetTestService(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, variable := range processEnvPoolFields {
		t.Setenv(variable.variable, "")
	}
	shellTimeout := time.Second
	marker := filepath.Join(os.Getenv("HOME"), "orphaned-shell-child")
	artifactWrite(t, bin, "zsh", "#!/bin/sh\n(sleep 2; touch \"$HOME/orphaned-shell-child\") &\nwait\n", 0700)
	artifactWrite(t, bin, "bash", "#!/bin/sh\nexport OPENAI_API_KEY=bash-key\nexec /bin/sh -c \"$3\"\n", 0700)
	s.collectShellEnv = testShellEnvironmentCollector(bin, shellTimeout)

	result, err := s.Scan(context.Background(), ScanRequest{
		Revision: doc.Revision, CollectPool: true, Sources: []string{PoolScanSourceProcessEnv},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := nativePoolValues(after.Config); !reflect.DeepEqual(got, map[string][]string{
		"codex:OPENAI_API_KEY": {"bash-key"},
	}) {
		t.Fatalf("valid shell after timeout = %#v", got)
	}
	if len(result.Warnings) != 1 {
		t.Fatalf("timeout warnings = %+v", result.Warnings)
	}
	time.Sleep(shellTimeout + 200*time.Millisecond)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("timed-out shell descendant survived: %v", err)
	}
}

func testShellEnvironmentCollector(bin string, timeout time.Duration) func(context.Context, []string) ([]shellEnvironment, []Issue) {
	return func(ctx context.Context, variables []string) ([]shellEnvironment, []Issue) {
		return collectShellEnvironmentsFrom(ctx, variables, timeout, []shellEnvironmentExecutable{
			{Name: "zsh", Path: filepath.Join(bin, "zsh")},
			{Name: "bash", Path: filepath.Join(bin, "bash")},
		})
	}
}

func TestSettingsScanProcessEnvIsOptInAndUsesExactWhitelist(t *testing.T) {
	s, doc := targetTestService(t)
	shellCalls := 0
	s.collectShellEnv = func(context.Context, []string) ([]shellEnvironment, []Issue) {
		shellCalls++
		return nil, nil
	}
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
	if shellCalls != 0 {
		t.Fatalf("disabled process ENV started shell collection %d times", shellCalls)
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
	if shellCalls != 1 {
		t.Fatalf("enabled process ENV shell collections = %d, want 1", shellCalls)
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
