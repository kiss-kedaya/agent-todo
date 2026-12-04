package store_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kedaya/todo/internal/store"
)

func newAgentTestTempDir(t *testing.T) string {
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

func TestStoreAgentAutoRegistrationAndRemarks(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(newAgentTestTempDir(t), "todos.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	projDir := t.TempDir()

	// 1. TouchAgent auto-registers a distinct session agent.
	prof, err := st.TouchAgent(ctx, store.TouchAgentInput{
		AgentID:    "antigravity:6b0be260-935d-401b-adc9-e536a702574a",
		Client:     "antigravity",
		ProjectKey: projDir,
	})
	if err != nil {
		t.Fatalf("TouchAgent: %v", err)
	}
	if prof.AgentID != "antigravity:6b0be260-935d-401b-adc9-e536a702574a" || prof.Client != "antigravity" || prof.Remark != "" {
		t.Fatalf("unexpected agent profile: %+v", prof)
	}

	// 2. Repeated TouchAgent with identical client & project is read-only (no write churn).
	prof2, err := st.TouchAgent(ctx, store.TouchAgentInput{
		AgentID:    prof.AgentID,
		Client:     "antigravity",
		ProjectKey: projDir,
	})
	if err != nil {
		t.Fatalf("TouchAgent repeat: %v", err)
	}
	if prof2.UpdatedAt != prof.UpdatedAt {
		t.Fatalf("repeat TouchAgent should not rewrite unchanged row: got %s vs %s", prof2.UpdatedAt, prof.UpdatedAt)
	}

	// 3. SetAgentRemark sets and clears human-readable remarks.
	updated, err := st.SetAgentRemark(ctx, prof.AgentID, "发票对接助手")
	if err != nil {
		t.Fatalf("SetAgentRemark: %v", err)
	}
	if updated.Remark != "发票对接助手" || updated.Client != "antigravity" {
		t.Fatalf("unexpected updated remark profile: %+v", updated)
	}

	// 4. CreateTodo also registers its actor/owner so ListAgents merges everyone cleanly.
	if _, err := st.CreateTodo(ctx, store.CreateTodoInput{
		ProjectPath: projDir,
		Title:       "Seed task",
		AgentID:     "codex:thread-9",
		OwnerAgent:  "claude-code:sess-4",
	}); err != nil {
		t.Fatalf("CreateTodo: %v", err)
	}

	agents, err := st.ListAgents(ctx, projDir)
	if err != nil {
		t.Fatalf("ListAgents: %v", err)
	}
	if len(agents) < 3 {
		t.Fatalf("expected >= 3 agents, got %d: %+v", len(agents), agents)
	}
	if agents[0].AgentID != prof.AgentID || agents[0].Remark != "发票对接助手" {
		t.Fatalf("expected remarked project agent first, got %+v", agents[0])
	}

	// 5. Clearing remark works cleanly.
	cleared, err := st.SetAgentRemark(ctx, prof.AgentID, "")
	if err != nil {
		t.Fatalf("clear remark: %v", err)
	}
	if cleared.Remark != "" {
		t.Fatalf("expected empty remark after clear, got %q", cleared.Remark)
	}

	// 6. Strict per-project isolation: agents from another project must not leak into projDir.
	otherProj := t.TempDir()
	if _, err := st.TouchAgent(ctx, store.TouchAgentInput{
		AgentID:    "antigravity:other-project-noise",
		Client:     "antigravity",
		ProjectKey: otherProj,
	}); err != nil {
		t.Fatalf("TouchAgent otherProj: %v", err)
	}
	projAgents, err := st.ListAgents(ctx, projDir)
	if err != nil {
		t.Fatalf("ListAgents(projDir): %v", err)
	}
	for _, a := range projAgents {
		if a.AgentID == "antigravity:other-project-noise" {
			t.Fatalf("cross-project agent leaked into projDir: %+v", projAgents)
		}
	}

	// 7. PruneUnreferencedAgents removes empty unreferenced agents while keeping todo-referenced ones.
	removed, err := st.PruneUnreferencedAgents(ctx)
	if err != nil {
		t.Fatalf("PruneUnreferencedAgents: %v", err)
	}
	if removed < 2 {
		t.Fatalf("expected >= 2 unreferenced agents pruned, got %d", removed)
	}
	if _, found, err := st.GetAgent(ctx, "antigravity:other-project-noise"); err != nil || found {
		t.Fatalf("expected noise agent to be pruned, found=%v err=%v", found, err)
	}

	// 8. DeleteAgent explicitly removes an agent row.
	if _, err := st.SetAgentRemark(ctx, "antigravity:explicit-del", "Temp"); err != nil {
		t.Fatalf("SetAgentRemark: %v", err)
	}
	if err := st.DeleteAgent(ctx, "antigravity:explicit-del"); err != nil {
		t.Fatalf("DeleteAgent: %v", err)
	}
	if _, found, err := st.GetAgent(ctx, "antigravity:explicit-del"); err != nil || found {
		t.Fatalf("expected deleted agent to be gone, found=%v err=%v", found, err)
	}
}
