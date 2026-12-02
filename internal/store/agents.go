package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/kedaya/todo/internal/core"
)

// TouchAgentInput registers or refreshes a known agent identity in SQLite.
type TouchAgentInput struct {
	AgentID    string
	Client     string
	ProjectKey string
}

func normalizeAgentProjectKey(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if pk, _, err := core.ResolveProjectKey(trimmed); err == nil && pk != "" {
		return pk
	}
	return core.CanonicalizePath(trimmed)
}

// TouchAgent records agentID in the agents table so every distinct AI session
// automatically appears in the desktop app and CLI for remark assignment.
// When the agent already exists with matching client and project, TouchAgent
// returns immediately via a read-only query without acquiring a write lock or
// bumping PRAGMA data_version.
func (s *Store) TouchAgent(ctx context.Context, in TouchAgentInput) (core.AgentProfile, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	agentID := strings.TrimSpace(in.AgentID)
	if agentID == "" {
		return core.AgentProfile{}, fmt.Errorf("%w: agent_id is required", core.ErrInvalidInput)
	}
	client := strings.TrimSpace(in.Client)
	if client == "" {
		client = inferAgentClient(agentID)
	}
	projKey := normalizeAgentProjectKey(in.ProjectKey)

	if existing, found, err := s.GetAgent(ctx, agentID); err == nil && found {
		clientMatches := client == "" || existing.Client == client
		projMatches := projKey == "" || existing.LastProjectKey == projKey
		if clientMatches && projMatches {
			return existing, nil
		}
	}

	var out core.AgentProfile
	err := s.withWriteTx(ctx, func(conn *sql.Conn) error {
		now := core.NowUTC()
		if err := upsertAgentConn(ctx, conn, agentID, client, projKey, now); err != nil {
			return err
		}
		var getErr error
		out, getErr = getAgentConn(ctx, conn, agentID)
		return getErr
	})
	if err != nil {
		return core.AgentProfile{}, err
	}
	return out, nil
}

// GetAgent fetches an agent profile by canonical agent_id.
func (s *Store) GetAgent(ctx context.Context, agentID string) (core.AgentProfile, bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return core.AgentProfile{}, false, nil
	}
	var ap core.AgentProfile
	err := s.db.QueryRowContext(ctx, `
SELECT agent_id, remark, client, last_project_key, first_seen_at, last_seen_at, updated_at
FROM agents
WHERE agent_id = ?;`, agentID).Scan(
		&ap.AgentID,
		&ap.Remark,
		&ap.Client,
		&ap.LastProjectKey,
		&ap.FirstSeenAt,
		&ap.LastSeenAt,
		&ap.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return core.AgentProfile{}, false, nil
	}
	if err != nil {
		return core.AgentProfile{}, false, fmt.Errorf("get agent %s: %w", agentID, err)
	}
	return ap, true, nil
}

// SetAgentRemark sets or clears the user-defined human-readable remark for agentID.
// Passing an empty remark clears the remark while keeping the agent record intact.
func (s *Store) SetAgentRemark(ctx context.Context, agentID, remark string) (core.AgentProfile, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return core.AgentProfile{}, fmt.Errorf("%w: agent_id is required", core.ErrInvalidInput)
	}
	remark = strings.TrimSpace(remark)
	client := inferAgentClient(agentID)

	var out core.AgentProfile
	err := s.withWriteTx(ctx, func(conn *sql.Conn) error {
		now := core.NowUTC()
		_, err := conn.ExecContext(ctx, `
INSERT INTO agents (agent_id, remark, client, last_project_key, first_seen_at, last_seen_at, updated_at)
VALUES (?, ?, ?, '', ?, ?, ?)
ON CONFLICT(agent_id) DO UPDATE SET
	remark = excluded.remark,
	client = CASE WHEN agents.client = '' THEN excluded.client ELSE agents.client END,
	updated_at = excluded.updated_at;`,
			agentID, remark, client, now, now, now,
		)
		if err != nil {
			return fmt.Errorf("upsert agent remark %s: %w", agentID, err)
		}
		out, err = getAgentConn(ctx, conn, agentID)
		return err
	})
	if err != nil {
		return core.AgentProfile{}, err
	}
	return out, nil
}

