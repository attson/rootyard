package projectenv

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func targetTestService(t *testing.T) (*Service, Document) {
	t.Helper()
	root := targetTestDirectory(t)
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("USERPROFILE", filepath.Join(root, "home"))
	t.Setenv("CODEX_HOME", filepath.Join(root, "home", ".codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	s := NewService(filepath.Join(root, "config.json"))
	s.collectShellEnv = func(context.Context, []string) ([]shellEnvironment, []Issue) { return nil, nil }
	s.store = NewStore(filepath.Join(root, "config.json"), TargetPaths{
		UserSkills: filepath.Join(root, "home", ".agents", "skills"),
		UserSkillSources: []string{
			filepath.Join(root, "home", ".agents", "skills"),
			filepath.Join(root, "home", ".codex", "skills"),
		},
		SystemSkills: filepath.Join(root, "system", "skills"),
		UserCodex:    filepath.Join(root, "home", ".codex", "config.toml"),
	})
	s.skillPackageCatalog = func(context.Context) ([]recognizedSkillPackage, []Issue) { return nil, nil }
	doc, err := s.GetDocument(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return s, doc
}

func targetTestDirectory(t *testing.T) string {
	t.Helper()
	path := t.TempDir()
	// Privileged publication fixtures simulate an administrator-owned anchor.
	// testing.TempDir's nested directory inherits the process umask, which may
	// otherwise leave it group-writable and correctly rejected by the guard.
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return normalizePath(path)
}

func targetTestView(t *testing.T, s *Service, id string) TargetView {
	t.Helper()
	views, err := s.ListTargets(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range views {
		if view.Target.ID == id {
			return view
		}
	}
	t.Fatalf("target %q missing from %+v", id, views)
	return TargetView{}
}

func TestServiceSeedsBuiltInTargets(t *testing.T) {
	s, doc := targetTestService(t)
	views, err := s.ListTargets(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 {
		t.Fatalf("built-ins = %+v", views)
	}
	for i, want := range []struct {
		id   string
		kind TargetKind
		path string
	}{
		{UserTargetID, TargetUser, s.store.targetPaths.UserSkills},
		{SystemTargetID, TargetSystem, s.store.targetPaths.SystemSkills},
	} {
		view := views[i]
		if view.Target.ID != want.id || view.Target.Kind != want.kind || view.Target.Path != want.path {
			t.Fatalf("built-in = %+v, want %+v", view, want)
		}
		if view.Capabilities != (TargetCapabilities{Skills: true, Available: true}) || view.EffectivePresetID != "" {
			t.Fatalf("built-in capabilities/selection = %+v", view)
		}
		wantLocations := []TargetLocation{{Path: want.path, Role: TargetLocationPrimary}}
		if want.kind == TargetUser {
			wantLocations = append(wantLocations, TargetLocation{Path: s.store.targetPaths.UserSkillSources[1], Role: TargetLocationDiscovery})
		}
		if !reflect.DeepEqual(view.Locations, wantLocations) {
			t.Fatalf("built-in locations = %+v, want %+v", view.Locations, wantLocations)
		}
		if _, err := os.Stat(want.path); !os.IsNotExist(err) {
			t.Fatalf("listing created native root: %v", err)
		}
	}
	if _, err := os.Stat(s.store.paths.Config); !os.IsNotExist(err) {
		t.Fatalf("listing persisted config: %v", err)
	}
	reloaded, err := s.GetDocument(context.Background())
	if err != nil || reloaded.Revision != doc.Revision {
		t.Fatalf("listing changed document: %+v, %v", reloaded, err)
	}
}

func TestServiceAddDirectoryTargetAcceptsOrdinaryDirectory(t *testing.T) {
	s, doc := targetTestService(t)
	path := targetTestDirectory(t)
	s.now = func() time.Time { return time.Date(2026, 11, 30, 18, 0, 0, 0, time.FixedZone("CST", 8*60*60)) }
	updated, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: path + string(filepath.Separator) + ".", Name: "Notes"})
	if err != nil {
		t.Fatal(err)
	}
	target := updated.Config.Targets[2]
	if !strings.HasPrefix(target.ID, "target_") || target.Kind != TargetDirectory || target.Path != path || target.Name != "Notes" || target.CreatedAt != "2026-11-30T10:00:00Z" {
		t.Fatalf("registered target = %+v", target)
	}
	if targetTestView(t, s, target.ID).Capabilities != (TargetCapabilities{Codex: true, Skills: true, Available: true}) {
		t.Fatal("ordinary directory capabilities incorrect")
	}
	reloaded, err := s.GetDocument(context.Background())
	if err != nil || !reflect.DeepEqual(reloaded, updated) {
		t.Fatalf("target not durable: %+v, %v", reloaded, err)
	}
	entries, err := os.ReadDir(path)
	if err != nil || len(entries) != 0 {
		t.Fatalf("registration wrote native files: %v, %v", entries, err)
	}
}

func TestServiceRejectsDuplicateNormalizedTargetPath(t *testing.T) {
	s, doc := targetTestService(t)
	path := targetTestDirectory(t)
	alias := filepath.Join(targetTestDirectory(t), "alias")
	if err := os.Symlink(path, alias); err != nil {
		t.Fatal(err)
	}
	updated, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: alias})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Config.Targets[2].Path != path {
		t.Fatalf("symlink path not resolved: %+v", updated.Config.Targets[2])
	}
	for _, duplicate := range []string{path, path + string(filepath.Separator) + ".", alias} {
		if _, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: updated.Revision, Path: duplicate}); !IsCode(err, ErrDuplicateTarget) {
			t.Fatalf("duplicate %q: %v", duplicate, err)
		}
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetTestDirectory(t), alias); err != nil {
		t.Fatal(err)
	}
	if view := targetTestView(t, s, updated.Config.Targets[2].ID); view.Target.Path != path || !view.Capabilities.Available {
		t.Fatalf("registered root followed retargeted alias: %+v", view)
	}
}

