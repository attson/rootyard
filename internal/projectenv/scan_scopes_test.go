package projectenv

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestResourceScanRegistersClaudeSettingsOnlyDirectoriesSafely(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	local, shared := filepath.Join(root, "local-settings"), filepath.Join(root, "shared-settings")
	secret := "private-configuration-value"
	content := `{"env":{"PRIVATE_KEY":"` + secret + `"}}`
	artifactWrite(t, filepath.Join(local, ".claude"), "settings.local.json", content, 0600)
	artifactWrite(t, filepath.Join(shared, ".claude"), "settings.json", content, 0600)
	outside := targetTestDirectory(t)
	artifactWrite(t, outside, "settings.local.json", content, 0600)
	for _, name := range []string{"linked-file", "linked-parent"} {
		base := filepath.Join(root, name)
		if err := os.MkdirAll(base, 0755); err != nil {
			t.Fatal(err)
		}
		link, destination := outside, filepath.Join(base, ".claude")
		if name == "linked-file" {
			if err := os.Mkdir(destination, 0755); err != nil {
				t.Fatal(err)
			}
			link, destination = filepath.Join(outside, "settings.local.json"), filepath.Join(destination, "settings.local.json")
		}
		if err := os.Symlink(link, destination); err != nil {
			t.Fatal(err)
		}
	}
	home := os.Getenv("HOME")
	artifactWrite(t, filepath.Join(home, ".claude"), "settings.json", content, 0600)
	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root, home}, IncludeUser: true, MaxDepth: 1})
	after, _ := s.GetDocument(context.Background())
	if got := directoryScanPaths(after.Config); !reflect.DeepEqual(got, []string{local, shared}) {
		t.Fatalf("Claude settings directories = %v", got)
	}
	if len(after.Config.Resources.MCPServers) != 0 || len(after.Config.Resources.Settings) != 0 || len(result.MCPWarnings) < 2 {
		t.Fatalf("settings discovery imported values or missed unsafe paths: %+v", result)
	}
	raw, _ := json.Marshal(result)
	if strings.Contains(string(raw), secret) {
		t.Fatal("settings discovery exposed native values")
	}
	for _, path := range []string{filepath.Join(local, ".claude", "settings.local.json"), filepath.Join(shared, ".claude", "settings.json")} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != content {
			t.Fatalf("settings discovery changed %s: %v", path, err)
		}
	}
}

func TestClaudeSettingsOnlyScanRejectsStaleAndCanceledPublication(t *testing.T) {
	for _, mode := range []string{"stale", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			s, doc := targetTestService(t)
			root := targetTestDirectory(t)
			path := filepath.Join(root, ".claude", "settings.local.json")
			artifactWrite(t, filepath.Dir(path), filepath.Base(path), `{}`, 0600)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			observed := false
			_, err := s.ScanResources(ctx, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}, func(p ScanProgress) {
				if observed || p.Path != path {
					return
				}
				observed = true
				if mode == "canceled" {
					cancel()
				} else {
					_, saveErr := s.SaveDefaults(context.Background(), SaveDefaultsRequest{Revision: doc.Revision, Git: FieldMap{"user.name": {Mode: ModeSet, Value: "Concurrent"}}})
					if saveErr != nil {
						t.Fatal(saveErr)
					}
				}
			})
			if !observed || err == nil {
				t.Fatalf("settings observation=%v err=%v", observed, err)
			}
			if mode == "stale" && !IsCode(err, ErrEnvironmentStale) || mode == "canceled" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			after, _ := s.GetDocument(context.Background())
			if len(directoryScanPaths(after.Config)) != 0 {
				t.Fatal("unsuccessful settings scan registered a directory")
			}
		})
	}
}

func directoryScanPaths(cfg Config) []string {
	paths := []string{}
	for _, target := range cfg.Targets {
		if target.Kind == TargetDirectory {
			paths = append(paths, target.Path)
		}
	}
	sort.Strings(paths)
	return paths
}

