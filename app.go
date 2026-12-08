package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"rootyard/internal/cmdparse"
	"rootyard/internal/detector"
	"rootyard/internal/docker"
	"rootyard/internal/filetree"
	"rootyard/internal/git"
	"rootyard/internal/projectenv"
	"rootyard/internal/projectenv/codexadapter"
	"rootyard/internal/projectenv/gitadapter"
	"rootyard/internal/runner"
	"rootyard/internal/scanner"
	"rootyard/internal/store"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App 是 Wails 绑定层,组装各内部模块并暴露方法给前端。
type App struct {
	ctx                        context.Context
	store                      *store.Store
	runner                     *runner.Runner
	updater                    *updater
	docker                     *docker.Client
	configPath                 string
	dockerStop                 chan struct{}
	lastDockerSnapshot         string // 上次快照的序列化,用于 diff
	watcher                    *filetree.Watcher
	control                    *controlServer
	logBatcher                 *logBatcher
	envService                 *projectenv.Service
	environmentScans           map[string]context.CancelFunc
	environmentScanMu          sync.Mutex
	environmentScanWG          sync.WaitGroup
	factoryResetting           bool
	environmentScan            func(context.Context, projectenv.ScanRequest, func(projectenv.ScanProgress)) (projectenv.ScanResult, error)
	environmentScanID          func() (string, error)
	environmentEmit            func(string, any)
	environmentOpen            func(string) error
	environmentDirectoryDialog func(context.Context, runtime.OpenDialogOptions) (string, error)
	containerOpenDialog        func(context.Context, runtime.OpenDialogOptions) (string, error)
	containerSaveDialog        func(context.Context, runtime.SaveDialogOptions) (string, error)
	userCacheDir               func() (string, error)
	removePath                 func(string) error
	removeAll                  func(string) error
	runtimeQuit                func(context.Context)
}

type CommandInput struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Line      string            `json:"line"`
	Cwd       string            `json:"cwd"`
	Env       map[string]string `json:"env"`
	IsDefault bool              `json:"isDefault"`
}

type LaunchResult struct {
	ProjectID string `json:"projectId"`
	CommandID string `json:"commandId"`
	RunID     string `json:"runId"`
	Error     string `json:"error"`
}

type AppSettings struct {
	Language         string   `json:"language"`
	Shell            string   `json:"shell"`
	AutoShell        string   `json:"autoShell"`
	AvailableShells  []string `json:"availableShells"`
	LogFontFamily    string   `json:"logFontFamily"`
	LogFontSize      int      `json:"logFontSize"`
	LogLetterSpacing int      `json:"logLetterSpacing"`
}

const (
	defaultLogFontFamily = "monospace"
	defaultLogFontSize   = 11
)

func appSettingsFromConfig(settings store.AppSettings) AppSettings {
	fontFamily := strings.TrimSpace(settings.LogFontFamily)
	if fontFamily == "" {
		fontFamily = defaultLogFontFamily
	}
	fontSize := settings.LogFontSize
	if fontSize < 9 || fontSize > 20 {
		fontSize = defaultLogFontSize
	}
	letterSpacing := settings.LogLetterSpacing
	if letterSpacing < 0 || letterSpacing > 4 {
		letterSpacing = 0
	}
	return AppSettings{
		Language: normalizeLanguagePreference(settings.Language),
		Shell:    strings.TrimSpace(settings.Shell), AutoShell: runner.DefaultShell(),
		AvailableShells: runner.AvailableShells(), LogFontFamily: fontFamily,
		LogFontSize: fontSize, LogLetterSpacing: letterSpacing,
	}
}

func normalizeLanguagePreference(value string) string {
	switch value {
	case "system", "zh-CN", "en":
		return value
	default:
		return "system"
	}
}

// NewApp 用默认配置路径(用户配置目录)构造。
func NewApp() *App {
	return NewAppWithConfig(defaultConfigPath())
}

// NewAppWithConfig 用指定配置路径构造(测试用)。
func NewAppWithConfig(cfgPath string) *App {
	app := &App{
		store:            store.New(cfgPath),
		runner:           runner.New(5000),
		updater:          newUpdater(),
		docker:           docker.New(),
		configPath:       cfgPath,
		environmentScans: make(map[string]context.CancelFunc),
		userCacheDir:     os.UserCacheDir,
		removePath:       os.Remove,
		removeAll:        os.RemoveAll,
		runtimeQuit:      runtime.Quit,
	}
	app.envService = projectenv.NewService(cfgPath, gitadapter.New(), codexadapter.New())
	app.envService.SetPrivilegedWriter(projectenv.NewPrivilegedWriter(cfgPath))
	app.environmentOpen = openInSystem
	app.environmentDirectoryDialog = runtime.OpenDirectoryDialog
	app.environmentScan = app.envService.Scan
	app.environmentScanID = newEnvironmentScanID
	app.environmentEmit = func(name string, payload any) {
		if app.ctx != nil {
			runtime.EventsEmit(app.ctx, name, payload)
		}
	}
	return app
}

