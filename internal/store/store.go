// Package store implements multi-agent safe SQLite WAL persistence for todos
// and their immutable audit events.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/kedaya/todo/internal/core"
	"github.com/kedaya/todo/internal/platform"
)

const defaultLockTimeout = 15 * time.Second

// Store provides thread-safe and process-safe Todo persistence backed by SQLite WAL.
type Store struct {
	db       *sql.DB
	dbPath   string
	lockPath string
}

// CreateTodoInput configures creation of a new Todo item.
type CreateTodoInput struct {
	ProjectPath string
	ProjectKey  string
	ProjectName string
	Title       string
	Notes       string
	Status      core.TodoStatus
	OwnerAgent  string
	AgentID     string
}

// ListTodosFilter restricts which Todos are returned by ListTodos.
type ListTodosFilter struct {
	ProjectKey  string
	Status      core.TodoStatus
	OwnerAgent  string
	IncludeDone bool
}

// ClaimTodoInput claims an unclaimed or re-assignable Todo for AgentID.
type ClaimTodoInput struct {
	ID              string
	AgentID         string
	ExpectedVersion int64
	Force           bool
}

// UpdateTodoInput updates fields on an existing Todo with optimistic CAS and ownership checks.
type UpdateTodoInput struct {
	ID              string
	AgentID         string
	Title           *string
	Notes           *string
	Status          *core.TodoStatus
	OwnerAgent      *string
	ExpectedVersion int64
	Force           bool
}

// CompleteTodoInput marks a Todo as done.
type CompleteTodoInput struct {
	ID              string
	AgentID         string
	ExpectedVersion int64
	Force           bool
}

// ReopenTodoInput reopens a completed (or active) Todo and clears completed_at.
type ReopenTodoInput struct {
	ID              string
	AgentID         string
	Status          core.TodoStatus
	ExpectedVersion int64
	Force           bool
}

// DeleteTodoInput deletes an existing Todo item with ownership and CAS checks.
type DeleteTodoInput struct {
	ID              string
	AgentID         string
	ExpectedVersion int64
	Force           bool
}

// MoveTodoProjectInput moves an existing Todo (and its audit events) to another project.
type MoveTodoProjectInput struct {
	ID              string
	ProjectPath     string
	ProjectKey      string
	ProjectName     string
	AgentID         string
	ExpectedVersion int64
	Force           bool
}

// Open opens (or initializes) the SQLite WAL database at dbPath.
// When dbPath is empty, platform.DefaultDBPath() is used.
func Open(dbPath string) (*Store, error) {
	if strings.TrimSpace(dbPath) == "" {
		var err error
		dbPath, err = platform.DefaultDBPath()
		if err != nil {
			return nil, fmt.Errorf("resolve default db path: %w", err)
		}
	}
	dbPath = filepath.Clean(dbPath)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", dbPath, err)
	}
	// Keep one persistent connection per Store instance so connection-scoped
	// PRAGMAs (busy_timeout, foreign_keys, synchronous) stay active reliably.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	s := &Store{
		db:       db,
		dbPath:   dbPath,
		lockPath: dbPath + ".lock",
	}

	if err := s.init(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// DBPath returns the filesystem path of the opened SQLite database.
func (s *Store) DBPath() string {
	return s.dbPath
}

// Close checkpoints the WAL (best effort) and closes the underlying SQLite database handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE);")
	return s.db.Close()
}

func (s *Store) init(ctx context.Context) error {
	unlock, err := platform.AcquireFileLock(ctx, s.lockPath, defaultLockTimeout)
	if err != nil {
		return fmt.Errorf("acquire init lock: %w", err)
	}
	defer func() { _ = unlock() }()

	pragmas := []string{
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA foreign_keys = ON;",
	}
	for _, p := range pragmas {
		if _, err := s.db.ExecContext(ctx, p); err != nil {
			return fmt.Errorf("exec %q: %w", p, err)
		}
	}

	schema := `
CREATE TABLE IF NOT EXISTS todos (
	id TEXT PRIMARY KEY,
	project_key TEXT NOT NULL,
	project_name TEXT NOT NULL,
	title TEXT NOT NULL,
	notes TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL CHECK(status IN ('open', 'waiting', 'in_progress', 'done')),
	created_by TEXT NOT NULL,
	owner_agent TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	completed_at TEXT NULL,
	version INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_todos_project_created ON todos(project_key, created_at, id);
CREATE INDEX IF NOT EXISTS idx_todos_project_status ON todos(project_key, status);

CREATE TABLE IF NOT EXISTS todo_events (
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
CREATE INDEX IF NOT EXISTS idx_todo_events_todo_created ON todo_events(todo_id, created_at, event_id);
CREATE INDEX IF NOT EXISTS idx_todo_events_project_created ON todo_events(project_key, created_at, event_id);

CREATE TABLE IF NOT EXISTS agents (
	agent_id TEXT PRIMARY KEY,
	remark TEXT NOT NULL DEFAULT '',
	client TEXT NOT NULL DEFAULT '',
	last_project_key TEXT NOT NULL DEFAULT '',
	first_seen_at TEXT NOT NULL,
	last_seen_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_agents_last_seen ON agents(last_seen_at DESC, agent_id);
`
	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("init schema: %w", err)
	}
	if err := s.migrateTodosWaitingCheck(ctx); err != nil {
		return fmt.Errorf("migrate todos waiting check: %w", err)
	}
	return nil
}

