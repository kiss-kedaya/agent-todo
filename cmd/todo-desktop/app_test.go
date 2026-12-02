package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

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
