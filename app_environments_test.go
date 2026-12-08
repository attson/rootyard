package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"rootyard/internal/projectenv"
	"rootyard/internal/store"
)

func TestEnvironmentAppDelegatesDocumentCRUD(t *testing.T) {
	app := newTestApp(t)
	doc, err := app.GetEnvironmentDocument()
	if err != nil {
		t.Fatal(err)
	}
	name := "Company"
	doc, err = app.SaveEnvironmentPreset(projectenv.SavePresetRequest{Revision: doc.Revision, Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Presets) != 1 || doc.Config.Presets[0].Name != "Company" {
		t.Fatalf("document = %+v", doc)
	}
	clone, err := app.CloneEnvironmentPreset(projectenv.ClonePresetRequest{Revision: doc.Revision, ID: doc.Config.Presets[0].ID, Name: "Clone"})
	if err != nil {
		t.Fatal(err)
	}
	if len(clone.Config.Presets) != 2 {
		t.Fatalf("clone = %+v", clone)
	}
}

func TestEnvironmentAppPersistsSkillDiscoveryPaths(t *testing.T) {
	app := newTestApp(t)
	view, err := app.GetEnvironmentSkillDiscoveryPaths()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(view.BuiltInPaths, []string{".agents/skills", ".claude/skills"}) || len(view.CustomPaths) != 0 {
		t.Fatalf("initial view = %+v", view)
	}

	doc, err := app.SaveEnvironmentSkillDiscoveryPaths(projectenv.SaveSkillDiscoveryPathsRequest{
		Revision: view.Revision,
		Paths:    []string{"tools\\agent-skills"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(doc.Config.SkillDiscoveryPaths, []string{"tools/agent-skills"}) || doc.Revision == view.Revision {
		t.Fatalf("saved document = %+v", doc)
	}
	view, err = app.GetEnvironmentSkillDiscoveryPaths()
	if err != nil || view.Revision != doc.Revision || !reflect.DeepEqual(view.CustomPaths, []string{"tools/agent-skills"}) {
		t.Fatalf("persisted view = %+v, %v", view, err)
	}
	if _, err := app.SaveEnvironmentSkillDiscoveryPaths(projectenv.SaveSkillDiscoveryPathsRequest{
		Revision: view.Revision + "-stale",
		Paths:    []string{"another/path"},
	}); !projectenv.IsCode(err, projectenv.ErrEnvironmentStale) {
		t.Fatalf("stale save error = %v", err)
	}
}

// Break: returning the pre-sync document makes the first user edit stale and hides registered projects.
func TestAppEnvironmentDocumentSyncsProjects(t *testing.T) {
	app := newTestApp(t)
	projectPath := filepath.Join(t.TempDir(), "registered")
	if err := os.Mkdir(projectPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := app.store.Add(store.Project{Name: "Registered project", Path: projectPath}); err != nil {
		t.Fatal(err)
	}

	doc, err := app.GetEnvironmentDocument()
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Targets) != 3 {
		t.Fatalf("synchronized targets = %+v", doc.Config.Targets)
	}
	target := doc.Config.Targets[2]
	if target.Kind != projectenv.TargetDirectory || target.Path != projectPath || target.Name != "Registered project" {
		t.Fatalf("project scope = %+v", target)
	}
	name := "First edit"
	updated, err := app.SaveEnvironmentPreset(projectenv.SavePresetRequest{Revision: doc.Revision, Name: &name})
	if err != nil || len(updated.Config.Presets) != 1 {
		t.Fatalf("post-sync edit = %+v, %v", updated, err)
	}
}

func TestEnvironmentPoolMutationsDelegateAndPropagateStaleErrors(t *testing.T) {
	app := newTestApp(t)
	doc, err := app.GetEnvironmentDocument()
	if err != nil {
		t.Fatal(err)
	}
	initialRevision := doc.Revision
	adapter := projectenv.AdapterGit
	field := "user.email"
	value := "dev@example.com"
	doc, err = app.SaveEnvironmentPoolItem(projectenv.SavePoolItemRequest{
		Revision: initialRevision,
		Adapter:  &adapter,
		Field:    &field,
		Value:    &value,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Resources.Settings) != 1 {
		t.Fatalf("pool = %+v", doc.Config.Resources)
	}
	itemID := doc.Config.Resources.Settings[0].ID
	staleRevision := doc.Revision
	name := "Company"
	doc, err = app.SaveEnvironmentPoolItem(projectenv.SavePoolItemRequest{
		Revision: doc.Revision,
		ID:       itemID,
		Name:     &name,
	})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Config.Resources.Settings[0].Name != name {
		t.Fatalf("item = %+v", doc.Config.Resources.Settings[0])
	}
	doc, err = app.IgnoreEnvironmentPoolItem(projectenv.IgnorePoolItemRequest{Revision: doc.Revision, ID: itemID})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Resources.Settings) != 0 || len(doc.Config.Resources.IgnoredSettings) != 1 {
		t.Fatalf("pool = %+v", doc.Config.Resources)
	}
	doc, err = app.RestoreIgnoredEnvironmentPoolItem(projectenv.RestoreIgnoredPoolItemRequest{
		Revision: doc.Revision,
		Adapter:  adapter,
		Field:    field,
		Value:    value,
		Source:   doc.Config.Resources.IgnoredSettings[0].Source,
	})
	if err != nil {
		t.Fatal(err)
	}
	itemID = doc.Config.Resources.Settings[0].ID
	doc, err = app.ReplaceEnvironmentPoolItem(projectenv.ReplacePoolItemRequest{
		Revision:     doc.Revision,
		ID:           itemID,
		Adapter:      adapter,
		Field:        field,
		Value:        "replacement@example.com",
		DeleteSource: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Resources.Settings) != 1 || doc.Config.Resources.Settings[0].Value != "replacement@example.com" {
		t.Fatalf("pool = %+v", doc.Config.Resources)
	}
	doc, err = app.DeleteEnvironmentPoolItem(projectenv.DeletePoolItemRequest{
		Revision: doc.Revision,
		ID:       doc.Config.Resources.Settings[0].ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Config.Resources.Settings) != 0 {
		t.Fatalf("pool = %+v", doc.Config.Resources)
	}
	_, err = app.SaveEnvironmentPoolItem(projectenv.SavePoolItemRequest{
		Revision: staleRevision,
		Adapter:  &adapter,
		Field:    &field,
		Value:    &value,
	})
	if !projectenv.IsCode(err, projectenv.ErrEnvironmentStale) {
		t.Fatalf("err = %v", err)
	}
}

func TestStartEnvironmentPoolScanPassesRequestAndCollectionFlag(t *testing.T) {
	app := newTestApp(t)
	app.ctx = context.Background()
	app.environmentScanID = func() (string, error) { return "scan_pool", nil }
	app.environmentEmit = func(string, any) {}
	requests := make(chan projectenv.ScanRequest, 1)
	app.environmentScan = func(_ context.Context, got projectenv.ScanRequest, _ func(projectenv.ScanProgress)) (projectenv.ScanResult, error) {
		requests <- got
		return projectenv.ScanResult{}, nil
	}
	if _, err := app.StartEnvironmentPoolScan(projectenv.PoolScanRequest{
		Roots: []string{"/workspace", "/one-time"}, Revision: "rev-1", Sources: []string{projectenv.PoolScanSourceProcessEnv},
	}); err != nil {
		t.Fatal(err)
	}
	got := <-requests
	if !got.CollectPool || got.Revision != "rev-1" || !reflect.DeepEqual(got.RepositoryRoots, []string{"/workspace", "/one-time"}) || !reflect.DeepEqual(got.Sources, []string{projectenv.PoolScanSourceProcessEnv}) || len(got.RuleIDs) != 0 {
		t.Fatalf("request = %+v", got)
	}
}

func TestEnvironmentAppScanIDsProgressCompletionAndCancellation(t *testing.T) {
	app := newTestApp(t)
	app.ctx = context.Background()
	ids := []string{"scan_one", "scan_two"}
	app.environmentScanID = func() (string, error) {
		id := ids[0]
		ids = ids[1:]
		return id, nil
	}
	started := make(chan projectenv.ScanRequest, 2)
	released := make(chan struct{})
	app.environmentScan = func(ctx context.Context, request projectenv.ScanRequest, emit func(projectenv.ScanProgress)) (projectenv.ScanResult, error) {
		started <- request
		emit(projectenv.ScanProgress{RuleID: "rule", Repositories: 1})
		select {
		case <-ctx.Done():
			return projectenv.ScanResult{Canceled: true}, ctx.Err()
		case <-released:
			return projectenv.ScanResult{Repositories: []projectenv.RepositoryCandidate{{Path: "/repo"}}}, nil
		}
	}
	type event struct {
		name    string
		payload any
	}
	var mu sync.Mutex
	var events []event
	complete := make(chan struct{}, 2)
	app.environmentEmit = func(name string, payload any) {
		mu.Lock()
		events = append(events, event{name: name, payload: payload})
		mu.Unlock()
		if name == "projectenv:scan-complete" {
			complete <- struct{}{}
		}
	}

	first, err := app.StartEnvironmentScan([]string{"rule"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := app.StartEnvironmentScan(nil)
	if err != nil {
		t.Fatal(err)
	}
	if first == second || first != "scan_one" || second != "scan_two" {
		t.Fatalf("scan IDs = %q %q", first, second)
	}
	<-started
	<-started
	if !app.CancelEnvironmentScan(first) {
		t.Fatal("expected first scan cancellation")
	}
	close(released)
	<-complete
	<-complete
	mu.Lock()
	defer mu.Unlock()
	progressCount := 0
	completeCount := 0
	for _, event := range events {
		switch event.name {
		case "projectenv:scan-progress":
			progressCount++
		case "projectenv:scan-complete":
			completeCount++
		}
	}
	if progressCount != 2 || completeCount != 2 {
		t.Fatalf("events = %+v", events)
	}
}

func TestEnvironmentAppShutdownCancelsAllScans(t *testing.T) {
	app := newTestApp(t)
	app.ctx = context.Background()
	canceled := make(chan struct{})
	app.environmentScan = func(ctx context.Context, _ projectenv.ScanRequest, _ func(projectenv.ScanProgress)) (projectenv.ScanResult, error) {
		<-ctx.Done()
		close(canceled)
		return projectenv.ScanResult{Canceled: true}, ctx.Err()
	}
	app.environmentEmit = func(string, any) {}
	if _, err := app.StartEnvironmentScan(nil); err != nil {
		t.Fatal(err)
	}
	app.cancelEnvironmentScans()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("scan was not canceled")
	}
}

func TestEnvironmentAppAutomaticDiscoveryUsesAutoOnly(t *testing.T) {
	app := newTestApp(t)
	app.ctx = context.Background()
	request := make(chan projectenv.ScanRequest, 1)
	app.environmentScan = func(_ context.Context, got projectenv.ScanRequest, _ func(projectenv.ScanProgress)) (projectenv.ScanResult, error) {
		request <- got
		return projectenv.ScanResult{}, nil
	}
	app.environmentEmit = func(string, any) {}
	app.startAutomaticEnvironmentScan()
	select {
	case got := <-request:
		if !got.AutoOnly || len(got.RuleIDs) != 0 {
			t.Fatalf("request = %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("automatic scan did not start")
	}
}

// Break: a missing/misrouted target binding loses revisioned durable CRUD.
func TestEnvironmentTargetCRUD(t *testing.T) {
	app := newTestApp(t)
	doc, err := app.GetEnvironmentDocument()
	if err != nil {
		t.Fatal(err)
	}
	initial := doc.Revision
	doc, err = app.AddEnvironmentTarget(projectenv.AddTargetRequest{Revision: doc.Revision, Path: t.TempDir(), Name: "Tools"})
	if err != nil {
		t.Fatal(err)
	}
	target := doc.Config.Targets[2]
	views, err := app.GetEnvironmentTargets()
	if err != nil || len(views) != 3 || views[2].Target.ID != target.ID || !views[2].Capabilities.Skills {
		t.Fatalf("targets = %+v, %v", views, err)
	}
	name := "Renamed"
	doc, err = app.UpdateEnvironmentTarget(projectenv.UpdateTargetRequest{Revision: doc.Revision, ID: target.ID, Name: &name})
	if err != nil || doc.Config.Targets[2].Name != name {
		t.Fatalf("update = %+v, %v", doc, err)
	}
	if _, err := app.DeleteEnvironmentTarget(projectenv.DeleteTargetRequest{Revision: initial, ID: target.ID}); !projectenv.IsCode(err, projectenv.ErrEnvironmentStale) {
		t.Fatalf("stale = %v", err)
	}
	doc, err = app.DeleteEnvironmentTarget(projectenv.DeleteTargetRequest{Revision: doc.Revision, ID: target.ID})
	if err != nil || len(doc.Config.Targets) != 2 {
		t.Fatalf("delete = %+v, %v", doc, err)
	}
}

// Break: bypassing candidate authority could register an unknown or changed root.
func TestEnvironmentTargetCandidateAcceptance(t *testing.T) {
	app := newTestApp(t)
	doc, err := app.GetEnvironmentDocument()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	source := filepath.Join(root, ".agents", "skills", "review")
	writeFile(t, filepath.Join(source, "SKILL.md"), "---\nname: review\n---\nReview carefully.\n")
	scan, err := app.envService.ScanResources(context.Background(), projectenv.ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}, nil)
	if err != nil || len(scan.Candidates) != 1 {
		t.Fatalf("scan = %+v, %v", scan, err)
	}
	doc, err = app.GetEnvironmentDocument()
	if err != nil {
		t.Fatal(err)
	}
	doc, err = app.AcceptEnvironmentTargetCandidate(projectenv.AcceptTargetCandidateRequest{Revision: doc.Revision, CandidateID: scan.Candidates[0].ID, SkillPaths: []string{scan.Candidates[0].Skills[0].Path}, Name: "Review"})
	if err != nil || len(doc.Config.Targets) != 3 || len(doc.Config.Resources.Skills) != 1 {
		t.Fatalf("accept = %+v, %v", doc, err)
	}
}

// Break: dropped target IDs or a transformed plan/result breaks preview/apply/history.
func TestEnvironmentTargetPlanningApplyHistoryRollback(t *testing.T) {
	app := newTestApp(t)
	doc, err := app.GetEnvironmentDocument()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if output, err := exec.Command("git", "init", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s, %v", output, err)
	}
	doc, err = app.AddEnvironmentTarget(projectenv.AddTargetRequest{Revision: doc.Revision, Path: root})
	if err != nil {
		t.Fatal(err)
	}
	id := doc.Config.Targets[2].ID
	plans, err := app.PlanEnvironmentTargets(projectenv.TargetPlanRequest{TargetIDs: []string{id}})
	if err != nil || len(plans) != 1 || plans[0].Target.ID != id {
		t.Fatalf("plans = %+v, %v", plans, err)
	}
	results := app.ApplyEnvironmentTargetPlans(plans)
	if len(results) != 1 || results[0].TargetID != id || results[0].Status != projectenv.TargetApplyUnchanged {
		t.Fatalf("apply = %+v", results)
	}
	history, err := app.GetEnvironmentTargetHistory(EnvironmentTargetHistoryRequest{TargetID: id})
	if err != nil || !reflect.DeepEqual(history, results) {
		t.Fatalf("history = %+v, %v", history, err)
	}
	rollback := app.RollbackEnvironmentTarget(projectenv.RollbackTargetRequest{TargetID: id, ApplyID: "missing"})
	if rollback.TargetID != id || rollback.Status != projectenv.TargetApplyBlocked {
		t.Fatalf("rollback = %+v", rollback)
	}
}

// Break: resource scans using a separate registry cannot be canceled by the UI.
func TestEnvironmentResourceScanReusesEventsAndCancellation(t *testing.T) {
	for _, cancelScan := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelScan), func(t *testing.T) {
			app := newTestApp(t)
			doc, err := app.GetEnvironmentDocument()
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			writeFile(t, filepath.Join(root, ".agents", "skills", "review", "SKILL.md"), "---\nname: review\n---\nReview.\n")
			app.environmentScanID = func() (string, error) { return "scan_resource", nil }
			complete := make(chan map[string]any, 1)
			progress := 0
			app.environmentEmit = func(name string, payload any) {
				p := payload.(map[string]any)
				if p["scanId"] != "scan_resource" {
					t.Errorf("envelope = %+v", p)
				}
				if name == "projectenv:scan-progress" {
					progress++
					if _, ok := p["progress"].(projectenv.ScanProgress); !ok {
						t.Errorf("progress = %+v", p)
					}
					if cancelScan {
						app.CancelEnvironmentScan("scan_resource")
					}
				}
				if name == "projectenv:scan-complete" {
					complete <- p
				}
			}
			id, err := app.StartEnvironmentResourceScan(projectenv.ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}})
			if err != nil || id != "scan_resource" {
				t.Fatalf("start = %q, %v", id, err)
			}
			select {
			case payload := <-complete:
				result, ok := payload["result"].(projectenv.ResourceScanResult)
				if !ok || result.Canceled != cancelScan || progress == 0 {
					t.Fatalf("result = %+v, progress = %d", payload, progress)
				}
				if !cancelScan && len(result.Candidates) != 1 {
					t.Fatalf("candidates = %+v", result)
				}
				if cancelScan && payload["error"] == nil {
					t.Fatal("missing cancellation error")
				}
				if app.CancelEnvironmentScan(id) {
					t.Fatal("completed scan retained in registry")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("resource scan did not complete")
			}
		})
	}
}

// Break: trusting a caller path or skipping artifact guards opens/reads unrelated files.
func TestEnvironmentSkillReadAndOpenUseAuthoritativeArtifacts(t *testing.T) {
	app := newTestApp(t)
	doc, err := app.GetEnvironmentDocument()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".agents", "skills", "review", "SKILL.md"), "---\nname: review\n---\nExact bytes.\n")
	scan, err := app.envService.ScanResources(context.Background(), projectenv.ResourceScanRequest{Revision: doc.Revision, Roots: []string{root}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = app.GetEnvironmentDocument()
	if err != nil {
		t.Fatal(err)
	}
	doc, err = app.AcceptEnvironmentTargetCandidate(projectenv.AcceptTargetCandidateRequest{Revision: doc.Revision, CandidateID: scan.Candidates[0].ID, SkillPaths: []string{scan.Candidates[0].Skills[0].Path}})
	if err != nil {
		t.Fatal(err)
	}
	id := doc.Config.Resources.Skills[0].ID
	text, err := app.ReadEnvironmentSkillFile(EnvironmentSkillFileRequest{SkillID: id, Path: "SKILL.md"})
	if err != nil || text != "---\nname: review\n---\nExact bytes.\n" {
		t.Fatalf("read = %q, %v", text, err)
	}
	for _, request := range []EnvironmentSkillFileRequest{{SkillID: "missing", Path: "SKILL.md"}, {SkillID: id, Path: "../config.json"}, {SkillID: id, Path: "unlisted.txt"}} {
		if _, err := app.ReadEnvironmentSkillFile(request); err == nil {
			t.Fatalf("unsafe read = %+v", request)
		}
	}
	opened := ""
	app.environmentOpen = func(path string) error { opened = path; return nil }
	if err := app.OpenEnvironmentSkillArtifact(EnvironmentSkillArtifactRequest{SkillID: "missing"}); err == nil || opened != "" {
		t.Fatalf("unknown open = %q, %v", opened, err)
	}
	if err := app.OpenEnvironmentSkillArtifact(EnvironmentSkillArtifactRequest{SkillID: id}); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(projectenv.PathsForConfig(app.configPath).Skills, id))
	if err != nil {
		t.Fatal(err)
	}
	if opened != want {
		t.Fatalf("opened = %q, want %q", opened, want)
	}
	opened = ""
	if err := os.RemoveAll(want); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, want); err != nil {
		t.Fatal(err)
	}
	if err := app.OpenEnvironmentSkillArtifact(EnvironmentSkillArtifactRequest{SkillID: id}); err == nil || opened != "" {
		t.Fatalf("linked open = %q, %v", opened, err)
	}
}

// Break: a picker that registers or swallows cancellation changes durable targets.
func TestEnvironmentTargetDirectoryPickerDoesNotRegister(t *testing.T) {
	app := newTestApp(t)
	before, err := app.GetEnvironmentDocument()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	app.ctx = context.WithValue(context.Background(), "picker", "context")
	app.environmentDirectoryDialog = func(ctx context.Context, options wailsruntime.OpenDialogOptions) (string, error) {
		if ctx != app.ctx || options.Title == "" {
			t.Errorf("dialog context/options = %v, %+v", ctx, options)
		}
		return root, nil
	}
	got, err := app.PickEnvironmentTargetDirectory("en")
	if err != nil || got != root {
		t.Fatalf("picker = %q, %v", got, err)
	}
	app.environmentDirectoryDialog = func(context.Context, wailsruntime.OpenDialogOptions) (string, error) {
		return "", errors.New("dialog unavailable")
	}
	if _, err := app.PickEnvironmentTargetDirectory("en"); err == nil {
		t.Fatal("dialog error lost")
	}
	after, err := app.GetEnvironmentDocument()
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("picker changed document = %+v, %v", after, err)
	}
}

func TestEnvironmentTargetDirectoryPickerLocalizedTitle(t *testing.T) {
	app := newTestApp(t)
	picker, ok := any(app.PickEnvironmentTargetDirectory).(func(string) (string, error))
	if !ok {
		t.Fatal("target picker does not accept the current effective locale")
	}
	for _, test := range []struct{ locale, title string }{{"en", "Select target directory"}, {"zh-CN", "选择目标目录"}, {"unknown", "Select target directory"}} {
		app.environmentDirectoryDialog = func(_ context.Context, options wailsruntime.OpenDialogOptions) (string, error) {
			if options.Title != test.title {
				t.Errorf("locale %s title = %q, want %q", test.locale, options.Title, test.title)
			}
			return "", nil
		}
		if _, err := picker(test.locale); err != nil {
			t.Fatal(err)
		}
	}
}

// Break: a temporary Store.Load does not install its native roots into the App.
func TestEnvironmentTargetFixtureUsesTemporaryBuiltInRoots(t *testing.T) {
	app := newTestApp(t)
	base := filepath.Dir(app.configPath)
	want := []string{filepath.Join(base, ".agents", "skills"), filepath.Join(base, "codex", "skills")}
	// Guard metadata before GetEnvironmentTargets inspects capabilities, so this
	// regression cannot stat any real native Skill directory when it fails.
	doc, err := app.GetEnvironmentDocument()
	if err != nil {
		t.Fatal(err)
	}
	for i, path := range want {
		if doc.Config.Targets[i].Path != path {
			t.Fatalf("App built-in %d path = %q, want temporary %q", i, doc.Config.Targets[i].Path, path)
		}
	}
	views, err := app.GetEnvironmentTargets()
	if err != nil {
		t.Fatal(err)
	}
	for i, path := range want {
		if views[i].Target.Path != path {
			t.Fatalf("App target view %d = %q, want %q", i, views[i].Target.Path, path)
		}
	}
}
