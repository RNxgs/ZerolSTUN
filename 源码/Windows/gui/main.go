package main

import (
	"embed"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"zerolstun_gui/internal/config"
	"zerolstun_gui/internal/core"
	"zerolstun_gui/internal/model"
)

//go:embed all:frontend/dist
var assets embed.FS

var coreInstance *core.Core
var mainWindow *application.WebviewWindow
var quitting bool

type CoreService struct{}

func (s *CoreService) Snapshot() model.Snapshot {
	return coreInstance.Snapshot()
}

func (s *CoreService) Command(typ string, payload map[string]any) (any, error) {
	return coreInstance.Command(typ, payload)
}

func (s *CoreService) BrandIcon() map[string]any {
	return coreInstance.BrandIcon()
}

func (s *CoreService) PickBrandIcon() (map[string]any, error) {
	return coreInstance.PickBrandIcon()
}

func (s *CoreService) OpenPath(kind string) (string, error) {
	return coreInstance.OpenPath(kind), nil
}

func (s *CoreService) ExportDiagnostics() (map[string]any, error) {
	return coreInstance.ExportDiagnostics()
}

func (s *CoreService) AppVersion() string {
	return config.AppVersion
}

func (s *CoreService) OpenExternal(url string) error {
	return coreInstance.OpenExternal(url)
}

func (s *CoreService) SetTheme(theme string) string {
	return coreInstance.SetTheme(theme)
}

func main() {
	// Linux 的 GNOME 等 Wayland 会话同时带 Xwayland：默认走 X11 后端，自定义无边框标题栏的
	// 拖动/最大化走与已验收一致的路径；没有 X 显示或显式设了 GDK_BACKEND 时不干预。
	if runtime.GOOS == "linux" && os.Getenv("GDK_BACKEND") == "" && os.Getenv("DISPLAY") != "" {
		_ = os.Setenv("GDK_BACKEND", "x11")
	}
	paths := config.ResolvePaths()
	coreInstance = core.New(paths, config.AppVersion)
	debugPort := os.Getenv("ZEROLSTUN_GUI_DEBUG_PORT")
	windowsOptions := application.WindowsOptions{}
	if debugPort != "" {
		windowsOptions.AdditionalBrowserArgs = []string{"--remote-debugging-port=" + debugPort}
	}
	if dir := os.Getenv("ZEROLSTUN_GUI_WEBVIEW_DATA"); dir != "" {
		windowsOptions.WebviewUserDataPath = dir
	}

	app := application.New(application.Options{
		Name:        "ZerolSTUN",
		Description: "ZerolSTUN 内网端口打洞",
		Services: []application.Service{
			application.NewService(&CoreService{}),
		},
		Assets: application.AssetOptions{
			Handler:        application.BundledAssetFileServer(assets),
			DisableLogging: true,
		},
		Windows: windowsOptions,
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:      "com.zerolowo.zerolstun-gui",
			EncryptionKey: [32]byte{0x5a, 0x1f, 0x2c, 0x3d, 0x4e, 0x5f, 0x60, 0x71, 0x12, 0x23, 0x34, 0x45, 0x56, 0x67, 0x78, 0x09, 0x8a, 0x9b, 0xac, 0xbd, 0xce, 0xdf, 0xe0, 0xf1, 0x02, 0x13, 0x24, 0x35, 0x46, 0x57, 0x68, 0x79},
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				if mainWindow != nil {
					mainWindow.Restore()
					mainWindow.Focus()
				}
			},
		},
		OnShutdown: func() {
			coreInstance.Shutdown()
		},
	})
	coreInstance.SetApp(app)

	width, height := 1280, 860
	if runtime.GOOS == "windows" {
		width, height = 1280, 860
	}
	mainWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "ZerolSTUN",
		Width:            width,
		Height:           height,
		MinWidth:         1180,
		MinHeight:        720,
		Frameless:        true,
		BackgroundColour: application.NewRGB(243, 245, 249),
		DevToolsEnabled:  debugPort != "",
		URL:              "/",
	})
	mainWindow.OnWindowEvent(events.Common.WindowMaximise, func(_ *application.WindowEvent) {
		app.Event.Emit("window:maximized", true)
	})
	mainWindow.OnWindowEvent(events.Common.WindowUnMaximise, func(_ *application.WindowEvent) {
		app.Event.Emit("window:maximized", false)
	})
	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if quitting || !coreInstance.SnapshotRunning() {
			return
		}
		e.Cancel()
		dialog := app.Dialog.Question().
			SetTitle("确认退出").
			SetMessage("内核正在运行，确定要停止并退出吗？").
			AttachToWindow(mainWindow)
		stop := dialog.AddButton("停止并退出")
		stop.OnClick(func() {
			quitting = true
			coreInstance.Shutdown()
			app.Quit()
		})
		cancel := dialog.AddButton("取消")
		dialog.SetDefaultButton(stop)
		dialog.SetCancelButton(cancel)
		dialog.Show()
	})

	if os.Getenv("ZEROLSTUN_DEBUG") != "" {
		go func() {
			time.Sleep(time.Second)
			log.Println("[debug] kernel:", paths.ZerolstunExe, "root:", paths.Root)
		}()
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
