package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"rootyard/internal/projectenv"
	"rootyard/internal/runner"
	"rootyard/internal/store"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	base := filepath.Dir(cfgPath)
	roots := projectenv.TargetPaths{UserSkills: filepath.Join(base, ".agents", "skills"), SystemSkills: filepath.Join(base, "codex", "skills")}
	environments := projectenv.NewStore(cfgPath, roots)
	doc, err := environments.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Load of an absent config is read-only. Persist the injected built-ins so
	// the actual App service loads these roots before inspecting native files.
	if _, err := environments.Update(context.Background(), doc.Revision, func(*projectenv.Config) error { return nil }); err != nil {
		t.Fatal(err)
	}
	return NewAppWithConfig(cfgPath)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(old); err != nil {
			t.Fatal(err)
		}
	})
}

// TestListMissingProjectIDs 验证只有 Path 不存在的项目 ID 会被返回,存在的项目
// 不会被误报。前端据此显示 missing 标记 + 快捷移除,不做静默清理是刻意选择:
// worktree 临时删除、外置盘未挂载等场景常见,静默删会丢用户配置的 commands
// 与分组归属。
func TestListMissingProjectIDs(t *testing.T) {
	app := newTestApp(t)
	dir := t.TempDir()
	realPath := filepath.Join(dir, "real")
	if err := os.MkdirAll(realPath, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(realPath, "package.json"), `{}`)
	real, err := app.AddProject(realPath)
	if err != nil {
		t.Fatal(err)
	}
	// 直接注入一个 Path 不存在的项目,绕过 AddProject 的 os.Stat 校验。
	ghost := store.Project{
		ID:   store.IDForPath("/nonexistent/ghost"),
		Name: "ghost",
		Path: "/nonexistent/ghost",
	}
	if err := app.store.Add(ghost); err != nil {
		t.Fatal(err)
	}

	got, err := app.ListMissingProjectIDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != ghost.ID {
		t.Fatalf("missing ids = %v, want exactly [%s]", got, ghost.ID)
	}
	// real 项目路径存在,绝不能出现在返回里。
	for _, id := range got {
		if id == real.ID {
			t.Fatalf("real project %s wrongly reported missing", real.ID)
		}
	}
}

func TestNewAppUsesDevConfigInWorkingDirectory(t *testing.T) {
	oldVersion := Version
	Version = "dev"
	t.Cleanup(func() { Version = oldVersion })

	dir := t.TempDir()
	chdir(t, dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))

	app := NewApp()
	if err := app.SetWorkspaces([]string{"/tmp/workspace"}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, ".dev")); err != nil {
		t.Fatalf("expected dev config at .dev: %v", err)
	}
}