func (s *Store) migrateTodosWaitingCheck(ctx context.Context) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("get migration conn: %w", err)
	}
	defer func() { _ = conn.Close() }()

	var tableSQL sql.NullString
	if err := conn.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'todos';`).Scan(&tableSQL); err != nil {
		return fmt.Errorf("inspect todos schema: %w", err)
	}
	if !tableSQL.Valid || strings.Contains(strings.ToLower(tableSQL.String), "'waiting'") {
		return nil
	}

	// Disable foreign keys OUTSIDE the transaction so swapping/dropping todos
	// never triggers ON DELETE CASCADE on todo_events.
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF;"); err != nil {
		return fmt.Errorf("disable foreign_keys: %w", err)
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), "PRAGMA foreign_keys = ON;")
	}()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE;"); err != nil {
		return fmt.Errorf("begin migration tx: %w", err)
	}

	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK;")
		}
	}()

	steps := []string{
		`DROP TABLE IF EXISTS todos_new;`,
		`CREATE TABLE todos_new (
			id TEXT PRIMARY KEY,
			project_key TEXT NOT NULL,
			project_name TEXT NOT NULL,
			title TEXT NOT NULL,
			notes TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL CHECK(status IN ('open', 'waiting', 'in_progress', 'done')),
			created_by TEXT NOT NULL,
			owner_agent TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			completed_at TEXT NULL,
			version INTEGER NOT NULL DEFAULT 1
		);`,
		`INSERT INTO todos_new (
			id, project_key, project_name, title, notes, status,
			created_by, owner_agent, created_at, updated_at, completed_at, version
		)
		SELECT
			id, project_key, project_name, title, notes, status,
			created_by, owner_agent, created_at, updated_at, completed_at, version
		FROM todos;`,
		`DROP TABLE todos;`,
		`ALTER TABLE todos_new RENAME TO todos;`,
		`CREATE INDEX IF NOT EXISTS idx_todos_project_created ON todos(project_key, created_at, id);`,
		`CREATE INDEX IF NOT EXISTS idx_todos_project_status ON todos(project_key, status);`,
	}
	for _, stmt := range steps {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migration step failed: %w", err)
		}
	}

	if _, err := conn.ExecContext(ctx, "COMMIT;"); err != nil {
		return fmt.Errorf("commit migration: %w", err)
	}
	committed = true

	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON;"); err != nil {
		return fmt.Errorf("re-enable foreign_keys: %w", err)
	}

	rows, err := conn.QueryContext(ctx, "PRAGMA foreign_key_check;")
	if err != nil {
		return fmt.Errorf("foreign_key_check: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		var tbl, parent string
		var rowid, fkid int64
		_ = rows.Scan(&tbl, &rowid, &parent, &fkid)
		return fmt.Errorf("foreign_key_check failed: table=%s rowid=%d parent=%s fkid=%d", tbl, rowid, parent, fkid)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("foreign_key_check rows: %w", err)
	}
	return nil
}

// DataVersion returns SQLite's PRAGMA data_version to detect external writes.
func (s *Store) DataVersion(ctx context.Context) (int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var v int64
	if err := s.db.QueryRowContext(ctx, "PRAGMA data_version;").Scan(&v); err != nil {
		return 0, fmt.Errorf("query data_version: %w", err)
	}
	return v, nil
}

func (s *Store) withWriteTx(ctx context.Context, fn func(conn *sql.Conn) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	unlock, err := platform.AcquireFileLock(ctx, s.lockPath, defaultLockTimeout)
	if err != nil {
		return fmt.Errorf("acquire write lock: %w", err)
	}
	defer func() { _ = unlock() }()

	conn, err := s.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("get db conn: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE;"); err != nil {
		return fmt.Errorf("begin immediate: %w", err)
	}

	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK;")
		}
	}()

	if err := fn(conn); err != nil {
		return err
	}

	if _, err := conn.ExecContext(ctx, "COMMIT;"); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	committed = true
	return nil
}

// CreateTodo inserts a new Todo item and records a "create" audit event.
func (s *Store) CreateTodo(ctx context.Context, in CreateTodoInput) (core.Todo, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return core.Todo{}, fmt.Errorf("%w: title is required", core.ErrInvalidInput)
	}
	actor := strings.TrimSpace(in.AgentID)
	if actor == "" {
		return core.Todo{}, fmt.Errorf("%w: agent_id is required", core.ErrInvalidInput)
	}

	projectKey := strings.TrimSpace(in.ProjectKey)
	projectName := strings.TrimSpace(in.ProjectName)
	if projectKey == "" {
		var err error
		projectKey, projectName, err = core.ResolveProjectKey(in.ProjectPath)
		if err != nil {
			return core.Todo{}, fmt.Errorf("%w: %v", core.ErrInvalidInput, err)
		}
	} else {
		projectKey = core.CanonicalizePath(projectKey)
		if projectName == "" {
			projectName = filepath.Base(filepath.FromSlash(projectKey))
		}
	}

	owner := strings.TrimSpace(in.OwnerAgent)
	status := in.Status
	if status == "" {
		if owner != "" {
			status = core.StatusInProgress
		} else {
			status = core.StatusOpen
		}
	}
	if !status.IsValid() {
		return core.Todo{}, fmt.Errorf("%w: %q", core.ErrInvalidStatus, status)
	}

	now := core.NowUTC()
	var completedAt *string
	if status == core.StatusDone {
		completedAt = &now
	}

	todo := core.Todo{
		ID:          core.NewID("td"),
		ProjectKey:  projectKey,
		ProjectName: projectName,
		Title:       title,
		Notes:       strings.TrimSpace(in.Notes),
		Status:      status,
		CreatedBy:   actor,
		OwnerAgent:  owner,
		CreatedAt:   now,
		UpdatedAt:   now,
		CompletedAt: completedAt,
		Version:     1,
	}

	err := s.withWriteTx(ctx, func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(ctx, `
