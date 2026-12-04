package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/kedaya/todo/internal/core"
	"github.com/kedaya/todo/internal/store"
)

const defaultPollInterval = 400 * time.Millisecond

// Build-time injectable repository metadata (override via -ldflags "-X main.AppVersion=...").
var (
	AppVersion     = core.Version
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
	Agents             []core.AgentProfile   `json:"agents"`
	Pinned             bool                  `json:"pinned"`
	Prefs              DesktopPrefs          `json:"prefs"`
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

	mu           sync.Mutex
	ctx          context.Context
	pinned       bool
	prefs        DesktopPrefs
	watchCancel  context.CancelFunc
	watchWG      sync.WaitGroup
	tray         *trayController
	trayActive   atomic.Bool
	trayNotified atomic.Bool
	quitting     atomic.Bool
	windowHidden atomic.Bool
}

// NewApp constructs an App bound to st, resolving default project and desktop agent identity.
func NewApp(st *store.Store, projectPath string, agentID string) (*App, error) {
	if st == nil {
		return nil, fmt.Errorf("store is required")
	}

	prefs := LoadDesktopPrefs(st.DBPath())

	var (
		pk  string
		pn  string
		err error
	)
	if strings.TrimSpace(projectPath) != "" {
		pk, pn, err = core.ResolveProjectKey(projectPath)
		if err != nil {
			return nil, fmt.Errorf("resolve project key: %w", err)
		}
	} else if prefs.LastProjectKey != "" {
		pk = core.CanonicalizePath(prefs.LastProjectKey)
		pn = filepath.Base(filepath.FromSlash(pk))
	} else {
		pk, pn, err = core.ResolveProjectKey("")
		if err != nil {
			return nil, fmt.Errorf("resolve project key: %w", err)
		}
		// When launched from Explorer/Start Menu (e.g. C:\Windows\System32) with no
		// saved lastProjectKey and no todos in CWD, prefer the most recently active
		// tracked project so the sticky note opens directly onto real tasks.
		if projects, listErr := st.ListProjects(context.Background()); listErr == nil && len(projects) > 0 {
			hasCWD := false
			for _, proj := range projects {
				if proj.ProjectKey == pk {
					hasCWD = true
					break
				}
			}
			if !hasCWD {
				pk = projects[0].ProjectKey
				pn = projects[0].ProjectName
			}
		}
	}

	resolvedAgent := strings.TrimSpace(agentID)
	if resolvedAgent == "" {
		resolvedAgent = strings.TrimSpace(os.Getenv("TODO_AGENT_ID"))
	}
	if resolvedAgent == "" {
		resolvedAgent = prefs.AgentID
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
		pinned: prefs.Pinned,
		prefs:  prefs,
	}, nil
}

// Startup is invoked by Wails when the desktop window is initialized.
func (a *App) Startup(ctx context.Context) {
	CleanupStaleUpdateFiles("")

	a.mu.Lock()
	a.ctx = ctx
	prefs := a.prefs
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		runtime.WindowSetAlwaysOnTop(ctx, prefs.Pinned)
		if prefs.MiniMode {
			runtime.WindowSetMinSize(ctx, miniWindowMinWidth, miniWindowMinHeight)
			runtime.WindowSetSize(ctx, prefs.WindowWidth, prefs.WindowHeight)
		} else {
			runtime.WindowSetMinSize(ctx, normalWindowMinWidth, normalWindowMinHeight)
			if prefs.HasBounds {
				runtime.WindowSetSize(ctx, prefs.WindowWidth, prefs.WindowHeight)
			}
		}
		if prefs.HasBounds {
			screens := getEffectiveScreens(ctx)
			if isWindowPositionValid(prefs.WindowX, prefs.WindowY, prefs.WindowWidth, prefs.WindowHeight, screens) {
				targetX, targetY := adjustWindowPositionForSet(prefs.WindowX, prefs.WindowY)
				runtime.WindowSetPosition(ctx, targetX, targetY)
			} else {
				runtime.WindowCenter(ctx)
			}
		}
		applyWindowTheme(ctx, prefs.Theme)
		if prefs.Opacity < 0.999 {
			_ = setWindowOpacity(windowTitle, prefs.Opacity)
		}

		// Start native system tray (Windows bottom-right tray / macOS menu bar).
		if tc := startPlatformTray(a); tc != nil {
			a.mu.Lock()
			a.tray = tc
			a.mu.Unlock()
			a.trayActive.Store(true)
			go a.refreshTrayTooltip()
		}

		// Ensure the sticky note surfaces clearly on initial launch and applies
		// its branded Taskbar/Alt+Tab icon once the HWND is visible.
		go func() {
			time.Sleep(120 * time.Millisecond)
			a.refreshWindowIcon()
			bringWindowToFront(windowTitle)
		}()
	}
	a.startWatcher(ctx)
}