func TestAppSettingsDefaultsAndSave(t *testing.T) {
	app := newTestApp(t)
	defaults, err := app.GetAppSettings()
	if err != nil {
		t.Fatal(err)
	}
	if defaults.Language != "system" || defaults.LogFontFamily != "monospace" || defaults.LogFontSize != 11 || defaults.LogLetterSpacing != 0 {
		t.Fatalf("unexpected defaults: %+v", defaults)
	}

	shell := filepath.Join(t.TempDir(), "custom-shell")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	saved, err := app.SaveAppSettings(AppSettings{
		Language: "en", Shell: shell, LogFontFamily: "JetBrains Mono", LogFontSize: 13, LogLetterSpacing: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Language != "en" || saved.Shell != shell || saved.LogFontFamily != "JetBrains Mono" || saved.LogFontSize != 13 || saved.LogLetterSpacing != 1 {
		t.Fatalf("saved settings = %+v", saved)
	}
	reloaded, err := app.GetAppSettings()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Language != "en" || reloaded.Shell != shell || reloaded.LogFontFamily != "JetBrains Mono" {
		t.Fatalf("reloaded settings = %+v", reloaded)
	}
}

func TestAppSettingsLanguageDefaultsAndNormalizes(t *testing.T) {
	app := newTestApp(t)
	defaults, err := app.GetAppSettings()
	if err != nil {
		t.Fatal(err)
	}
	if defaults.Language != "system" {
		t.Fatalf("default language = %q, want system", defaults.Language)
	}

	for _, tc := range []struct{ input, want string }{
		{"system", "system"}, {"zh-CN", "zh-CN"}, {"en", "en"},
		{"", "system"}, {"fr", "system"}, {" EN ", "system"},
	} {
		saved, err := app.SaveAppSettings(AppSettings{
			Language: tc.input, LogFontFamily: "monospace", LogFontSize: 11,
		})
		if err != nil {
			t.Fatalf("SaveAppSettings(%q): %v", tc.input, err)
		}
		if saved.Language != tc.want {
			t.Fatalf("SaveAppSettings(%q).Language = %q, want %q", tc.input, saved.Language, tc.want)
		}
	}
}

func TestSaveAppSettingsRejectsInvalidShell(t *testing.T) {
	app := newTestApp(t)
	_, err := app.SaveAppSettings(AppSettings{
		Shell: "relative/zsh", LogFontFamily: "monospace", LogFontSize: 11,
	})
	if err == nil {
		t.Fatal("expected invalid shell path to be rejected")
	}
}

func TestDefaultConfigPathHonorsRootyardEnvOverride(t *testing.T) {
	want := filepath.Join(t.TempDir(), "custom.json")
	t.Setenv("ROOTYARD_CONFIG", want)

	if got := defaultConfigPath(); got != want {
		t.Fatalf("defaultConfigPath = %q, want %q", got, want)
	}
}

func TestDefaultConfigPathIgnoresLegacyEnvOverride(t *testing.T) {
	oldVersion := Version
	Version = "v1.2.3"
	t.Cleanup(func() { Version = oldVersion })

	home := t.TempDir()
	t.Setenv("HOME", home)
	legacyConfigEnv := "AT" + "STARTER_CONFIG"
	t.Setenv(legacyConfigEnv, filepath.Join(t.TempDir(), "legacy.json"))

	configHome, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(configHome, "rootyard", "config.json")
	if got := defaultConfigPath(); got != want {
		t.Fatalf("defaultConfigPath = %q, want %q", got, want)
	}
}

func TestGetStatusesReturnsOneSnapshotForAllRunIDs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell command is unix-specific")
	}
	app := newTestApp(t)
	app.runner.SetEmitter(func(runner.LogLine) {})
	if err := app.runner.Start(runner.Spec{
		ID: "running", Command: "sh", Args: []string{"-c", "sleep 5"}, Dir: t.TempDir(),
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.runner.StopAll)

	deadline := time.Now().Add(2 * time.Second)
	for app.runner.Status("running").State != runner.StatusRunning && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	got := app.GetStatuses([]string{"running", "unknown"})
	if got["running"].State != runner.StatusRunning {
		t.Fatalf("running state = %q, want %q", got["running"].State, runner.StatusRunning)
	}
	if got["unknown"].State != runner.StatusStopped {
		t.Fatalf("unknown state = %q, want %q", got["unknown"].State, runner.StatusStopped)
	}
}

func TestNewAppUsesUserConfigOutsideDev(t *testing.T) {
	oldVersion := Version
	Version = "v1.2.3"
	t.Cleanup(func() { Version = oldVersion })

	dir := t.TempDir()
	home := t.TempDir()
	configHome := filepath.Join(home, "config")
	chdir(t, dir)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	userConfigDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}

	app := NewApp()
	if err := app.SetWorkspaces([]string{"/tmp/workspace"}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, ".dev")); !os.IsNotExist(err) {
		t.Fatalf("expected no .dev config outside dev, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(userConfigDir, "rootyard", "config.json")); err != nil {
		t.Fatalf("expected user config outside dev: %v", err)
	}
}

func TestAppAddProjectDetectsCommand(t *testing.T) {
	app := newTestApp(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "package.json"), `{"scripts":{"dev":"vite"}}`)
	writeFile(t, filepath.Join(dir, "pnpm-lock.yaml"), "")

	p, err := app.AddProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Command != "pnpm" {
		t.Errorf("Command = %q, want pnpm", p.Command)
	}
	if p.DetectedType != "node-pnpm" {
		t.Errorf("DetectedType = %q", p.DetectedType)
	}

	list, _ := app.ListProjects()
	if len(list) != 1 {
		t.Errorf("expected 1 persisted project, got %d", len(list))
	}
}

