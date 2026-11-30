package main

import (
	"embed"
	"io"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

// Version is stamped by the build via -ldflags "-X main.Version=…" during
// release builds; local `wails dev` builds keep the "dev" default.
var Version = "dev"

// UpdateVerifyPublicKey is the base64-encoded Ed25519 public key used to
// verify SHA256SUMS.sig on downloaded update artifacts. Injected via
// -ldflags "-X main.UpdateVerifyPublicKey=…" from the CI secret. Empty in
// dev builds — the updater downgrades to check-only (no install) in that case.
var UpdateVerifyPublicKey = ""

func main() {
	if handled, code := dispatchTopLevel(os.Args, os.Stdin, os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}

	// Linux 下若探测到会让 WebKitGTK 在 DMABUF/GBM 路径 abort 的 GPU 环境
	// (如 NVIDIA 驱动升级后未重启的版本 mismatch),兜底禁用 DMABUF 渲染器,
	// 避免进程 SIGABRT。其他平台为空操作。详见 gpu_linux.go。
	maybeDisableDMABUF()

	// Create an instance of the app structure
	app := NewApp()

	title := "Rootyard"
	if Version != "dev" {
		title = "Rootyard " + Version
	}

	// Create application with options
	err := wails.Run(&options.App{
		Title:             title,
		Width:             1024,
		Height:            768,
		HideWindowOnClose: useNativeHideOnClose(),
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: newProjectFSHandler(app),
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		OnShutdown:       app.shutdown,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}

func dispatchTopLevel(args []string, stdin io.Reader, stdout, stderr io.Writer) (bool, int) {
	if len(args) <= 1 {
		return false, 0
	}
	switch args[1] {
	case "system-helper":
		return true, runSystemHelper(args[2:], stdout, stderr)
	case "env":
		return true, runEnvCLI(args[2:], stdin, stdout, stderr)
	case "cli":
		return true, runCLIWithIO(args[2:], stdout, stderr)
	case "mcp":
		return true, runMCP(stdin, stdout)
	default:
		return false, 0
	}
}
