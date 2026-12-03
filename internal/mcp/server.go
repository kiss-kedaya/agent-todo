// Package mcpserver implements the official Go SDK MCP server exposing
// project Todo CRUD, claiming, completion, and multi-project queries.
package mcpserver

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kedaya/todo/internal/core"
	"github.com/kedaya/todo/internal/store"
)

// ServerName is the canonical MCP server name.
const ServerName = "project-todo"

// ServerVersion returns the MCP server implementation version.
var ServerVersion = core.Version

// NewServer constructs an MCP server wired to st with all project-todo tools.
func NewServer(st *store.Store) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    ServerName,
		Version: ServerVersion,
	}, &mcp.ServerOptions{
		Instructions: "Use project-todo tools to track per-project tasks across multiple AI agents and preserve requirements across context compaction. " +
			"IMMEDIATELY call create_todo as soon as you receive an actionable user requirement or the user confirms a plan — do not delay or wait until completion (use status=waiting when awaiting user confirmation on a plan, or status=in_progress with owner_agent set when starting right away). " +
			"Always pass your unique session agent_id (shown by hooks) on write calls so pre-response reminders route strictly to the owning agent. " +
			"Only self-claim unclaimed tasks that directly match your current conversation context, never overwrite tasks owned by another agent unless force=true is explicitly intended, and call complete_todo once verified.",
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_todos",
		Description: "List chronological todos for a project (defaults to current working directory, git root normalized).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in ListTodosInput) (*mcp.CallToolResult, ListTodosOutput, error) {
		pk, pn, err := core.ResolveProjectKey(in.ProjectPath)
		if err != nil {
			return nil, ListTodosOutput{}, err
		}
		var stFilter core.TodoStatus
		if strings.TrimSpace(in.Status) != "" {
			stFilter, err = core.ParseStatus(in.Status)
			if err != nil {
				return nil, ListTodosOutput{}, err
			}
		}
		includeDone := true
		if in.IncludeDone != nil {
			includeDone = *in.IncludeDone
		}
		todos, err := st.ListTodos(ctx, store.ListTodosFilter{
			ProjectKey:  pk,
			Status:      stFilter,
			OwnerAgent:  strings.TrimSpace(in.OwnerAgent),
			IncludeDone: includeDone,
		})
		if err != nil {
			return nil, ListTodosOutput{}, err
		}
		if todos == nil {
			todos = make([]core.Todo, 0)
		}
		return nil, ListTodosOutput{
			ProjectKey:  pk,
			ProjectName: pn,
			Todos:       todos,
			Count:       len(todos),
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_todo",
		Description: "Create a new todo item in the project timeline with immutable created_by.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in CreateTodoInput) (*mcp.CallToolResult, TodoOutput, error) {
		agent := resolveAgent(req, in.AgentID)
		var status core.TodoStatus
		if strings.TrimSpace(in.Status) != "" {
			var err error
			status, err = core.ParseStatus(in.Status)
			if err != nil {
				return nil, TodoOutput{}, err
			}
		}
		todo, err := st.CreateTodo(ctx, store.CreateTodoInput{
			ProjectPath: in.ProjectPath,
			Title:       in.Title,
			Notes:       in.Notes,
			Status:      status,
			OwnerAgent:  in.OwnerAgent,
			AgentID:     agent,
		})
		if err != nil {
			return nil, TodoOutput{}, err
		}
		return nil, TodoOutput{Todo: todo}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "claim_todo",
		Description: "Claim an unclaimed todo for the current agent (rejects if owned by another agent unless force=true).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in ClaimTodoInput) (*mcp.CallToolResult, TodoOutput, error) {
		agent := resolveAgent(req, in.AgentID)
		todo, err := st.ClaimTodo(ctx, store.ClaimTodoInput{
			ID:              in.ID,
			AgentID:         agent,
			ExpectedVersion: in.ExpectedVersion,
			Force:           in.Force,
		})
		if err != nil {
			return nil, TodoOutput{}, err
		}
		return nil, TodoOutput{Todo: todo}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_todo",
		Description: "Update title, notes, status, or owner_agent on a todo owned by the current agent or unclaimed.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in UpdateTodoInput) (*mcp.CallToolResult, TodoOutput, error) {
		agent := resolveAgent(req, in.AgentID)
		var parsedStatus *core.TodoStatus
		if in.Status != nil {
			ps, err := core.ParseStatus(*in.Status)
			if err != nil {
				return nil, TodoOutput{}, err
			}
			parsedStatus = &ps
		}
		todo, err := st.UpdateTodo(ctx, store.UpdateTodoInput{
			ID:              in.ID,
			AgentID:         agent,
			Title:           in.Title,
			Notes:           in.Notes,
			Status:          parsedStatus,
			OwnerAgent:      in.OwnerAgent,
			ExpectedVersion: in.ExpectedVersion,
			Force:           in.Force,
		})
		if err != nil {
			return nil, TodoOutput{}, err
		}
		return nil, TodoOutput{Todo: todo}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "complete_todo",
		Description: "Mark a todo as done and atomically record completed_at (enforces ownership).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in CompleteTodoInput) (*mcp.CallToolResult, TodoOutput, error) {
		agent := resolveAgent(req, in.AgentID)
		todo, err := st.CompleteTodo(ctx, store.CompleteTodoInput{
			ID:              in.ID,
			AgentID:         agent,
			ExpectedVersion: in.ExpectedVersion,
			Force:           in.Force,
		})
		if err != nil {
			return nil, TodoOutput{}, err
		}
		return nil, TodoOutput{Todo: todo}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "reopen_todo",
		Description: "Reopen a completed todo and clear completed_at (enforces ownership).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in ReopenTodoInput) (*mcp.CallToolResult, TodoOutput, error) {
		agent := resolveAgent(req, in.AgentID)
		var status core.TodoStatus
		if strings.TrimSpace(in.Status) != "" {
			var err error
			status, err = core.ParseStatus(in.Status)
			if err != nil {
				return nil, TodoOutput{}, err
			}
		}
		todo, err := st.ReopenTodo(ctx, store.ReopenTodoInput{
			ID:              in.ID,
			AgentID:         agent,
			Status:          status,
			ExpectedVersion: in.ExpectedVersion,
			Force:           in.Force,
		})
		if err != nil {
			return nil, TodoOutput{}, err
		}
		return nil, TodoOutput{Todo: todo}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_todo",
		Description: "Delete a todo item and its audit events (enforces ownership and optional version check).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in DeleteTodoInput) (*mcp.CallToolResult, DeleteTodoOutput, error) {
		agent := resolveAgent(req, in.AgentID)
		if err := st.DeleteTodo(ctx, store.DeleteTodoInput{
			ID:              in.ID,
			AgentID:         agent,
			ExpectedVersion: in.ExpectedVersion,
			Force:           in.Force,
		}); err != nil {
			return nil, DeleteTodoOutput{}, err
		}
		return nil, DeleteTodoOutput{
			Deleted: true,
			ID:      strings.TrimSpace(in.ID),
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_projects",
		Description: "List all projects tracked in the local todo store with status counts.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ ListProjectsInput) (*mcp.CallToolResult, ListProjectsOutput, error) {
		projects, err := st.ListProjects(ctx)
		if err != nil {
			return nil, ListProjectsOutput{}, err
		}
		if projects == nil {
			projects = make([]core.ProjectSummary, 0)
		}
		return nil, ListProjectsOutput{
			Projects: projects,
			Count:    len(projects),
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_agents",
		Description: "List automatically registered agents and their user-defined remarks.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in ListAgentsInput) (*mcp.CallToolResult, ListAgentsOutput, error) {
		pk := ""
		if strings.TrimSpace(in.ProjectPath) != "" {
			var err error
			pk, _, err = core.ResolveProjectKey(in.ProjectPath)
			if err != nil {
				return nil, ListAgentsOutput{}, err
			}
		}
		agents, err := st.ListAgents(ctx, pk)
		if err != nil {
			return nil, ListAgentsOutput{}, err
		}
		if agents == nil {
			agents = make([]core.AgentProfile, 0)
		}
		return nil, ListAgentsOutput{
			Agents: agents,
			Count:  len(agents),
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "set_agent_remark",
		Description: "Set or clear a human-readable remark (alias) for an agent_id.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in SetAgentRemarkInput) (*mcp.CallToolResult, AgentOutput, error) {
		agent, err := st.SetAgentRemark(ctx, in.AgentID, in.Remark)
		if err != nil {
			return nil, AgentOutput{}, err
		}
		return nil, AgentOutput{Agent: agent}, nil
	})

	return s
}

// RunStdio runs the MCP server over stdin/stdout until ctx is canceled or EOF.
func RunStdio(ctx context.Context, st *store.Store) error {
	if st == nil {
		return fmt.Errorf("store must not be nil")
	}
	srv := NewServer(st)
	return srv.Run(ctx, &mcp.StdioTransport{})
}

func resolveAgent(req *mcp.CallToolRequest, explicit string) string {
	var clientName, clientVersion string
	if req != nil && req.Session != nil {
		if initParams := req.Session.InitializeParams(); initParams != nil && initParams.ClientInfo != nil {
			clientName = initParams.ClientInfo.Name
			clientVersion = initParams.ClientInfo.Version
		}
	}
	return core.ResolveAgentID(core.AgentIdentityInput{
		Explicit:          explicit,
		ClientInfoName:    clientName,
		ClientInfoVersion: clientVersion,
		PID:               os.Getpid(),
	})
}

// ListTodosInput defines parameters for list_todos.
type ListTodosInput struct {
	ProjectPath string `json:"project_path,omitempty" jsonschema:"Project directory or file path (defaults to current working directory)"`
	Status      string `json:"status,omitempty" jsonschema:"Filter by status: open, waiting, in_progress, or done"`
	OwnerAgent  string `json:"owner_agent,omitempty" jsonschema:"Filter by owner agent ID"`
	IncludeDone *bool  `json:"include_done,omitempty" jsonschema:"Whether to include done items (defaults to true)"`
}

// ListTodosOutput defines the result of list_todos.
type ListTodosOutput struct {
	ProjectKey  string      `json:"project_key"`
	ProjectName string      `json:"project_name"`
	Todos       []core.Todo `json:"todos"`
	Count       int         `json:"count"`
}

// CreateTodoInput defines parameters for create_todo.
type CreateTodoInput struct {
	ProjectPath string `json:"project_path,omitempty" jsonschema:"Project directory or file path (defaults to current working directory)"`
	Title       string `json:"title" jsonschema:"Short summary of the todo item"`
	Notes       string `json:"notes,omitempty" jsonschema:"Optional details or acceptance notes"`
	Status      string `json:"status,omitempty" jsonschema:"Optional initial status: open, waiting, or in_progress (defaults to in_progress if owner_agent is set, otherwise open)"`
	OwnerAgent  string `json:"owner_agent,omitempty" jsonschema:"Optional initial owner agent ID"`
	AgentID     string `json:"agent_id,omitempty" jsonschema:"Explicit caller agent identity override"`
}

// ClaimTodoInput defines parameters for claim_todo.
type ClaimTodoInput struct {
	ID              string `json:"id" jsonschema:"Todo ID to claim"`
	AgentID         string `json:"agent_id,omitempty" jsonschema:"Explicit caller agent identity override"`
	ExpectedVersion int64  `json:"expected_version,omitempty" jsonschema:"Optional optimistic concurrency version check"`
	Force           bool   `json:"force,omitempty" jsonschema:"Force takeover even if owned by another agent"`
}

// UpdateTodoInput defines parameters for update_todo.
type UpdateTodoInput struct {
	ID              string  `json:"id" jsonschema:"Todo ID to update"`
	Title           *string `json:"title,omitempty" jsonschema:"New title"`
	Notes           *string `json:"notes,omitempty" jsonschema:"New notes"`
	Status          *string `json:"status,omitempty" jsonschema:"New status: open, waiting, in_progress, or done"`
	OwnerAgent      *string `json:"owner_agent,omitempty" jsonschema:"New owner agent ID"`
	AgentID         string  `json:"agent_id,omitempty" jsonschema:"Explicit caller agent identity override"`
	ExpectedVersion int64   `json:"expected_version,omitempty" jsonschema:"Optional optimistic concurrency version check"`
	Force           bool    `json:"force,omitempty" jsonschema:"Force update even if owned by another agent"`
}

// CompleteTodoInput defines parameters for complete_todo.
type CompleteTodoInput struct {
	ID              string `json:"id" jsonschema:"Todo ID to complete"`
	AgentID         string `json:"agent_id,omitempty" jsonschema:"Explicit caller agent identity override"`
	ExpectedVersion int64  `json:"expected_version,omitempty" jsonschema:"Optional optimistic concurrency version check"`
	Force           bool   `json:"force,omitempty" jsonschema:"Force completion even if owned by another agent"`
}

// ReopenTodoInput defines parameters for reopen_todo.
type ReopenTodoInput struct {
	ID              string `json:"id" jsonschema:"Todo ID to reopen"`
	Status          string `json:"status,omitempty" jsonschema:"Target status: open (default), waiting, or in_progress"`
	AgentID         string `json:"agent_id,omitempty" jsonschema:"Explicit caller agent identity override"`
	ExpectedVersion int64  `json:"expected_version,omitempty" jsonschema:"Optional optimistic concurrency version check"`
	Force           bool   `json:"force,omitempty" jsonschema:"Force reopen even if owned by another agent"`
}

// DeleteTodoInput defines parameters for delete_todo.
type DeleteTodoInput struct {
	ID              string `json:"id" jsonschema:"Todo ID to delete"`
	AgentID         string `json:"agent_id,omitempty" jsonschema:"Explicit caller agent identity override"`
	ExpectedVersion int64  `json:"expected_version,omitempty" jsonschema:"Optional optimistic concurrency version check"`
	Force           bool   `json:"force,omitempty" jsonschema:"Force deletion even if owned by another agent"`
}

// DeleteTodoOutput confirms deletion of a Todo item.
type DeleteTodoOutput struct {
	Deleted bool   `json:"deleted"`
	ID      string `json:"id"`
}

// TodoOutput wraps a single Todo item.
type TodoOutput struct {
	Todo core.Todo `json:"todo"`
}

// ListProjectsInput defines parameters for list_projects.
type ListProjectsInput struct{}

// ListProjectsOutput defines the result of list_projects.
type ListProjectsOutput struct {
	Projects []core.ProjectSummary `json:"projects"`
	Count    int                   `json:"count"`
}

// ListAgentsInput defines parameters for list_agents.
type ListAgentsInput struct {
	ProjectPath string `json:"project_path,omitempty" jsonschema:"Optional project directory path to prioritize agents active in that project"`
}

// ListAgentsOutput defines the result of list_agents.
type ListAgentsOutput struct {
	Agents []core.AgentProfile `json:"agents"`
	Count  int                 `json:"count"`
}

// SetAgentRemarkInput defines parameters for set_agent_remark.
type SetAgentRemarkInput struct {
	AgentID string `json:"agent_id" jsonschema:"Canonical agent_id to annotate"`
	Remark  string `json:"remark" jsonschema:"Human-readable remark or alias (empty string clears the remark)"`
}

// AgentOutput wraps a single AgentProfile.
type AgentOutput struct {
	Agent core.AgentProfile `json:"agent"`
}
