package mcpserver_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kedaya/todo/internal/core"
	mcpserver "github.com/kedaya/todo/internal/mcp"
	"github.com/kedaya/todo/internal/store"
)

func newMCPTestTempDir(t *testing.T) string {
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

func TestMCPStdioLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tmpDir := newMCPTestTempDir(t)
	binName := "todo-mcp"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(tmpDir, binName)

	buildCmd := exec.CommandContext(ctx, "go", "build", "-o", binPath, "../../cmd/todo-mcp")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build todo-mcp: %v\n%s", err, string(out))
	}

	dbPath := filepath.Join(tmpDir, "todos.db")
	projDir := t.TempDir()
	expectedProjKey, _, err := core.ResolveProjectKey(projDir)
	if err != nil {
		t.Fatalf("ResolveProjectKey: %v", err)
	}

	cmd := exec.Command(binPath, "--db", dbPath)
	transport := &mcp.CommandTransport{Command: cmd}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-mcp-client", Version: "1.0.0"}, nil)

	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}
	defer func() { _ = session.Close() }()

	// 1. Verify tools/list
	toolsRes, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	wantTools := map[string]bool{
		"list_todos":       false,
		"create_todo":      false,
		"claim_todo":       false,
		"update_todo":      false,
		"complete_todo":    false,
		"reopen_todo":      false,
		"delete_todo":      false,
		"list_projects":    false,
		"list_agents":      false,
		"set_agent_remark": false,
	}
	for _, tl := range toolsRes.Tools {
		if _, ok := wantTools[tl.Name]; ok {
			wantTools[tl.Name] = true
		}
	}
	for name, seen := range wantTools {
		if !seen {
			t.Fatalf("missing expected MCP tool %q", name)
		}
	}

	// 2. create_todo
	createRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_todo",
		Arguments: map[string]any{
			"project_path": projDir,
			"title":        "Verify MCP stdio roundtrip",
			"notes":        "Created by claude",
			"agent_id":     "claude:sess-1",
		},
	})
	if err != nil {
		t.Fatalf("create_todo call: %v", err)
	}
	if createRes.IsError {
		t.Fatalf("create_todo error: %+v", createRes.Content)
	}
	var createdOut mcpserver.TodoOutput
	unmarshalToolResult(t, createRes, &createdOut)
	todoID := createdOut.Todo.ID
	if todoID == "" || createdOut.Todo.CreatedBy != "claude:sess-1" || createdOut.Todo.ProjectKey != expectedProjKey {
		t.Fatalf("unexpected create_todo output: %+v", createdOut)
	}

	// 3. list_todos
	listRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "list_todos",
		Arguments: map[string]any{
			"project_path": projDir,
		},
	})
	if err != nil {
		t.Fatalf("list_todos call: %v", err)
	}
	var listOut mcpserver.ListTodosOutput
	unmarshalToolResult(t, listRes, &listOut)
	if listOut.Count != 1 || len(listOut.Todos) != 1 || listOut.Todos[0].ID != todoID {
		t.Fatalf("unexpected list_todos output: %+v", listOut)
	}

	// 4. claim_todo by codex:sess-2
	claimRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "claim_todo",
		Arguments: map[string]any{
			"id":       todoID,
			"agent_id": "codex:sess-2",
		},
	})
	if err != nil {
		t.Fatalf("claim_todo call: %v", err)
	}
	if claimRes.IsError {
		t.Fatalf("claim_todo error: %+v", claimRes.Content)
	}
	var claimedOut mcpserver.TodoOutput
	unmarshalToolResult(t, claimRes, &claimedOut)
	if claimedOut.Todo.OwnerAgent != "codex:sess-2" || claimedOut.Todo.Status != core.StatusInProgress {
		t.Fatalf("unexpected claim_todo output: %+v", claimedOut)
	}

	// 5. claim_todo conflict by gemini:sess-3 without force
	conflictRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "claim_todo",
		Arguments: map[string]any{
			"id":       todoID,
			"agent_id": "gemini:sess-3",
		},
	})
	if err != nil {
		t.Fatalf("conflict claim_todo call: %v", err)
	}
	if !conflictRes.IsError {
		t.Fatalf("expected IsError=true on owner conflict, got %+v", conflictRes)
	}

	// 6. update_todo by codex:sess-2
	updRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_todo",
		Arguments: map[string]any{
			"id":       todoID,
			"notes":    "Updated via MCP",
			"agent_id": "codex:sess-2",
		},
	})
	if err != nil {
		t.Fatalf("update_todo call: %v", err)
	}
	if updRes.IsError {
		t.Fatalf("update_todo error: %+v", updRes.Content)
	}

	// 7. complete_todo by codex:sess-2
	compRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "complete_todo",
		Arguments: map[string]any{
			"id":       todoID,
			"agent_id": "codex:sess-2",
		},
	})
	if err != nil {
		t.Fatalf("complete_todo call: %v", err)
	}
	if compRes.IsError {
		t.Fatalf("complete_todo error: %+v", compRes.Content)
	}
	var compOut mcpserver.TodoOutput
	unmarshalToolResult(t, compRes, &compOut)
	if compOut.Todo.Status != core.StatusDone || compOut.Todo.CompletedAt == nil {
		t.Fatalf("unexpected complete_todo output: %+v", compOut)
	}

	// 8. list_todos again (include_done defaults true)
	listRes2, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "list_todos",
		Arguments: map[string]any{
			"project_path": projDir,
		},
	})
	if err != nil {
		t.Fatalf("list_todos 2 call: %v", err)
	}
	var listOut2 mcpserver.ListTodosOutput
	unmarshalToolResult(t, listRes2, &listOut2)
	if listOut2.Count != 1 || listOut2.Todos[0].Status != core.StatusDone || listOut2.Todos[0].Notes != "Updated via MCP" {
		t.Fatalf("unexpected list_todos 2 output: %+v", listOut2)
	}

	// 9. list_projects
	projRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_projects",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatalf("list_projects call: %v", err)
	}
	var projOut mcpserver.ListProjectsOutput
	unmarshalToolResult(t, projRes, &projOut)
	if projOut.Count != 1 || projOut.Projects[0].DoneCount != 1 {
		t.Fatalf("unexpected list_projects output: %+v", projOut)
	}

	// 9a. set_agent_remark & list_agents roundtrip
	remRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "set_agent_remark",
		Arguments: map[string]any{
			"agent_id": "codex:sess-2",
			"remark":   "Backend Worker",
		},
	})
	if err != nil || remRes.IsError {
		t.Fatalf("set_agent_remark failed: err=%v res=%+v", err, remRes)
	}
	agentsRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_agents",
		Arguments: map[string]any{"project_path": projDir},
	})
	if err != nil || agentsRes.IsError {
		t.Fatalf("list_agents failed: err=%v res=%+v", err, agentsRes)
	}
	var agentsOut mcpserver.ListAgentsOutput
	unmarshalToolResult(t, agentsRes, &agentsOut)
	foundRemark := false
	for _, a := range agentsOut.Agents {
		if a.AgentID == "codex:sess-2" && a.Remark == "Backend Worker" {
			foundRemark = true
			break
		}
	}
	if !foundRemark {
		t.Fatalf("expected codex:sess-2 remark in list_agents, got %+v", agentsOut)
	}

	// 9b. create_todo without explicit agent_id falls back to MCP clientInfo + PID
	fallbackRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_todo",
		Arguments: map[string]any{
			"project_path": projDir,
			"title":        "ClientInfo fallback task",
		},
	})
	if err != nil {
		t.Fatalf("fallback create_todo call: %v", err)
	}
	if fallbackRes.IsError {
		t.Fatalf("fallback create_todo error: %+v", fallbackRes.Content)
	}
	var fallbackOut mcpserver.TodoOutput
	unmarshalToolResult(t, fallbackRes, &fallbackOut)
	if !strings.HasPrefix(fallbackOut.Todo.CreatedBy, "test-mcp-client@1.0.0-") {
		t.Fatalf("expected CreatedBy from clientInfo fallback, got %q", fallbackOut.Todo.CreatedBy)
	}

	// 9c. create_todo with status=waiting -> reopen_todo(waiting) -> delete_todo
	waitRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_todo",
		Arguments: map[string]any{
			"project_path": projDir,
			"title":        "Wait for user signoff",
			"status":       "waiting",
			"agent_id":     "claude:sess-1",
		},
	})
	if err != nil {
		t.Fatalf("create_todo(waiting) call: %v", err)
	}
	if waitRes.IsError {
		t.Fatalf("create_todo(waiting) error: %+v", waitRes.Content)
	}
	var waitOut mcpserver.TodoOutput
	unmarshalToolResult(t, waitRes, &waitOut)
	if waitOut.Todo.Status != core.StatusWaiting {
		t.Fatalf("expected waiting status, got %q", waitOut.Todo.Status)
	}

	// list_projects shows waiting_count=1
	projRes2, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_projects",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatalf("list_projects 2 call: %v", err)
	}
	var projOut2 mcpserver.ListProjectsOutput
	unmarshalToolResult(t, projRes2, &projOut2)
	if projOut2.Count != 1 || projOut2.Projects[0].WaitingCount != 1 {
		t.Fatalf("expected WaitingCount=1, got %+v", projOut2)
	}

	// claim_todo promotes waiting -> in_progress
	claimWaitRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "claim_todo",
		Arguments: map[string]any{
			"id":       waitOut.Todo.ID,
			"agent_id": "codex:sess-2",
		},
	})
	if err != nil || claimWaitRes.IsError {
		t.Fatalf("claim_todo(waiting) failed: err=%v res=%+v", err, claimWaitRes)
	}
	var claimWaitOut mcpserver.TodoOutput
	unmarshalToolResult(t, claimWaitRes, &claimWaitOut)
	if claimWaitOut.Todo.Status != core.StatusInProgress {
		t.Fatalf("expected claim_todo(waiting) -> in_progress, got %q", claimWaitOut.Todo.Status)
	}

	// delete_todo rejects non-owner without force
	delConflictRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "delete_todo",
		Arguments: map[string]any{
			"id":       waitOut.Todo.ID,
			"agent_id": "gemini:sess-3",
		},
	})
	if err != nil {
		t.Fatalf("delete_todo conflict call: %v", err)
	}
	if !delConflictRes.IsError {
		t.Fatalf("expected delete_todo conflict error for non-owner")
	}

	// delete_todo succeeds for owner with expected_version
	delRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "delete_todo",
		Arguments: map[string]any{
			"id":               waitOut.Todo.ID,
			"agent_id":         "codex:sess-2",
			"expected_version": claimWaitOut.Todo.Version,
		},
	})
	if err != nil || delRes.IsError {
		t.Fatalf("delete_todo failed: err=%v res=%+v", err, delRes)
	}
	var delOut mcpserver.DeleteTodoOutput
	unmarshalToolResult(t, delRes, &delOut)
	if !delOut.Deleted || delOut.ID != waitOut.Todo.ID {
		t.Fatalf("unexpected delete_todo output: %+v", delOut)
	}

	// 10. Close MCP session and verify direct SQLite persistence
	if err := session.Close(); err != nil {
		t.Fatalf("session.Close: %v", err)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open(%s): %v", dbPath, err)
	}
	defer func() { _ = st.Close() }()

	persisted, err := st.GetTodo(ctx, todoID)
	if err != nil {
		t.Fatalf("GetTodo: %v", err)
	}
	if persisted.CreatedBy != "claude:sess-1" || persisted.OwnerAgent != "codex:sess-2" || persisted.Status != core.StatusDone || persisted.CompletedAt == nil {
		t.Fatalf("persisted todo mismatch: %+v", persisted)
	}
}

func unmarshalToolResult(t *testing.T, res *mcp.CallToolResult, dst any) {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatal("empty tool result content")
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected *mcp.TextContent, got %T", res.Content[0])
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(tc.Text)), dst); err != nil {
		t.Fatalf("unmarshal tool text %q: %v", tc.Text, err)
	}
}
