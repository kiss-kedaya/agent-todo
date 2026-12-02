package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/kedaya/todo/internal/core"
	"github.com/kedaya/todo/internal/store"
)

const defaultPollInterval = 400 * time.Millisecond

// Build-time injectable repository metadata (override via -ldflags "-X main.AppVersion=...").
var (
	AppVersion     = "0.1.0"
	DefaultRepoURL = "https://github.com/kiss-kedaya/agent-todo"
)

// AppInfo describes release and repository links for the desktop window.
type AppInfo struct {
	Version   string `json:"version"`
	RepoURL   string `json:"repoUrl"`
	IssuesURL string `json:"issuesUrl"`
}

// InitialState is returned to the frontend on initial mount so the sticky-note
// window renders immediately with the active project, timeline, and settings.
type InitialState struct {
	DefaultProjectKey  string                `json:"defaultProjectKey"`
	DefaultProjectName string                `json:"defaultProjectName"`
	Projects           []core.ProjectSummary `json:"projects"`
	Todos              []core.Todo           `json:"todos"`
	Pinned             bool                  `json:"pinned"`
	DBPath             string                `json:"dbPath"`
	AgentID            string                `json:"agentId"`
	Version            string                `json:"version"`
	RepoURL            string                `json:"repoUrl"`
	IssuesURL          string                `json:"issuesUrl"`
}

// UpdateTodoRequest carries partial updates for UpdateTodo.
type UpdateTodoRequest struct {
	ID              string  `json:"id"`
	AgentID         string  `json:"agent_id"`
	Title           *string `json:"title,omitempty"`
	Notes           *string `json:"notes,omitempty"`
	Status          *string `json:"status,omitempty"`
	OwnerAgent      *string `json:"owner_agent,omitempty"`
	ExpectedVersion int64   `json:"expected_version"`
	Force           bool    `json:"force"`
}

// App exposes Wails-bound backend methods for the desktop sticky-note UI and
// runs a lightweight SQLite PRAGMA data_version watcher for external updates.
type App struct {
	store              *store.Store
	defaultProjectKey  string
	defaultProjectName string
	agentID            string
	appInfo            AppInfo

	mu          sync.Mutex
	ctx         context.Context
	pinned      bool
	watchCancel context.CancelFunc
	watchWG     sync.WaitGroup
}

// NewApp constructs an App bound to st, resolving default project and desktop agent identity.
func NewApp(st *store.Store, projectPath string, agentID string) (*App, error) {
	if st == nil {
		return nil, fmt.Errorf("store is required")
	}

	pk, pn, err := core.ResolveProjectKey(projectPath)
	if err != nil {
		return nil, fmt.Errorf("resolve project key: %w", err)
	}

	resolvedAgent := strings.TrimSpace(agentID)
	if resolvedAgent == "" {
		resolvedAgent = strings.TrimSpace(os.Getenv("TODO_AGENT_ID"))
	}
	if resolvedAgent == "" {
		resolvedAgent = "desktop:user"
	}

	repoURL := strings.TrimSpace(os.Getenv("TODO_REPO_URL"))
	if repoURL == "" {
		repoURL = DefaultRepoURL
	}
	repoURL = strings.TrimRight(repoURL, "/")

	issuesURL := strings.TrimSpace(os.Getenv("TODO_ISSUES_URL"))
	if issuesURL == "" {
		issuesURL = repoURL + "/issues"
	}

	return &App{
		store:              st,
		defaultProjectKey:  pk,
		defaultProjectName: pn,
		agentID:            resolvedAgent,
		appInfo: AppInfo{
			Version:   AppVersion,
			RepoURL:   repoURL,
			IssuesURL: issuesURL,
		},
		pinned: true,
	}, nil
}

// Startup is invoked by Wails when the desktop window is initialized.
func (a *App) Startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	pinned := a.pinned
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		runtime.WindowSetAlwaysOnTop(ctx, pinned)
	}
	a.startWatcher(ctx)
}

// Shutdown stops the background SQLite data_version watcher and closes the store.
func (a *App) Shutdown(ctx context.Context) {
	a.stopWatcher()
	if a.store != nil {
		_ = a.store.Close()
	}
}

// Close releases watcher and store resources cleanly (useful in tests).
func (a *App) Close() error {
	a.stopWatcher()
	if a.store != nil {
		return a.store.Close()
	}
	return nil
}