// defaultConfigPath 返回配置文件路径。dev 构建使用项目目录下的 .dev 隔离本地数据。
func defaultConfigPath() string {
	if override := os.Getenv("ROOTYARD_CONFIG"); override != "" {
		return override
	}
	if Version == "dev" {
		dir, err := os.Getwd()
		if err != nil {
			dir = "."
		}
		return filepath.Join(dir, ".dev")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "rootyard", "config.json")
}

// startup 由 Wails 在启动时调用,保存 ctx 并接好日志事件转发。
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.logBatcher = newLogBatcher(75*time.Millisecond, 200, func(batch LogBatch) {
		runtime.EventsEmit(a.ctx, "logs:batch", batch)
	})
	a.runner.SetEmitter(a.logBatcher.Add)
	a.runner.SetStatusListener(func(id string, st runner.Status) {
		runtime.EventsEmit(a.ctx, "status:"+id, map[string]interface{}{
			"state": string(st.State), "pid": st.PID, "exitCode": st.ExitCode,
		})
		updateTrayRunning(a.runner.RunningCount())
	})
	a.startDockerPoll()
	if srv, err := startControlServer(a, controlStatePath(a.configPath)); err == nil {
		a.control = srv
	}
	if w, err := filetree.NewWatcher(); err == nil {
		a.watcher = w
		w.OnChange(func(relDir string) {
			runtime.EventsEmit(a.ctx, "fs:dir-changed", relDir)
		})
	}
	if traySupported() {
		startTray(a)
	}
	a.startAutomaticEnvironmentScan()
}

// shutdown 由 Wails 在退出时调用,停掉所有进程。
func (a *App) shutdown(ctx context.Context) {
	a.cancelEnvironmentScans()
	if a.control != nil {
		a.control.Close()
	}
	if a.dockerStop != nil {
		close(a.dockerStop)
	}
	if a.watcher != nil {
		a.watcher.Close()
	}
	a.runner.StopAll()
	if a.logBatcher != nil {
		a.logBatcher.Close()
	}
}

// beforeClose 由 Wails 在窗口关闭前调用。macOS 的窗口关闭由
// HideWindowOnClose 原生处理,因此进入这里的是应用退出请求,必须放行。
// 其他平台仍区分主动退出与窗口关闭:主动退出或无托盘时放行,其余隐藏到托盘。
func (a *App) beforeClose(ctx context.Context) (prevent bool) {
	if !shouldPreventClose(quitRequested.Load(), isTrayReady(), useNativeHideOnClose()) {
		return false
	}
	runtime.WindowHide(ctx)
	setTrayWindowVisible(false)
	return true
}

func shouldPreventClose(quitRequested, trayReady, nativeHideOnClose bool) bool {
	return !quitRequested && trayReady && !nativeHideOnClose
}

// ---- 暴露给前端的方法 ----

// ListProjects 返回所有已保存项目。
func (a *App) ListProjects() ([]store.Project, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return nil, err
	}
	for i := range cfg.Projects {
		cfg.Projects[i] = scanner.AddDetectionOptions(cfg.Projects[i])
	}
	return cfg.Projects, nil
}

// ListMissingProjectIDs 返回配置里 Path 已不存在的项目 ID 列表。
// 单独出一个方法而非改 Project struct,避免这种运行时状态被持久化回 config.json。
// 前端可据此渲染"missing"标记并给出移除入口,让用户显式确认后再删,
// 以免 worktree 临时删除或外置盘未挂载时误清理掉配置(commands / 分组归属都会一起丢)。
func (a *App) ListMissingProjectIDs() ([]string, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return nil, err
	}
	missing := make([]string, 0)
	for _, p := range cfg.Projects {
		if p.Path == "" {
			continue
		}
		if _, err := os.Stat(p.Path); err != nil && errors.Is(err, os.ErrNotExist) {
			missing = append(missing, p.ID)
		}
	}
	return missing, nil
}

// projectRoot 用 projectID 从 store 查出项目根路径,作为文件浏览的 root。
func (a *App) projectRoot(projectID string) (string, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return "", err
	}
	for _, p := range cfg.Projects {
		if p.ID == projectID {
			return p.Path, nil
		}
	}
	return "", errors.New("project not found: " + projectID)
}

// ListProjectDir 列出项目 projectID 下 relPath 目录的直接子项(懒加载用)。
func (a *App) ListProjectDir(projectID, relPath string) ([]filetree.Entry, error) {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return nil, err
	}
	return filetree.ListDir(root, relPath)
}

// SearchProjectFiles 在项目 projectID 下按文件名/相对路径搜索文件与目录。
func (a *App) SearchProjectFiles(projectID, query string, limit int) (filetree.SearchResults, error) {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return filetree.SearchResults{}, err
	}
	return filetree.Search(root, query, limit)
}