func TestServiceAddDirectoryTargetRejectsInvalidPaths(t *testing.T) {
	s, doc := targetTestService(t)
	file := filepath.Join(targetTestDirectory(t), "file")
	if err := os.WriteFile(file, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", " ", file, filepath.Join(filepath.Dir(file), "missing")} {
		if _, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: path}); err == nil {
			t.Fatalf("invalid directory accepted: %q", path)
		}
	}
	reloaded, err := s.GetDocument(context.Background())
	if err != nil || reloaded.Revision != doc.Revision {
		t.Fatalf("invalid registration changed config: %+v, %v", reloaded, err)
	}
}

func TestServiceKeepsMissingDirectoryTargetVisible(t *testing.T) {
	s, doc := targetTestService(t)
	path := targetTestDirectory(t)
	updated, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: path})
	if err != nil {
		t.Fatal(err)
	}
	id := updated.Config.Targets[2].ID
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if view := targetTestView(t, s, id); view.Target.Path != path || view.Capabilities != (TargetCapabilities{}) {
		t.Fatalf("missing target = %+v", view)
	}
	if err := os.WriteFile(path, []byte("replacement file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if view := targetTestView(t, s, id); view.Capabilities.Available {
		t.Fatalf("file treated as directory: %+v", view)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if view := targetTestView(t, s, id); !view.Capabilities.Available {
		t.Fatalf("restored target unavailable: %+v", view)
	}
}

// Break: project synchronization that rewrites existing scopes or drops missing paths loses durable user intent.
func TestSyncProjectScopesAddsOnlyMissingNormalizedPaths(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	existing := filepath.Join(root, "existing")
	added := filepath.Join(root, "added")
	missing := filepath.Join(root, "missing")
	for _, path := range []string{existing, added} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	doc, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: existing, Name: "Custom name"})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Presets = []Preset{{ID: "work", Name: "Work"}}
		cfg.Targets[2].PresetID = "work"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	beforeID := doc.Config.Targets[2].ID

	synced, err := s.SyncProjectScopes(context.Background(), []ProjectScope{
		{Name: "Overwritten", Path: existing + string(filepath.Separator) + "."},
		{Name: "Added", Path: added},
		{Name: "Duplicate", Path: filepath.Join(added, ".")},
		{Name: "Offline", Path: missing},
		{Name: "Ignored", Path: "   "},
	})
	if err != nil {
		t.Fatal(err)
	}
	if synced.Revision == doc.Revision || len(synced.Config.Targets) != 5 {
		t.Fatalf("synced document = %+v", synced)
	}
	existingTarget := synced.Config.Targets[2]
	if existingTarget.ID != beforeID || existingTarget.Name != "Custom name" || existingTarget.PresetID != "work" {
		t.Fatalf("existing scope changed = %+v", existingTarget)
	}
	if got := synced.Config.Targets[3]; got.Kind != TargetDirectory || got.Path != added || got.Name != "Added" {
		t.Fatalf("added scope = %+v", got)
	}
	if got := synced.Config.Targets[4]; got.Kind != TargetDirectory || got.Path != missing || got.Name != "Offline" {
		t.Fatalf("missing scope = %+v", got)
	}
	if view := targetTestView(t, s, synced.Config.Targets[4].ID); view.Capabilities.Available {
		t.Fatalf("missing scope reported available = %+v", view)
	}

	repeated, err := s.SyncProjectScopes(context.Background(), []ProjectScope{{Name: "Renamed", Path: added}})
	if err != nil || !reflect.DeepEqual(repeated, synced) {
		t.Fatalf("repeat sync = %+v, %v", repeated, err)
	}
}

