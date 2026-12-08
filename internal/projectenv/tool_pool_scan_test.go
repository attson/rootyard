package projectenv

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func nativePoolValues(cfg Config) map[string][]string {
	result := map[string][]string{}
	for _, item := range cfg.Resources.Settings {
		key := string(item.Adapter) + ":" + item.Field
		result[key] = append(result[key], item.Value)
	}
	for key := range result {
		sort.Strings(result[key])
	}
	return result
}

// Tests exercising every supported native field explicitly opt in to the full catalog.
func enableAllTestSettingFields(t *testing.T, s *Service, doc Document) Document {
	t.Helper()
	fields := EffectiveSettingFields(doc.Config)
	for i := range fields {
		fields[i].Enabled = true
	}
	saved, err := s.SaveSettingFields(context.Background(), SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestSettingsScanImportsNativeClientsAndRegistersConfigurationScopes(t *testing.T) {
	s, doc := targetTestService(t)
	doc = enableAllTestSettingFields(t, s, doc)
	home := os.Getenv("HOME")
	root := targetTestDirectory(t)
	project := filepath.Join(root, "project")
	registered := targetTestDirectory(t)
	files := map[string]string{
		filepath.Join(home, ".claude", "settings.json"):                       `{"model":"claude-user","alwaysThinkingEnabled":false,"permissions":{"deny":["Bash(rm *)"],"allow":[]},"env":{"ANTHROPIC_API_KEY":"claude-static","ANTHROPIC_BASE_URL":"https://claude.example.test","LANG":"en_US"},"unsupported":"ignore"}`,
		filepath.Join(project, ".claude", "settings.json"):                    `{"model":"claude-shared","hooks":{"Stop":[]}}`,
		filepath.Join(project, ".claude", "settings.local.json"):              `{"model":"claude-local","env":{"ANTHROPIC_AUTH_TOKEN":"claude-token"}}`,
		filepath.Join(registered, ".claude", "settings.local.json"):           `{"language":"zh-CN"}`,
		filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"):    `{"model":"gemini-user","notifications":false,"permissions":{"deny":["command(rm *)"]},"modelProvider":"gemini"}`,
		filepath.Join(home, ".codex", "config.toml"):                          "model_provider = 'custom'\nbase_url = 'https://root.example.test'\n[model_providers.custom]\nbase_url = 'https://codex.example.test'\nexperimental_bearer_token = 'codex-static-token'\n[model_providers.unselected]\nbase_url = 'https://ignored.example.test'\nexperimental_bearer_token = 'unselected-secret'\n",
		filepath.Join(home, ".codex", "auth.json"):                            `{"OPENAI_API_KEY":"codex-static-key","tokens":{"access_token":"oauth-access","refresh_token":"oauth-refresh","id_token":"oauth-id"}}`,
		filepath.Join(project, ".codex", "config.toml"):                       "base_url = 'https://project.example.test'\nexperimental_bearer_token = 'project-static-token'\n",
		filepath.Join(project, ".codex", "auth.json"):                         `{"OPENAI_API_KEY":"project-auth-unsupported"}`,
		filepath.Join(project, ".gemini", "antigravity-cli", "settings.json"): `{"model":"unsupported-directory-agy"}`,
		filepath.Join(project, ".env"):                                        "OPENAI_API_KEY=dotenv-secret\n",
	}
	for path, content := range files {
		artifactWrite(t, filepath.Dir(path), filepath.Base(path), content, 0600)
	}
	var err error
	doc, err = s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: registered})
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true, RepositoryRoots: []string{root}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := nativePoolValues(after.Config)
	expected := map[string][]string{
		"claude:model":                                 {"claude-local", "claude-shared", "claude-user"},
		"claude:alwaysThinkingEnabled":                 {"false"},
		"claude:permissions":                           {`{"allow":[],"deny":["Bash(rm *)"]}`},
		"claude:hooks":                                 {`{"Stop":[]}`},
		"claude:language":                              {"zh-CN"},
		"claude:env":                                   {`{"LANG":"en_US"}`},
		"claude:env.ANTHROPIC_API_KEY":                 {"claude-static"},
		"claude:env.ANTHROPIC_AUTH_TOKEN":              {"claude-token"},
		"claude:env.ANTHROPIC_BASE_URL":                {"https://claude.example.test"},
		"antigravity:model":                            {"gemini-user"},
		"antigravity:modelProvider":                    {"gemini"},
		"antigravity:notifications":                    {"false"},
		"antigravity:permissions":                      {`{"deny":["command(rm *)"]}`},
		"codex:auth.OPENAI_API_KEY":                    {"codex-static-key"},
		"codex:config.base_url":                        {"https://project.example.test", "https://root.example.test"},
		"codex:config.experimental_bearer_token":       {"project-static-token"},
		"codex:config.model_providers.custom.base_url": {"https://codex.example.test"},
		"codex:config.model_providers.custom.experimental_bearer_token": {"codex-static-token"},
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("native settings = %#v, want %#v; warnings=%+v", got, expected, result.Warnings)
	}
	if paths := directoryScanPaths(after.Config); !reflect.DeepEqual(paths, []string{project, registered}) && !reflect.DeepEqual(paths, []string{registered, project}) {
		t.Fatalf("scope registration=%v", paths)
	}
	for path, content := range files {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != content {
			t.Fatalf("scan modified %s", path)
		}
	}
	repeated, err := s.Scan(context.Background(), ScanRequest{Revision: after.Revision, CollectPool: true, RepositoryRoots: []string{root, project}}, nil)
	if err != nil || repeated.PoolImport == nil || len(repeated.PoolImport.AddedItemIDs) != 0 || repeated.PoolImport.Existing != len(after.Config.Resources.Settings) {
		t.Fatalf("repeat scan=%+v error=%v", repeated, err)
	}
}