// ProjectFileMeta 返回项目 projectID 下 relPath 的元信息。
func (a *App) ProjectFileMeta(projectID, relPath string) (filetree.FileMetaInfo, error) {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return filetree.FileMetaInfo{}, err
	}
	return filetree.FileMeta(root, relPath)
}

// ReadProjectFileBytes 读取项目 projectID 下 relPath 的原始字节(最多 maxBytes)。
// 供 CodeMirror 编辑器加载(带 modtime 冲突检测)。
func (a *App) ReadProjectFileBytes(projectID, relPath string, maxBytes int64) (filetree.FileBytes, error) {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return filetree.FileBytes{}, err
	}
	return filetree.ReadFileBytes(root, relPath, maxBytes)
}

// WriteProjectFileBytes 原子写字节到项目 projectID 下 relPath,返回新 modtime。
// expectedModTime!=0 时做冲突检测(不符返回 stale_modtime 错误)。
func (a *App) WriteProjectFileBytes(projectID, relPath string, data []byte, expectedModTime int64, createIfMissing bool) (int64, error) {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return 0, err
	}
	return filetree.WriteFileBytes(root, relPath, data, expectedModTime, createIfMissing)
}

// ProjectAssetURL 返回项目 projectID 下 relPath 的资源 URL,供 <img>/<video>/<embed>
// 直接访问本地文件(见 projectFSHandler)。
func (a *App) ProjectAssetURL(projectID, relPath string) string {
	return projectFSURLPrefix + projectID + "/" + base64.URLEncoding.EncodeToString([]byte(relPath))
}

// OpenProjectPath 用系统默认程序打开项目 projectID 下的 relPath(不支持预览的文件用)。
func (a *App) OpenProjectPath(projectID, relPath string) error {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return err
	}
	full, err := filetree.ResolveWithin(root, relPath)
	if err != nil {
		return err
	}
	return openInSystem(full)
}

// ReadProjectFile 读取项目 projectID 下 relPath 文件的预览内容。
func (a *App) ReadProjectFile(projectID, relPath string) (filetree.FileContent, error) {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return filetree.FileContent{}, err
	}
	return filetree.ReadFile(root, relPath)
}

// WriteProjectFile 把 content 写回项目 projectID 下的 relPath 文本文件。
// 仅允许写「可完整读取的文本文件」,约束见 filetree.WriteFile。
func (a *App) WriteProjectFile(projectID, relPath, content string) error {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return err
	}
	return filetree.WriteFile(root, relPath, content)
}

// CreateProjectFile 在项目 projectID 下 relPath 创建空文件。
func (a *App) CreateProjectFile(projectID, relPath string) error {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return err
	}
	return filetree.CreateFile(root, relPath)
}

// MkdirProject 在项目 projectID 下 relPath 创建目录。
func (a *App) MkdirProject(projectID, relPath string) error {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return err
	}
	return filetree.Mkdir(root, relPath)
}

// RenameProject 把项目 projectID 下 from 重命名/移动到 to。
func (a *App) RenameProject(projectID, from, to string) error {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return err
	}
	return filetree.Rename(root, from, to)
}

// RemoveProjectPath 删除项目 projectID 下 relPath(recursive 控制是否递归)。
func (a *App) RemoveProjectPath(projectID, relPath string, recursive bool) error {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return err
	}
	return filetree.Remove(root, relPath, recursive)
}

// TrashProjectPath 把项目 projectID 下 relPath 移入废纸篓。
// 返回错误含 "trash unavailable" 时前端应降级为硬删确认。
func (a *App) TrashProjectPath(projectID, relPath string) error {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return err
	}
	return filetree.Trash(root, relPath)
}

// CopyProjectPath 把 srcProjectID/srcRel 拷贝到 dstProjectID/dstRel,返回实际写入的
// 目标 relPath(目标同名时自动改名,永不覆盖)。两端各自过自己项目根的 guard,
// 因此支持跨项目粘贴。
func (a *App) CopyProjectPath(srcProjectID, srcRel, dstProjectID, dstRel string) (string, error) {
	srcRoot, err := a.projectRoot(srcProjectID)
	if err != nil {
		return "", err
	}
	dstRoot, err := a.projectRoot(dstProjectID)
	if err != nil {
		return "", err
	}
	return filetree.Copy(srcRoot, srcRel, dstRoot, dstRel)
}

// MoveProjectPath 把 srcProjectID/srcRel 移动到 dstProjectID/dstRel,返回实际写入的
// 目标 relPath。跨项目时 Rename 失败会降级为拷贝后删除。
func (a *App) MoveProjectPath(srcProjectID, srcRel, dstProjectID, dstRel string) (string, error) {
	srcRoot, err := a.projectRoot(srcProjectID)
	if err != nil {
		return "", err
	}
	dstRoot, err := a.projectRoot(dstProjectID)
	if err != nil {
		return "", err
	}
	return filetree.Move(srcRoot, srcRel, dstRoot, dstRel)
}

