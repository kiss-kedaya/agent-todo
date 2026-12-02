package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"github.com/kedaya/todo/frontend"
	"github.com/kedaya/todo/internal/store"
)

func singleInstanceID(explicitDBPath string) string {
	trimmed := strings.TrimSpace(explicitDBPath)
	if trimmed == "" {
		return "ai.kedaya.agent-todo.desktop.v1"
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		abs = filepath.Clean(trimmed)
	}
	sum := sha256.Sum256([]byte(strings.ToLower(abs)))
	return "ai.kedaya.agent-todo.desktop." + hex.EncodeToString(sum[:6])
}

func main() {
	var dbPath string
	var projectPath string
	var agentID string
	var waitPID int

	flag.StringVar(&dbPath, "db", "", "Path to SQLite todo database (defaults to TODO_DB_PATH or OS app data dir)")
	flag.StringVar(&projectPath, "project", "", "Initial project directory path (defaults to current working directory)")
	flag.StringVar(&agentID, "agent", "", "Desktop operator agent ID (defaults to TODO_AGENT_ID or desktop:user)")
	flag.IntVar(&waitPID, "wait-pid", 0, "Wait for a previous instance PID to exit before opening the window")
	flag.Parse()

	if waitPID > 0 {
		waitForProcessExit(waitPID, 10*time.Second)
	}

	st, err := store.Open(dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "todo-desktop: open store: %v\n", err)
		os.Exit(1)
	}

	app, err := NewApp(st, projectPath, agentID)
	if err != nil {
		_ = st.Close()
		fmt.Fprintf(os.Stderr, "todo-desktop: init app: %v\n", err)
		os.Exit(1)
	}

	prefs := app.GetPreferences()
	minWidth, minHeight := normalWindowMinWidth, normalWindowMinHeight
	if prefs.MiniMode {
		minWidth, minHeight = miniWindowMinWidth, miniWindowMinHeight
	}
	bgColour := &options.RGBA{R: 251, G: 248, B: 241, A: 255}
	winTheme := windows.Light
	if prefs.Theme == "obsidian" {
		bgColour = &options.RGBA{R: 22, G: 25, B: 32, A: 255}
		winTheme = windows.Dark
	}

	assetsFS := fs.FS(frontend.DistFS)
	if subFS, subErr := fs.Sub(frontend.DistFS, "dist"); subErr == nil {
		assetsFS = subFS
	}

	webviewDataDir := filepath.Join(filepath.Dir(st.DBPath()), "webview2")
	_ = os.MkdirAll(webviewDataDir, 0o755)

	err = wails.Run(&options.App{
		Title:            windowTitle,
		Width:            prefs.WindowWidth,
		Height:           prefs.WindowHeight,
		MinWidth:         minWidth,
		MinHeight:        minHeight,
		Frameless:        true,
		AlwaysOnTop:      prefs.Pinned,
		BackgroundColour: bgColour,
		CSSDragProperty:  "--wails-draggable",
		CSSDragValue:     "drag",
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: singleInstanceID(dbPath),
			OnSecondInstanceLaunch: func(data options.SecondInstanceData) {
				app.OnSecondInstanceLaunch(data)
			},
		},
		AssetServer: &assetserver.Options{
			Assets: assetsFS,
		},
		OnStartup:     app.Startup,
		OnBeforeClose: app.BeforeClose,
		OnShutdown:    app.Shutdown,
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			WebviewUserDataPath:  webviewDataDir,
			Theme:                winTheme,
		},
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarHiddenInset(),
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			About: &mac.AboutInfo{
				Title:   "Agent Todo",
				Message: "Cross-platform minimalist sticky-note & multi-agent project timeline.",
			},
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "todo-desktop: run failed: %v\n", err)
		os.Exit(1)
	}
}
