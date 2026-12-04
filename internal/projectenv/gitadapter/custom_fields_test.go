package gitadapter

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rootyard/internal/projectenv"
)

func isolateCustomGitHome(t *testing.T) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func TestCustomNativeGitFieldsPreviewAndBuild(t *testing.T) {
	isolateCustomGitHome(t)
	a := New()
	target := projectenv.Target{Adapter: "git", ConfigPath: filepath.Join(t.TempDir(), "config")}
	original := []byte("# preserve\n[core]\n editor = old\n autocrlf = true\n[include]\n path = /unread/native.inc\n")
	snapshot, err := a.InspectNativeSettings(context.Background(), target, original, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot.Values["core.editor"]; len(got) != 1 || got[0].Value != "old" {
		t.Fatal("custom native value missing")
	}
	resolved := projectenv.ResolvedEnvironment{Git: map[string]projectenv.ResolvedField{
		"core.editor": {Intent: projectenv.FieldIntent{Mode: projectenv.ModeSet, Value: "literal $(do-not-run) `do-not-run`"}, Source: projectenv.Source{Kind: projectenv.SourcePreset, ID: "custom"}},
	}}
	plan := a.Plan(resolved, snapshot)
	if plan.Desired["core.editor"].Mode != projectenv.ModeSet {
		t.Fatal("custom desired field missing")
	}
	output, err := a.BuildNativeSettings(context.Background(), plan, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	after, err := a.InspectNativeSettings(context.Background(), target, output, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := after.Values["core.editor"]; len(got) != 1 || got[0].Value != resolved.Git["core.editor"].Intent.Value {
		t.Fatal("custom native value was not applied literally")
	}
	if !strings.Contains(string(output), "autocrlf = true") || !strings.Contains(string(output), "path = /unread/native.inc") {
		t.Fatal("unmanaged configuration changed")
	}
	clear := a.Plan(projectenv.ResolvedEnvironment{Git: map[string]projectenv.ResolvedField{"core.editor": {Intent: projectenv.FieldIntent{Mode: projectenv.ModeClear}}}}, after)
	output, err = a.BuildNativeSettings(context.Background(), clear, after)
	if err != nil {
		t.Fatal(err)
	}
	after, err = a.InspectNativeSettings(context.Background(), target, output, true)
	if err != nil || len(after.Values["core.editor"]) != 0 {
		t.Fatal("custom native field was not cleared")
	}
}

func TestCustomRepositoryGitPlanApplyPreservesUnknownFields(t *testing.T) {
	isolateCustomGitHome(t)
	repo := newGitRepository(t)
	runGit(t, repo, "config", "--local", "core.editor", "old")
	runGit(t, repo, "config", "--local", "rootyard.unmanaged", "keep")
	a := New()
	target := identifyTarget(t, a, repo)
	snapshot, err := a.Inspect(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Values["core.editor"]) != 1 {
		t.Fatal("custom repository value missing")
	}
	plan := a.Plan(projectenv.ResolvedEnvironment{RepoPath: repo, Git: map[string]projectenv.ResolvedField{"core.editor": {Intent: projectenv.FieldIntent{Mode: projectenv.ModeSet, Value: "new"}}}}, snapshot)
	if plan.Desired["core.editor"].Mode != projectenv.ModeSet {
		t.Fatal("custom repository plan missing")
	}
	result := a.Apply(context.Background(), plan)
	if result.Status != projectenv.ApplySuccess {
		t.Fatalf("apply status=%s issues=%+v", result.Status, result.Issues)
	}
	if strings.TrimSpace(runGit(t, repo, "config", "--local", "--get", "core.editor")) != "new" {
		t.Fatal("custom repository value unchanged")
	}
	if strings.TrimSpace(runGit(t, repo, "config", "--local", "--get", "rootyard.unmanaged")) != "keep" {
		t.Fatal("unmanaged value changed")
	}
}

func TestCustomIncludedGitFieldBlocksOnlyWhenManaged(t *testing.T) {
	isolateCustomGitHome(t)
	repo := newGitRepository(t)
	a := New()
	target := identifyTarget(t, a, repo)
	include := filepath.Join(filepath.Dir(target.ConfigPath), "custom.inc")
	if err := os.WriteFile(include, []byte("[core]\n editor = included\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "config", "--local", "include.path", "custom.inc")
	snapshot, err := a.Inspect(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := a.InspectPoolRepository(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(pool.Values["core.editor"]) != 0 {
		t.Fatal("legacy pool inspector collected custom included value")
	}
	current, err := a.InspectCurrent(context.Background(), target)
	if err != nil || len(current.Values["core.editor"]) != 1 {
		t.Fatal("current view omitted custom included value")
	}
	unmanaged := a.Plan(projectenv.ResolvedEnvironment{}, snapshot)
	if len(unmanaged.Blockers) != 0 {
		t.Fatal("unselected custom field blocks unrelated plan")
	}
	managed := a.Plan(projectenv.ResolvedEnvironment{Git: map[string]projectenv.ResolvedField{"core.editor": {Intent: projectenv.FieldIntent{Mode: projectenv.ModeSet, Value: "new"}}}}, snapshot)
	if len(managed.Blockers) == 0 {
		t.Fatal("managed included custom field should block repository edit")
	}
}

func TestSelectedCustomGitScanPresetExactPlanApply(t *testing.T) {
	isolateCustomGitHome(t)
	ctx := context.Background()
	home := os.Getenv("HOME")
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	global := os.Getenv("GIT_CONFIG_GLOBAL")
	original := []byte("[rootyard]\n custom = selected\n keep = untouched\n[include]\n path = /unread/rootyard-custom.inc\n")
	if err := os.WriteFile(global, original, 0600); err != nil {
		t.Fatal(err)
	}
	repo := newGitRepository(t)
	runGit(t, repo, "config", "--local", "rootyard.custom", "before")
	runGit(t, repo, "config", "--local", "rootyard.keep", "untouched")
	service := projectenv.NewService(filepath.Join(home, "data", "environments.json"), New())
	doc, err := service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	fields := projectenv.EffectiveSettingFields(doc.Config)
	fields = append(fields, projectenv.SettingField{Adapter: projectenv.AdapterGit, Key: "rootyard.custom", Type: "string", Custom: true, Enabled: true})
	doc, err = service.SaveSettingFields(ctx, projectenv.SaveSettingFieldsRequest{Revision: doc.Revision, Fields: fields})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Scan(ctx, projectenv.ScanRequest{Revision: doc.Revision, CollectPool: true, RepositoryRoots: []string{repo}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = service.GetDocument(ctx)
	if err != nil {
		t.Fatal(err)
	}
	poolID := ""
	for _, item := range doc.Config.Resources.Settings {
		if item.Adapter == projectenv.AdapterGit && item.Field == "rootyard.custom" && item.Value == "selected" {
			poolID = item.ID
		}
	}
	if poolID == "" {
		t.Fatal("selected custom Git main-file value was not scanned")
	}
	if b, err := os.ReadFile(global); err != nil || string(b) != string(original) {
		t.Fatal("scan changed native Git configuration")
	}
	name := "Custom Git"
	doc, err = service.SavePreset(ctx, projectenv.SavePresetRequest{Revision: doc.Revision, Name: &name, Git: projectenv.FieldMap{"rootyard.custom": {Mode: projectenv.ModeSet, PoolItemID: poolID}}})
	if err != nil {
		t.Fatal(err)
	}
	presetID := doc.Config.Presets[0].ID
	repoID := ""
	for _, target := range doc.Config.Targets {
		if target.Kind == projectenv.TargetDirectory {
			repoID = target.ID
		}
	}
	if repoID == "" {
		t.Fatal("repository target missing")
	}
	for _, id := range []string{projectenv.UserTargetID, repoID} {
		doc, err = service.UpdateTarget(ctx, projectenv.UpdateTargetRequest{Revision: doc.Revision, ID: id, PresetID: &presetID})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(global, []byte(strings.Replace(string(original), "custom = selected", "custom = before", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	plans, err := service.PlanTargets(ctx, projectenv.TargetPlanRequest{TargetIDs: []string{projectenv.UserTargetID, repoID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 {
		t.Fatal("native scopes did not produce plans")
	}
	for _, plan := range plans {
		if len(plan.Blockers) != 0 || len(plan.SettingPlans) != 1 {
			t.Fatalf("unexpected scope plan blockers/count: %d/%d", len(plan.Blockers), len(plan.SettingPlans))
		}
		setting := plan.SettingPlans[0]
		if setting.Desired["rootyard.custom"].Value != "selected" {
			t.Fatal("custom Preset reference did not resolve")
		}
		found := false
		for _, change := range setting.Changes {
			if change.Key == "rootyard.custom" {
				found = true
				if change.Operation != projectenv.OperationReplace || change.Source.ID != presetID {
					t.Fatal("custom plan lost operation/provenance")
				}
			}
		}
		if !found {
			t.Fatal("custom change missing from exact preview")
		}
	}
	encoded, err := json.Marshal(plans)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &plans); err != nil {
		t.Fatal(err)
	}
	for _, result := range service.ApplyTargetPlans(ctx, plans) {
		if result.Status != projectenv.TargetApplySuccess {
			t.Fatalf("custom scope apply status=%s issues=%+v", result.Status, result.Issues)
		}
	}
	if got := strings.TrimSpace(runGit(t, repo, "config", "--local", "--get", "rootyard.custom")); got != "selected" {
		t.Fatal("repository custom value was not applied")
	}
	data, err := os.ReadFile(global)
	if err != nil || !strings.Contains(string(data), "custom = selected") || !strings.Contains(string(data), "keep = untouched") || !strings.Contains(string(data), "path = /unread/rootyard-custom.inc") {
		t.Fatal("user custom publication lost preserved fields")
	}
}

func TestSelectedCustomNativeGitFieldsDoNotExpandIncludes(t *testing.T) {
	isolateCustomGitHome(t)
	a := New()
	dir := t.TempDir()
	included := filepath.Join(dir, "included")
	if err := os.WriteFile(included, []byte("[rootyard]\n custom = included\n"), 0600); err != nil {
		t.Fatal(err)
	}
	target := projectenv.Target{Adapter: "git", ConfigPath: filepath.Join(dir, "config")}
	data := []byte("[rootyard]\n custom =\n ignored = hidden\n[include]\n path = " + included + "\n")
	snapshot, err := a.InspectNativeSettingsFields(context.Background(), target, data, true, []string{"rootyard.custom"})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Values) != 1 || len(snapshot.Values["rootyard.custom"]) != 1 || snapshot.Values["rootyard.custom"][0].Value != "" {
		t.Fatal("selected inspector expanded includes or lost empty value")
	}
	plan := a.Plan(projectenv.ResolvedEnvironment{Git: map[string]projectenv.ResolvedField{"rootyard.custom": {Intent: projectenv.FieldIntent{Mode: projectenv.ModeSet, Value: ""}}}}, snapshot)
	_, err = a.BuildNativeSettings(context.Background(), plan, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.InspectNativeSettingsFields(context.Background(), target, data, true, []string{"--invalid"}); err == nil {
		t.Fatal("invalid native key accepted")
	}
}