func TestServiceTargetCapabilitiesDetectRepositoriesAndWorktrees(t *testing.T) {
	s, doc := targetTestService(t)
	repo := targetTestDirectory(t)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	git("init", "-q")
	git("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "initial")
	worktree := filepath.Join(targetTestDirectory(t), "worktree")
	git("worktree", "add", "--detach", worktree)
	for _, path := range []string{repo, worktree} {
		var err error
		doc, err = s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: path})
		if err != nil {
			t.Fatal(err)
		}
		view := targetTestView(t, s, doc.Config.Targets[len(doc.Config.Targets)-1].ID)
		if view.Capabilities != (TargetCapabilities{Git: true, Codex: true, Skills: true, Available: true}) {
			t.Fatalf("repository capability = %+v", view)
		}
	}
}

func TestServiceTargetBindingRenameAndDeleteLifecycle(t *testing.T) {
	s, doc := targetTestService(t)
	path := targetTestDirectory(t)
	doc, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: doc.Revision, Path: path})
	if err != nil {
		t.Fatal(err)
	}
	id := doc.Config.Targets[2].ID
	created := doc.Config.Targets[2].CreatedAt
	doc, err = s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Presets = []Preset{{ID: "manual", Name: "Manual"}, {ID: "rule-preset", Name: "Rule"}}
		cfg.Rules = []Rule{{ID: "rule", Name: "Fallback", Path: path, PresetID: "rule-preset"}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: id, Name: stringPointer("Renamed"), PresetID: stringPointer("manual")})
	if err != nil {
		t.Fatal(err)
	}
	view := targetTestView(t, s, id)
	if view.Target.Name != "Renamed" || view.Target.CreatedAt != created || view.Target.Path != path || view.EffectivePresetID != "manual" || view.EffectiveSource != (Source{Kind: SourceTarget, ID: id}) {
		t.Fatalf("bound target = %+v", view)
	}
	if _, err := s.DeletePreset(context.Background(), DeletePresetRequest{Revision: doc.Revision, ID: "manual"}); !IsCode(err, ErrPresetInUse) {
		t.Fatalf("target-bound preset deletion: %v", err)
	}
	if _, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: id, PresetID: stringPointer("missing")}); !IsCode(err, ErrPresetNotFound) {
		t.Fatalf("missing preset accepted: %v", err)
	}
	doc, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: id, Name: stringPointer(""), PresetID: stringPointer("")})
	if err != nil {
		t.Fatal(err)
	}
	view = targetTestView(t, s, id)
	if view.Target.Name != "" || view.Target.PresetID != "" || view.EffectivePresetID != "rule-preset" || view.EffectiveSource != (Source{Kind: SourceRule, ID: "rule", Name: "Fallback"}) {
		t.Fatalf("unbound target = %+v", view)
	}
	doc, err = s.DeleteTarget(context.Background(), DeleteTargetRequest{Revision: doc.Revision, ID: id})
	if err != nil || len(doc.Config.Targets) != 2 {
		t.Fatalf("delete target = %+v, %v", doc, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("deletion removed native directory: %v", err)
	}
}