func (a *App) refreshWindowIcon() {
	a.mu.Lock()
	tc := a.tray
	a.mu.Unlock()
	if tc != nil {
		tc.RefreshWindowIcon()
	}
}

func (a *App) stopTray() {
	a.mu.Lock()
	tc := a.tray
	a.tray = nil
	a.mu.Unlock()
	a.trayActive.Store(false)
	if tc != nil {
		tc.Stop()
	}
}

func (a *App) refreshTrayTooltip() {
	a.mu.Lock()
	tc := a.tray
	st := a.store
	a.mu.Unlock()
	if tc == nil || st == nil {
		return
	}
	projects, err := st.ListProjects(context.Background())
	if err != nil {
		return
	}
	active, waiting := 0, 0
	for _, p := range projects {
		active += p.OpenCount + p.WaitingCount + p.InProgressCount
		waiting += p.WaitingCount
	}
	var tip string
	switch {
	case active == 0:
		tip = "Agent Todo — 当前暂无未完成待办 · 单击显示/隐藏"
	case waiting > 0:
		tip = fmt.Sprintf("Agent Todo — %d 项未完成（%d 待确认）· 单击显示/隐藏", active, waiting)
	default:
		tip = fmt.Sprintf("Agent Todo — %d 项未完成 · 单击显示/隐藏", active)
	}
	tc.SetTooltip(tip)
}

// ShowAndFocus restores the sticky-note window from tray/minimized state and
// reliably surfaces it above other applications.
func (a *App) ShowAndFocus() {
	a.mu.Lock()
	ctx := a.ctx
	pinned := a.pinned
	prefs := a.prefs
	a.mu.Unlock()
	if !hasWailsFrontend(ctx) {
		return
	}

	a.windowHidden.Store(false)
	runtime.WindowUnminimise(ctx)
	runtime.WindowShow(ctx)

	screens := getEffectiveScreens(ctx)
	if len(screens) > 0 {
		x, y := runtime.WindowGetPosition(ctx)
		w, h := runtime.WindowGetSize(ctx)
		if !isWindowPositionValid(x, y, w, h, screens) {
			runtime.WindowCenter(ctx)
		}
	}

	// Briefly pulse always-on-top when unpinned so Windows reliably surfaces the
	// sticky note above full-screen IDEs/browsers even under foreground lock.
	if !pinned {
		runtime.WindowSetAlwaysOnTop(ctx, true)
		runtime.WindowSetAlwaysOnTop(ctx, false)
	} else {
		runtime.WindowSetAlwaysOnTop(ctx, true)
	}
	a.refreshWindowIcon()
	bringWindowToFront(windowTitle)
	if prefs.Opacity < 0.999 {
		_ = setWindowOpacity(windowTitle, prefs.Opacity)
	}
	if hasWailsEvents(ctx) {
		runtime.EventsEmit(ctx, "todos:updated", int64(0))
	}
}

// HideToTray saves current window bounds and tucks the sticky note into the
// bottom-right system tray (or macOS menu bar), showing a one-time notice.
func (a *App) HideToTray() {
	a.mu.Lock()
	ctx := a.ctx
	tc := a.tray
	a.mu.Unlock()
	if !hasWailsFrontend(ctx) {
		return
	}
	_, _ = a.SaveWindowBounds()
	if !a.trayActive.Load() {
		runtime.WindowMinimise(ctx)
		return
	}
	a.windowHidden.Store(true)
	runtime.WindowHide(ctx)
	if tc != nil && a.trayNotified.CompareAndSwap(false, true) {
		tc.ShowBalloon("Agent Todo 已缩小到右下角托盘", "单击托盘图标或再次双击软件即可弹出，右键托盘可重启或彻底退出。")
	}
}

