package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kedaya/todo/internal/core"
	"github.com/kedaya/todo/internal/hooks"
	"github.com/kedaya/todo/internal/installer"
	"github.com/kedaya/todo/internal/platform"
	"github.com/kedaya/todo/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	sub := os.Args[1]
	args := os.Args[2:]
	ctx := context.Background()

	var err error
	switch sub {
	case "list":
		err = runList(ctx, args)
	case "create":
		err = runCreate(ctx, args)
	case "claim":
		err = runClaim(ctx, args)
	case "update":
		err = runUpdate(ctx, args)
	case "complete":
		err = runComplete(ctx, args)
	case "reopen":
		err = runReopen(ctx, args)
	case "move":
		err = runMove(ctx, args)
	case "delete":
		err = runDelete(ctx, args)
	case "projects":
		err = runProjects(ctx, args)
	case "agents":
		err = runAgents(ctx, args)
	case "agent-remark":
		err = runAgentRemark(ctx, args)
	case "agent-delete":
		err = runAgentDelete(ctx, args)
	case "events":
		err = runEvents(ctx, args)
	case "hook":
		runHook(ctx, args)
		return
	case "install":
		err = runInstall(ctx, args)
	case "version", "-v", "--version":
		err = runVersion(args)
	case "-h", "--help", "help":
		printUsage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n", sub)
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `Usage: todo-cli <command> [flags]

Commands:
  list       List todos for a project
  create     Create a new todo
  claim      Claim an unclaimed todo
  update     Update an existing todo
  complete   Mark a todo as done
  reopen        Reopen a completed todo
  move          Move a todo to another project directory
  delete        Delete a todo
  projects      List tracked projects
  agents        List known agents and their remarks (--prune removes unused)
  agent-remark  Set or clear a human-readable remark for an agent
  agent-delete  Delete an agent profile entry
  events        List audit events for a todo
  hook       Run pre-response AI client hook (always exits 0)
  install       Install or uninstall MCP, Hooks, and Skills for AI clients
  version       Print Agent Todo version and installation metadata`)
}