func TestServiceTargetsProtectBuiltInsAndRejectMissingOrStaleRequests(t *testing.T) {
	s, doc := targetTestService(t)
	for _, id := range []string{UserTargetID, SystemTargetID} {
		if _, err := s.DeleteTarget(context.Background(), DeleteTargetRequest{Revision: doc.Revision, ID: id}); !IsCode(err, ErrInvalidEnvironment) {
			t.Fatalf("deleted built-in: %v", err)
		}
		if _, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: id, Name: stringPointer("Rename")}); !IsCode(err, ErrInvalidEnvironment) {
			t.Fatalf("renamed built-in: %v", err)
		}
	}
	if _, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: "target_missing"}); !IsCode(err, ErrTargetNotFound) {
		t.Fatalf("update missing: %v", err)
	}
	if _, err := s.DeleteTarget(context.Background(), DeleteTargetRequest{Revision: doc.Revision, ID: "target_missing"}); !IsCode(err, ErrTargetNotFound) {
		t.Fatalf("delete missing: %v", err)
	}
	path := targetTestDirectory(t)
	if _, err := s.AddTarget(context.Background(), AddTargetRequest{Revision: "stale", Path: path}); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale add: %v", err)
	}
	if _, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: "stale", ID: UserTargetID}); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale update: %v", err)
	}
	if _, err := s.DeleteTarget(context.Background(), DeleteTargetRequest{Revision: "stale", ID: UserTargetID}); !IsCode(err, ErrEnvironmentStale) {
		t.Fatalf("stale delete: %v", err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.ListTargets(canceled); err != context.Canceled {
		t.Fatalf("canceled list: %v", err)
	}
}

func TestServiceTargetBuiltInsMayBindAndUnbindPresets(t *testing.T) {
	s, doc := targetTestService(t)
	doc, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Presets = []Preset{{ID: "manual", Name: "Manual"}}
		cfg.Rules = []Rule{{ID: "native-rule", Path: s.store.targetPaths.UserSkills, Recursive: true, PresetID: "manual"}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{UserTargetID, SystemTargetID} {
		doc, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: id, PresetID: stringPointer("manual")})
		if err != nil {
			t.Fatal(err)
		}
		if view := targetTestView(t, s, id); view.EffectivePresetID != "manual" || view.EffectiveSource != (Source{Kind: SourceTarget, ID: id}) {
			t.Fatalf("built-in binding = %+v", view)
		}
		doc, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: id, PresetID: stringPointer("")})
		if err != nil {
			t.Fatal(err)
		}
		if view := targetTestView(t, s, id); view.EffectivePresetID != "" {
			t.Fatalf("built-in used rule fallback: %+v", view)
		}
	}
}

