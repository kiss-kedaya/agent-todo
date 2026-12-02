package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	mcpserver "github.com/kedaya/todo/internal/mcp"
	"github.com/kedaya/todo/internal/store"
)

func main() {
	var dbPath string
	flag.StringVar(&dbPath, "db", "", "Path to SQLite todo database (defaults to TODO_DB_PATH or OS app data dir)")
	flag.Parse()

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