// ToggleWindowFromTray surfaces the window when hidden/backgrounded, or tucks
// it back into the tray when it is already the active foreground window.
func (a *App) ToggleWindowFromTray() {
	if a.windowHidden.Load() || !isWindowVisibleAndForeground(windowTitle) {
		a.ShowAndFocus()
		return
	}
	a.HideToTray()
}

// TogglePinnedFromTray toggles always-on-top from the system tray menu and syncs the UI.
func (a *App) TogglePinnedFromTray() {
	a.mu.Lock()
	nextPinned := !a.pinned
	ctx := a.ctx
	a.mu.Unlock()
	a.SetAlwaysOnTop(nextPinned)
	if hasWailsEvents(ctx) {
		runtime.EventsEmit(ctx, "prefs:updated", a.GetPreferences())
	}
}

// ToggleMiniModeFromTray toggles mini sticky mode from the system tray menu and syncs the UI.
func (a *App) ToggleMiniModeFromTray() {
	cur := a.GetPreferences()
	updated := a.SetMiniMode(!cur.MiniMode)
	a.ShowAndFocus()
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if hasWailsEvents(ctx) {
		runtime.EventsEmit(ctx, "prefs:updated", updated)
	}
}

// ShowAndCheckUpdates brings the sticky note to front and opens the GitHub update panel.
func (a *App) ShowAndCheckUpdates() {
	a.ShowAndFocus()
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if hasWailsEvents(ctx) {
		runtime.EventsEmit(ctx, "tray:check-update", true)
	}
}

// RestartApp spawns a fresh instance of Agent Todo (resolving back to the
// canonical executable if the running binary was hot-swapped aside) with
// --wait-pid so the new window surfaces smoothly once this process exits.
func (a *App) RestartApp() error {
	exePath, err := os.Executable()
	if err != nil || strings.TrimSpace(exePath) == "" {
		return fmt.Errorf("无法定位当前可执行文件路径: %w", err)
	}
	if resolved, evalErr := filepath.EvalSymlinks(exePath); evalErr == nil && resolved != "" {
		exePath = resolved
	}
	targetExe := resolveRestartExecutable(exePath)
	relaunchArgs := buildRelaunchArgs(os.Args[1:], os.Getpid())
	if err := spawnRelaunch(targetExe, relaunchArgs); err != nil {
		return fmt.Errorf("启动新实例失败: %w", err)
	}

	a.quitting.Store(true)
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		go func() {
			time.Sleep(120 * time.Millisecond)
			_, _ = a.SaveWindowBounds()
			a.stopTray()
			runtime.Quit(ctx)
		}()
	} else {
		_, _ = a.SaveWindowBounds()
		a.stopTray()
	}
	return nil
}

// QuitApp removes the system tray icon, persists window bounds, and exits cleanly.
func (a *App) QuitApp() {
	a.quitting.Store(true)
	_, _ = a.SaveWindowBounds()
	a.stopTray()

	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if hasWailsFrontend(ctx) {
		runtime.Quit(ctx)
	}
}

// OnSecondInstanceLaunch restores and surfaces the existing sticky-note window
// whenever a user opens todo-desktop a second time instead of letting WebView2
// fail with ERROR_BUSY (0x800700aa).
func (a *App) OnSecondInstanceLaunch(_ options.SecondInstanceData) {
	a.ShowAndFocus()
}

// BeforeClose intercepts window close to hide into the system tray while the
// tray is active, and exits cleanly when QuitApp or ApplyUpdate is invoked.
func (a *App) BeforeClose(ctx context.Context) bool {
	a.mu.Lock()
	if a.ctx == nil && ctx != nil {
		a.ctx = ctx
	}
	a.mu.Unlock()

	if !a.quitting.Load() && a.trayActive.Load() {
		a.HideToTray()
		return true
	}

	_, _ = a.SaveWindowBounds()
	a.stopTray()
	return false
}