// ListAgents returns all known agent profiles merged with any historical
// created_by / owner_agent values present in todos so pre-existing agents can
// also receive remarks immediately.
func (s *Store) ListAgents(ctx context.Context, projectKey string) ([]core.AgentProfile, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	projKey := normalizeAgentProjectKey(projectKey)

	byID := make(map[string]core.AgentProfile)

	rows, err := s.db.QueryContext(ctx, `
SELECT agent_id, remark, client, last_project_key, first_seen_at, last_seen_at, updated_at
FROM agents;`)
	if err != nil {
		return nil, fmt.Errorf("list agents: %w", err)
	}
	for rows.Next() {
		var ap core.AgentProfile
		if err := rows.Scan(
			&ap.AgentID,
			&ap.Remark,
			&ap.Client,
			&ap.LastProjectKey,
			&ap.FirstSeenAt,
			&ap.LastSeenAt,
			&ap.UpdatedAt,
		); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan agent: %w", err)
		}
		if ap.Client == "" {
			ap.Client = inferAgentClient(ap.AgentID)
		}
		byID[ap.AgentID] = ap
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate agents: %w", err)
	}
	_ = rows.Close()

	// Merge any agent IDs referenced in todos that have not yet been touched in agents.
	todoRows, err := s.db.QueryContext(ctx, `
SELECT agent_id, project_key, MAX(updated_at) AS last_ts
FROM (
	SELECT owner_agent AS agent_id, project_key, updated_at FROM todos WHERE owner_agent != ''
	UNION ALL
	SELECT created_by AS agent_id, project_key, updated_at FROM todos WHERE created_by != ''
)
GROUP BY agent_id, project_key;`)
	if err != nil {
		return nil, fmt.Errorf("list todo agents: %w", err)
	}
	projectMembers := make(map[string]bool)
	for todoRows.Next() {
		var id, pk, ts string
		if err := todoRows.Scan(&id, &pk, &ts); err != nil {
			_ = todoRows.Close()
			return nil, fmt.Errorf("scan todo agent: %w", err)
		}
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if projKey != "" && pk == projKey {
			projectMembers[id] = true
		}
		existing, ok := byID[id]
		if !ok {
			byID[id] = core.AgentProfile{
				AgentID:        id,
				Client:         inferAgentClient(id),
				LastProjectKey: pk,
				FirstSeenAt:    ts,
				LastSeenAt:     ts,
				UpdatedAt:      ts,
			}
		} else {
			if existing.LastProjectKey == "" {
				existing.LastProjectKey = pk
			}
			if ts > existing.LastSeenAt {
				existing.LastSeenAt = ts
			}
			byID[id] = existing
		}
	}
	if err := todoRows.Err(); err != nil {
		_ = todoRows.Close()
		return nil, fmt.Errorf("iterate todo agents: %w", err)
	}
	_ = todoRows.Close()

	out := make([]core.AgentProfile, 0, len(byID))
	for _, ap := range byID {
		if projKey != "" {
			if ap.LastProjectKey != projKey && !projectMembers[ap.AgentID] {
				continue
			}
		}
		out = append(out, ap)
	}

	sort.Slice(out, func(i, j int) bool {
		hasRemI := out[i].Remark != ""
		hasRemJ := out[j].Remark != ""
		if hasRemI != hasRemJ {
			return hasRemI
		}
		if out[i].LastSeenAt != out[j].LastSeenAt {
			return out[i].LastSeenAt > out[j].LastSeenAt
		}
		return out[i].AgentID < out[j].AgentID
	})

	return out, nil
}