func runHook(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("hook", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var client, event, project, agent, dbPath string
	fs.StringVar(&client, "client", "auto", "Target AI client: auto|claude-code|codex|gemini-cli|antigravity|cursor")
	fs.StringVar(&event, "event", "", "Optional hook event name override")
	fs.StringVar(&project, "project", "", "Project directory path")
	fs.StringVar(&agent, "agent", "", "Explicit agent identity override")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	if err := fs.Parse(args); err != nil {
		// Never block AI client reply even on malformed flags.
		return
	}

	hooks.Run(ctx, hooks.Options{
		Client:      client,
		Event:       event,
		ProjectPath: project,
		AgentID:     agent,
		DBPath:      dbPath,
	})
}

func runList(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	var project, status, owner, dbPath string
	var includeDone, asJSON bool
	fs.StringVar(&project, "project", "", "Project directory path")
	fs.StringVar(&status, "status", "", "Filter by status (open|waiting|in_progress|done)")
	fs.StringVar(&owner, "owner", "", "Filter by owner agent")
	fs.BoolVar(&includeDone, "include-done", false, "Include completed todos")
	fs.BoolVar(&includeDone, "all", false, "Alias for --include-done")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	pk, _, err := core.ResolveProjectKey(project)
	if err != nil {
		return err
	}
	var parsedStatus core.TodoStatus
	if strings.TrimSpace(status) != "" {
		parsedStatus, err = core.ParseStatus(status)
		if err != nil {
			return err
		}
	}

	todos, err := st.ListTodos(ctx, store.ListTodosFilter{
		ProjectKey:  pk,
		Status:      parsedStatus,
		OwnerAgent:  owner,
		IncludeDone: includeDone,
	})
	if err != nil {
		return err
	}

	if asJSON {
		return printJSON(todos)
	}
	if len(todos) == 0 {
		fmt.Println("(no matching todos)")
		return nil
	}
	for _, t := range todos {
		ownerLabel := t.OwnerAgent
		if ownerLabel == "" {
			ownerLabel = "unclaimed"
		}
		doneLabel := "-"
		if t.CompletedAt != nil {
			doneLabel = *t.CompletedAt
		}
		fmt.Printf("[%s] (%s) %s | by=%s | owner=%s | created=%s | done=%s | v%d\n",
			t.ID, t.Status, t.Title, t.CreatedBy, ownerLabel, t.CreatedAt, doneLabel, t.Version)
	}
	return nil
}

func runCreate(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("create", flag.ContinueOnError)
	var project, title, notes, status, owner, agent, dbPath string
	var asJSON bool
	fs.StringVar(&project, "project", "", "Project directory path")
	fs.StringVar(&title, "title", "", "Todo title")
	fs.StringVar(&notes, "notes", "", "Optional notes")
	fs.StringVar(&status, "status", "", "Optional initial status (open|waiting|in_progress)")
	fs.StringVar(&owner, "owner", "", "Optional initial owner agent")
	fs.StringVar(&agent, "agent", "", "Caller agent ID")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	var parsedStatus core.TodoStatus
	if strings.TrimSpace(status) != "" {
		var err error
		parsedStatus, err = core.ParseStatus(status)
		if err != nil {
			return err
		}
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	resolvedAgent := core.ResolveAgentID(core.AgentIdentityInput{
		Explicit: agent,
		Client:   "cli",
		PID:      os.Getpid(),
	})

	todo, err := st.CreateTodo(ctx, store.CreateTodoInput{
		ProjectPath: project,
		Title:       title,
		Notes:       notes,
		Status:      parsedStatus,
		OwnerAgent:  owner,
		AgentID:     resolvedAgent,
	})
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(todo)
	}
	fmt.Printf("created %s (%s): %s [by=%s]\n", todo.ID, todo.Status, todo.Title, todo.CreatedBy)
	return nil
}

func runClaim(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("claim", flag.ContinueOnError)
	var id, agent, dbPath string
	var version int64
	var force, asJSON bool
	fs.StringVar(&id, "id", "", "Todo ID")
	fs.StringVar(&agent, "agent", "", "Caller agent ID")
	fs.Int64Var(&version, "version", 0, "Expected version")
	fs.BoolVar(&force, "force", false, "Force claim")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	resolvedAgent := core.ResolveAgentID(core.AgentIdentityInput{
		Explicit: agent,
		Client:   "cli",
		PID:      os.Getpid(),
	})

	todo, err := st.ClaimTodo(ctx, store.ClaimTodoInput{
		ID:              id,
		AgentID:         resolvedAgent,
		ExpectedVersion: version,
		Force:           force,
	})
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(todo)
	}
	fmt.Printf("claimed %s -> owner=%s status=%s v%d\n", todo.ID, todo.OwnerAgent, todo.Status, todo.Version)
	return nil
}

func runUpdate(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	var id, title, notes, status, owner, agent, dbPath string
	var version int64
	var force, asJSON bool
	fs.StringVar(&id, "id", "", "Todo ID")
	fs.StringVar(&title, "title", "", "New title")
	fs.StringVar(&notes, "notes", "", "New notes")
	fs.StringVar(&status, "status", "", "New status")
	fs.StringVar(&owner, "owner", "", "New owner agent")
	fs.StringVar(&agent, "agent", "", "Caller agent ID")
	fs.Int64Var(&version, "version", 0, "Expected version")
	fs.BoolVar(&force, "force", false, "Force update")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

	in := store.UpdateTodoInput{
		ID:              id,
		ExpectedVersion: version,
		Force:           force,
		AgentID: core.ResolveAgentID(core.AgentIdentityInput{
			Explicit: agent,
			Client:   "cli",
			PID:      os.Getpid(),
		}),
	}
	if setFlags["title"] {
		in.Title = &title
	}
	if setFlags["notes"] {
		in.Notes = &notes
	}
	if setFlags["owner"] {
		in.OwnerAgent = &owner
	}
	if setFlags["status"] {
		parsed, err := core.ParseStatus(status)
		if err != nil {
			return err
		}
		in.Status = &parsed
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	todo, err := st.UpdateTodo(ctx, in)
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(todo)
	}
	fmt.Printf("updated %s -> status=%s owner=%s v%d\n", todo.ID, todo.Status, todo.OwnerAgent, todo.Version)
	return nil
}