// Shutdown stops the tray icon, background SQLite data_version watcher, and closes the store.
func (a *App) Shutdown(ctx context.Context) {
	a.stopTray()
	a.stopWatcher()
	if a.store != nil {
		_ = a.store.Close()
	}
}

// Close releases tray, watcher, and store resources cleanly (useful in tests).
func (a *App) Close() error {
	a.stopTray()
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
	if a.trayActive.Load() {
		go a.refreshTrayTooltip()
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
	projects = a.mergeSavedProjects(projects)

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

	agents, err := a.store.ListAgents(ctx, activeKey)
	if err != nil {
		return InitialState{}, err
	}
	if agents == nil {
		agents = make([]core.AgentProfile, 0)
	}

	a.mu.Lock()
	pinned := a.pinned
	prefs := a.prefs
	a.mu.Unlock()

	return InitialState{
		DefaultProjectKey:  activeKey,
		DefaultProjectName: activeName,
		Projects:           projects,
		Todos:              todos,
		Agents:             agents,
		Pinned:             pinned,
		Prefs:              prefs,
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

// ListProjects returns aggregated Todo counts across all tracked and saved projects.
func (a *App) ListProjects() ([]core.ProjectSummary, error) {
	projects, err := a.store.ListProjects(a.opContext())
	if err != nil {
		return nil, err
	}
	return a.mergeSavedProjects(projects), nil
}

func (a *App) mergeSavedProjects(projects []core.ProjectSummary) []core.ProjectSummary {
	if projects == nil {
		projects = make([]core.ProjectSummary, 0)
	}
	a.mu.Lock()
	saved := append([]string(nil), a.prefs.SavedProjects...)
	a.mu.Unlock()

	if len(saved) == 0 {
		return projects
	}

	seen := make(map[string]bool, len(projects))
	for _, p := range projects {
		seen[p.ProjectKey] = true
	}
	for _, raw := range saved {
		pk := core.CanonicalizePath(raw)
		if pk == "" || seen[pk] {
			continue
		}
		seen[pk] = true
		projects = append(projects, core.ProjectSummary{
			ProjectKey:  pk,
			ProjectName: filepath.Base(filepath.FromSlash(pk)),
		})
	}
	return projects
}

// AddProjectPath validates and resolves rawPath (git-root normalized), adds it to
// persisted SavedProjects so it appears in the desktop project switcher immediately,
// and returns its ProjectSummary.
func (a *App) AddProjectPath(rawPath string) (core.ProjectSummary, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return core.ProjectSummary{}, fmt.Errorf("项目路径不能为空")
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		return core.ProjectSummary{}, fmt.Errorf("找不到目录 %q: %w", trimmed, err)
	}
	if !info.IsDir() {
		trimmed = filepath.Dir(trimmed)
	}

	pk, pn, err := core.ResolveProjectKey(trimmed)
	if err != nil {
		return core.ProjectSummary{}, fmt.Errorf("解析项目目录失败: %w", err)
	}

	a.mu.Lock()
	next := a.prefs
	exists := false
	for _, existing := range next.SavedProjects {
		if core.CanonicalizePath(existing) == pk {
			exists = true
			break
		}
	}
	if !exists {
		next.SavedProjects = append(next.SavedProjects, pk)
	}
	next.LastProjectKey = pk
	if saved, saveErr := SaveDesktopPrefs(a.store.DBPath(), next); saveErr == nil {
		a.prefs = saved
	} else {
		a.prefs = NormalizeDesktopPrefs(next)
	}
	a.mu.Unlock()

	projects, err := a.ListProjects()
	if err == nil {
		for _, p := range projects {
			if p.ProjectKey == pk {
				a.emitUpdated(time.Now().UnixNano())
				return p, nil
			}
		}
	}
	a.emitUpdated(time.Now().UnixNano())
	return core.ProjectSummary{ProjectKey: pk, ProjectName: pn}, nil
}

// PickProjectDirectory opens the native OS directory picker and adds the chosen
// project folder to the desktop sticky-note project list. Returns an empty
// ProjectSummary without error when the user cancels the dialog.
func (a *App) PickProjectDirectory() (core.ProjectSummary, error) {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if !hasWailsFrontend(ctx) {
		return core.ProjectSummary{}, fmt.Errorf("当前环境不支持原生文件夹选择器，请使用输入路径添加")
	}
	dir, err := runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{
		Title: "选择要添加的项目文件夹",
	})
	if err != nil {
		return core.ProjectSummary{}, err
	}
	if strings.TrimSpace(dir) == "" {
		return core.ProjectSummary{}, nil
	}
	return a.AddProjectPath(dir)
}

// MoveTodoProject relocates a Todo and its audit events to targetProjectPath.
func (a *App) MoveTodoProject(id, targetProjectPath, agentID string, expectedVersion int64, force bool) (core.Todo, error) {
	todo, err := a.store.MoveTodoProject(a.opContext(), store.MoveTodoProjectInput{
		ID:              id,
		ProjectPath:     targetProjectPath,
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
	return a.CreateTodoWithStatus(projectKey, title, notes, agentID, ownerAgent, "")
}

// CreateTodoWithStatus creates a new Todo item with an optional explicit initial status
// (open, waiting, or in_progress) while preserving immutable created_by.
func (a *App) CreateTodoWithStatus(project, title, notes, writerAgent, ownerAgent, status string) (core.Todo, error) {
	pk := strings.TrimSpace(project)
	if pk == "" {
		pk = a.defaultProjectKey
	}
	var parsedStatus core.TodoStatus
	if strings.TrimSpace(status) != "" {
		var err error
		parsedStatus, err = core.ParseStatus(status)
		if err != nil {
			return core.Todo{}, err
		}
	}
	actor := a.resolveActor(writerAgent)
	todo, err := a.store.CreateTodo(a.opContext(), store.CreateTodoInput{
		ProjectKey: pk,
		Title:      title,
		Notes:      notes,
		Status:     parsedStatus,
		OwnerAgent: ownerAgent,
		AgentID:    actor,
	})
	if err != nil {
		return core.Todo{}, err
	}
	a.emitUpdated(todo.Version)
	return todo, nil
}

// DeleteTodo permanently removes a Todo (and its cascaded audit events) with
// ownership and optional optimistic version verification.
func (a *App) DeleteTodo(id, agentID string, expectedVersion int64, force bool) error {
	if err := a.store.DeleteTodo(a.opContext(), store.DeleteTodoInput{
		ID:              id,
		AgentID:         a.resolveActor(agentID),
		ExpectedVersion: expectedVersion,
		Force:           force,
	}); err != nil {
		return err
	}
	a.emitUpdated(time.Now().UnixNano())
	return nil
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

// ListAgents returns all automatically discovered agents and their user-defined remarks.
func (a *App) ListAgents(projectKey string) ([]core.AgentProfile, error) {
	pk := strings.TrimSpace(projectKey)
	if pk == "" {
		pk = a.defaultProjectKey
	}
	agents, err := a.store.ListAgents(a.opContext(), pk)
	if err != nil {
		return nil, err
	}
	if agents == nil {
		return make([]core.AgentProfile, 0), nil
	}
	return agents, nil
}

// SetAgentRemark sets or clears a human-readable remark for agentID and notifies the UI.
func (a *App) SetAgentRemark(agentID, remark string) (core.AgentProfile, error) {
	profile, err := a.store.SetAgentRemark(a.opContext(), agentID, remark)
	if err != nil {
		return core.AgentProfile{}, err
	}
	a.emitUpdated(time.Now().UnixNano())
	return profile, nil
}

// DeleteAgent removes an agent profile row from SQLite and notifies the UI.
func (a *App) DeleteAgent(agentID string) error {
	if err := a.store.DeleteAgent(a.opContext(), agentID); err != nil {
		return err
	}
	a.emitUpdated(time.Now().UnixNano())
	return nil
}

// PruneAgents cleans up unreferenced agent entries that have no remark and no todos.
func (a *App) PruneAgents() (int64, error) {
	removed, err := a.store.PruneUnreferencedAgents(a.opContext())
	if err != nil {
		return 0, err
	}
	if removed > 0 {
		a.emitUpdated(time.Now().UnixNano())
	}
	return removed, nil
}

// GetPreferences returns the currently loaded desktop preferences.
func (a *App) GetPreferences() DesktopPrefs {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.prefs
}

// SavePreferences persists updated desktop preferences atomically to desktop-prefs.json.
func (a *App) SavePreferences(prefs DesktopPrefs) (DesktopPrefs, error) {
	a.mu.Lock()
	cur := a.prefs
	ctx := a.ctx
	if !prefs.HasBounds && cur.HasBounds {
		prefs.WindowX = cur.WindowX
		prefs.WindowY = cur.WindowY
		prefs.WindowWidth = cur.WindowWidth
		prefs.WindowHeight = cur.WindowHeight
		prefs.ExpandedWidth = cur.ExpandedWidth
		prefs.ExpandedHeight = cur.ExpandedHeight
		prefs.HasBounds = cur.HasBounds
	}
	if len(prefs.SavedProjects) == 0 && len(cur.SavedProjects) > 0 {
		prefs.SavedProjects = append([]string(nil), cur.SavedProjects...)
	}
	saved, err := SaveDesktopPrefs(a.store.DBPath(), prefs)
	if err != nil {
		a.mu.Unlock()
		return cur, err
	}
	a.prefs = saved
	a.pinned = saved.Pinned
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		if saved.Pinned != cur.Pinned {
			runtime.WindowSetAlwaysOnTop(ctx, saved.Pinned)
		}
		if saved.Theme != cur.Theme {
			applyWindowTheme(ctx, saved.Theme)
		}
		if saved.Opacity != cur.Opacity {
			_ = setWindowOpacity(windowTitle, saved.Opacity)
		}
	}
	return saved, nil
}

// SaveWindowBounds snapshots the current non-minimized window position and size.
func (a *App) SaveWindowBounds() (DesktopPrefs, error) {
	a.mu.Lock()
	ctx := a.ctx
	cur := a.prefs
	a.mu.Unlock()

	if !hasWailsFrontend(ctx) || runtime.WindowIsMinimised(ctx) {
		return cur, nil
	}

	x, y := runtime.WindowGetPosition(ctx)
	w, h := runtime.WindowGetSize(ctx)
	if w <= 0 || h <= 0 || x <= -10000 || y <= -10000 {
		return cur, nil
	}

	a.mu.Lock()
	next := a.prefs
	next.WindowX = x
	next.WindowY = y
	next.WindowWidth = w
	next.WindowHeight = h
	next.HasBounds = true
	if !next.MiniMode && w >= normalWindowMinWidth && h >= normalWindowMinHeight {
		next.ExpandedWidth = w
		next.ExpandedHeight = h
	}
	saved, err := SaveDesktopPrefs(a.store.DBPath(), next)
	if err == nil {
		a.prefs = saved
	}
	a.mu.Unlock()
	return saved, err
}

// SetMiniMode toggles compact sticky-note mode, adjusting minimum window size and dimensions.
func (a *App) SetMiniMode(mini bool) DesktopPrefs {
	a.mu.Lock()
	ctx := a.ctx
	next := a.prefs
	a.mu.Unlock()

	if hasWailsFrontend(ctx) && !runtime.WindowIsMinimised(ctx) {
		curW, curH := runtime.WindowGetSize(ctx)
		curX, curY := runtime.WindowGetPosition(ctx)
		if !next.MiniMode && mini && curW >= normalWindowMinWidth && curH >= normalWindowMinHeight {
			next.ExpandedWidth = curW
			next.ExpandedHeight = curH
		}
		if curX > -10000 && curY > -10000 {
			next.WindowX = curX
			next.WindowY = curY
			next.HasBounds = true
		}
	}

	next.MiniMode = mini
	if mini {
		targetW := next.ExpandedWidth
		if targetW <= 0 || targetW > defaultExpandedWidth {
			targetW = miniWindowDefaultWidth
		}
		if targetW < miniWindowMinWidth {
			targetW = miniWindowMinWidth
		}
		next.WindowWidth = targetW
		next.WindowHeight = miniWindowDefaultHeight
	} else {
		if next.ExpandedWidth < normalWindowMinWidth {
			next.ExpandedWidth = defaultExpandedWidth
		}
		if next.ExpandedHeight < normalWindowMinHeight {
			next.ExpandedHeight = defaultExpandedHeight
		}
		next.WindowWidth = next.ExpandedWidth
		next.WindowHeight = next.ExpandedHeight
	}

	a.mu.Lock()
	saved, err := SaveDesktopPrefs(a.store.DBPath(), next)
	if err == nil {
		a.prefs = saved
	} else {
		saved = NormalizeDesktopPrefs(next)
		a.prefs = saved
	}
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		if mini {
			runtime.WindowSetMinSize(ctx, miniWindowMinWidth, miniWindowMinHeight)
			runtime.WindowSetSize(ctx, saved.WindowWidth, saved.WindowHeight)
		} else {
			runtime.WindowSetSize(ctx, saved.WindowWidth, saved.WindowHeight)
			runtime.WindowSetMinSize(ctx, normalWindowMinWidth, normalWindowMinHeight)
		}
	}
	return saved
}

// SetWindowOpacity clamps opacity to [0.65, 1.0], persists it, and applies native window alpha on Windows.
func (a *App) SetWindowOpacity(opacity float64) DesktopPrefs {
	a.mu.Lock()
	ctx := a.ctx
	next := a.prefs
	next.Opacity = ClampOpacity(opacity)
	saved, err := SaveDesktopPrefs(a.store.DBPath(), next)
	if err == nil {
		a.prefs = saved
	} else {
		saved = NormalizeDesktopPrefs(next)
		a.prefs = saved
	}
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		_ = setWindowOpacity(windowTitle, saved.Opacity)
	}
	return saved
}

// SetTheme updates and persists the desktop sticky-note theme ("paper" or "obsidian").
func (a *App) SetTheme(theme string) DesktopPrefs {
	a.mu.Lock()
	ctx := a.ctx
	next := a.prefs
	next.Theme = NormalizeTheme(theme)
	saved, err := SaveDesktopPrefs(a.store.DBPath(), next)
	if err == nil {
		a.prefs = saved
	} else {
		saved = NormalizeDesktopPrefs(next)
		a.prefs = saved
	}
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		applyWindowTheme(ctx, saved.Theme)
	}
	return saved
}