INSERT INTO todos (
	id, project_key, project_name, title, notes, status,
	created_by, owner_agent, created_at, updated_at, completed_at, version
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`,
			todo.ID, todo.ProjectKey, todo.ProjectName, todo.Title, todo.Notes, string(todo.Status),
			todo.CreatedBy, todo.OwnerAgent, todo.CreatedAt, todo.UpdatedAt, nullableString(todo.CompletedAt), todo.Version,
		); err != nil {
			return fmt.Errorf("insert todo: %w", err)
		}

		if err := upsertAgentConn(ctx, conn, actor, "", todo.ProjectKey, now); err != nil {
			return err
		}
		if todo.OwnerAgent != "" && todo.OwnerAgent != actor {
			if err := upsertAgentConn(ctx, conn, todo.OwnerAgent, "", todo.ProjectKey, now); err != nil {
				return err
			}
		}

		return insertEvent(ctx, conn, core.TodoEvent{
			EventID:    core.NewID("ev"),
			TodoID:     todo.ID,
			ProjectKey: todo.ProjectKey,
			ActorAgent: actor,
			Action:     "create",
			PrevOwner:  "",
			NewOwner:   todo.OwnerAgent,
			PrevStatus: "",
			NewStatus:  string(todo.Status),
			Detail:     todo.Title,
			CreatedAt:  now,
		})
	})
	if err != nil {
		return core.Todo{}, err
	}
	return todo, nil
}

// GetTodo returns a single Todo by ID.
func (s *Store) GetTodo(ctx context.Context, id string) (core.Todo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return core.Todo{}, fmt.Errorf("%w: id is required", core.ErrInvalidInput)
	}
	row := s.db.QueryRowContext(ctx, selectTodoSQL+" WHERE id = ?;", id)
	todo, err := scanTodo(row)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Todo{}, core.ErrNotFound
	}
	if err != nil {
		return core.Todo{}, fmt.Errorf("get todo %s: %w", id, err)
	}
	return todo, nil
}

// ListTodos returns todos sorted chronologically (created_at ASC, id ASC).
func (s *Store) ListTodos(ctx context.Context, filter ListTodosFilter) ([]core.Todo, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	var where []string
	var args []any

	if pk := strings.TrimSpace(filter.ProjectKey); pk != "" {
		where = append(where, "project_key = ?")
		args = append(args, core.CanonicalizePath(pk))
	}
	if filter.Status != "" {
		if !filter.Status.IsValid() {
			return nil, fmt.Errorf("%w: %q", core.ErrInvalidStatus, filter.Status)
		}
		where = append(where, "status = ?")
		args = append(args, string(filter.Status))
	} else if !filter.IncludeDone {
		where = append(where, "status != ?")
		args = append(args, string(core.StatusDone))
	}
	if oa := strings.TrimSpace(filter.OwnerAgent); oa != "" {
		where = append(where, "owner_agent = ?")
		args = append(args, oa)
	}

	query := selectTodoSQL
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY created_at ASC, id ASC;"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list todos: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]core.Todo, 0)
	for rows.Next() {
		t, err := scanTodo(rows)
		if err != nil {
			return nil, fmt.Errorf("scan todo: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate todos: %w", err)
	}
	return out, nil
}

// ClaimTodo assigns owner_agent to AgentID if unclaimed or already owned by AgentID
// (unless Force is true).
func (s *Store) ClaimTodo(ctx context.Context, in ClaimTodoInput) (core.Todo, error) {
	id := strings.TrimSpace(in.ID)
	actor := strings.TrimSpace(in.AgentID)
	if id == "" || actor == "" {
		return core.Todo{}, fmt.Errorf("%w: id and agent_id are required", core.ErrInvalidInput)
	}

	var updated core.Todo
	err := s.withWriteTx(ctx, func(conn *sql.Conn) error {
		cur, err := getTodoConn(ctx, conn, id)
		if err != nil {
			return err
		}
		if in.ExpectedVersion > 0 && cur.Version != in.ExpectedVersion {
			return fmt.Errorf("%w: expected %d, actual %d", core.ErrVersionConflict, in.ExpectedVersion, cur.Version)
		}
		if cur.OwnerAgent != "" && cur.OwnerAgent != actor && !in.Force {
			return fmt.Errorf("%w: owned by %q", core.ErrOwnerConflict, cur.OwnerAgent)
		}
		if cur.Status == core.StatusDone && !in.Force {
			return fmt.Errorf("%w: cannot claim completed todo without force or reopen", core.ErrInvalidStatus)
		}

		nextStatus := cur.Status
		if nextStatus == core.StatusOpen || nextStatus == core.StatusWaiting {
			nextStatus = core.StatusInProgress
		}
		now := core.NowUTC()
		nextVersion := cur.Version + 1

		if _, err := conn.ExecContext(ctx, `
UPDATE todos
SET owner_agent = ?, status = ?, updated_at = ?, version = ?
WHERE id = ? AND version = ?;`,
			actor, string(nextStatus), now, nextVersion, cur.ID, cur.Version,
		); err != nil {
			return fmt.Errorf("claim todo: %w", err)
		}

		if err := upsertAgentConn(ctx, conn, actor, "", cur.ProjectKey, now); err != nil {
			return err
		}

		if err := insertEvent(ctx, conn, core.TodoEvent{
			EventID:    core.NewID("ev"),
			TodoID:     cur.ID,
			ProjectKey: cur.ProjectKey,
			ActorAgent: actor,
			Action:     "claim",
			PrevOwner:  cur.OwnerAgent,
			NewOwner:   actor,
			PrevStatus: string(cur.Status),
			NewStatus:  string(nextStatus),
			Detail:     fmt.Sprintf("force=%v", in.Force),
			CreatedAt:  now,
		}); err != nil {
			return err
		}

		updated = cur
		updated.OwnerAgent = actor
		updated.Status = nextStatus
		updated.UpdatedAt = now
		updated.Version = nextVersion
		return nil
	})
	if err != nil {
		return core.Todo{}, err
	}
	return updated, nil
}

// UpdateTodo modifies mutable Todo fields while preserving immutable created_by
// and enforcing ownership + version CAS.
func (s *Store) UpdateTodo(ctx context.Context, in UpdateTodoInput) (core.Todo, error) {
	id := strings.TrimSpace(in.ID)
	actor := strings.TrimSpace(in.AgentID)
	if id == "" || actor == "" {
		return core.Todo{}, fmt.Errorf("%w: id and agent_id are required", core.ErrInvalidInput)
	}

	var updated core.Todo
	err := s.withWriteTx(ctx, func(conn *sql.Conn) error {
		cur, err := getTodoConn(ctx, conn, id)
		if err != nil {
			return err
		}
		if in.ExpectedVersion > 0 && cur.Version != in.ExpectedVersion {
			return fmt.Errorf("%w: expected %d, actual %d", core.ErrVersionConflict, in.ExpectedVersion, cur.Version)
		}
		if cur.OwnerAgent != "" && cur.OwnerAgent != actor && !in.Force {
			return fmt.Errorf("%w: owned by %q", core.ErrOwnerConflict, cur.OwnerAgent)
		}

		nextTitle := cur.Title
		if in.Title != nil {
			t := strings.TrimSpace(*in.Title)
			if t == "" {
				return fmt.Errorf("%w: title cannot be empty", core.ErrInvalidInput)
			}
			nextTitle = t
		}

		nextNotes := cur.Notes
		if in.Notes != nil {
			nextNotes = strings.TrimSpace(*in.Notes)
		}

		nextOwner := cur.OwnerAgent
		if in.OwnerAgent != nil {
			nextOwner = strings.TrimSpace(*in.OwnerAgent)
		}

		nextStatus := cur.Status
		if in.Status != nil {
			if !in.Status.IsValid() {
				return fmt.Errorf("%w: %q", core.ErrInvalidStatus, *in.Status)
			}
			nextStatus = *in.Status
		}

		now := core.NowUTC()
		nextCompletedAt := cur.CompletedAt
		if nextStatus == core.StatusDone {
			if nextCompletedAt == nil {
				c := now
				nextCompletedAt = &c
			}
			if nextOwner == "" && in.OwnerAgent == nil {
				nextOwner = actor
			}
		} else {
			nextCompletedAt = nil
		}

		nextVersion := cur.Version + 1
		if _, err := conn.ExecContext(ctx, `
UPDATE todos
SET title = ?, notes = ?, status = ?, owner_agent = ?, updated_at = ?, completed_at = ?, version = ?
WHERE id = ? AND version = ?;`,
			nextTitle, nextNotes, string(nextStatus), nextOwner, now, nullableString(nextCompletedAt), nextVersion, cur.ID, cur.Version,
		); err != nil {
			return fmt.Errorf("update todo: %w", err)
		}

		if nextOwner != "" {
			if err := upsertAgentConn(ctx, conn, nextOwner, "", cur.ProjectKey, now); err != nil {
				return err
			}
		}

		if err := insertEvent(ctx, conn, core.TodoEvent{
			EventID:    core.NewID("ev"),
			TodoID:     cur.ID,
			ProjectKey: cur.ProjectKey,
			ActorAgent: actor,
			Action:     "update",
			PrevOwner:  cur.OwnerAgent,
			NewOwner:   nextOwner,
			PrevStatus: string(cur.Status),
			NewStatus:  string(nextStatus),
			Detail:     nextTitle,
			CreatedAt:  now,
		}); err != nil {
			return err
		}

		updated = cur
		updated.Title = nextTitle
		updated.Notes = nextNotes
		updated.Status = nextStatus
		updated.OwnerAgent = nextOwner
		updated.UpdatedAt = now
		updated.CompletedAt = nextCompletedAt
		updated.Version = nextVersion
		return nil
	})
	if err != nil {
		return core.Todo{}, err
	}
	return updated, nil
}

// MoveTodoProject relocates a Todo and its audit trail to a different project_key
// while preserving created_by, owner_agent, timestamps, and recording a "move" event.
func (s *Store) MoveTodoProject(ctx context.Context, in MoveTodoProjectInput) (core.Todo, error) {
	id := strings.TrimSpace(in.ID)
	actor := strings.TrimSpace(in.AgentID)
	if id == "" || actor == "" {
		return core.Todo{}, fmt.Errorf("%w: id and agent_id are required", core.ErrInvalidInput)
	}

	targetKey := strings.TrimSpace(in.ProjectKey)
	targetName := strings.TrimSpace(in.ProjectName)
	if targetKey == "" {
		if strings.TrimSpace(in.ProjectPath) == "" {
			return core.Todo{}, fmt.Errorf("%w: target project path is required", core.ErrInvalidInput)
		}
		var err error
		targetKey, targetName, err = core.ResolveProjectKey(in.ProjectPath)
		if err != nil {
			return core.Todo{}, fmt.Errorf("%w: %v", core.ErrInvalidInput, err)
		}
	} else {
		if pk, pn, err := core.ResolveProjectKey(targetKey); err == nil && pk != "" {
			targetKey = pk
			if targetName == "" {
				targetName = pn
			}
		} else {
			targetKey = core.CanonicalizePath(targetKey)
			if targetName == "" {
				targetName = filepath.Base(filepath.FromSlash(targetKey))
			}
		}
	}

	var updated core.Todo
	err := s.withWriteTx(ctx, func(conn *sql.Conn) error {
		cur, err := getTodoConn(ctx, conn, id)
		if err != nil {
			return err
		}
		if in.ExpectedVersion > 0 && cur.Version != in.ExpectedVersion {
			return fmt.Errorf("%w: expected %d, actual %d", core.ErrVersionConflict, in.ExpectedVersion, cur.Version)
		}
		if cur.OwnerAgent != "" && cur.OwnerAgent != actor && !in.Force {
			return fmt.Errorf("%w: owned by %q", core.ErrOwnerConflict, cur.OwnerAgent)
		}
		if cur.ProjectKey == targetKey {
			updated = cur
			return nil
		}

		now := core.NowUTC()
		nextVersion := cur.Version + 1
		if _, err := conn.ExecContext(ctx, `
UPDATE todos
SET project_key = ?, project_name = ?, updated_at = ?, version = ?
WHERE id = ? AND version = ?;`,
			targetKey, targetName, now, nextVersion, cur.ID, cur.Version,
		); err != nil {
			return fmt.Errorf("move todo project: %w", err)
		}

		if _, err := conn.ExecContext(ctx, `
UPDATE todo_events
SET project_key = ?
WHERE todo_id = ?;`, targetKey, cur.ID); err != nil {
			return fmt.Errorf("move todo_events project: %w", err)
		}

		if cur.OwnerAgent != "" {
			if err := upsertAgentConn(ctx, conn, cur.OwnerAgent, "", targetKey, now); err != nil {
				return err
			}
		}

		if err := insertEvent(ctx, conn, core.TodoEvent{
			EventID:    core.NewID("ev"),
			TodoID:     cur.ID,
			ProjectKey: targetKey,
			ActorAgent: actor,
			Action:     "move",
			PrevOwner:  cur.OwnerAgent,
			NewOwner:   cur.OwnerAgent,
			PrevStatus: string(cur.Status),
			NewStatus:  string(cur.Status),
			Detail:     fmt.Sprintf("%s -> %s", cur.ProjectKey, targetKey),
			CreatedAt:  now,
		}); err != nil {
			return err
		}

		updated = cur
		updated.ProjectKey = targetKey
		updated.ProjectName = targetName
		updated.UpdatedAt = now
		updated.Version = nextVersion
		return nil
	})
	if err != nil {
		return core.Todo{}, err
	}
	return updated, nil
}

// CompleteTodo transitions a Todo to status="done" and sets completed_at.
func (s *Store) CompleteTodo(ctx context.Context, in CompleteTodoInput) (core.Todo, error) {
	id := strings.TrimSpace(in.ID)
	actor := strings.TrimSpace(in.AgentID)
	if id == "" || actor == "" {
		return core.Todo{}, fmt.Errorf("%w: id and agent_id are required", core.ErrInvalidInput)
	}

	var updated core.Todo
	err := s.withWriteTx(ctx, func(conn *sql.Conn) error {
		cur, err := getTodoConn(ctx, conn, id)
		if err != nil {
			return err
		}
		if in.ExpectedVersion > 0 && cur.Version != in.ExpectedVersion {
			return fmt.Errorf("%w: expected %d, actual %d", core.ErrVersionConflict, in.ExpectedVersion, cur.Version)
		}
		if cur.OwnerAgent != "" && cur.OwnerAgent != actor && !in.Force {
			return fmt.Errorf("%w: owned by %q", core.ErrOwnerConflict, cur.OwnerAgent)
		}

		now := core.NowUTC()
		nextOwner := cur.OwnerAgent
		if nextOwner == "" {
			nextOwner = actor
		}
		completedAt := now
		nextVersion := cur.Version + 1

		if _, err := conn.ExecContext(ctx, `
UPDATE todos
SET status = ?, owner_agent = ?, updated_at = ?, completed_at = ?, version = ?
WHERE id = ? AND version = ?;`,
			string(core.StatusDone), nextOwner, now, completedAt, nextVersion, cur.ID, cur.Version,
		); err != nil {
			return fmt.Errorf("complete todo: %w", err)
		}

		if err := insertEvent(ctx, conn, core.TodoEvent{
			EventID:    core.NewID("ev"),
			TodoID:     cur.ID,
			ProjectKey: cur.ProjectKey,
			ActorAgent: actor,
			Action:     "complete",
			PrevOwner:  cur.OwnerAgent,
			NewOwner:   nextOwner,
			PrevStatus: string(cur.Status),
			NewStatus:  string(core.StatusDone),
			Detail:     fmt.Sprintf("force=%v", in.Force),
			CreatedAt:  now,
		}); err != nil {
			return err
		}

		updated = cur
		updated.Status = core.StatusDone
		updated.OwnerAgent = nextOwner
		updated.UpdatedAt = now
		updated.CompletedAt = &completedAt
		updated.Version = nextVersion
		return nil
	})
	if err != nil {
		return core.Todo{}, err
	}
	return updated, nil
}

// ReopenTodo clears completed_at and transitions a Todo back to open, waiting, or in_progress.
func (s *Store) ReopenTodo(ctx context.Context, in ReopenTodoInput) (core.Todo, error) {
	id := strings.TrimSpace(in.ID)
	actor := strings.TrimSpace(in.AgentID)
	if id == "" || actor == "" {
		return core.Todo{}, fmt.Errorf("%w: id and agent_id are required", core.ErrInvalidInput)
	}

	nextStatus := in.Status
	if nextStatus == "" {
		nextStatus = core.StatusOpen
	}
	if nextStatus != core.StatusOpen && nextStatus != core.StatusWaiting && nextStatus != core.StatusInProgress {
		return core.Todo{}, fmt.Errorf("%w: reopen status must be open, waiting, or in_progress, got %q", core.ErrInvalidStatus, nextStatus)
	}

	var updated core.Todo
	err := s.withWriteTx(ctx, func(conn *sql.Conn) error {
		cur, err := getTodoConn(ctx, conn, id)
		if err != nil {
			return err
		}
		if in.ExpectedVersion > 0 && cur.Version != in.ExpectedVersion {
			return fmt.Errorf("%w: expected %d, actual %d", core.ErrVersionConflict, in.ExpectedVersion, cur.Version)
		}
		if cur.OwnerAgent != "" && cur.OwnerAgent != actor && !in.Force {
			return fmt.Errorf("%w: owned by %q", core.ErrOwnerConflict, cur.OwnerAgent)
		}

		now := core.NowUTC()
		nextVersion := cur.Version + 1

		if _, err := conn.ExecContext(ctx, `
UPDATE todos
SET status = ?, updated_at = ?, completed_at = NULL, version = ?
WHERE id = ? AND version = ?;`,
			string(nextStatus), now, nextVersion, cur.ID, cur.Version,
		); err != nil {
			return fmt.Errorf("reopen todo: %w", err)
		}

		if err := insertEvent(ctx, conn, core.TodoEvent{
			EventID:    core.NewID("ev"),
			TodoID:     cur.ID,
			ProjectKey: cur.ProjectKey,
			ActorAgent: actor,
			Action:     "reopen",
			PrevOwner:  cur.OwnerAgent,
			NewOwner:   cur.OwnerAgent,
			PrevStatus: string(cur.Status),
			NewStatus:  string(nextStatus),
			Detail:     fmt.Sprintf("force=%v", in.Force),
			CreatedAt:  now,
		}); err != nil {
			return err
		}

		updated = cur
		updated.Status = nextStatus
		updated.UpdatedAt = now
		updated.CompletedAt = nil
		updated.Version = nextVersion
		return nil
	})
	if err != nil {
		return core.Todo{}, err
	}
	return updated, nil
}

// DeleteTodo deletes an existing Todo (cascading todo_events) while enforcing
// ownership and optional optimistic version CAS.
func (s *Store) DeleteTodo(ctx context.Context, in DeleteTodoInput) error {
	id := strings.TrimSpace(in.ID)
	actor := strings.TrimSpace(in.AgentID)
	if id == "" || actor == "" {
		return fmt.Errorf("%w: id and agent_id are required", core.ErrInvalidInput)
	}

	return s.withWriteTx(ctx, func(conn *sql.Conn) error {
		cur, err := getTodoConn(ctx, conn, id)
		if err != nil {
			return err
		}
		if in.ExpectedVersion > 0 && cur.Version != in.ExpectedVersion {
			return fmt.Errorf("%w: expected %d, actual %d", core.ErrVersionConflict, in.ExpectedVersion, cur.Version)
		}
		if cur.OwnerAgent != "" && cur.OwnerAgent != actor && !in.Force {
			return fmt.Errorf("%w: owned by %q", core.ErrOwnerConflict, cur.OwnerAgent)
		}

		res, err := conn.ExecContext(ctx, `DELETE FROM todos WHERE id = ? AND version = ?;`, cur.ID, cur.Version)
		if err != nil {
			return fmt.Errorf("delete todo: %w", err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("delete todo rows affected: %w", err)
		}
		if affected == 0 {
			return core.ErrVersionConflict
		}
		return nil
	})
}

// ListProjects returns aggregated Todo counts per canonical project_key.
func (s *Store) ListProjects(ctx context.Context) ([]core.ProjectSummary, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT
	project_key,
	MAX(project_name) AS project_name,
	COUNT(*) AS total_count,
	SUM(CASE WHEN status = 'open' THEN 1 ELSE 0 END) AS open_count,
	SUM(CASE WHEN status = 'waiting' THEN 1 ELSE 0 END) AS waiting_count,
	SUM(CASE WHEN status = 'in_progress' THEN 1 ELSE 0 END) AS in_progress_count,
	SUM(CASE WHEN status = 'done' THEN 1 ELSE 0 END) AS done_count,
	MAX(updated_at) AS last_updated_at
FROM todos
GROUP BY project_key
ORDER BY last_updated_at DESC, project_key ASC;`)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]core.ProjectSummary, 0)
	for rows.Next() {
		var p core.ProjectSummary
		if err := rows.Scan(
			&p.ProjectKey,
			&p.ProjectName,
			&p.TotalCount,
			&p.OpenCount,
			&p.WaitingCount,
			&p.InProgressCount,
			&p.DoneCount,
			&p.LastUpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan project summary: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate projects: %w", err)
	}
	return out, nil
}