func TestPoolScanRegistersDiscoveredRepositoriesWithoutSettings(t *testing.T) {
	s, repo, revision := newPoolScanService(t, nil)
	result, err := s.Scan(context.Background(), ScanRequest{Revision: revision, CollectPool: true, RepositoryRoots: []string{repo, repo}}, nil)
	if err != nil || len(result.Repositories) != 1 {
		t.Fatalf("scan: %+v %v", result, err)
	}
	after, err := s.GetDocument(context.Background())
	if err != nil || !reflect.DeepEqual(directoryScanPaths(after.Config), []string{repo}) {
		t.Fatalf("discovered repository missing from status: %+v %v", after, err)
	}
	if after.Config.Targets[2].Name != filepath.Base(repo) {
		t.Fatalf("missing repository display name: %+v", after.Config.Targets[2])
	}
	name := "Chosen preset"
	after, err = s.SavePreset(context.Background(), SavePresetRequest{Revision: after.Revision, Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	name, presetID := "Chosen directory name", after.Config.Presets[0].ID
	after, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: after.Revision, ID: after.Config.Targets[2].ID, Name: &name, PresetID: &presetID})
	if err != nil {
		t.Fatal(err)
	}
	after, _ = s.GetDocument(context.Background())
	_, err = s.Scan(context.Background(), ScanRequest{Revision: after.Revision, CollectPool: true, RepositoryRoots: []string{repo}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	repeated, _ := s.GetDocument(context.Background())
	if !reflect.DeepEqual(after, repeated) {
		t.Fatal("repeated scan duplicated or modified a scope")
	}
}

func TestNativeResourceScanRegistersOnlyRepositoriesAndNativeDirectories(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	repo := filepath.Join(root, "repository")
	makeRepositoryMarker(t, repo, false)
	mcp := filepath.Join(root, "mcp-only")
	artifactWrite(t, mcp, ".mcp.json", `{"mcpServers":{"local":{"command":"never-run"}}}`, 0600)
	codex := filepath.Join(root, "codex-only")
	artifactWrite(t, filepath.Join(codex, ".codex"), "config.toml", "model = 'local'\n", 0600)
	skills := filepath.Join(root, "skills-only")
	scanSkill(t, filepath.Join(skills, ".agents", "skills"), "review", "review")
	empty := filepath.Join(root, "empty")
	if err := os.Mkdir(empty, 0755); err != nil {
		t.Fatal(err)
	}
	// Built-in native sources remain global even if their parent is explicitly traversed.
	home := os.Getenv("HOME")
	artifactWrite(t, filepath.Join(home, ".codex"), "config.toml", "model = 'global'\n", 0600)
	scanSkill(t, s.store.targetPaths.UserSkills, "global", "global")
	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root, root, home}, IncludeUser: true, MaxDepth: 1})
	after, _ := s.GetDocument(context.Background())
	want := []string{codex, mcp, repo, skills}
	sort.Strings(want)
	if got := directoryScanPaths(after.Config); !reflect.DeepEqual(got, want) {
		t.Fatalf("repository status paths = %v, want %v", got, want)
	}
	if len(result.Candidates) != 1 || result.Candidates[0].Path != skills {
		t.Fatalf("unknown Skills must remain pending: %+v", result.Candidates)
	}
}

func TestResourceScanScopeRegistrationRejectsStaleOrCanceledPublication(t *testing.T) {
	for _, mode := range []string{"stale", "canceled", "write-failure"} {
		t.Run(mode, func(t *testing.T) {
			s, doc := targetTestService(t)
			root := targetTestDirectory(t)
			skill := scanSkill(t, filepath.Join(root, ".agents", "skills"), "review", "review")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			changed := false
			_, err := s.ScanResources(ctx, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}, func(p ScanProgress) {
				if changed || p.Path != skill {
					return
				}
				changed = true
				switch mode {
				case "stale":
					var saveErr error
					doc, saveErr = s.SaveDefaults(context.Background(), SaveDefaultsRequest{Revision: doc.Revision, Git: FieldMap{"user.name": {Mode: ModeSet, Value: "Concurrent"}}})
					if saveErr != nil {
						t.Fatal(saveErr)
					}
					doc, saveErr = s.GetDocument(context.Background())
					if saveErr != nil {
						t.Fatal(saveErr)
					}
				case "canceled":
					cancel()
				case "write-failure":
					s.store.writeFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
				}
			})
			if err == nil {
				t.Fatal("failed scan unexpectedly succeeded")
			}
			after, _ := s.GetDocument(context.Background())
			if !reflect.DeepEqual(doc, after) {
				t.Fatalf("failed scan registered directory: %+v", after)
			}
			noScanArtifacts(t, s)
		})
	}
}