func TestSettingsScanNativeOverridesAndMalformedFieldsDoNotLeakSecrets(t *testing.T) {
	s, doc := targetTestService(t)
	doc = enableAllTestSettingFields(t, s, doc)
	alternate := targetTestDirectory(t)
	t.Setenv("CLAUDE_CONFIG_DIR", alternate)
	t.Setenv("ANTHROPIC_API_KEY", "process-secret")
	artifactWrite(t, alternate, "settings.json", `{"model":"alternate","alwaysThinkingEnabled":"secret-invalid-boolean","env":{"ANTHROPIC_API_KEY":"valid-static-key","ANTHROPIC_AUTH_TOKEN":{"value":"secret-invalid-token"},"ANTHROPIC_BASE_URL":"invalid-secret-url","LANG":"C"},"permissions":null,"ignored":{"secret":"ignored-value"}}`, 0600)
	artifactWrite(t, filepath.Join(os.Getenv("HOME"), ".gemini", "antigravity-cli"), "settings.json", `{"model":"valid-agy","notifications":"secret-invalid","verbosity":"low"}`, 0600)
	artifactWrite(t, filepath.Join(os.Getenv("HOME"), ".codex"), "auth.json", `{"tokens":{"access_token":"oauth-must-not-import"}}`, 0600)
	result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.GetDocument(context.Background())
	got := nativePoolValues(after.Config)
	if !reflect.DeepEqual(got, map[string][]string{"claude:model": {"alternate"}, "claude:env.ANTHROPIC_API_KEY": {"valid-static-key"}, "claude:env": {`{"LANG":"C"}`}, "antigravity:model": {"valid-agy"}, "antigravity:verbosity": {"low"}}) {
		t.Fatalf("valid sibling settings=%#v", got)
	}
	if result.PoolImport.Invalid != 5 {
		t.Fatalf("invalid field count=%d; warnings=%+v", result.PoolImport.Invalid, result.Warnings)
	}
	raw, _ := json.Marshal(result.Warnings)
	for _, forbidden := range []string{"secret-invalid", "valid-static-key", "ignored-value", "process-secret", "oauth-must-not-import"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("warning leaked value %s: %s", forbidden, raw)
		}
	}
}