// ListEvents returns chronological audit events for todoID (or all events when todoID is empty).
func (s *Store) ListEvents(ctx context.Context, todoID string) ([]core.TodoEvent, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	todoID = strings.TrimSpace(todoID)

	query := `
SELECT event_id, todo_id, project_key, actor_agent, action, prev_owner, new_owner, prev_status, new_status, detail, created_at
FROM todo_events`
	var args []any
	if todoID != "" {
		query += " WHERE todo_id = ?"
		args = append(args, todoID)
	}
	query += " ORDER BY created_at ASC, event_id ASC;"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]core.TodoEvent, 0)
	for rows.Next() {
		var ev core.TodoEvent
		if err := rows.Scan(
			&ev.EventID,
			&ev.TodoID,
			&ev.ProjectKey,
			&ev.ActorAgent,
			&ev.Action,
			&ev.PrevOwner,
			&ev.NewOwner,
			&ev.PrevStatus,
			&ev.NewStatus,
			&ev.Detail,
			&ev.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}
	return out, nil
}

const selectTodoSQL = `
SELECT id, project_key, project_name, title, notes, status, created_by, owner_agent, created_at, updated_at, completed_at, version
FROM todos`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTodo(rs rowScanner) (core.Todo, error) {
	var (
		t           core.Todo
		statusStr   string
		completedAt sql.NullString
	)
	err := rs.Scan(
		&t.ID,
		&t.ProjectKey,
		&t.ProjectName,
		&t.Title,
		&t.Notes,
		&statusStr,
		&t.CreatedBy,
		&t.OwnerAgent,
		&t.CreatedAt,
		&t.UpdatedAt,
		&completedAt,
		&t.Version,
	)
	if err != nil {
		return core.Todo{}, err
	}
	t.Status = core.TodoStatus(statusStr)
	if completedAt.Valid {
		v := completedAt.String
		t.CompletedAt = &v
	}
	return t, nil
}

func getTodoConn(ctx context.Context, conn *sql.Conn, id string) (core.Todo, error) {
	row := conn.QueryRowContext(ctx, selectTodoSQL+" WHERE id = ?;", id)
	t, err := scanTodo(row)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Todo{}, core.ErrNotFound
	}
	if err != nil {
		return core.Todo{}, fmt.Errorf("query todo %s: %w", id, err)
	}
	return t, nil
}

func insertEvent(ctx context.Context, conn *sql.Conn, ev core.TodoEvent) error {
	_, err := conn.ExecContext(ctx, `
INSERT INTO todo_events (
	event_id, todo_id, project_key, actor_agent, action,
	prev_owner, new_owner, prev_status, new_status, detail, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`,
		ev.EventID, ev.TodoID, ev.ProjectKey, ev.ActorAgent, ev.Action,
		ev.PrevOwner, ev.NewOwner, ev.PrevStatus, ev.NewStatus, ev.Detail, ev.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert todo_event: %w", err)
	}
	return nil
}

func nullableString(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}