func runComplete(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("complete", flag.ContinueOnError)
	var id, agent, dbPath string
	var version int64
	var force, asJSON bool
	fs.StringVar(&id, "id", "", "Todo ID")
	fs.StringVar(&agent, "agent", "", "Caller agent ID")
	fs.Int64Var(&version, "version", 0, "Expected version")
	fs.BoolVar(&force, "force", false, "Force completion")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	todo, err := st.CompleteTodo(ctx, store.CompleteTodoInput{
		ID: id,
		AgentID: core.ResolveAgentID(core.AgentIdentityInput{
			Explicit: agent,
			Client:   "cli",
			PID:      os.Getpid(),
		}),
		ExpectedVersion: version,
		Force:           force,
	})
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(todo)
	}
	fmt.Printf("completed %s at %s\n", todo.ID, *todo.CompletedAt)
	return nil
}

func runReopen(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("reopen", flag.ContinueOnError)
	var id, status, agent, dbPath string
	var version int64
	var force, asJSON bool
	fs.StringVar(&id, "id", "", "Todo ID")
	fs.StringVar(&status, "status", "open", "Target status (open|waiting|in_progress)")
	fs.StringVar(&agent, "agent", "", "Caller agent ID")
	fs.Int64Var(&version, "version", 0, "Expected version")
	fs.BoolVar(&force, "force", false, "Force reopen")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	parsedStatus, err := core.ParseStatus(status)
	if err != nil {
		return err
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	todo, err := st.ReopenTodo(ctx, store.ReopenTodoInput{
		ID: id,
		AgentID: core.ResolveAgentID(core.AgentIdentityInput{
			Explicit: agent,
			Client:   "cli",
			PID:      os.Getpid(),
		}),
		Status:          parsedStatus,
		ExpectedVersion: version,
		Force:           force,
	})
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(todo)
	}
	fmt.Printf("reopened %s -> status=%s v%d\n", todo.ID, todo.Status, todo.Version)
	return nil
}

func runDelete(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("delete", flag.ContinueOnError)
	var id, agent, dbPath string
	var version int64
	var force, asJSON bool
	fs.StringVar(&id, "id", "", "Todo ID")
	fs.StringVar(&agent, "agent", "", "Caller agent ID")
	fs.Int64Var(&version, "version", 0, "Expected version")
	fs.BoolVar(&force, "force", false, "Force delete")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	err = st.DeleteTodo(ctx, store.DeleteTodoInput{
		ID: id,
		AgentID: core.ResolveAgentID(core.AgentIdentityInput{
			Explicit: agent,
			Client:   "cli",
			PID:      os.Getpid(),
		}),
		ExpectedVersion: version,
		Force:           force,
	})
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(map[string]any{
			"deleted": true,
			"id":      strings.TrimSpace(id),
		})
	}
	fmt.Printf("deleted %s\n", strings.TrimSpace(id))
	return nil
}

func runProjects(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("projects", flag.ContinueOnError)
	var dbPath string
	var asJSON bool
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	projects, err := st.ListProjects(ctx)
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(projects)
	}
	for _, p := range projects {
		fmt.Printf("%s (%s): total=%d open=%d waiting=%d in_progress=%d done=%d\n",
			p.ProjectName, p.ProjectKey, p.TotalCount, p.OpenCount, p.WaitingCount, p.InProgressCount, p.DoneCount)
	}
	return nil
}

func runEvents(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("events", flag.ContinueOnError)
	var id, dbPath string
	var asJSON bool
	fs.StringVar(&id, "id", "", "Todo ID (optional)")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	events, err := st.ListEvents(ctx, id)
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(events)
	}
	for _, ev := range events {
		fmt.Printf("[%s] %s todo=%s actor=%s owner:%s->%s status:%s->%s (%s)\n",
			ev.CreatedAt, ev.Action, ev.TodoID, ev.ActorAgent, ev.PrevOwner, ev.NewOwner, ev.PrevStatus, ev.NewStatus, ev.Detail)
	}
	return nil
}

func runMove(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("move", flag.ContinueOnError)
	var id, project, agent, dbPath string
	var expectedVersion int64
	var force, asJSON bool
	fs.StringVar(&id, "id", "", "Todo ID (required)")
	fs.StringVar(&project, "project", "", "Target project directory path (required)")
	fs.StringVar(&agent, "agent", "", "Acting agent ID")
	fs.Int64Var(&expectedVersion, "expected-version", 0, "Expected todo version")
	fs.BoolVar(&force, "force", false, "Force move even if owned by another agent")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("--id is required")
	}
	if strings.TrimSpace(project) == "" {
		return fmt.Errorf("--project is required")
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	actor := core.ResolveAgentID(core.AgentIdentityInput{
		Explicit: agent,
		Client:   "cli",
		PID:      os.Getpid(),
	})

	todo, err := st.MoveTodoProject(ctx, store.MoveTodoProjectInput{
		ID:              id,
		ProjectPath:     project,
		AgentID:         actor,
		ExpectedVersion: expectedVersion,
		Force:           force,
	})
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(todo)
	}
	fmt.Printf("moved %s -> %s (%s) (v%d)\n", todo.ID, todo.ProjectName, todo.ProjectKey, todo.Version)
	return nil
}

