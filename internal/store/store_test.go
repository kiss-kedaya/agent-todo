package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kedaya/todo/internal/core"
)

func newStoreTestTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		// On Windows parallel -race runs, SQLite -wal/-shm files may briefly
		// linger in DELETE_PENDING right after Close(); drain removal with short
		// backoff before t.TempDir()'s RemoveAll runs.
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

func openTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	dbPath := filepath.Join(newStoreTestTempDir(t), "todos.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open(%s): %v", dbPath, err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return s, dbPath
}

func TestStoreLifecycleAndAntiMixup(t *testing.T) {
	ctx := context.Background()
	s, _ := openTestStore(t)
	projDir := t.TempDir()

	// 1. Create unclaimed todo by agent-alpha
	created, err := s.CreateTodo(ctx, CreateTodoInput{
		ProjectPath: projDir,
		Title:       "Implement WAL store",
		Notes:       "Initial note",
		AgentID:     "agent-alpha",
	})
	if err != nil {
		t.Fatalf("CreateTodo: %v", err)
	}
	if created.CreatedBy != "agent-alpha" {
		t.Fatalf("CreatedBy = %q, want agent-alpha", created.CreatedBy)
	}
	if created.OwnerAgent != "" {
		t.Fatalf("OwnerAgent = %q, want empty", created.OwnerAgent)
	}
	if created.Status != core.StatusOpen {
		t.Fatalf("Status = %q, want open", created.Status)
	}
	if created.CompletedAt != nil {
		t.Fatalf("CompletedAt = %v, want nil", *created.CompletedAt)
	}
	if created.Version != 1 {
		t.Fatalf("Version = %d, want 1", created.Version)
	}

	// 2. Claim by agent-beta
	claimed, err := s.ClaimTodo(ctx, ClaimTodoInput{
		ID:              created.ID,
		AgentID:         "agent-beta",
		ExpectedVersion: 1,
	})
	if err != nil {
		t.Fatalf("ClaimTodo: %v", err)
	}
	if claimed.CreatedBy != "agent-alpha" {
		t.Fatalf("CreatedBy mutated to %q", claimed.CreatedBy)
	}
	if claimed.OwnerAgent != "agent-beta" {
		t.Fatalf("OwnerAgent = %q, want agent-beta", claimed.OwnerAgent)
	}
	if claimed.Status != core.StatusInProgress {
		t.Fatalf("Status = %q, want in_progress", claimed.Status)
	}
	if claimed.Version != 2 {
		t.Fatalf("Version = %d, want 2", claimed.Version)
	}

	// 3. Stale version CAS check
	if _, err := s.UpdateTodo(ctx, UpdateTodoInput{
		ID:              created.ID,
		AgentID:         "agent-beta",
		ExpectedVersion: 1,
	}); !errors.Is(err, core.ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}

	// 4. Another agent cannot steal, update, complete, or reopen without Force
	if _, err := s.ClaimTodo(ctx, ClaimTodoInput{
		ID:      created.ID,
		AgentID: "agent-gamma",
	}); !errors.Is(err, core.ErrOwnerConflict) {
		t.Fatalf("ClaimTodo by non-owner got %v, want ErrOwnerConflict", err)
	}
	newTitle := "Hijacked"
	if _, err := s.UpdateTodo(ctx, UpdateTodoInput{
		ID:      created.ID,
		AgentID: "agent-gamma",
		Title:   &newTitle,
	}); !errors.Is(err, core.ErrOwnerConflict) {
		t.Fatalf("UpdateTodo by non-owner got %v, want ErrOwnerConflict", err)
	}
	if _, err := s.CompleteTodo(ctx, CompleteTodoInput{
		ID:      created.ID,
		AgentID: "agent-gamma",
	}); !errors.Is(err, core.ErrOwnerConflict) {
		t.Fatalf("CompleteTodo by non-owner got %v, want ErrOwnerConflict", err)
	}

	// 5. Owner updates notes
	updNotes := "Verified WAL & locks"
	updated, err := s.UpdateTodo(ctx, UpdateTodoInput{
		ID:              created.ID,
		AgentID:         "agent-beta",
		Notes:           &updNotes,
		ExpectedVersion: 2,
	})
	if err != nil {
		t.Fatalf("UpdateTodo: %v", err)
	}
	if updated.Notes != updNotes || updated.CreatedBy != "agent-alpha" || updated.Version != 3 {
		t.Fatalf("unexpected updated todo: %+v", updated)
	}

	// 6. Owner completes todo -> completed_at populated
	done, err := s.CompleteTodo(ctx, CompleteTodoInput{
		ID:              created.ID,
		AgentID:         "agent-beta",
		ExpectedVersion: 3,
	})
	if err != nil {
		t.Fatalf("CompleteTodo: %v", err)
	}
	if done.Status != core.StatusDone || done.CompletedAt == nil || *done.CompletedAt == "" {
		t.Fatalf("expected done with completed_at, got %+v", done)
	}
	if done.CreatedBy != "agent-alpha" {
		t.Fatalf("CreatedBy mutated on complete: %q", done.CreatedBy)
	}

	// 7. Reopen clears completed_at
	reopened, err := s.ReopenTodo(ctx, ReopenTodoInput{
		ID:              created.ID,
		AgentID:         "agent-beta",
		ExpectedVersion: done.Version,
	})
	if err != nil {
		t.Fatalf("ReopenTodo: %v", err)
	}
	if reopened.Status != core.StatusOpen || reopened.CompletedAt != nil {
		t.Fatalf("expected open with nil completed_at, got %+v", reopened)
	}

	// 8. Force claim override works when explicitly requested
	forced, err := s.ClaimTodo(ctx, ClaimTodoInput{
		ID:      created.ID,
		AgentID: "agent-gamma",
		Force:   true,
	})
	if err != nil {
		t.Fatalf("Force ClaimTodo: %v", err)
	}
	if forced.OwnerAgent != "agent-gamma" || forced.CreatedBy != "agent-alpha" {
		t.Fatalf("unexpected forced claim result: %+v", forced)
	}

	// 9. Audit events recorded in chronological order
	events, err := s.ListEvents(ctx, created.ID)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	wantActions := []string{"create", "claim", "update", "complete", "reopen", "claim"}
	if len(events) != len(wantActions) {
		t.Fatalf("got %d events, want %d", len(events), len(wantActions))
	}
	for i, want := range wantActions {
		if events[i].Action != want {
			t.Fatalf("event[%d].Action = %q, want %q", i, events[i].Action, want)
		}
	}
}