func TestPendingSkillAcceptanceReusesRegisteredScopeAndPreservesBinding(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	skill := scanSkill(t, filepath.Join(root, ".agents", "skills"), "review", "review")
	candidate := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}).Candidates[0]
	doc, _ = s.GetDocument(context.Background())
	name := "Saved preset"
	doc, err := s.SavePreset(context.Background(), SavePresetRequest{Revision: doc.Revision, Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	name, presetID := "Saved directory name", doc.Config.Presets[0].ID
	doc, err = s.UpdateTarget(context.Background(), UpdateTargetRequest{Revision: doc.Revision, ID: doc.Config.Targets[2].ID, Name: &name, PresetID: &presetID})
	if err != nil {
		t.Fatal(err)
	}
	want := doc.Config.Targets[2]
	want.PendingSkillImport = false
	doc, err = s.AcceptTargetCandidate(context.Background(), AcceptTargetCandidateRequest{Revision: doc.Revision, CandidateID: candidate.ID, Name: "Replacement name", SkillPaths: []string{skill}})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Targets) != 3 || !reflect.DeepEqual(doc.Config.Targets[2], want) || len(doc.Config.Resources.Skills) != 1 {
		t.Fatalf("acceptance changed directory metadata or lost selected Skill: %+v", doc)
	}
}

func TestScanRegisteredSkillsRemainPendingAcrossScansAndRestart(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	location := filepath.Join(root, ".agents", "skills")
	skill := scanSkill(t, location, "review", "review")
	first := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}})
	if len(first.Candidates) != 1 {
		t.Fatalf("initial pending Skills: %+v", first)
	}
	for _, restart := range []bool{false, true} {
		if restart {
			// Preserve only durable configuration; session-local candidate cache is empty.
			restarted := NewService(s.store.paths.Config)
			restarted.store = NewStore(s.store.paths.Config, s.store.targetPaths)
			restarted.skillPackageCatalog = s.skillPackageCatalog
			s = restarted
		}
		doc, _ = s.GetDocument(context.Background())
		result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}, TargetIDs: []string{doc.Config.Targets[2].ID}})
		after, _ := s.GetDocument(context.Background())
		if len(result.Candidates) != 1 || len(result.Imported) != 0 || len(after.Config.Resources.Skills) != 0 {
			t.Fatalf("unaccepted Skills imported (restart=%v): %+v", restart, result)
		}
		noScanArtifacts(t, s)
		if restart {
			doc, err := s.AcceptTargetCandidate(context.Background(), AcceptTargetCandidateRequest{Revision: after.Revision, CandidateID: result.Candidates[0].ID, SkillPaths: []string{skill}})
			if err != nil {
				t.Fatal(err)
			}
			scanSkill(t, location, "future", "future")
			acceptedScan := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, TargetIDs: []string{doc.Config.Targets[2].ID}})
			if len(acceptedScan.Candidates) != 0 || len(acceptedScan.Imported) != 1 || acceptedScan.Imported[0].Name != "future" {
				t.Fatalf("accepted directory did not restore known-location behavior: %+v", acceptedScan)
			}
		}
	}
}

func TestSettingsScanDoesNotAuthorizeLaterNativeSkillImports(t *testing.T) {
	s, doc := targetTestService(t)
	root := targetTestDirectory(t)
	makeRepositoryMarker(t, root, false)
	scanSkill(t, filepath.Join(root, ".agents", "skills"), "review", "review")
	_, err := s.Scan(context.Background(), ScanRequest{Revision: doc.Revision, CollectPool: true, RepositoryRoots: []string{root}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ = s.GetDocument(context.Background())
	result := scanResources(t, s, ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}, TargetIDs: []string{doc.Config.Targets[2].ID}})
	after, _ := s.GetDocument(context.Background())
	if len(result.Candidates) != 1 || len(result.Imported) != 0 || len(after.Config.Resources.Skills) != 0 {
		t.Fatalf("Settings discovery authorized unaccepted Skill imports: %+v", result)
	}
	noScanArtifacts(t, s)
}