func TestSettingsScanNativeRejectsLinksMalformedFilesAndBoundsRootTraversal(t *testing.T) {
	s, doc := targetTestService(t)
	doc = enableAllTestSettingFields(t, s, doc)
	root := targetTestDirectory(t)
	outside := targetTestDirectory(t)
	artifactWrite(t, filepath.Join(outside, ".claude"), "settings.json", `{"model":"linked-secret"}`, 0600)
	linked := filepath.Join(root, "linked")
	if err := os.Symlink(outside, linked); err != nil {
		t.Skip(err)
	}
	artifactWrite(t, filepath.Join(root, "safe", ".claude"), "settings.json", `{"model":"safe"}`, 0600)
	artifactWrite(t, filepath.Join(root, "bad", ".claude"), "settings.json", `{"model":"malformed-secret",`, 0600)
	artifactWrite(t, filepath.Join(root, "duplicate", ".claude"), "settings.json", `{"model":"duplicate-secret","model":"duplicate-secret"}`, 0600)
	artifactWrite(t, filepath.Join(root, "node_modules", "ignored", ".claude"), "settings.json", `{"model":"excluded"}`, 0600)
	artifactWrite(t, filepath.Join(root, "a", "b", "c", "d", ".claude"), "settings.json", `{"model":"too-deep"}`, 0600)
	unsafe := filepath.Join(root, "unsafe")
	if err := os.MkdirAll(unsafe, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, ".claude"), filepath.Join(unsafe, ".claude")); err != nil {
		t.Skip(err)
	}
	result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true, RepositoryRoots: []string{root}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.GetDocument(context.Background())
	if got := nativePoolValues(after.Config); !reflect.DeepEqual(got, map[string][]string{"claude:model": {"safe"}}) {
		t.Fatalf("unsafe/malformed settings imported: %#v", got)
	}
	if len(result.Warnings) < 3 {
		t.Fatalf("missing malformed/unsafe warnings: %+v", result.Warnings)
	}
	raw, _ := json.Marshal(result.Warnings)
	if strings.Contains(string(raw), "malformed-secret") || strings.Contains(string(raw), "duplicate-secret") {
		t.Fatalf("malformed file values leaked: %s", raw)
	}
	for _, path := range directoryScanPaths(after.Config) {
		if path == unsafe || path == linked {
			t.Fatalf("unsafe scope registered: %s", path)
		}
	}
}

func TestSettingsScanNativeCanceledOrStalePublishesNothing(t *testing.T) {
	for _, mode := range []string{"canceled", "stale"} {
		t.Run(mode, func(t *testing.T) {
			s, doc := targetTestService(t)
			doc = enableAllTestSettingFields(t, s, doc)
			root := targetTestDirectory(t)
			artifactWrite(t, filepath.Join(root, ".claude"), "settings.json", `{"model":"pending"}`, 0600)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			revision := doc.Revision
			var emit func(ScanProgress)
			if mode == "stale" {
				revision = "stale"
			} else {
				emit = func(ScanProgress) { cancel() }
			}
			result, err := s.Scan(ctx, ScanRequest{Revision: revision, CollectPool: true, RepositoryRoots: []string{root}}, emit)
			if mode == "stale" && !IsCode(err, ErrEnvironmentStale) {
				t.Fatalf("stale=%v", err)
			}
			if mode == "canceled" && !result.Canceled {
				t.Fatalf("cancellation not reported: %+v %v", result, err)
			}
			after, _ := s.GetDocument(context.Background())
			if len(after.Config.Resources.Settings) != 0 || len(directoryScanPaths(after.Config)) != 0 {
				t.Fatal("failed scan published native settings/scopes")
			}
		})
	}
}

func TestSettingsScanPreservesNativeJSONTypesBeforePoolSerialization(t *testing.T) {
	s, doc := targetTestService(t)
	doc = enableAllTestSettingFields(t, s, doc)
	home := os.Getenv("HOME")
	artifactWrite(t, filepath.Join(home, ".claude"), "settings.json", `{"model":123,"language":true,"alwaysThinkingEnabled":"false","effortLevel":"high"}`, 0600)
	artifactWrite(t, filepath.Join(home, ".gemini", "antigravity-cli"), "settings.json", `{"model":123,"notifications":"false","verbosity":"low"}`, 0600)
	result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.GetDocument(context.Background())
	if got := nativePoolValues(after.Config); !reflect.DeepEqual(got, map[string][]string{"claude:effortLevel": {"high"}, "antigravity:verbosity": {"low"}}) {
		t.Fatalf("native JSON types coerced: %#v", got)
	}
	if result.PoolImport.Invalid != 5 {
		t.Fatalf("invalid=%d want 5", result.PoolImport.Invalid)
	}
}