// RevealProjectPath 在系统文件管理器中定位项目 projectID 下的 relPath
// (而不是用默认程序打开它)。
func (a *App) RevealProjectPath(projectID, relPath string) error {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return err
	}
	full, err := filetree.ResolveWithin(root, relPath)
	if err != nil {
		return err
	}
	return revealInSystem(full)
}

// ProjectAbsPath 返回项目 projectID 下 relPath 的绝对路径,供「复制绝对路径」用。
// 仍走 root guard,不允许穿越。
func (a *App) ProjectAbsPath(projectID, relPath string) (string, error) {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return "", err
	}
	return filetree.ResolveWithin(root, relPath)
}

// WatchProjectDir 监听项目 projectID 下 relPath 目录变化,返回句柄。
// 变化通过 "fs:dir-changed" 事件推送(payload 为变化目录的 relPath)。
func (a *App) WatchProjectDir(projectID, relPath string) (int64, error) {
	if a.watcher == nil {
		return 0, errors.New("watcher unavailable")
	}
	root, err := a.projectRoot(projectID)
	if err != nil {
		return 0, err
	}
	return a.watcher.Watch(root, relPath)
}

// UnwatchProjectDir 取消 WatchProjectDir 返回的句柄。
func (a *App) UnwatchProjectDir(id int64) error {
	if a.watcher == nil {
		return nil
	}
	return a.watcher.Unwatch(id)
}

// expandHome 把开头的 ~ 或 ~/... 展开为用户家目录。
// 其它形式(绝对路径、相对路径、~user)原样返回。空字符串原样返回。
func expandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, path[2:])
}

// normalizePath 返回清理过的绝对路径,作为项目去重与存储的规范形式。
// 先展开 ~,再取绝对路径。失败(极少见,如 os.Getwd 出错)时退回 filepath.Clean。
func normalizePath(path string) string {
	path = expandHome(path)
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return abs
}

// AddProject 识别目录并保存为项目。
func (a *App) AddProject(path string) (store.Project, error) {
	path = normalizePath(path)
	if _, err := os.Stat(path); err != nil {
		return store.Project{}, errors.New("path not found: " + path)
	}
	res := detector.Detect(path)
	p := store.Project{
		ID:           store.IDForPath(path),
		Name:         filepath.Base(path),
		Path:         path,
		DetectedType: res.Type,
		AutoDetected: true,
	}
	if res.Command != "" {
		if cmd, args, err := cmdparse.Parse(res.Command); err == nil {
			p.Command, p.Args = cmd, args
		}
	}
	p = scanner.AddDetectionOptions(p)
	p = store.NormalizeProjectCommands(p)
	if err := a.store.Add(p); err != nil {
		return store.Project{}, err
	}
	return p, nil
}

// ScanWorkspaces 扫描给定根目录,返回候选(不自动保存)。
// 每个根目录先展开 ~,让手输的 ~/xxx 也能扫描。
func (a *App) ScanWorkspaces(roots []string) []store.Project {
	expanded := make([]string, len(roots))
	for i, r := range roots {
		expanded[i] = expandHome(r)
	}
	return scanner.Scan(expanded)
}

// PickDirectory 调起系统原生文件夹选择器,返回选中的目录绝对路径。
// 用户取消时返回空字符串(无错误)。
func (a *App) PickDirectory() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择工作区根目录",
	})
}

// PickDirectoryFrom 调起系统原生文件夹选择器,defaultDir 作为初始定位目录。
// 用户取消时返回空字符串(无错误)。用于编辑命令的工作目录:从当前值起步比从
// 用户主目录起步少点很多次。
func (a *App) PickDirectoryFrom(defaultDir string) (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "选择工作目录",
		DefaultDirectory: expandHome(strings.TrimSpace(defaultDir)),
	})
}

// PackageScript 是 package.json scripts 里的一条:脚本名 + 实际命令。
type PackageScript struct {
	Name   string `json:"name"`
	Script string `json:"script"`
}

// ListPackageScripts 读取 dir 下 package.json 的 scripts,按脚本名字典序返回,
// 供前端在 `npm run ` 之类的输入上做补全。
//
// 读不到内容(目录不存在、没有 package.json、JSON 非法、没有 scripts 字段)一律
// 返回空切片且不报错:补全是锦上添花,目录还没填完或不是 Node 项目都属于常态,
// 弹错误只会打断用户输入。
func (a *App) ListPackageScripts(dir string) ([]PackageScript, error) {
	out := []PackageScript{}
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return out, nil
	}
	scripts := detector.ReadScripts(expandHome(dir))
	names := make([]string, 0, len(scripts))
	for name := range scripts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		out = append(out, PackageScript{Name: name, Script: scripts[name]})
	}
	return out, nil
}