func runAgents(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("agents", flag.ContinueOnError)
	var project, dbPath string
	var asJSON, prune bool
	fs.StringVar(&project, "project", "", "Filter agents to a specific project directory")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&prune, "prune", false, "Remove unreferenced agents that have no remark and no todos")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	pk := ""
	if strings.TrimSpace(project) != "" {
		var err error
		pk, _, err = core.ResolveProjectKey(project)
		if err != nil {
			return err
		}
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	if prune {
		removed, err := st.PruneUnreferencedAgents(ctx)
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(map[string]any{"pruned": removed})
		}
		fmt.Printf("pruned %d unreferenced agent(s)\n", removed)
		return nil
	}

	agents, err := st.ListAgents(ctx, pk)
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(agents)
	}
	if len(agents) == 0 {
		fmt.Println("No agents recorded yet.")
		return nil
	}
	for _, a := range agents {
		if a.Remark != "" {
			fmt.Printf("%s  [%s]  client=%s  last_seen=%s\n", a.AgentID, a.Remark, a.Client, a.LastSeenAt)
		} else {
			fmt.Printf("%s  client=%s  last_seen=%s\n", a.AgentID, a.Client, a.LastSeenAt)
		}
	}
	return nil
}

func runAgentRemark(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("agent-remark", flag.ContinueOnError)
	var agentID, remark, dbPath string
	var asJSON bool
	fs.StringVar(&agentID, "agent", "", "Target agent_id (required)")
	fs.StringVar(&remark, "remark", "", "Human-readable remark (empty to clear)")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(agentID) == "" {
		return fmt.Errorf("--agent is required")
	}

	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	profile, err := st.SetAgentRemark(ctx, agentID, remark)
	if err != nil {
		return err
	}
	if asJSON {
		return printJSON(profile)
	}
	if profile.Remark != "" {
		fmt.Printf("updated agent %s remark -> %s\n", profile.AgentID, profile.Remark)
	} else {
		fmt.Printf("cleared remark for agent %s\n", profile.AgentID)
	}
	return nil
}

func runAgentDelete(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("agent-delete", flag.ContinueOnError)
	var agentID, dbPath string
	fs.StringVar(&agentID, "agent", "", "Target agent_id to remove (required)")
	fs.StringVar(&dbPath, "db", "", "Path to SQLite database")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(agentID) == "" {
		return fmt.Errorf("--agent is required")
	}
	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	if err := st.DeleteAgent(ctx, agentID); err != nil {
		return err
	}
	fmt.Printf("deleted agent %s\n", strings.TrimSpace(agentID))
	return nil
}