func TestTimelineOrderingFiltersAndProjectSummaries(t *testing.T) {
	ctx := context.Background()
	s, _ := openTestStore(t)
	projA := t.TempDir()
	projB := t.TempDir()

	t1, err := s.CreateTodo(ctx, CreateTodoInput{ProjectPath: projA, Title: "First", AgentID: "a1"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	t2, err := s.CreateTodo(ctx, CreateTodoInput{ProjectPath: projA, Title: "Second", AgentID: "a2", OwnerAgent: "a2"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	t3, err := s.CreateTodo(ctx, CreateTodoInput{ProjectPath: projA, Title: "Third", AgentID: "a1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CompleteTodo(ctx, CompleteTodoInput{ID: t2.ID, AgentID: "a2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTodo(ctx, CreateTodoInput{ProjectPath: projB, Title: "Other Project", AgentID: "b1"}); err != nil {
		t.Fatal(err)
	}

	keyA, _, err := core.ResolveProjectKey(projA)
	if err != nil {
		t.Fatal(err)
	}

	// Default IncludeDone=false excludes t2
	openOnly, err := s.ListTodos(ctx, ListTodosFilter{ProjectKey: keyA})
	if err != nil {
		t.Fatal(err)
	}
	if len(openOnly) != 2 || openOnly[0].ID != t1.ID || openOnly[1].ID != t3.ID {
		t.Fatalf("unexpected openOnly timeline: %+v", openOnly)
	}

	// IncludeDone=true returns all 3 in chronological order
	allA, err := s.ListTodos(ctx, ListTodosFilter{ProjectKey: keyA, IncludeDone: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(allA) != 3 || allA[0].ID != t1.ID || allA[1].ID != t2.ID || allA[2].ID != t3.ID {
		t.Fatalf("unexpected full timeline: %+v", allA)
	}

	// Project summaries
	projs, err := s.ListProjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(projs) != 2 {
		t.Fatalf("got %d projects, want 2", len(projs))
	}
}

func TestMultiAgentConcurrencyAndClaimRaceAcrossStores(t *testing.T) {
	ctx := context.Background()
	primary, dbPath := openTestStore(t)
	projDir := t.TempDir()
	projKey, _, err := core.ResolveProjectKey(projDir)
	if err != nil {
		t.Fatal(err)
	}

	// Open 8 independent Store handles pointing at the same SQLite DB to
	// simulate distinct AI client / desktop / CLI processes.
	const numAgents = 8
	stores := make([]*Store, numAgents)
	for i := 0; i < numAgents; i++ {
		st, err := Open(dbPath)
		if err != nil {
			t.Fatalf("Open store[%d]: %v", i, err)
		}
		stores[i] = st
		defer func(idx int) {
			if err := stores[idx].Close(); err != nil {
				t.Errorf("Close store[%d]: %v", idx, err)
			}
		}(i)
	}

	// Phase A: Concurrent writes from all 8 agents (5 todos each = 40 todos).
	const perAgent = 5
	var wg sync.WaitGroup
	for i := 0; i < numAgents; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			agentID := fmt.Sprintf("agent-%d", idx)
			st := stores[idx]
			for j := 0; j < perAgent; j++ {
				created, err := st.CreateTodo(ctx, CreateTodoInput{
					ProjectPath: projDir,
					Title:       fmt.Sprintf("Task %d-%d", idx, j),
					AgentID:     agentID,
					OwnerAgent:  agentID,
				})
				if err != nil {
					t.Errorf("agent %s CreateTodo %d: %v", agentID, j, err)
					return
				}
				// Attempt cross-agent tamper by neighboring agent (must be rejected)
				otherAgent := fmt.Sprintf("agent-%d", (idx+1)%numAgents)
				if _, err := stores[(idx+1)%numAgents].CompleteTodo(ctx, CompleteTodoInput{
					ID:      created.ID,
					AgentID: otherAgent,
				}); !errors.Is(err, core.ErrOwnerConflict) {
					t.Errorf("expected ErrOwnerConflict for cross-agent complete, got %v", err)
				}

				if j%2 == 0 {
					if _, err := st.CompleteTodo(ctx, CompleteTodoInput{
						ID:      created.ID,
						AgentID: agentID,
					}); err != nil {
						t.Errorf("agent %s CompleteTodo %s: %v", agentID, created.ID, err)
					}
				}
			}
		}(i)
	}
	wg.Wait()

	all, err := primary.ListTodos(ctx, ListTodosFilter{ProjectKey: projKey, IncludeDone: true})
	if err != nil {
		t.Fatalf("ListTodos: %v", err)
	}
	if len(all) != numAgents*perAgent {
		t.Fatalf("got %d todos, want %d (lost records!)", len(all), numAgents*perAgent)
	}
	for _, td := range all {
		if td.CreatedBy == "" || td.CreatedBy != td.OwnerAgent {
			t.Fatalf("cross-agent contamination detected: %+v", td)
		}
		if td.Status == core.StatusDone && td.CompletedAt == nil {
			t.Fatalf("done todo missing completed_at: %+v", td)
		}
		if td.Status != core.StatusDone && td.CompletedAt != nil {
			t.Fatalf("incomplete todo has non-nil completed_at: %+v", td)
		}
	}

	// Phase B: Claim race — all 8 independent Store instances race to claim 1 unclaimed todo.
	raceTodo, err := primary.CreateTodo(ctx, CreateTodoInput{
		ProjectPath: projDir,
		Title:       "Contended single task",
		AgentID:     "coordinator",
	})
	if err != nil {
		t.Fatalf("CreateTodo race target: %v", err)
	}

	dvBefore, err := primary.DataVersion(ctx)
	if err != nil {
		t.Fatalf("DataVersion before: %v", err)
	}

	var winners atomic.Int32
	var conflicts atomic.Int32
	var winnerID sync.Map
	startGate := make(chan struct{})

	for i := 0; i < numAgents; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startGate
			agentID := fmt.Sprintf("racer-%d", idx)
			_, err := stores[idx].ClaimTodo(ctx, ClaimTodoInput{
				ID:      raceTodo.ID,
				AgentID: agentID,
			})
			if err == nil {
				winners.Add(1)
				winnerID.Store("winner", agentID)
				return
			}
			if errors.Is(err, core.ErrOwnerConflict) || errors.Is(err, core.ErrVersionConflict) {
				conflicts.Add(1)
				return
			}
			t.Errorf("unexpected claim error for %s: %v", agentID, err)
		}(i)
	}
	close(startGate)
	wg.Wait()

	if w := winners.Load(); w != 1 {
		t.Fatalf("expected exactly 1 claim race winner, got %d", w)
	}
	if c := conflicts.Load(); c != numAgents-1 {
		t.Fatalf("expected %d claim conflicts, got %d", numAgents-1, c)
	}

	finalTarget, err := primary.GetTodo(ctx, raceTodo.ID)
	if err != nil {
		t.Fatalf("GetTodo race target: %v", err)
	}
	wVal, _ := winnerID.Load("winner")
	if finalTarget.OwnerAgent != wVal.(string) {
		t.Fatalf("stored owner_agent %q != winner %q", finalTarget.OwnerAgent, wVal)
	}
	if finalTarget.CreatedBy != "coordinator" {
		t.Fatalf("created_by mutated from coordinator to %q", finalTarget.CreatedBy)
	}

	dvAfter, err := primary.DataVersion(ctx)
	if err != nil {
		t.Fatalf("DataVersion after: %v", err)
	}
	if dvAfter == dvBefore {
		t.Fatalf("expected PRAGMA data_version to change after external store write (before=%d, after=%d)", dvBefore, dvAfter)
	}
}

func TestLegacyThreeStatusMigrationPreservesTodosAndEvents(t *testing.T) {
	ctx := context.Background()
	tmpDir := newStoreTestTempDir(t)
	dbPath := filepath.Join(tmpDir, "legacy.db")

	// Seed a legacy 3-status SQLite DB without 'waiting' in CHECK constraint.
	legacyDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open legacy: %v", err)
	}
	_, err = legacyDB.ExecContext(ctx, `
PRAGMA foreign_keys = ON;
CREATE TABLE todos (
	id TEXT PRIMARY KEY,
	project_key TEXT NOT NULL,
	project_name TEXT NOT NULL,
	title TEXT NOT NULL,
	notes TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL CHECK(status IN ('open', 'in_progress', 'done')),
	created_by TEXT NOT NULL,
	owner_agent TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	completed_at TEXT NULL,
	version INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX idx_todos_project_created ON todos(project_key, created_at, id);
CREATE INDEX idx_todos_project_status ON todos(project_key, status);

CREATE TABLE todo_events (
	event_id TEXT PRIMARY KEY,
	todo_id TEXT NOT NULL,
	project_key TEXT NOT NULL,
	actor_agent TEXT NOT NULL,
	action TEXT NOT NULL,
	prev_owner TEXT NOT NULL DEFAULT '',
	new_owner TEXT NOT NULL DEFAULT '',
	prev_status TEXT NOT NULL DEFAULT '',
	new_status TEXT NOT NULL DEFAULT '',
	detail TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	FOREIGN KEY (todo_id) REFERENCES todos(id) ON DELETE CASCADE
);

INSERT INTO todos (id, project_key, project_name, title, notes, status, created_by, owner_agent, created_at, updated_at, completed_at, version)
VALUES ('td_legacy_1', '/work/demo', 'demo', 'Legacy task', 'keep me', 'in_progress', 'claude-1', 'claude-1', '2026-12-01T10:00:00.000000Z', '2026-12-01T10:01:00.000000Z', NULL, 2);

INSERT INTO todo_events (event_id, todo_id, project_key, actor_agent, action, prev_owner, new_owner, prev_status, new_status, detail, created_at)
VALUES
	('ev_legacy_1', 'td_legacy_1', '/work/demo', 'claude-1', 'create', '', '', '', 'open', 'Legacy task', '2026-12-01T10:00:00.000000Z'),
	('ev_legacy_2', 'td_legacy_1', '/work/demo', 'claude-1', 'claim', '', 'claude-1', 'open', 'in_progress', 'force=false', '2026-12-01T10:01:00.000000Z');
`)
	if err != nil {
		_ = legacyDB.Close()
		t.Fatalf("seed legacy DB: %v", err)
	}
	if err := legacyDB.Close(); err != nil {
		t.Fatalf("close legacy DB: %v", err)
	}

	// Open with Store -> should migrate CHECK constraint without wiping todo_events!
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open migrated store: %v", err)
	}
	defer func() { _ = st.Close() }()

	gotTodo, err := st.GetTodo(ctx, "td_legacy_1")
	if err != nil {
		t.Fatalf("GetTodo legacy item after migration: %v", err)
	}
	if gotTodo.Title != "Legacy task" || gotTodo.Version != 2 || gotTodo.OwnerAgent != "claude-1" {
		t.Fatalf("migrated todo corrupted: %+v", gotTodo)
	}

	events, err := st.ListEvents(ctx, "td_legacy_1")
	if err != nil {
		t.Fatalf("ListEvents after migration: %v", err)
	}
	if len(events) != 2 || events[0].EventID != "ev_legacy_1" || events[1].EventID != "ev_legacy_2" {
		t.Fatalf("todo_events lost or altered during migration: %+v", events)
	}

	// Confirm 'waiting' is now accepted on migrated table.
	waitingTodo, err := st.CreateTodo(ctx, CreateTodoInput{
		ProjectKey: "/work/demo",
		Title:      "Needs confirmation",
		Status:     core.StatusWaiting,
		AgentID:    "claude-1",
	})
	if err != nil {
		t.Fatalf("CreateTodo(waiting) on migrated DB: %v", err)
	}
	if waitingTodo.Status != core.StatusWaiting {
		t.Fatalf("Status = %q, want waiting", waitingTodo.Status)
	}

	// Re-open store to verify migration is idempotent.
	if err := st.Close(); err != nil {
		t.Fatalf("Close first store: %v", err)
	}
	st2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Re-open migrated store: %v", err)
	}
	defer func() { _ = st2.Close() }()

	var schemaSQL string
	if err := st2.db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type='table' AND name='todos';`).Scan(&schemaSQL); err != nil {
		t.Fatalf("inspect schema after reopen: %v", err)
	}
	if !strings.Contains(strings.ToLower(schemaSQL), "'waiting'") {
		t.Fatalf("migrated schema missing 'waiting': %s", schemaSQL)
	}
	events2, err := st2.ListEvents(ctx, "td_legacy_1")
	if err != nil || len(events2) != 2 {
		t.Fatalf("events after idempotent reopen = %+v, err=%v", events2, err)
	}
}

func TestWaitingLifecycleAndDeleteTodo(t *testing.T) {
	ctx := context.Background()
	s, _ := openTestStore(t)
	projDir := t.TempDir()
	projKey, _, err := core.ResolveProjectKey(projDir)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Create with StatusWaiting
	waiting, err := s.CreateTodo(ctx, CreateTodoInput{
		ProjectPath: projDir,
		Title:       "Confirm API schema with user",
		Status:      core.StatusWaiting,
		AgentID:     "agent-a",
	})
	if err != nil {
		t.Fatalf("CreateTodo(waiting): %v", err)
	}
	if waiting.Status != core.StatusWaiting {
		t.Fatalf("Status = %q, want waiting", waiting.Status)
	}

	// Waiting item appears in active (IncludeDone=false) and status=waiting filter.
	active, err := s.ListTodos(ctx, ListTodosFilter{ProjectKey: projKey})
	if err != nil || len(active) != 1 || active[0].ID != waiting.ID {
		t.Fatalf("ListTodos active = %+v, err=%v", active, err)
	}
	waitingOnly, err := s.ListTodos(ctx, ListTodosFilter{ProjectKey: projKey, Status: core.StatusWaiting})
	if err != nil || len(waitingOnly) != 1 || waitingOnly[0].ID != waiting.ID {
		t.Fatalf("ListTodos waiting = %+v, err=%v", waitingOnly, err)
	}

	// ListProjects counts WaitingCount.
	projs, err := s.ListProjects(ctx)
	if err != nil || len(projs) != 1 || projs[0].WaitingCount != 1 || projs[0].TotalCount != 1 {
		t.Fatalf("ListProjects = %+v, err=%v", projs, err)
	}

	// 2. ClaimTodo promotes waiting -> in_progress
	claimed, err := s.ClaimTodo(ctx, ClaimTodoInput{
		ID:              waiting.ID,
		AgentID:         "agent-b",
		ExpectedVersion: waiting.Version,
	})
	if err != nil {
		t.Fatalf("ClaimTodo(waiting): %v", err)
	}
	if claimed.Status != core.StatusInProgress || claimed.OwnerAgent != "agent-b" {
		t.Fatalf("claimed waiting = %+v", claimed)
	}

	// 3. Complete and Reopen directly to waiting
	done, err := s.CompleteTodo(ctx, CompleteTodoInput{ID: waiting.ID, AgentID: "agent-b"})
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := s.ReopenTodo(ctx, ReopenTodoInput{
		ID:              waiting.ID,
		AgentID:         "agent-b",
		Status:          core.StatusWaiting,
		ExpectedVersion: done.Version,
	})
	if err != nil {
		t.Fatalf("ReopenTodo(waiting): %v", err)
	}
	if reopened.Status != core.StatusWaiting || reopened.CompletedAt != nil {
		t.Fatalf("reopened waiting = %+v", reopened)
	}

	// 4. DeleteTodo ownership & CAS checks
	if err := s.DeleteTodo(ctx, DeleteTodoInput{
		ID:              waiting.ID,
		AgentID:         "agent-c",
		ExpectedVersion: reopened.Version,
	}); !errors.Is(err, core.ErrOwnerConflict) {
		t.Fatalf("DeleteTodo non-owner = %v, want ErrOwnerConflict", err)
	}

	if err := s.DeleteTodo(ctx, DeleteTodoInput{
		ID:              waiting.ID,
		AgentID:         "agent-b",
		ExpectedVersion: reopened.Version - 1,
	}); !errors.Is(err, core.ErrVersionConflict) {
		t.Fatalf("DeleteTodo stale version = %v, want ErrVersionConflict", err)
	}

	// Delete with Force=true by agent-c succeeds and cascades todo_events.
	if err := s.DeleteTodo(ctx, DeleteTodoInput{
		ID:              waiting.ID,
		AgentID:         "agent-c",
		ExpectedVersion: reopened.Version,
		Force:           true,
	}); err != nil {
		t.Fatalf("DeleteTodo(force): %v", err)
	}

	if _, err := s.GetTodo(ctx, waiting.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("GetTodo after delete = %v, want ErrNotFound", err)
	}
	eventsAfterDelete, err := s.ListEvents(ctx, waiting.ID)
	if err != nil {
		t.Fatalf("ListEvents after delete: %v", err)
	}
	if len(eventsAfterDelete) != 0 {
		t.Fatalf("expected cascaded delete of todo_events, got %+v", eventsAfterDelete)
	}
}