// AddScanned 批量保存用户勾选的候选项目。
func (a *App) AddScanned(projects []store.Project) error {
	for _, p := range projects {
		p.Path = normalizePath(p.Path)
		p = scanner.AddDetectionOptions(p)
		p = store.NormalizeProjectCommands(p)
		if err := a.store.Add(p); err != nil {
			return err
		}
	}
	return nil
}

// UpdateProject 覆盖保存一个项目。
func (a *App) UpdateProject(p store.Project) error {
	p = store.NormalizeProjectCommands(p)
	return a.store.Update(p)
}

// ResetProjects 清空项目和启动分组,保留工作区配置。
func (a *App) ResetProjects() error {
	a.runner.StopAll()
	return a.store.ResetProjects()
}

// UpdateProjectCommand 用 UI 单行命令更新项目的 command/args,并标记为手动。
func (a *App) UpdateProjectCommand(id, line string) (store.Project, error) {
	return a.UpdateProjectCommands(id, "", []CommandInput{{Name: "Default", Line: line, IsDefault: true}})
}

// UpdateProjectCommands 覆盖项目的多套启动命令。分组引用 commandId,因此已有 ID 会保留。
func (a *App) UpdateProjectCommands(id, name string, inputs []CommandInput) (store.Project, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return store.Project{}, err
	}
	for _, p := range cfg.Projects {
		if p.ID == id {
			if strings.TrimSpace(name) != "" {
				p.Name = strings.TrimSpace(name)
			}
			commands := make([]store.LaunchCommand, 0, len(inputs))
			defaultIndex := -1
			for i, input := range inputs {
				cmd, args, err := cmdparse.Parse(input.Line)
				if err != nil {
					return store.Project{}, err
				}
				if input.IsDefault && defaultIndex == -1 {
					defaultIndex = i
				}
				commandName := strings.TrimSpace(input.Name)
				if commandName == "" {
					commandName = "Command"
				}
				commands = append(commands, store.LaunchCommand{
					ID:        input.ID,
					Name:      commandName,
					Command:   cmd,
					Args:      args,
					Cwd:       input.Cwd,
					Env:       input.Env,
					IsDefault: input.IsDefault,
				})
			}
			if len(commands) == 0 {
				return store.Project{}, errors.New("at least one command is required")
			}
			if defaultIndex == -1 {
				defaultIndex = 0
			}
			for i := range commands {
				commands[i].IsDefault = i == defaultIndex
				line := cmdparse.Join(commands[i].Command, commands[i].Args)
				if i == defaultIndex {
					commands[i].ID = store.DefaultCommandID
					p.Command = commands[i].Command
					p.Args = commands[i].Args
					p.Cwd = commands[i].Cwd
					p.Env = commands[i].Env
				} else if commands[i].ID == "" || commands[i].ID == store.DefaultCommandID {
					commands[i].ID = store.IDForCommand(p.ID, commands[i].Name, line)
				}
			}
			p.Commands = commands
			p.AutoDetected = false
			p = store.NormalizeProjectCommands(p)
			if err := a.store.Update(p); err != nil {
				return store.Project{}, err
			}
			return p, nil
		}
	}
	return store.Project{}, errors.New("project not found: " + id)
}

func (a *App) switchProjectDetectionType(id, detectedType string) (store.Project, error) {
	if strings.TrimSpace(detectedType) == "" {
		return store.Project{}, errors.New("detected type is required")
	}
	cfg, err := a.store.Load()
	if err != nil {
		return store.Project{}, err
	}
	for _, p := range cfg.Projects {
		if p.ID != id {
			continue
		}
		p = scanner.AddDetectionOptions(p)
		var option store.DetectionOption
		found := false
		for _, opt := range p.DetectionOptions {
			if opt.Type == detectedType {
				option = opt
				found = true
				break
			}
		}
		if !found && p.DetectedType == detectedType {
			return p, nil
		}
		if !found {
			return store.Project{}, errors.New("detection type not available: " + detectedType)
		}
		p.DetectedType = option.Type
		p.Command = option.Command
		p.Args = option.Args
		p.AutoDetected = false
		if option.Type == "compose" || option.Command == "" {
			p.Commands = nil
		} else {
			p.Commands = []store.LaunchCommand{{
				ID:        store.DefaultCommandID,
				Name:      "Default",
				Command:   option.Command,
				Args:      option.Args,
				Cwd:       p.Cwd,
				Env:       p.Env,
				IsDefault: true,
			}}
		}
		p = store.NormalizeProjectCommands(p)
		if err := a.store.Update(p); err != nil {
			return store.Project{}, err
		}
		return p, nil
	}
	return store.Project{}, errors.New("project not found: " + id)
}