func applyWindowTheme(ctx context.Context, theme string) {
	if NormalizeTheme(theme) == "obsidian" {
		runtime.WindowSetDarkTheme(ctx)
		runtime.WindowSetBackgroundColour(ctx, 22, 25, 32, 255)
		return
	}
	runtime.WindowSetLightTheme(ctx)
	runtime.WindowSetBackgroundColour(ctx, 251, 248, 241, 255)
}

// SetAlwaysOnTop toggles the sticky-note window always-on-top pin state.
func (a *App) SetAlwaysOnTop(pinned bool) bool {
	a.mu.Lock()
	a.pinned = pinned
	next := a.prefs
	next.Pinned = pinned
	if saved, err := SaveDesktopPrefs(a.store.DBPath(), next); err == nil {
		a.prefs = saved
	} else {
		a.prefs = next
	}
	ctx := a.ctx
	a.mu.Unlock()

	if hasWailsFrontend(ctx) {
		runtime.WindowSetAlwaysOnTop(ctx, pinned)
	}
	return pinned
}

// WindowMinimize tucks the desktop sticky-note window into the system tray
// (falling back to OS minimize when tray is unavailable).
func (a *App) WindowMinimize() {
	a.HideToTray()
}

// WindowClose tucks the desktop sticky-note window into the system tray when
// tray is active, or exits gracefully when running without tray.
func (a *App) WindowClose() {
	if a.trayActive.Load() {
		a.HideToTray()
		return
	}
	a.QuitApp()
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