func (a *App) startWatcher(parent context.Context) {
	a.stopWatcher()
	if parent == nil {
		parent = context.Background()
	}
	watchCtx, cancel := context.WithCancel(parent)

	a.mu.Lock()
	a.watchCancel = cancel
	a.mu.Unlock()

	a.watchWG.Add(1)
	go func() {
		defer a.watchWG.Done()
		lastVer, err := a.store.DataVersion(watchCtx)
		if err != nil {
			lastVer = 0
		}

		ticker := time.NewTicker(defaultPollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-watchCtx.Done():
				return
			case <-ticker.C:
				ver, err := a.store.DataVersion(watchCtx)
				if err != nil {
					continue
				}
				if ver != lastVer {
					lastVer = ver
					a.emitUpdated(ver)
				}
			}
		}
	}()
}

func (a *App) stopWatcher() {
	a.mu.Lock()
	cancel := a.watchCancel
	a.watchCancel = nil
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	a.watchWG.Wait()
}

func (a *App) emitUpdated(ver int64) {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()

	if hasWailsEvents(ctx) {
		runtime.EventsEmit(ctx, "todos:updated", ver)
	}
}

// GetInitialState returns the active project key, project list, initial timeline
// todos (including completed items), pin state, DB path, and desktop agent ID.
func (a *App) GetInitialState() (InitialState, error) {
	ctx := a.opContext()

	projects, err := a.store.ListProjects(ctx)
	if err != nil {
		return InitialState{}, err
	}
	if projects == nil {
		projects = make([]core.ProjectSummary, 0)
	}

	activeKey := a.defaultProjectKey
	activeName := a.defaultProjectName
	if activeKey == "" && len(projects) > 0 {
		activeKey = projects[0].ProjectKey
		activeName = projects[0].ProjectName
	}

	todos, err := a.store.ListTodos(ctx, store.ListTodosFilter{
		ProjectKey:  activeKey,
		IncludeDone: true,
	})
	if err != nil {
		return InitialState{}, err
	}
	if todos == nil {
		todos = make([]core.Todo, 0)
	}

	a.mu.Lock()
	pinned := a.pinned
	a.mu.Unlock()

	return InitialState{
		DefaultProjectKey:  activeKey,
		DefaultProjectName: activeName,
		Projects:           projects,
		Todos:              todos,
		Pinned:             pinned,
		DBPath:             a.store.DBPath(),
		AgentID:            a.agentID,
		Version:            a.appInfo.Version,
		RepoURL:            a.appInfo.RepoURL,
		IssuesURL:          a.appInfo.IssuesURL,
	}, nil
}

// GetAppInfo returns application version and GitHub repository/issues URLs.
func (a *App) GetAppInfo() AppInfo {
	return a.appInfo
}

// OpenIssues opens the configured GitHub repository issues page in the system browser.
func (a *App) OpenIssues() (string, error) {
	target := strings.TrimSpace(a.appInfo.IssuesURL)
	if !strings.HasPrefix(target, "https://") && !strings.HasPrefix(target, "http://") {
		return "", fmt.Errorf("invalid issues url %q", target)
	}
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		runtime.BrowserOpenURL(ctx, target)
	}
	return target, nil
}

// ListProjects returns aggregated Todo counts across all tracked projects.
func (a *App) ListProjects() ([]core.ProjectSummary, error) {
	projects, err := a.store.ListProjects(a.opContext())
	if err != nil {
		return nil, err
	}
	if projects == nil {
		return make([]core.ProjectSummary, 0), nil
	}
	return projects, nil
}

// ListTodos lists chronological Todos for projectKey, optionally filtering
// completed items and owner_agent.
func (a *App) ListTodos(projectKey string, includeDone bool, ownerFilter string) ([]core.Todo, error) {
	pk := strings.TrimSpace(projectKey)
	if pk == "" {
		pk = a.defaultProjectKey
	}
	todos, err := a.store.ListTodos(a.opContext(), store.ListTodosFilter{
		ProjectKey:  pk,
		IncludeDone: includeDone,
		OwnerAgent:  strings.TrimSpace(ownerFilter),
	})
	if err != nil {
		return nil, err
	}
	if todos == nil {
		return make([]core.Todo, 0), nil
	}
	return todos, nil
}