func runInstall(ctx context.Context, args []string) error {
	_ = ctx
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	var (
		clientsRaw   string
		scopeRaw     string
		project      string
		mcpBin       string
		cliBin       string
		binDir       string
		homeDir      string
		claudeHome   string
		claudeJSON   string
		codexHome    string
		geminiHome   string
		agyConfigDir string
		cursorHome   string
		agentsHome   string
		dryRun       bool
		uninstall    bool
		noBackup     bool
		asJSON       bool
	)

	fs.StringVar(&clientsRaw, "clients", "all", "Target AI clients: all or comma-separated (claude-code,codex,gemini-cli,antigravity,cursor)")
	fs.StringVar(&scopeRaw, "scope", "user", "Install scope: user|project|both")
	fs.StringVar(&project, "project", "", "Project directory for project/both scope (defaults to cwd)")
	fs.StringVar(&mcpBin, "mcp-bin", "", "Path to todo-mcp binary")
	fs.StringVar(&cliBin, "cli-bin", "", "Path to todo-cli binary")
	fs.StringVar(&binDir, "bin-dir", "", "Directory containing todo-cli and todo-mcp binaries")
	fs.BoolVar(&dryRun, "dry-run", false, "Preview changes without modifying files")
	fs.BoolVar(&uninstall, "uninstall", false, "Remove only project-todo entries while preserving existing config")
	fs.BoolVar(&noBackup, "no-backup", false, "Do not create timestamped .bak files before modifying existing configs")
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	fs.StringVar(&homeDir, "home", "", "Override user home directory")
	fs.StringVar(&claudeHome, "claude-home", "", "Override Claude Code config directory (~/.claude)")
	fs.StringVar(&claudeJSON, "claude-json", "", "Override Claude Code user MCP file (~/.claude.json)")
	fs.StringVar(&codexHome, "codex-home", "", "Override Codex home directory (~/.codex)")
	fs.StringVar(&geminiHome, "gemini-home", "", "Override Gemini CLI home directory (~/.gemini)")
	fs.StringVar(&agyConfigDir, "agy-config-dir", "", "Override Antigravity config directory (~/.gemini/config)")
	fs.StringVar(&cursorHome, "cursor-home", "", "Override Cursor home directory (~/.cursor)")
	fs.StringVar(&agentsHome, "agents-home", "", "Override shared ~/.agents directory")

	if err := fs.Parse(args); err != nil {
		return err
	}

	clients, err := installer.ParseClients(clientsRaw)
	if err != nil {
		return err
	}
	scope, err := installer.ParseScope(scopeRaw)
	if err != nil {
		return err
	}

	res, err := installer.Run(installer.Options{
		Clients:      clients,
		Scope:        scope,
		ProjectDir:   project,
		MCPBin:       mcpBin,
		CLIBin:       cliBin,
		BinDir:       binDir,
		DryRun:       dryRun,
		Uninstall:    uninstall,
		NoBackup:     noBackup,
		HomeDir:      homeDir,
		ClaudeHome:   claudeHome,
		ClaudeJSON:   claudeJSON,
		CodexHome:    codexHome,
		GeminiHome:   geminiHome,
		AgyConfigDir: agyConfigDir,
		CursorHome:   cursorHome,
		AgentsHome:   agentsHome,
	})
	if err != nil {
		return err
	}

	if asJSON {
		return printJSON(res)
	}

	modeTag := ""
	if res.DryRun {
		modeTag = " (dry-run)"
	}
	fmt.Printf("project-todo %s%s [scope=%s]\n", res.Action, modeTag, res.Scope)
	fmt.Printf("  cli-bin: %s\n", res.CLIBin)
	fmt.Printf("  mcp-bin: %s\n", res.MCPBin)
	if res.ProjectDir != "" {
		fmt.Printf("  project: %s\n", res.ProjectDir)
	}
	for _, ch := range res.Changes {
		if ch.BackupPath != "" {
			fmt.Printf("  [%s] %s %s (%s): %s (backup: %s)\n", ch.Action, ch.Client, ch.Kind, ch.Scope, ch.Path, ch.BackupPath)
		} else {
			fmt.Printf("  [%s] %s %s (%s): %s\n", ch.Action, ch.Client, ch.Kind, ch.Scope, ch.Path)
		}
	}
	for _, note := range res.Notes {
		fmt.Printf("  note: %s\n", note)
	}
	return nil
}

func runVersion(args []string) error {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	var asJSON bool
	fs.BoolVar(&asJSON, "json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	exePath, _ := os.Executable()
	dbPath, _ := platform.DefaultDBPath()
	manifestPath := ""
	var manifest map[string]any
	if dbPath != "" {
		candidate := filepath.Join(filepath.Dir(dbPath), "install-manifest.json")
		if raw, err := os.ReadFile(candidate); err == nil {
			manifestPath = candidate
			_ = json.Unmarshal(raw, &manifest)
		}
	}

	if asJSON {
		out := map[string]any{
			"version":  core.Version,
			"os":       runtime.GOOS,
			"arch":     runtime.GOARCH,
			"bin_path": exePath,
			"db_path":  dbPath,
		}
		if manifestPath != "" {
			out["manifest_path"] = manifestPath
		}
		if manifest != nil {
			out["manifest"] = manifest
		}
		return printJSON(out)
	}

	fmt.Printf("Agent Todo v%s (%s/%s)\n", core.Version, runtime.GOOS, runtime.GOARCH)
	if exePath != "" {
		fmt.Printf("  binary: %s\n", exePath)
	}
	if dbPath != "" {
		fmt.Printf("  store:  %s\n", dbPath)
	}
	if manifestPath != "" {
		fmt.Printf("  manifest: %s\n", manifestPath)
	}
	return nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
