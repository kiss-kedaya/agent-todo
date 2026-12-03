package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/kedaya/todo/internal/core"
	mcpserver "github.com/kedaya/todo/internal/mcp"
	"github.com/kedaya/todo/internal/store"
)

func main() {
	var dbPath string
	var showVersion bool
	flag.StringVar(&dbPath, "db", "", "Path to SQLite todo database (defaults to TODO_DB_PATH or OS app data dir)")
	flag.BoolVar(&showVersion, "version", false, "Print version and exit")
	flag.Parse()

	if showVersion {
		fmt.Printf("todo-mcp v%s\n", core.Version)
		return
	}

	st, err := store.Open(dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "todo-mcp: open store: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = st.Close() }()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := mcpserver.RunStdio(ctx, st); err != nil && ctx.Err() == nil {
		fmt.Fprintf(os.Stderr, "todo-mcp: server error: %v\n", err)
		os.Exit(1)
	}
}