// CreateTodo creates a new Todo item in projectKey with immutable created_by.
func (a *App) CreateTodo(projectKey string, title string, notes string, ownerAgent string, agentID string) (core.Todo, error) {
	pk := strings.TrimSpace(projectKey)
	if pk == "" {
		pk = a.defaultProjectKey
	}
	actor := a.resolveActor(agentID)
	todo, err := a.store.CreateTodo(a.opContext(), store.CreateTodoInput{
		ProjectKey: pk,
		Title:      title,
		Notes:      notes,
		OwnerAgent: ownerAgent,
		AgentID:    actor,
	})
	if err != nil {
		return core.Todo{}, err
	}
	a.emitUpdated(todo.Version)
	return todo, nil
}

// ClaimTodo assigns owner_agent to agentID if unclaimed or already owned by agentID
// unless force is true.
func (a *App) ClaimTodo(id string, agentID string, expectedVersion int64, force bool) (core.Todo, error) {
	todo, err := a.store.ClaimTodo(a.opContext(), store.ClaimTodoInput{
		ID:              id,
		AgentID:         a.resolveActor(agentID),
		ExpectedVersion: expectedVersion,
		Force:           force,
	})
	if err != nil {
		return core.Todo{}, err
	}
	a.emitUpdated(todo.Version)
	return todo, nil
}

// UpdateTodo modifies mutable Todo fields while enforcing ownership and CAS.
func (a *App) UpdateTodo(req UpdateTodoRequest) (core.Todo, error) {
	var parsedStatus *core.TodoStatus
	if req.Status != nil && strings.TrimSpace(*req.Status) != "" {
		st, err := core.ParseStatus(*req.Status)
		if err != nil {
			return core.Todo{}, err
		}
		parsedStatus = &st
	}

	todo, err := a.store.UpdateTodo(a.opContext(), store.UpdateTodoInput{
		ID:              req.ID,
		AgentID:         a.resolveActor(req.AgentID),
		Title:           req.Title,
		Notes:           req.Notes,
		Status:          parsedStatus,
		OwnerAgent:      req.OwnerAgent,
		ExpectedVersion: req.ExpectedVersion,
		Force:           req.Force,
	})
	if err != nil {
		return core.Todo{}, err
	}
	a.emitUpdated(todo.Version)
	return todo, nil
}

// CompleteTodo marks a Todo as done and records completed_at.
func (a *App) CompleteTodo(id string, agentID string, expectedVersion int64, force bool) (core.Todo, error) {
	todo, err := a.store.CompleteTodo(a.opContext(), store.CompleteTodoInput{
		ID:              id,
		AgentID:         a.resolveActor(agentID),
		ExpectedVersion: expectedVersion,
		Force:           force,
	})
	if err != nil {
		return core.Todo{}, err
	}
	a.emitUpdated(todo.Version)
	return todo, nil
}

// ReopenTodo clears completed_at and returns a Todo to active status.
func (a *App) ReopenTodo(id string, agentID string, expectedVersion int64, force bool) (core.Todo, error) {
	todo, err := a.store.ReopenTodo(a.opContext(), store.ReopenTodoInput{
		ID:              id,
		AgentID:         a.resolveActor(agentID),
		ExpectedVersion: expectedVersion,
		Force:           force,
	})
	if err != nil {
		return core.Todo{}, err
	}
	a.emitUpdated(todo.Version)
	return todo, nil
}

// ListEvents returns the immutable chronological audit trail for todoID.
func (a *App) ListEvents(todoID string) ([]core.TodoEvent, error) {
	events, err := a.store.ListEvents(a.opContext(), todoID)
	if err != nil {
		return nil, err
	}
	if events == nil {
		return make([]core.TodoEvent, 0), nil
	}
	return events, nil
}

// SetAlwaysOnTop toggles the sticky-note window always-on-top pin state.
func (a *App) SetAlwaysOnTop(pinned bool) bool {
	a.mu.Lock()
	a.pinned = pinned
	ctx := a.ctx
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		runtime.WindowSetAlwaysOnTop(ctx, pinned)
	}
	return pinned
}

// WindowMinimize minimizes the desktop sticky-note window.
func (a *App) WindowMinimize() {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		runtime.WindowMinimise(ctx)
	}
}

// WindowClose gracefully closes the desktop sticky-note window.
func (a *App) WindowClose() {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		runtime.Quit(ctx)
	}
}

func (a *App) resolveActor(agentID string) string {
	if trimmed := strings.TrimSpace(agentID); trimmed != "" {
		return trimmed
	}
	return a.agentID
}

func (a *App) opContext() context.Context {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

func hasWailsFrontend(ctx context.Context) bool {
	return ctx != nil && ctx.Value("frontend") != nil
}

func hasWailsEvents(ctx context.Context) bool {
	return ctx != nil && ctx.Value("events") != nil
}