// RemoveProject 删除项目(若在运行先停止)。
func (a *App) RemoveProject(id string) error {
	_ = a.StopProject(id)
	return a.store.Remove(id)
}

// SetProjectPinned 置顶或取消置顶项目。
func (a *App) SetProjectPinned(id string, pinned bool) error {
	return a.store.SetProjectPinned(id, pinned)
}

// ReorderPinnedProjects 按传入 ID 顺序重排置顶项目。
func (a *App) ReorderPinnedProjects(orderedIDs []string) error {
	return a.store.ReorderPinned(orderedIDs)
}

func runIDForCommand(projectID, commandID string) string {
	if commandID == "" {
		commandID = store.DefaultCommandID
	}
	return projectID + ":" + commandID
}

func commandByID(p store.Project, commandID string) (store.LaunchCommand, bool) {
	if commandID == "" {
		commandID = store.DefaultCommandID
	}
	p = store.NormalizeProjectCommands(p)
	for _, c := range p.Commands {
		if c.ID == commandID {
			return c, true
		}
	}
	return store.LaunchCommand{}, false
}

// StartProject 启动项目对应的进程。
func (a *App) StartProject(id string) error {
	return a.StartProjectCommand(id, store.DefaultCommandID)
}

// StartProjectCommand 启动项目下指定命令,运行时 ID 为 projectId:commandId。
func (a *App) StartProjectCommand(id, commandID string) error {
	cfg, err := a.store.Load()
	if err != nil {
		return err
	}
	for _, p := range cfg.Projects {
		if p.ID == id {
			cmd, ok := commandByID(p, commandID)
			if !ok {
				return errors.New("command not found: " + commandID)
			}
			dir := cmd.Cwd
			if dir == "" {
				dir = p.Path
			}
			env := map[string]string{}
			for k, v := range p.Env {
				env[k] = v
			}
			for k, v := range cmd.Env {
				env[k] = v
			}
			return a.runner.Start(runner.Spec{
				ID: runIDForCommand(p.ID, cmd.ID), Command: cmd.Command, Args: cmd.Args, Dir: dir, Env: env,
				Shell: strings.TrimSpace(cfg.Settings.Shell),
			})
		}
	}
	return errors.New("project not found: " + id)
}

// StopProject 停止项目进程。
func (a *App) StopProject(id string) error {
	cfg, err := a.store.Load()
	if err != nil {
		return a.runner.Stop(id)
	}
	for _, p := range cfg.Projects {
		if p.ID == id {
			for _, c := range store.NormalizeProjectCommands(p).Commands {
				_ = a.runner.Stop(runIDForCommand(p.ID, c.ID))
			}
			_ = a.runner.Stop(id)
			return nil
		}
	}
	return a.runner.Stop(id)
}

// StopProjectCommand 停止项目下指定命令。
func (a *App) StopProjectCommand(id, commandID string) error {
	return a.runner.Stop(runIDForCommand(id, commandID))
}

// GetStatus 返回项目运行时状态。
func (a *App) GetStatus(id string) runner.Status {
	return a.runner.Status(id)
}

// GetStatuses 返回多个 RunID 的运行时状态快照,减少前端跨 Wails 桥调用次数。
func (a *App) GetStatuses(ids []string) map[string]runner.Status {
	return a.runner.Statuses(ids)
}

// GetLogs 返回项目日志缓冲快照。
func (a *App) GetLogs(id string) []string {
	return a.runner.Logs(id)
}

// ClearLogs 清空某项目的日志缓冲(前端"清空日志"调用)。
func (a *App) ClearLogs(id string) {
	a.runner.ClearLogs(id)
}

func (a *App) ListGroups() ([]store.LaunchGroup, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return nil, err
	}
	return cfg.Groups, nil
}

func (a *App) SaveGroup(group store.LaunchGroup) (store.LaunchGroup, error) {
	return a.store.SaveGroup(group)
}

func (a *App) RemoveGroup(id string) error {
	return a.store.RemoveGroup(id)
}

func (a *App) StartGroup(id string) ([]LaunchResult, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return nil, err
	}
	var group *store.LaunchGroup
	for i := range cfg.Groups {
		if cfg.Groups[i].ID == id {
			group = &cfg.Groups[i]
			break
		}
	}
	if group == nil {
		return nil, errors.New("group not found: " + id)
	}
	results := make([]LaunchResult, 0, len(group.Items))
	for _, item := range group.Items {
		res := LaunchResult{ProjectID: item.ProjectID, CommandID: item.CommandID, RunID: runIDForCommand(item.ProjectID, item.CommandID)}
		if err := a.StartProjectCommand(item.ProjectID, item.CommandID); err != nil {
			res.Error = err.Error()
		}
		results = append(results, res)
	}
	return results, nil
}