// The Codex parser lives in codexadapter (which imports projectenv); this codec
// fixture exercises native-directory collection without a package import cycle.
type nativePoolCodexCodec struct{ *serviceAdapter }

func (adapter *nativePoolCodexCodec) InspectNativeSettings(ctx context.Context, target Target, data []byte, exists bool) (Snapshot, error) {
	return Snapshot{Target: target, Exists: exists, NativeContent: data, Values: map[string][]OriginValue{"model": {{Value: "gpt-config-only", MainConfig: true}}}}, ctx.Err()
}
func (adapter *nativePoolCodexCodec) BuildNativeSettings(context.Context, ChangePlan, Snapshot) ([]byte, error) {
	panic("native scan must not build configuration")
}

func TestSettingsScanReadsLegacyCodexFieldsInNativeOnlyDirectory(t *testing.T) {
	s, doc := targetTestService(t)
	doc = enableAllTestSettingFields(t, s, doc)
	codec := &nativePoolCodexCodec{&serviceAdapter{name: "codex"}}
	s.adapters = []Adapter{codec}
	s.adapterByName = map[string]Adapter{"codex": codec}
	root := targetTestDirectory(t)
	artifactWrite(t, filepath.Join(root, ".codex"), "config.toml", "model = 'gpt-config-only'\n", 0600)
	result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true, RepositoryRoots: []string{root}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.GetDocument(context.Background())
	if got := nativePoolValues(after.Config); !reflect.DeepEqual(got, map[string][]string{"codex:model": {"gpt-config-only"}}) {
		t.Fatalf("native-only Codex fields=%#v; warnings=%+v", got, result.Warnings)
	}
	if len(result.Repositories) != 0 {
		t.Fatal("native-only scope became a Git repository")
	}
	if got := directoryScanPaths(after.Config); !reflect.DeepEqual(got, []string{root}) {
		t.Fatalf("native-only scope not registered: %v", got)
	}
}

func TestSettingsScanDoesNotRegisterOverlappingUserSources(t *testing.T) {
	s, doc := targetTestService(t)
	doc = enableAllTestSettingFields(t, s, doc)
	home := os.Getenv("HOME")
	artifactWrite(t, filepath.Join(home, ".claude"), "settings.json", `{"alwaysThinkingEnabled":false}`, 0600)
	artifactWrite(t, filepath.Join(home, ".codex"), "config.toml", "base_url = 'https://global.example.test'\n", 0600)
	result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true, RepositoryRoots: []string{home}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.GetDocument(context.Background())
	if len(after.Config.Resources.Settings) != 2 {
		t.Fatalf("global imports=%+v", result.PoolImport)
	}
	if got := directoryScanPaths(after.Config); len(got) != 0 {
		t.Fatalf("user configuration became directory scope: %v", got)
	}
}

func TestSettingsScanSkipsEmptyCredentialsWhileRetainingExplicitOptionalSettings(t *testing.T) {
	s, doc := targetTestService(t)
	doc = enableAllTestSettingFields(t, s, doc)
	home := os.Getenv("HOME")
	artifactWrite(t, filepath.Join(home, ".claude"), "settings.json", `{"env":{"ANTHROPIC_API_KEY":"","ANTHROPIC_AUTH_TOKEN":"   ","ANTHROPIC_BASE_URL":"","LANG":"C"}}`, 0600)
	artifactWrite(t, filepath.Join(home, ".codex"), "auth.json", `{"OPENAI_API_KEY":""}`, 0600)
	artifactWrite(t, filepath.Join(home, ".codex"), "config.toml", "base_url = ''\nexperimental_bearer_token = '   '\n", 0600)
	artifactWrite(t, filepath.Join(home, ".gemini", "antigravity-cli"), "settings.json", `{"model":"","modelProvider":""}`, 0600)
	result, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.GetDocument(context.Background())
	if got := nativePoolValues(after.Config); !reflect.DeepEqual(got, map[string][]string{"claude:env": {`{"LANG":"C"}`}, "antigravity:model": {""}, "antigravity:modelProvider": {""}}) {
		t.Fatalf("empty credentials imported: %#v", got)
	}
	if result.PoolImport.Invalid != 6 {
		t.Fatalf("invalid=%d want 6; warnings=%+v", result.PoolImport.Invalid, result.Warnings)
	}
}