// DeleteAgent removes an agent profile row from the agents table.
// Historical todos still preserve their immutable created_by/owner_agent values.
func (s *Store) DeleteAgent(ctx context.Context, agentID string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return fmt.Errorf("%w: agent_id is required", core.ErrInvalidInput)
	}
	return s.withWriteTx(ctx, func(conn *sql.Conn) error {
		_, err := conn.ExecContext(ctx, `DELETE FROM agents WHERE agent_id = ?;`, agentID)
		if err != nil {
			return fmt.Errorf("delete agent %s: %w", agentID, err)
		}
		return nil
	})
}

// PruneUnreferencedAgents deletes rows in agents that have no user-defined
// remark and are not referenced as created_by or owner_agent on any todo.
func (s *Store) PruneUnreferencedAgents(ctx context.Context) (int64, error) {
	var removed int64
	err := s.withWriteTx(ctx, func(conn *sql.Conn) error {
		res, err := conn.ExecContext(ctx, `
DELETE FROM agents
WHERE TRIM(remark) = ''
  AND agent_id NOT IN (SELECT owner_agent FROM todos WHERE owner_agent != '')
  AND agent_id NOT IN (SELECT created_by FROM todos WHERE created_by != '');`)
		if err != nil {
			return fmt.Errorf("prune unreferenced agents: %w", err)
		}
		n, err := res.RowsAffected()
		if err == nil {
			removed = n
		}
		return nil
	})
	return removed, err
}

func upsertAgentConn(ctx context.Context, conn *sql.Conn, agentID, client, projKey, now string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return nil
	}
	client = strings.TrimSpace(client)
	if client == "" {
		client = inferAgentClient(agentID)
	}
	projKey = strings.TrimSpace(projKey)
	_, err := conn.ExecContext(ctx, `
INSERT INTO agents (agent_id, remark, client, last_project_key, first_seen_at, last_seen_at, updated_at)
VALUES (?, '', ?, ?, ?, ?, ?)
ON CONFLICT(agent_id) DO UPDATE SET
	client = CASE WHEN excluded.client != '' THEN excluded.client ELSE agents.client END,
	last_project_key = CASE WHEN excluded.last_project_key != '' THEN excluded.last_project_key ELSE agents.last_project_key END,
	last_seen_at = excluded.last_seen_at,
	updated_at = CASE WHEN excluded.last_project_key != agents.last_project_key OR (excluded.client != '' AND excluded.client != agents.client) THEN excluded.updated_at ELSE agents.updated_at END;`,
		agentID, client, projKey, now, now, now,
	)
	if err != nil {
		return fmt.Errorf("upsert agent %s: %w", agentID, err)
	}
	return nil
}

func getAgentConn(ctx context.Context, conn *sql.Conn, agentID string) (core.AgentProfile, error) {
	var ap core.AgentProfile
	err := conn.QueryRowContext(ctx, `
SELECT agent_id, remark, client, last_project_key, first_seen_at, last_seen_at, updated_at
FROM agents
WHERE agent_id = ?;`, agentID).Scan(
		&ap.AgentID,
		&ap.Remark,
		&ap.Client,
		&ap.LastProjectKey,
		&ap.FirstSeenAt,
		&ap.LastSeenAt,
		&ap.UpdatedAt,
	)
	if err != nil {
		return core.AgentProfile{}, fmt.Errorf("query agent %s: %w", agentID, err)
	}
	return ap, nil
}

func inferAgentClient(agentID string) string {
	lower := strings.ToLower(strings.TrimSpace(agentID))
	switch {
	case strings.HasPrefix(lower, "antigravity"):
		return "antigravity"
	case strings.HasPrefix(lower, "claude"):
		return "claude-code"
	case strings.HasPrefix(lower, "codex"):
		return "codex"
	case strings.HasPrefix(lower, "gemini"):
		return "gemini-cli"
	case strings.HasPrefix(lower, "cursor"):
		return "cursor"
	case strings.HasPrefix(lower, "desktop"):
		return "desktop"
	default:
		if prefix, _, ok := strings.Cut(lower, ":"); ok && prefix != "" {
			return prefix
		}
		return ""
	}
}