func TestServiceUserTargetPersistsCustomSkillSourceAndClearsToInherit(t *testing.T) {
	s, doc := resourceTestService(t)
	selection := &ResourceSelection{Mode: ResourceSelectionCustom, ResourceIDs: []string{"skill_review_b", "skill_build"}}

	saved, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{
		Revision: doc.Revision, ID: UserTargetID, SkillSource: selection,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := saved.Config.Targets[0].SkillSource
	if got == nil || got.Mode != ResourceSelectionCustom || !reflect.DeepEqual(got.ResourceIDs, []string{"skill_build", "skill_review_b"}) {
		t.Fatalf("custom Skill source = %+v", got)
	}
	selection.ResourceIDs[0] = "skill_review_a"
	reloaded, err := s.GetDocument(context.Background())
	if err != nil || !reflect.DeepEqual(reloaded.Config.Targets[0].SkillSource.ResourceIDs, []string{"skill_build", "skill_review_b"}) {
		t.Fatalf("persisted Skill source aliases request: %+v, %v", reloaded.Config.Targets[0].SkillSource, err)
	}

	inherited, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{
		Revision: saved.Revision, ID: UserTargetID,
		SkillSource: &ResourceSelection{Mode: ResourceSelectionInherit, ResourceIDs: []string{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if inherited.Config.Targets[0].SkillSource != nil {
		t.Fatalf("inherit must remove persisted Skill source: %+v", inherited.Config.Targets[0].SkillSource)
	}
}

func TestServiceRejectsInvalidUserSkillSources(t *testing.T) {
	tests := []struct {
		name      string
		targetID  string
		selection ResourceSelection
	}{
		{name: "inherit with resources", targetID: UserTargetID, selection: ResourceSelection{Mode: ResourceSelectionInherit, ResourceIDs: []string{"skill_build"}}},
		{name: "unmanaged with resources", targetID: UserTargetID, selection: ResourceSelection{Mode: ResourceSelectionUnmanaged, ResourceIDs: []string{"skill_build"}}},
		{name: "missing resource", targetID: UserTargetID, selection: ResourceSelection{Mode: ResourceSelectionCustom, ResourceIDs: []string{"missing"}}},
		{name: "duplicate resource", targetID: UserTargetID, selection: ResourceSelection{Mode: ResourceSelectionCustom, ResourceIDs: []string{"skill_build", "skill_build"}}},
		{name: "conflicting versions", targetID: UserTargetID, selection: ResourceSelection{Mode: ResourceSelectionCustom, ResourceIDs: []string{"skill_review_a", "skill_review_b"}}},
		{name: "system target", targetID: SystemTargetID, selection: ResourceSelection{Mode: ResourceSelectionCustom, ResourceIDs: []string{"skill_build"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, doc := resourceTestService(t)
			if _, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: tt.targetID, SkillSource: &tt.selection}); err == nil {
				t.Fatalf("invalid Skill source accepted: %+v", tt.selection)
			}
			loaded, err := s.GetDocument(context.Background())
			if err != nil || loaded.Revision != doc.Revision || loaded.Config.Targets[0].SkillSource != nil {
				t.Fatalf("rejected source changed document: %+v, %v", loaded, err)
			}
		})
	}
}

func TestServiceUserTargetPatchesIndependentMCPSourcesAndClearsLegacyIDs(t *testing.T) {
	s, doc := targetTestService(t)
	doc, err := s.store.Update(context.Background(), doc.Revision, func(cfg *Config) error {
		cfg.Resources.MCPServers = []MCPServer{
			{ID: "mcp_alpha", Name: "alpha", Transport: "stdio", Command: "alpha"},
			{ID: "mcp_beta", Name: "beta", Transport: "stdio", Command: "beta"},
		}
		cfg.Targets[0].Tools = map[string]ToolConfiguration{
			"codex": {
				Settings:     map[string]json.RawMessage{"model": json.RawMessage(`"gpt-test"`)},
				MCPServerIDs: []string{"mcp_alpha"},
			},
			"claude": {
				Settings:     map[string]json.RawMessage{"model": json.RawMessage(`"sonnet"`)},
				MCPServerIDs: []string{"mcp_beta"},
			},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	saved, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{
		Revision: doc.Revision,
		ID:       UserTargetID,
		MCPSources: map[string]ResourceSelection{
			"codex": {Mode: ResourceSelectionCustom, ResourceIDs: []string{"mcp_beta", "mcp_alpha"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	user := saved.Config.Targets[0]
	if !reflect.DeepEqual(user.MCPSources, map[string]ResourceSelection{
		"codex": {Mode: ResourceSelectionCustom, ResourceIDs: []string{"mcp_alpha", "mcp_beta"}},
	}) {
		t.Fatalf("MCP sources = %+v", user.MCPSources)
	}
	if got := user.Tools["codex"]; len(got.MCPServerIDs) != 0 || string(got.Settings["model"]) != `"gpt-test"` {
		t.Fatalf("Codex legacy cleanup changed settings: %+v", got)
	}
	if got := user.Tools["claude"]; !reflect.DeepEqual(got.MCPServerIDs, []string{"mcp_beta"}) {
		t.Fatalf("Codex source changed Claude configuration: %+v", got)
	}

	inherited, err := s.UpdateTarget(context.Background(), UpdateTargetRequest{
		Revision: saved.Revision,
		ID:       UserTargetID,
		MCPSources: map[string]ResourceSelection{
			"claude": {Mode: ResourceSelectionInherit, ResourceIDs: []string{}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if inherited.Config.Targets[0].MCPSources["claude"].Mode != ResourceSelectionInherit {
		t.Fatalf("explicit inherit was not persisted: %+v", inherited.Config.Targets[0].MCPSources)
	}
	if got := inherited.Config.Targets[0].Tools["claude"]; len(got.MCPServerIDs) != 0 || string(got.Settings["model"]) != `"sonnet"` {
		t.Fatalf("Claude legacy cleanup changed settings: %+v", got)
	}
}

func TestEffectivePresetManualBindingOverridesDirectoryRule(t *testing.T) {
	root := targetTestDirectory(t)
	cfg := skillValidationFixture()
	cfg.Presets = append(cfg.Presets, Preset{ID: "manual", Name: "Manual", SkillIDs: []string{"skill_review_b"}})
	cfg.Rules = []Rule{{ID: "rule", Path: root, Recursive: true, PresetID: "preset_work"}}
	target := ManagedTarget{ID: "target_notes", Kind: TargetDirectory, Path: root, PresetID: "manual"}
	preset, source, found, err := EffectivePreset(cfg, target)
	if err != nil || !found || preset.ID != "manual" || !reflect.DeepEqual(preset.SkillIDs, []string{"skill_review_b"}) || source != (Source{Kind: SourceTarget, ID: "target_notes"}) {
		t.Fatalf("effective preset = %+v, %+v, %v, %v", preset, source, found, err)
	}
}

func TestEffectivePresetFallsBackToDeepestDirectoryRule(t *testing.T) {
	root := targetTestDirectory(t)
	inner := filepath.Join(root, "team")
	path := filepath.Join(inner, "notes")
	cfg := skillValidationFixture()
	cfg.Presets = append(cfg.Presets, Preset{ID: "inner", Name: "Inner", SkillIDs: []string{"skill_review_b"}})
	cfg.Rules = []Rule{
		{ID: "inline", Path: path, Git: FieldMap{"user.name": {Mode: ModeSet, Value: "Inline"}}},
		{ID: "inner-rule", Name: "Inner rule", Path: inner, Recursive: true, PresetID: "inner"},
		{ID: "outer-rule", Path: root, Recursive: true, PresetID: "preset_work"},
	}
	preset, source, found, err := EffectivePreset(cfg, ManagedTarget{Kind: TargetDirectory, Path: path})
	if err != nil || !found || preset.ID != "inner" || !reflect.DeepEqual(preset.SkillIDs, []string{"skill_review_b"}) || source != (Source{Kind: SourceRule, ID: "inner-rule", Name: "Inner rule"}) {
		t.Fatalf("effective preset = %+v, %+v, %v, %v", preset, source, found, err)
	}
}

func TestEffectivePresetNoFallbackForBuiltInsDefaultsOrUnmatchedPaths(t *testing.T) {
	root := targetTestDirectory(t)
	cfg := Config{Version: 3, Presets: []Preset{{ID: "preset", Name: "Preset"}}, Defaults: LayerConfig{PresetID: "preset"}, Rules: []Rule{{ID: "exact", Path: root, PresetID: "preset"}}}
	for _, target := range []ManagedTarget{
		{Kind: TargetUser, Path: root}, {Kind: TargetSystem, Path: root},
		{Kind: TargetDirectory, Path: filepath.Join(root, "child")},
		{Kind: TargetDirectory, Path: root + "-sibling"},
	} {
		preset, source, found, err := EffectivePreset(cfg, target)
		if err != nil || found || preset.ID != "" || source != (Source{}) {
			t.Fatalf("unexpected fallback for %+v: %+v, %+v, %v, %v", target, preset, source, found, err)
		}
	}
	preset, source, found, err := EffectivePreset(cfg, ManagedTarget{Kind: TargetDirectory, Path: root})
	if err != nil || !found || preset.ID != "preset" || source.ID != "exact" {
		t.Fatalf("exact rule not selected: %+v, %+v, %v, %v", preset, source, found, err)
	}
}

func TestEffectivePresetRejectsInvalidConfigAndMissingBinding(t *testing.T) {
	root := targetTestDirectory(t)
	for _, cfg := range []Config{{Version: 99}, {Version: 3, Defaults: LayerConfig{PresetID: "missing"}}} {
		if _, _, _, err := EffectivePreset(cfg, ManagedTarget{Kind: TargetDirectory, Path: root}); err == nil {
			t.Fatal("invalid config accepted")
		}
	}
	if _, _, found, err := EffectivePreset(Config{Version: 3}, ManagedTarget{ID: "target_notes", Kind: TargetDirectory, Path: root, PresetID: "missing"}); !IsCode(err, ErrPresetNotFound) || found {
		t.Fatalf("missing binding = %v, %v", found, err)
	}
}
