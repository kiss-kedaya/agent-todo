package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"github.com/kedaya/todo/frontend"
	"github.com/kedaya/todo/internal/store"
)

func main() {
	var dbPath string
	var projectPath string
	var agentID string

	flag.StringVar(&dbPath, "db", "", "Path to SQLite todo database (defaults to TODO_DB_PATH or OS app data dir)")
	flag.StringVar(&projectPath, "project", "", "Initial project directory path (defaults to current working directory)")
	flag.StringVar(&agentID, "agent", "", "Desktop operator agent ID (defaults to TODO_AGENT_ID or desktop:user)")
	flag.Parse()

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

	assetsFS := fs.FS(frontend.DistFS)
	if subFS, subErr := fs.Sub(frontend.DistFS, "dist"); subErr == nil {
		assetsFS = subFS
	}

	err = wails.Run(&options.App{
		Title:            "Kedaya Todo",
		Width:            420,
		Height:           660,
		MinWidth:         360,
		MinHeight:        460,
		Frameless:        true,
		AlwaysOnTop:      true,
		BackgroundColour: &options.RGBA{R: 251, G: 248, B: 241, A: 255},
		CSSDragProperty:  "--wails-draggable",
		CSSDragValue:     "drag",
		AssetServer: &assetserver.Options{
			Assets: assetsFS,
		},
		OnStartup:  app.Startup,
		OnShutdown: app.Shutdown,
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.SystemDefault,
		},
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarHiddenInset(),
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			About: &mac.AboutInfo{
				Title:   "Kedaya Todo",
				Message: "Cross-platform minimalist sticky-note & multi-agent project timeline.",
			},
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "todo-desktop: run failed: %v\n", err)
		os.Exit(1)
	}
}
