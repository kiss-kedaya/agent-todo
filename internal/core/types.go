// Package core defines the shared domain types, errors, canonical project key
// normalization, and agent identity resolution used across the desktop app,
// MCP server, CLI, and pre-response hooks.
package core

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

var idSequence atomic.Uint64

// TimeLayout is a fixed-width UTC RFC3339 format with microsecond precision
// so lexical string ordering matches chronological ordering.
const TimeLayout = "2006-01-02T15:04:05.000000Z"

// TodoStatus represents the lifecycle state of a Todo item.
type TodoStatus string

const (
	StatusOpen       TodoStatus = "open"
	StatusWaiting    TodoStatus = "waiting"
	StatusInProgress TodoStatus = "in_progress"
	StatusDone       TodoStatus = "done"
)

// IsValid reports whether s is a supported TodoStatus.
func (s TodoStatus) IsValid() bool {
	switch s {
	case StatusOpen, StatusWaiting, StatusInProgress, StatusDone:
		return true
	default:
		return false
	}
}

// ParseStatus validates and converts a raw status string into a TodoStatus.
func ParseStatus(raw string) (TodoStatus, error) {
	s := TodoStatus(strings.TrimSpace(strings.ToLower(raw)))
	if !s.IsValid() {
		return "", fmt.Errorf("%w: %q (expected open, waiting, in_progress, or done)", ErrInvalidStatus, raw)
	}
	return s, nil
}

// Sentinel errors returned across core and store operations.
var (
	ErrNotFound        = errors.New("todo not found")
	ErrInvalidInput    = errors.New("invalid input")
	ErrInvalidStatus   = errors.New("invalid todo status")
	ErrOwnerConflict   = errors.New("todo is owned by another agent")
	ErrVersionConflict = errors.New("todo version conflict")
)

// Todo represents a project task persisted in the shared SQLite store.
type Todo struct {
	ID          string     `json:"id"`
	ProjectKey  string     `json:"project_key"`
	ProjectName string     `json:"project_name"`
	Title       string     `json:"title"`
	Notes       string     `json:"notes"`
	Status      TodoStatus `json:"status"`
	CreatedBy   string     `json:"created_by"`
	OwnerAgent  string     `json:"owner_agent"`
	CreatedAt   string     `json:"created_at"`
	UpdatedAt   string     `json:"updated_at"`
	CompletedAt *string    `json:"completed_at"`
	Version     int64      `json:"version"`
}

// TodoEvent records an immutable audit event for a Todo state transition.
type TodoEvent struct {
	EventID    string `json:"event_id"`
	TodoID     string `json:"todo_id"`
	ProjectKey string `json:"project_key"`
	ActorAgent string `json:"actor_agent"`
	Action     string `json:"action"`
	PrevOwner  string `json:"prev_owner"`
	NewOwner   string `json:"new_owner"`
	PrevStatus string `json:"prev_status"`
	NewStatus  string `json:"new_status"`
	Detail     string `json:"detail"`
	CreatedAt  string `json:"created_at"`
}

// ProjectSummary aggregates Todo counts for a canonical project_key.
type ProjectSummary struct {
	ProjectKey      string `json:"project_key"`
	ProjectName     string `json:"project_name"`
	TotalCount      int    `json:"total_count"`
	OpenCount       int    `json:"open_count"`
	WaitingCount    int    `json:"waiting_count"`
	InProgressCount int    `json:"in_progress_count"`
	DoneCount       int    `json:"done_count"`
	LastUpdatedAt   string `json:"last_updated_at"`
}

// AgentProfile tracks an automatically discovered or configured agent identifier
// along with its optional user-defined human-readable remark.
type AgentProfile struct {
	AgentID        string `json:"agent_id"`
	Remark         string `json:"remark"`
	Client         string `json:"client"`
	LastProjectKey string `json:"last_project_key"`
	FirstSeenAt    string `json:"first_seen_at"`
	LastSeenAt     string `json:"last_seen_at"`
	UpdatedAt      string `json:"updated_at"`
}

// FormatTime formats a time.Time in canonical UTC TimeLayout.
func FormatTime(t time.Time) string {
	return t.UTC().Format(TimeLayout)
}

// NowUTC returns the current UTC timestamp formatted with TimeLayout.
func NowUTC() string {
	return FormatTime(time.Now().UTC())
}

// NewID generates a time-ordered unique identifier with the given prefix.
// The embedded monotonic sequence ensures strict chronological ordering even
// when multiple IDs are created within the same microsecond.
func NewID(prefix string) string {
	seq := idSequence.Add(1) & 0xffff
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s_%014x_%04x_%08x", prefix, time.Now().UTC().UnixMicro(), seq, time.Now().UnixNano()&0xffffffff)
	}
	return fmt.Sprintf("%s_%014x_%04x_%s", prefix, time.Now().UTC().UnixMicro(), seq, hex.EncodeToString(b[:]))
}