func TestAppUpdateProjectCommandFromLine(t *testing.T) {
	app := newTestApp(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module x\n")
	writeFile(t, filepath.Join(dir, "main.go"), "package main\nfunc main(){}\n")
	p, _ := app.AddProject(dir)

	updated, err := app.UpdateProjectCommand(p.ID, "/home/attson/sdk/go1.23.12/bin/go run main.go serve")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Command != "/home/attson/sdk/go1.23.12/bin/go" {
		t.Errorf("Command = %q", updated.Command)
	}
	wantArgs := []string{"run", "main.go", "serve"}
	if len(updated.Args) != len(wantArgs) {
		t.Fatalf("Args = %v", updated.Args)
	}
	if updated.AutoDetected != false {
		t.Errorf("AutoDetected should be false after manual edit")
	}
}

func TestAppAddProjectNormalizesPath(t *testing.T) {
	app := newTestApp(t)
	dir := t.TempDir() // 绝对路径
	writeFile(t, filepath.Join(dir, "go.mod"), "module x\n")
	writeFile(t, filepath.Join(dir, "main.go"), "package main\nfunc main(){}\n")

	// 第一次:干净绝对路径
	p1, err := app.AddProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	// 第二次:同一目录的非规范写法(末尾加 /. )
	p2, err := app.AddProject(dir + string(filepath.Separator) + ".")
	if err != nil {
		t.Fatal(err)
	}

	// 两次应生成相同 ID(去重)
	if p1.ID != p2.ID {
		t.Errorf("same dir should yield same ID: %q vs %q", p1.ID, p2.ID)
	}
	// 存储里应只有 1 条
	list, _ := app.ListProjects()
	if len(list) != 1 {
		t.Fatalf("expected 1 project after adding same dir twice, got %d", len(list))
	}
	// 存储的 Path 应是干净的绝对路径(等于 filepath.Clean(dir))
	if list[0].Path != filepath.Clean(dir) {
		t.Errorf("stored Path = %q, want cleaned abs %q", list[0].Path, filepath.Clean(dir))
	}
}

func TestAppResetProjectsClearsProjectsAndGroupsButKeepsWorkspaces(t *testing.T) {
	app := newTestApp(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module x\n")
	writeFile(t, filepath.Join(dir, "main.go"), "package main\nfunc main(){}\n")

	p, err := app.AddProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.SetWorkspaces([]string{"/workspace"}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveGroup(store.LaunchGroup{Name: "stack", Items: []store.GroupItem{{ProjectID: p.ID, CommandID: store.DefaultCommandID}}}); err != nil {
		t.Fatal(err)
	}

	if err := app.ResetProjects(); err != nil {
		t.Fatal(err)
	}

	projects, err := app.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 0 {
		t.Fatalf("expected projects cleared, got %+v", projects)
	}
	groups, err := app.ListGroups()
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 0 {
		t.Fatalf("expected groups cleared, got %+v", groups)
	}
	workspaces, err := app.GetWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspaces) != 1 || workspaces[0] != "/workspace" {
		t.Fatalf("expected workspaces preserved, got %+v", workspaces)
	}
}

func TestEnvironmentPoolScanRootsMergePersistAndDeleteCustomRecords(t *testing.T) {
	app := newTestApp(t)
	workspace := t.TempDir()
	custom := t.TempDir()
	missing := filepath.Join(t.TempDir(), "missing")
	if err := app.SetWorkspaces([]string{workspace}); err != nil {
		t.Fatal(err)
	}

	roots, err := app.GetEnvironmentPoolScanRoots()
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != 1 || roots[0].Path != workspace || !roots[0].Selected || !roots[0].Workspace || !roots[0].Available {
		t.Fatalf("initial roots = %+v", roots)
	}

	err = app.SaveEnvironmentPoolScanRoots([]EnvironmentPoolScanRoot{
		{Path: workspace, Selected: false},
		{Path: custom, Selected: true},
		{Path: missing, Selected: false},
		{Path: "  ", Selected: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	roots, err = app.GetEnvironmentPoolScanRoots()
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]EnvironmentPoolScanRoot{}
	for _, root := range roots {
		byPath[root.Path] = root
	}
	if len(byPath) != 3 || byPath[workspace].Selected || !byPath[workspace].Workspace || !byPath[workspace].Available {
		t.Fatalf("workspace root = %+v", byPath[workspace])
	}
	if !byPath[custom].Selected || byPath[custom].Workspace || !byPath[custom].Available {
		t.Fatalf("custom root = %+v", byPath[custom])
	}
	if byPath[missing].Selected || byPath[missing].Workspace || byPath[missing].Available {
		t.Fatalf("missing root = %+v", byPath[missing])
	}

	if err := app.DeleteEnvironmentPoolScanRoot(custom); err != nil {
		t.Fatal(err)
	}
	if err := app.DeleteEnvironmentPoolScanRoot(workspace); err == nil {
		t.Fatal("workspace scan root deletion unexpectedly succeeded")
	}
	roots, err = app.GetEnvironmentPoolScanRoots()
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range roots {
		if root.Path == custom {
			t.Fatalf("custom root was not deleted: %+v", roots)
		}
	}
}

func TestEnvironmentPoolScanSourcesDefaultOffAndPersist(t *testing.T) {
	app := newTestApp(t)
	sources, err := app.GetEnvironmentPoolScanSources()
	if err != nil {
		t.Fatal(err)
	}
	if sources == nil || len(sources) != 0 {
		t.Fatalf("default sources = %#v, want empty", sources)
	}
	if err := app.SaveEnvironmentPoolScanSources([]string{"process-env", "process-env"}); err != nil {
		t.Fatal(err)
	}
	restarted := NewAppWithConfig(app.configPath)
	sources, err = restarted.GetEnvironmentPoolScanSources()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sources, []string{"process-env"}) {
		t.Fatalf("persisted sources = %#v", sources)
	}
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}
	cases := []struct {
		in   string
		want string
	}{
		{"~", home},
		{"~/GolandProjects", filepath.Join(home, "GolandProjects")},
		{"~/a/b", filepath.Join(home, "a", "b")},
		{"/absolute/path", "/absolute/path"}, // 非 ~ 前缀原样返回
		{"relative/x", "relative/x"},
		{"~notme/x", "~notme/x"}, // ~ 后非 / 的不展开(不是当前用户家目录写法)
		{"", ""},
	}
	for _, c := range cases {
		if got := expandHome(c.in); got != c.want {
			t.Errorf("expandHome(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestScanWorkspacesExpandsHome(t *testing.T) {
	// 在临时"家目录"下造一个含 go 项目的工作区,用 ~ 路径扫描应能找到。
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeFile(t, filepath.Join(home, "ws", "proj", "go.mod"), "module x\n")
	writeFile(t, filepath.Join(home, "ws", "proj", "main.go"), "package main\nfunc main(){}\n")

	app := newTestApp(t)
	got := app.ScanWorkspaces([]string{"~/ws"})
	if len(got) != 1 {
		t.Fatalf("expected 1 candidate under ~/ws, got %d: %+v", len(got), got)
	}
	if got[0].Name != "proj" || got[0].DetectedType != "go" {
		t.Errorf("candidate = %+v", got[0])
	}
}

func TestListProjectsAddsDetectionOptionsForSavedComposeProject(t *testing.T) {
	app := newTestApp(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "docker-compose.yml"), "services: {}\n")
	writeFile(t, filepath.Join(dir, "go.mod"), "module x\n")
	writeFile(t, filepath.Join(dir, "main.go"), "package main\nfunc main(){}\n")

	p, err := app.AddProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.DetectionOptions) != 2 {
		t.Fatalf("AddProject DetectionOptions = %+v, want compose and go", p.DetectionOptions)
	}

	list, err := app.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("ListProjects len = %d, want 1", len(list))
	}
	if len(list[0].DetectionOptions) != 2 {
		t.Fatalf("ListProjects DetectionOptions = %+v, want compose and go", list[0].DetectionOptions)
	}
	if list[0].DetectionOptions[1].Type != "go" {
		t.Fatalf("fallback option = %+v, want go", list[0].DetectionOptions[1])
	}
}

func TestAppUpdateProjectCommands(t *testing.T) {
	app := newTestApp(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module x\n")
	writeFile(t, filepath.Join(dir, "main.go"), "package main\nfunc main(){}\n")
	p, _ := app.AddProject(dir)

	updated, err := app.UpdateProjectCommands(p.ID, "api", []CommandInput{
		{Name: "Serve", Line: "go run main.go serve", IsDefault: true},
		{Name: "Worker", Line: "go run main.go worker", Cwd: dir},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "api" {
		t.Errorf("Name = %q, want api", updated.Name)
	}
	if len(updated.Commands) != 2 {
		t.Fatalf("Commands = %+v", updated.Commands)
	}
	if updated.Commands[0].ID == "" || updated.Commands[1].ID == "" || updated.Commands[0].ID == updated.Commands[1].ID {
		t.Fatalf("commands should have distinct IDs: %+v", updated.Commands)
	}
	if updated.Command != "go" || len(updated.Args) != 3 || updated.Args[2] != "serve" {
		t.Fatalf("legacy default fields not updated: %+v", updated)
	}
}

func TestRunIDForCommand(t *testing.T) {
	if got := runIDForCommand("p1", "serve"); got != "p1:serve" {
		t.Fatalf("runIDForCommand = %q", got)
	}
}