func (a *App) StopGroup(id string) error {
	cfg, err := a.store.Load()
	if err != nil {
		return err
	}
	for _, group := range cfg.Groups {
		if group.ID == id {
			for _, item := range group.Items {
				_ = a.StopProjectCommand(item.ProjectID, item.CommandID)
			}
			return nil
		}
	}
	return errors.New("group not found: " + id)
}

// SetWorkspaces 保存工作区根目录列表。
func (a *App) SetWorkspaces(dirs []string) error {
	return a.store.SetWorkspaces(dirs)
}

// GetWorkspaces 返回已保存的工作区根目录。
func (a *App) GetWorkspaces() ([]string, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return nil, err
	}
	return cfg.Workspaces, nil
}

// GetAppSettings 返回已保存偏好及当前系统可用的 shell 候选。
func (a *App) GetAppSettings() (AppSettings, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return AppSettings{}, err
	}
	return appSettingsFromConfig(cfg.Settings), nil
}

// SaveAppSettings 校验并保存跨项目应用偏好。
func (a *App) SaveAppSettings(settings AppSettings) (AppSettings, error) {
	settings.Language = normalizeLanguagePreference(settings.Language)
	settings.Shell = strings.TrimSpace(settings.Shell)
	settings.LogFontFamily = strings.TrimSpace(settings.LogFontFamily)
	if err := runner.ValidateShell(settings.Shell); err != nil {
		return AppSettings{}, err
	}
	if settings.LogFontFamily == "" || len(settings.LogFontFamily) > 128 {
		return AppSettings{}, errors.New("log font family is invalid")
	}
	if settings.LogFontSize < 9 || settings.LogFontSize > 20 {
		return AppSettings{}, errors.New("log font size must be between 9 and 20")
	}
	if settings.LogLetterSpacing < 0 || settings.LogLetterSpacing > 4 {
		return AppSettings{}, errors.New("log letter spacing must be between 0 and 4")
	}
	persisted := store.AppSettings{
		Language: settings.Language,
		Shell:    settings.Shell, LogFontFamily: settings.LogFontFamily,
		LogFontSize: settings.LogFontSize, LogLetterSpacing: settings.LogLetterSpacing,
	}
	if err := a.store.SetSettings(persisted); err != nil {
		return AppSettings{}, err
	}
	return appSettingsFromConfig(persisted), nil
}

// GetProjectBranch 返回项目工作目录当前的 git 分支名(纯 UI 显示用)。
// 非 git 仓库、detached HEAD、命令超时或 git 不在 PATH 都返回空串,前端据此隐藏 pill。
func (a *App) GetProjectBranch(projectPath string) string {
	return git.CurrentBranch(projectPath)
}

// ListProjectBranches 返回项目的分支列表与工作区状态,供分支切换器使用。
// 项目不是 git 仓库时返回 Repo=false 的空结果,而不是错误。
func (a *App) ListProjectBranches(projectID string) (git.Branches, error) {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return git.Branches{}, err
	}
	return git.ListBranches(root)
}

// CheckoutProjectBranch 把项目切到已有分支 name(只在远端存在时会自动建立
// 跟踪分支),返回切换后的分支列表。工作区有冲突改动时 git 会拒绝,
// 错误消息原样带回前端。
func (a *App) CheckoutProjectBranch(projectID, name string) (git.Branches, error) {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return git.Branches{}, err
	}
	return git.Checkout(root, name)
}

// CreateProjectBranch 以 startPoint(空则当前 HEAD)为起点新建分支并切过去。
func (a *App) CreateProjectBranch(projectID, name, startPoint string) (git.Branches, error) {
	root, err := a.projectRoot(projectID)
	if err != nil {
		return git.Branches{}, err
	}
	return git.CheckoutNew(root, name, startPoint)
}

// ---- Docker 绑定方法 ----

// shortCtx 给快命令(探测/查询)一个 10s 超时 ctx。
// 生命周期命令(compose up/down、容器 start/stop 等)不用它,走 defaultExec 的 5min 兜底,
// 以免首次拉镜像等耗时操作被 10s 误杀。
func shortCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}

// DockerAvailable 探测 Docker 可用性(前端据此降级)。
func (a *App) DockerAvailable() docker.Info {
	ctx, cancel := shortCtx()
	defer cancel()
	return a.docker.Detect(ctx)
}

// ListContainers 返回宿主机所有容器快照。
func (a *App) ListContainers() ([]docker.ContainerState, error) {
	ctx, cancel := shortCtx()
	defer cancel()
	return a.docker.ListContainers(ctx)
}
func (a *App) StartContainer(id string) error {
	return a.docker.StartContainer(context.Background(), id)
}
func (a *App) StopContainer(id string) error {
	return a.docker.StopContainer(context.Background(), id)
}
func (a *App) RestartContainer(id string) error {
	return a.docker.RestartContainer(context.Background(), id)
}

