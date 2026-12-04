package main

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/kedaya/todo/internal/core"
	"github.com/kedaya/todo/internal/store"
)

func newDesktopTestTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		for i := 0; i < 25; i++ {
			if err := os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		_ = os.RemoveAll(dir)
	})
	return dir
}

func openTestApp(t *testing.T) *App {
	t.Helper()
	tmpDir := newDesktopTestTempDir(t)
	dbPath := filepath.Join(tmpDir, "desktop-test.db")
	projDir := filepath.Join(tmpDir, "sample-project")

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open(%s): %v", dbPath, err)
	}

	app, err := NewApp(st, projDir, "desktop:tester")
	if err != nil {
		_ = st.Close()
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Errorf("app.Close: %v", err)
		}
	})
	return app
}

func TestAppLifecycleCreateClaimConflictCompleteReopenEvents(t *testing.T) {
	app := openTestApp(t)

	initState, err := app.GetInitialState()
	if err != nil {
		t.Fatalf("GetInitialState: %v", err)
	}
	if initState.DefaultProjectKey == "" {
		t.Fatalf("expected non-empty DefaultProjectKey")
	}
	if !initState.Pinned {
		t.Fatalf("expected default Pinned=true")
	}
	if initState.AgentID != "desktop:tester" {
		t.Fatalf("AgentID = %q, want desktop:tester", initState.AgentID)
	}
	if initState.Version == "" || initState.IssuesURL == "" || initState.RepoURL == "" {
		t.Fatalf("expected non-empty app info in InitialState: %+v", initState)
	}

	appInfo := app.GetAppInfo()
	if appInfo.IssuesURL != initState.IssuesURL {
		t.Fatalf("GetAppInfo().IssuesURL = %q, want %q", appInfo.IssuesURL, initState.IssuesURL)
	}
	openedURL, err := app.OpenIssues()
	if err != nil {
		t.Fatalf("OpenIssues: %v", err)
	}
	if openedURL != appInfo.IssuesURL {
		t.Fatalf("OpenIssues returned %q, want %q", openedURL, appInfo.IssuesURL)
	}

	// Toggle pin safely without Wails GUI context.
	if pinned := app.SetAlwaysOnTop(false); pinned {
		t.Fatalf("SetAlwaysOnTop(false) returned true")
	}
	if pinned := app.SetAlwaysOnTop(true); !pinned {
		t.Fatalf("SetAlwaysOnTop(true) returned false")
	}

	// Create todo by writer agent-a.
	created, err := app.CreateTodo(initState.DefaultProjectKey, "Verify sticky-note timeline", "Check all 4 metadata fields", "", "agent-a")
	if err != nil {
		t.Fatalf("CreateTodo: %v", err)
	}
	if created.CreatedBy != "agent-a" {
		t.Fatalf("CreatedBy = %q, want agent-a", created.CreatedBy)
	}
	if created.OwnerAgent != "" {
		t.Fatalf("OwnerAgent = %q, want empty", created.OwnerAgent)
	}
	if created.CompletedAt != nil {
		t.Fatalf("CompletedAt = %v, want nil", created.CompletedAt)
	}

	// List todos.
	listed, err := app.ListTodos(initState.DefaultProjectKey, true, "")
	if err != nil {
		t.Fatalf("ListTodos: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("ListTodos returned %+v, want [%s]", listed, created.ID)
	}

	// Claim by agent-b.
	claimed, err := app.ClaimTodo(created.ID, "agent-b", created.Version, false)
	if err != nil {
		t.Fatalf("ClaimTodo: %v", err)
	}
	if claimed.OwnerAgent != "agent-b" || claimed.Status != core.StatusInProgress {
		t.Fatalf("ClaimTodo got owner=%q status=%q", claimed.OwnerAgent, claimed.Status)
	}

	// Conflict when agent-c tries to claim without force.
	if _, err := app.ClaimTodo(created.ID, "agent-c", claimed.Version, false); !errors.Is(err, core.ErrOwnerConflict) {
		t.Fatalf("ClaimTodo by agent-c error = %v, want ErrOwnerConflict", err)
	}

	// Update title/notes by owning agent-b (preserving immutable created_by).
	newTitle := "Verify sticky-note timeline (updated)"
	updated, err := app.UpdateTodo(UpdateTodoRequest{
		ID:              created.ID,
		AgentID:         "agent-b",
		Title:           &newTitle,
		ExpectedVersion: claimed.Version,
	})
	if err != nil {
		t.Fatalf("UpdateTodo: %v", err)
	}
	if updated.Title != newTitle || updated.CreatedBy != "agent-a" {
		t.Fatalf("UpdateTodo got title=%q created_by=%q", updated.Title, updated.CreatedBy)
	}

	// Complete by agent-b.
	done, err := app.CompleteTodo(created.ID, "agent-b", updated.Version, false)
	if err != nil {
		t.Fatalf("CompleteTodo: %v", err)
	}
	if done.Status != core.StatusDone || done.CompletedAt == nil {
		t.Fatalf("CompleteTodo got status=%q completed_at=%v", done.Status, done.CompletedAt)
	}

	// Reopen by agent-b.
	reopened, err := app.ReopenTodo(created.ID, "agent-b", done.Version, false)
	if err != nil {
		t.Fatalf("ReopenTodo: %v", err)
	}
	if reopened.Status != core.StatusOpen || reopened.CompletedAt != nil {
		t.Fatalf("ReopenTodo got status=%q completed_at=%v", reopened.Status, reopened.CompletedAt)
	}

	// Verify projects summary & events audit trail.
	projects, err := app.ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 1 || projects[0].TotalCount != 1 {
		t.Fatalf("ListProjects = %+v", projects)
	}

	events, err := app.ListEvents(created.ID)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 5 {
		t.Fatalf("len(events) = %d, want 5 (create, claim, update, complete, reopen)", len(events))
	}
}

func TestDesktopPrefsLoadSaveClampAndPersistence(t *testing.T) {
	tmpDir := newDesktopTestTempDir(t)
	dbPath := filepath.Join(tmpDir, "desktop-prefs.db")

	// Missing file returns defaults.
	def := LoadDesktopPrefs(dbPath)
	if def.Theme != "paper" || !def.Pinned || def.Opacity != 1.0 || def.ExpandedWidth != 420 || def.ExpandedHeight != 660 {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	// Corrupt JSON falls back cleanly.
	if err := os.WriteFile(PrefsPath(dbPath), []byte("{corrupt"), 0o644); err != nil {
		t.Fatalf("write corrupt prefs: %v", err)
	}
	if got := LoadDesktopPrefs(dbPath); got.Theme != "paper" || got.Opacity != 1.0 {
		t.Fatalf("corrupt fallback mismatch: %+v", got)
	}

	// Save clamps opacity and normalizes theme & bounds.
	saved, err := SaveDesktopPrefs(dbPath, DesktopPrefs{
		Theme:          "OBSIDIAN",
		Pinned:         false,
		MiniMode:       true,
		Opacity:        0.2,
		WindowX:        120,
		WindowY:        80,
		WindowWidth:    200, // below mini min 300 -> clamped to 300
		WindowHeight:   50,  // below mini min 110 -> clamped to 110
		ExpandedWidth:  500,
		ExpandedHeight: 720,
		AgentID:        "  desktop:custom  ",
		LastProjectKey: " /work/demo ",
		HasBounds:      true,
	})
	if err != nil {
		t.Fatalf("SaveDesktopPrefs: %v", err)
	}
	if saved.Theme != "obsidian" || saved.Pinned || !saved.MiniMode || saved.Opacity != 0.65 {
		t.Fatalf("unexpected saved prefs: %+v", saved)
	}
	if saved.WindowWidth != 300 || saved.WindowHeight != 110 || saved.AgentID != "desktop:custom" {
		t.Fatalf("unexpected clamped bounds/agent: %+v", saved)
	}

	// Clamp upper bound and NaN.
	if got := ClampOpacity(1.8); got != 1.0 {
		t.Fatalf("ClampOpacity(1.8) = %v, want 1.0", got)
	}
	if got := ClampOpacity(math.NaN()); got != 1.0 {
		t.Fatalf("ClampOpacity(NaN) = %v, want 1.0", got)
	}

	// Reload from disk.
	reloaded := LoadDesktopPrefs(dbPath)
	if !reflect.DeepEqual(reloaded, saved) {
		t.Fatalf("reloaded prefs %+v != saved %+v", reloaded, saved)
	}

	// Reload from disk with UTF-8 BOM prefix (e.g. PowerShell Set-Content -Encoding UTF8).
	withBOM, err := os.ReadFile(PrefsPath(dbPath))
	if err != nil {
		t.Fatalf("read saved prefs: %v", err)
	}
	bomPayload := append([]byte{0xEF, 0xBB, 0xBF}, withBOM...)
	if err := os.WriteFile(PrefsPath(dbPath), bomPayload, 0o644); err != nil {
		t.Fatalf("write BOM prefs: %v", err)
	}
	reloadedBOM := LoadDesktopPrefs(dbPath)
	if !reflect.DeepEqual(reloadedBOM, saved) {
		t.Fatalf("BOM reloaded prefs %+v != saved %+v", reloadedBOM, saved)
	}
}

func makeTestScreen(w, h int) runtime.Screen {
	var s runtime.Screen
	s.Size.Width = w
	s.Size.Height = h
	return s
}

func TestIsWindowPositionValid(t *testing.T) {
	single := []runtime.Screen{makeTestScreen(1920, 1080)}
	if !isWindowPositionValid(100, 100, 420, 660, single) {
		t.Fatal("expected (100,100) on 1920x1080 to be valid")
	}
	if isWindowPositionValid(2200, 100, 420, 660, single) {
		t.Fatal("expected off-screen right x=2200 to be invalid on single screen")
	}
	if isWindowPositionValid(-32000, -32000, 420, 660, single) {
		t.Fatal("expected Windows minimized -32000 sentinel to be invalid")
	}
	if isWindowPositionValid(100, 1060, 420, 660, single) {
		t.Fatal("expected bottom-clipped y=1060 to be invalid")
	}
	if isWindowPositionValid(100, 100, 420, 660, nil) {
		t.Fatal("expected empty screen list to be invalid")
	}

	multi := []runtime.Screen{
		makeTestScreen(1920, 1080),
		makeTestScreen(2560, 1440),
	}
	if !isWindowPositionValid(2100, 120, 420, 660, multi) {
		t.Fatal("expected secondary monitor coordinate (2100,120) to be valid on multi-screen")
	}
	if isWindowPositionValid(99999, 99999, 440, 680, single) {
		t.Fatal("expected extreme off-screen (99999,99999) to be invalid on single screen")
	}
	if isWindowPositionValid(99999, 99999, 440, 680, multi) {
		t.Fatal("expected extreme off-screen (99999,99999) to be invalid on multi-screen")
	}
	if !isWindowPositionValid(-100, 100, 420, 660, single) {
		t.Fatal("expected partially-visible left window x=-100 (320px visible) to be valid")
	}
	if isWindowPositionValid(-380, 100, 420, 660, single) {
		t.Fatal("expected mostly off-screen left window x=-380 (40px visible) to be invalid")
	}

	var physOnly runtime.Screen
	physOnly.PhysicalSize.Width = 2560
	physOnly.PhysicalSize.Height = 1392
	if !isWindowPositionValid(180, 140, 440, 680, []runtime.Screen{physOnly}) {
		t.Fatal("expected (180,140) on 2560x1392 PhysicalSize screen to be valid")
	}
}

func TestListMonitorRectsAndGetEffectiveScreens(t *testing.T) {
	rects := listMonitorRects()
	screens := getEffectiveScreens(context.Background())

	if goruntime.GOOS == "windows" {
		if len(rects) == 0 {
			t.Fatal("expected non-empty monitor rects on Windows")
		}
		hasPrimary := false
		for _, r := range rects {
			if r.Width <= 0 || r.Height <= 0 {
				t.Fatalf("expected positive monitor rect dimensions, got %+v", r)
			}
			if r.IsPrimary {
				hasPrimary = true
			}
		}
		if !hasPrimary {
			t.Fatalf("expected at least one primary monitor in %+v", rects)
		}
		if len(screens) != len(rects) {
			t.Fatalf("getEffectiveScreens count = %d, want %d", len(screens), len(rects))
		}
		if !isWindowPositionValid(180, 140, 440, 680, screens) {
			t.Fatalf("expected (180,140,440,680) to be valid on effective screens %+v", screens)
		}
		if isWindowPositionValid(99999, 99999, 440, 680, screens) {
			t.Fatalf("expected (99999,99999) to be invalid on effective screens %+v", screens)
		}
	} else {
		if len(rects) != 0 {
			t.Fatalf("expected empty monitor rects on %s, got %+v", goruntime.GOOS, rects)
		}
		if len(screens) != 0 {
			t.Fatalf("expected nil/empty effective screens without Wails context on %s, got %+v", goruntime.GOOS, screens)
		}
	}

	// Ensure nil context never panics.
	_ = getEffectiveScreens(nil)
}

func TestAppWaitingStatusDeleteAndPrefsMethods(t *testing.T) {
	app := openTestApp(t)
	initState, err := app.GetInitialState()
	if err != nil {
		t.Fatalf("GetInitialState: %v", err)
	}
	if initState.Prefs.Theme != "paper" || initState.Prefs.Opacity != 1.0 {
		t.Fatalf("unexpected initial prefs: %+v", initState.Prefs)
	}

	// CreateTodoWithStatus("waiting")
	waitTodo, err := app.CreateTodoWithStatus(initState.DefaultProjectKey, "Confirm release notes", "Need signoff", "agent-w", "", "waiting")
	if err != nil {
		t.Fatalf("CreateTodoWithStatus(waiting): %v", err)
	}
	if waitTodo.Status != core.StatusWaiting || waitTodo.CreatedBy != "agent-w" {
		t.Fatalf("unexpected waiting todo: %+v", waitTodo)
	}
	if _, err := app.CreateTodoWithStatus(initState.DefaultProjectKey, "Bad", "", "agent-w", "", "bogus"); err == nil {
		t.Fatal("expected error for invalid status")
	}

	// Claim waiting todo -> in_progress owned by agent-owner
	claimed, err := app.ClaimTodo(waitTodo.ID, "agent-owner", waitTodo.Version, false)
	if err != nil {
		t.Fatalf("ClaimTodo: %v", err)
	}
	if claimed.Status != core.StatusInProgress {
		t.Fatalf("ClaimTodo status = %q, want in_progress", claimed.Status)
	}

	// DeleteTodo checks ownership & CAS, then deletes with owner/force
	if err := app.DeleteTodo(waitTodo.ID, "agent-intruder", claimed.Version, false); !errors.Is(err, core.ErrOwnerConflict) {
		t.Fatalf("DeleteTodo intruder = %v, want ErrOwnerConflict", err)
	}
	if err := app.DeleteTodo(waitTodo.ID, "agent-owner", claimed.Version-1, false); !errors.Is(err, core.ErrVersionConflict) {
		t.Fatalf("DeleteTodo stale version = %v, want ErrVersionConflict", err)
	}
	if err := app.DeleteTodo(waitTodo.ID, "agent-owner", claimed.Version, false); err != nil {
		t.Fatalf("DeleteTodo owner: %v", err)
	}

	remaining, err := app.ListTodos(initState.DefaultProjectKey, true, "")
	if err != nil {
		t.Fatalf("ListTodos after delete: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected 0 remaining todos after delete, got %+v", remaining)
	}

	// Prefs bound methods (headless without Wails GUI context)
	pTheme := app.SetTheme("obsidian")
	if pTheme.Theme != "obsidian" {
		t.Fatalf("SetTheme = %+v", pTheme)
	}
	pOp := app.SetWindowOpacity(0.5)
	if pOp.Opacity != 0.65 {
		t.Fatalf("SetWindowOpacity(0.5) = %v, want clamped 0.65", pOp.Opacity)
	}
	pMini := app.SetMiniMode(true)
	if !pMini.MiniMode || pMini.WindowHeight != miniWindowDefaultHeight {
		t.Fatalf("SetMiniMode(true) = %+v", pMini)
	}
	pExp := app.SetMiniMode(false)
	if pExp.MiniMode || pExp.WindowWidth != pExp.ExpandedWidth || pExp.WindowHeight != pExp.ExpandedHeight {
		t.Fatalf("SetMiniMode(false) = %+v", pExp)
	}
	pSaved, err := app.SavePreferences(DesktopPrefs{
		Theme:          "paper",
		Pinned:         false,
		Opacity:        0.9,
		LastProjectKey: initState.DefaultProjectKey,
	})
	if err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}
	if pSaved.Theme != "paper" || pSaved.Pinned || pSaved.Opacity != 0.9 || pSaved.LastProjectKey != initState.DefaultProjectKey {
		t.Fatalf("unexpected SavePreferences result: %+v", pSaved)
	}
}

func TestAppBeforeCloseAndShutdownHeadless(t *testing.T) {
	tmpDir := newDesktopTestTempDir(t)
	dbPath := filepath.Join(tmpDir, "shutdown-test.db")
	projDir := filepath.Join(tmpDir, "proj")

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	app, err := NewApp(st, projDir, "desktop:tester")
	if err != nil {
		_ = st.Close()
		t.Fatalf("NewApp: %v", err)
	}

	if prevent := app.BeforeClose(context.Background()); prevent {
		t.Fatal("BeforeClose returned true, want false")
	}

	for i := 0; i < 5; i++ {
		_ = app.SetWindowOpacity(0.9)
		_ = app.SetWindowOpacity(1.0)
	}

	app.Shutdown(context.Background())

	if _, err := st.ListProjects(context.Background()); err == nil {
		t.Fatal("expected error listing projects after Shutdown closed store")
	}
}

func TestNewAppFallsBackToTrackedProjectWhenCWDEmpty(t *testing.T) {
	tmpDir := newDesktopTestTempDir(t)
	dbPath := filepath.Join(tmpDir, "fallback.db")
	trackedProj := filepath.Join(tmpDir, "tracked-repo")
	emptyCWD := filepath.Join(tmpDir, "empty-cwd")
	if err := os.MkdirAll(trackedProj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(emptyCWD, 0o755); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	if _, err := st.CreateTodo(context.Background(), store.CreateTodoInput{
		ProjectPath: trackedProj,
		Title:       "Real tracked task",
		AgentID:     "tester",
	}); err != nil {
		t.Fatalf("CreateTodo: %v", err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(emptyCWD); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	app, err := NewApp(st, "", "")
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	defer func() { _ = app.Close() }()

	wantKey, _, err := core.ResolveProjectKey(trackedProj)
	if err != nil {
		t.Fatal(err)
	}
	if app.defaultProjectKey != wantKey {
		t.Fatalf("defaultProjectKey = %q, want tracked project %q", app.defaultProjectKey, wantKey)
	}
}

func TestSingleInstanceID(t *testing.T) {
	if got := singleInstanceID(""); got != "ai.kedaya.agent-todo.desktop.v1" {
		t.Fatalf("default singleInstanceID = %q", got)
	}
	customA := singleInstanceID(filepath.Join(t.TempDir(), "a.db"))
	customB := singleInstanceID(filepath.Join(t.TempDir(), "b.db"))
	if customA == customB || customA == "ai.kedaya.agent-todo.desktop.v1" {
		t.Fatalf("expected distinct custom singleInstanceIDs, got %q and %q", customA, customB)
	}
}

func TestAppAgentRemarksAndForcedStatusSwitching(t *testing.T) {
	app := openTestApp(t)
	initState, err := app.GetInitialState()
	if err != nil {
		t.Fatalf("GetInitialState: %v", err)
	}

	created, err := app.CreateTodo(initState.DefaultProjectKey, "Status dropdown test", "", "antigravity:6b0be260-935d-401b-adc9-e536a702574a", "desktop:tester")
	if err != nil {
		t.Fatalf("CreateTodo: %v", err)
	}

	prof, err := app.SetAgentRemark("antigravity:6b0be260-935d-401b-adc9-e536a702574a", "桌面开发")
	if err != nil {
		t.Fatalf("SetAgentRemark: %v", err)
	}
	if prof.Remark != "桌面开发" {
		t.Fatalf("Remark = %q, want 桌面开发", prof.Remark)
	}

	agents, err := app.ListAgents(initState.DefaultProjectKey)
	if err != nil {
		t.Fatalf("ListAgents: %v", err)
	}
	found := false
	for _, a := range agents {
		if a.AgentID == "antigravity:6b0be260-935d-401b-adc9-e536a702574a" && a.Remark == "桌面开发" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("ListAgents missing remarked agent: %+v", agents)
	}

	// Desktop user freely switches status on another agent's todo via status dropdown (force=true).
	stDone := "done"
	doneTodo, err := app.UpdateTodo(UpdateTodoRequest{
		ID:              created.ID,
		AgentID:         "desktop:tester",
		Status:          &stDone,
		ExpectedVersion: created.Version,
		Force:           true,
	})
	if err != nil || doneTodo.Status != core.StatusDone || doneTodo.CompletedAt == nil {
		t.Fatalf("forced status -> done failed: err=%v todo=%+v", err, doneTodo)
	}

	// Release owner back to unclaimed while reopening to waiting.
	stWait := "waiting"
	emptyOwner := ""
	released, err := app.UpdateTodo(UpdateTodoRequest{
		ID:              created.ID,
		AgentID:         "desktop:tester",
		Status:          &stWait,
		OwnerAgent:      &emptyOwner,
		ExpectedVersion: doneTodo.Version,
		Force:           true,
	})
	if err != nil || released.Status != core.StatusWaiting || released.OwnerAgent != "" || released.CompletedAt != nil {
		t.Fatalf("release + waiting failed: err=%v todo=%+v", err, released)
	}
}

func TestAppSavedProjectsAndMoveTodoProject(t *testing.T) {
	app := openTestApp(t)
	initState, err := app.GetInitialState()
	if err != nil {
		t.Fatalf("GetInitialState: %v", err)
	}

	targetDir := filepath.Join(newDesktopTestTempDir(t), "target-workspace")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}

	added, err := app.AddProjectPath(targetDir)
	if err != nil {
		t.Fatalf("AddProjectPath: %v", err)
	}
	if added.ProjectName != "target-workspace" || added.ProjectKey == "" {
		t.Fatalf("unexpected AddProjectPath summary: %+v", added)
	}

	// Saved project appears in ListProjects even before it has any todos.
	projects, err := app.ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	foundTarget := false
	for _, p := range projects {
		if p.ProjectKey == added.ProjectKey {
			foundTarget = true
			break
		}
	}
	if !foundTarget {
		t.Fatalf("ListProjects missing added saved project %q: %+v", added.ProjectKey, projects)
	}

	// SavePreferences without SavedProjects must preserve existing SavedProjects.
	savedPrefs, err := app.SavePreferences(DesktopPrefs{
		Theme:          "obsidian",
		Pinned:         true,
		Opacity:        0.9,
		LastProjectKey: added.ProjectKey,
	})
	if err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}
	if len(savedPrefs.SavedProjects) != 1 || savedPrefs.SavedProjects[0] != added.ProjectKey {
		t.Fatalf("SavePreferences dropped SavedProjects: %+v", savedPrefs.SavedProjects)
	}

	// Create an owned todo under default project, then relocate it to targetDir.
	created, err := app.CreateTodo(initState.DefaultProjectKey, "Misplaced task", "Needs relocation", "antigravity:worker-move", "desktop:tester")
	if err != nil {
		t.Fatalf("CreateTodo: %v", err)
	}
	if _, err := app.MoveTodoProject(created.ID, targetDir, "desktop:tester", created.Version, false); !errors.Is(err, core.ErrOwnerConflict) {
		t.Fatalf("MoveTodoProject without force err = %v, want ErrOwnerConflict", err)
	}

	moved, err := app.MoveTodoProject(created.ID, targetDir, "desktop:tester", created.Version, true)
	if err != nil {
		t.Fatalf("MoveTodoProject(force=true): %v", err)
	}
	if moved.ProjectKey != added.ProjectKey || moved.ProjectName != "target-workspace" || moved.Version != created.Version+1 {
		t.Fatalf("unexpected moved todo: %+v", moved)
	}

	oldList, err := app.ListTodos(initState.DefaultProjectKey, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(oldList) != 0 {
		t.Fatalf("source project should have 0 todos after move, got %+v", oldList)
	}
	newList, err := app.ListTodos(added.ProjectKey, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(newList) != 1 || newList[0].ID != created.ID {
		t.Fatalf("target project todos = %+v, want [%s]", newList, created.ID)
	}

	events, err := app.ListEvents(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	hasMoveEvent := false
	for _, ev := range events {
		if ev.ProjectKey != added.ProjectKey {
			t.Fatalf("event %s project_key = %q, want %q", ev.EventID, ev.ProjectKey, added.ProjectKey)
		}
		if ev.Action == "move" {
			hasMoveEvent = true
		}
	}
	if !hasMoveEvent {
		t.Fatalf("expected move audit event in %+v", events)
	}

	targetAgents, err := app.ListAgents(added.ProjectKey)
	if err != nil {
		t.Fatal(err)
	}
	foundMovedOwner := false
	for _, a := range targetAgents {
		if a.AgentID == "antigravity:worker-move" {
			foundMovedOwner = true
			break
		}
	}
	if !foundMovedOwner {
		t.Fatalf("expected moved todo owner in target project agents, got %+v", targetAgents)
	}
}