// RemoveContainer 删除容器;force=true 对应 rm -f(前端已二次确认)。
func (a *App) RemoveContainer(id string, force bool) error {
	return a.docker.RemoveContainer(context.Background(), id, force)
}

// composeDir 返回 compose 项目的工作目录(项目 path)、规整后的 project 名与 compose 文件。
// project 名按 docker compose 规则 normalize(小写 + 过滤),用于与容器 label 比对。
func (a *App) composeDir(projectID string) (dir, project, file string, err error) {
	cfg, e := a.store.Load()
	if e != nil {
		return "", "", "", e
	}
	for _, p := range cfg.Projects {
		if p.ID == projectID {
			return p.Path, docker.NormalizeProjectName(filepath.Base(p.Path)), p.ComposeFile, nil
		}
	}
	return "", "", "", errors.New("project not found: " + projectID)
}

// ListComposeServices 运行时解析 service 列表并聚合状态。
func (a *App) ListComposeServices(projectID string) ([]docker.ComposeService, error) {
	dir, project, file, err := a.composeDir(projectID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := shortCtx()
	defer cancel()
	names, err := a.docker.ListServiceNames(ctx, dir, file)
	if err != nil {
		return nil, err
	}
	containers, err := a.docker.ListContainers(ctx)
	if err != nil {
		return nil, err
	}
	return docker.ComposeServices(project, names, containers), nil
}

func (a *App) ComposeUp(projectID, service string) error {
	dir, _, file, err := a.composeDir(projectID)
	if err != nil {
		return err
	}
	return a.docker.ComposeUp(context.Background(), dir, file, service)
}
func (a *App) ComposeStop(projectID, service string) error {
	dir, _, file, err := a.composeDir(projectID)
	if err != nil {
		return err
	}
	return a.docker.ComposeStop(context.Background(), dir, file, service)
}
func (a *App) ComposeRestart(projectID, service string) error {
	dir, _, file, err := a.composeDir(projectID)
	if err != nil {
		return err
	}
	return a.docker.ComposeRestart(context.Background(), dir, file, service)
}
func (a *App) ComposeDown(projectID string) error {
	dir, _, file, err := a.composeDir(projectID)
	if err != nil {
		return err
	}
	return a.docker.ComposeDown(context.Background(), dir, file)
}

func containerRunID(id string) string { return "container:" + id }
func composeRunID(projectID, service string) string {
	if service == "" {
		return "compose:" + projectID
	}
	return "compose:" + projectID + ":" + service
}

func (a *App) configuredShell() (string, error) {
	cfg, err := a.store.Load()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(cfg.Settings.Shell), nil
}

// FollowContainerLogs 起一个 docker logs -f 长驻进程,日志走 logs:batch。
func (a *App) FollowContainerLogs(id string) error {
	shell, err := a.configuredShell()
	if err != nil {
		return err
	}
	return a.runner.Start(runner.Spec{
		ID: containerRunID(id), Command: a.docker.Command(), Args: []string{"logs", "-f", "--tail", "200", id},
		Shell: shell,
	})
}
func (a *App) StopFollowContainerLogs(id string) error {
	return a.runner.Stop(containerRunID(id))
}

// FollowComposeLogs 起 docker compose logs -f;service 为空=全部。
func (a *App) FollowComposeLogs(projectID, service string) error {
	dir, _, file, err := a.composeDir(projectID)
	if err != nil {
		return err
	}
	args := []string{"compose", "--project-directory", dir}
	if file != "" {
		args = append(args, "-f", file)
	}
	args = append(args, "logs", "-f", "--tail", "200")
	if service != "" {
		args = append(args, service)
	}
	shell, err := a.configuredShell()
	if err != nil {
		return err
	}
	return a.runner.Start(runner.Spec{ID: composeRunID(projectID, service), Command: a.docker.Command(), Args: args, Shell: shell})
}
func (a *App) StopFollowComposeLogs(projectID, service string) error {
	return a.runner.Stop(composeRunID(projectID, service))
}

// startDockerPoll 起一个 2s ticker 轮询容器状态,变化才推 docker:state。
func (a *App) startDockerPoll() {
	a.dockerStop = make(chan struct{})
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-a.dockerStop:
				return
			case <-ticker.C:
				a.pollDockerOnce()
			}
		}
	}()
}

func (a *App) pollDockerOnce() {
	ctx, cancel := shortCtx()
	defer cancel()
	info := a.docker.Detect(ctx)
	runtime.EventsEmit(a.ctx, "docker:available", info)
	if !info.Available {
		return
	}
	containers, err := a.docker.ListContainers(ctx)
	if err != nil {
		return
	}
	b, _ := json.Marshal(containers)
	if string(b) == a.lastDockerSnapshot {
		return // 无变化,不推
	}
	a.lastDockerSnapshot = string(b)
	runtime.EventsEmit(a.ctx, "docker:state", containers)
}
