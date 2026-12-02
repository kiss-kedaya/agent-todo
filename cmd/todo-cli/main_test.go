package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kedaya/todo/internal/core"
)

func newCLITestTempDir(t *testing.T) string {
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

func TestCLISubcommandsRoundtrip(t *testing.T) {
	binName := "todo-cli"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(newCLITestTempDir(t), binName)
	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build todo-cli: %v\n%s", err, string(out))
	}

	dbPath := filepath.Join(newCLITestTempDir(t), "todos.db")
	projDir := t.TempDir()

	run := func(args ...string) string {
		cmd := exec.Command(binPath, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("todo-cli %v failed: %v\nstderr=%s\nstdout=%s", args, err, stderr.String(), stdout.String())
		}
		return stdout.String()
	}

	// create
	createdRaw := run("create", "--db", dbPath, "--project", projDir, "--title", "CLI task", "--notes", "n1", "--agent", "cli-a", "--json")
	var created core.Todo
	if err := json.Unmarshal([]byte(createdRaw), &created); err != nil {
		t.Fatalf("unmarshal create: %v (%s)", err, createdRaw)
	}
	if created.CreatedBy != "cli-a" || created.Status != core.StatusOpen {
		t.Fatalf("unexpected created todo: %+v", created)
	}

	// claim
	claimedRaw := run("claim", "--db", dbPath, "--id", created.ID, "--agent", "cli-b", "--json")
	var claimed core.Todo
	if err := json.Unmarshal([]byte(claimedRaw), &claimed); err != nil {
		t.Fatalf("unmarshal claim: %v", err)
	}
	if claimed.OwnerAgent != "cli-b" || claimed.Status != core.StatusInProgress {
		t.Fatalf("unexpected claimed todo: %+v", claimed)
	}

	// update (including clearing notes with --notes "")
	updatedRaw := run("update", "--db", dbPath, "--id", created.ID, "--notes", "", "--title", "CLI task updated", "--agent", "cli-b", "--json")
	var updated core.Todo
	if err := json.Unmarshal([]byte(updatedRaw), &updated); err != nil {
		t.Fatalf("unmarshal update: %v", err)
	}
	if updated.Title != "CLI task updated" || updated.Notes != "" {
		t.Fatalf("unexpected updated todo: %+v", updated)
	}

	// complete
	compRaw := run("complete", "--db", dbPath, "--id", created.ID, "--agent", "cli-b", "--json")
	var completed core.Todo
	if err := json.Unmarshal([]byte(compRaw), &completed); err != nil {
		t.Fatalf("unmarshal complete: %v", err)
	}
	if completed.Status != core.StatusDone || completed.CompletedAt == nil {
		t.Fatalf("unexpected completed todo: %+v", completed)
	}

	// list --all
	listRaw := run("list", "--db", dbPath, "--project", projDir, "--all", "--json")
	var todos []core.Todo
	if err := json.Unmarshal([]byte(listRaw), &todos); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	if len(todos) != 1 || todos[0].ID != created.ID {
		t.Fatalf("unexpected list output: %+v", todos)
	}

	// reopen
	reopenRaw := run("reopen", "--db", dbPath, "--id", created.ID, "--agent", "cli-b", "--json")
	var reopened core.Todo
	if err := json.Unmarshal([]byte(reopenRaw), &reopened); err != nil {
		t.Fatalf("unmarshal reopen: %v", err)
	}
	if reopened.Status != core.StatusOpen || reopened.CompletedAt != nil {
		t.Fatalf("unexpected reopened todo: %+v", reopened)
	}

	// projects & events
	projOut := run("projects", "--db", dbPath, "--json")
	if !strings.Contains(projOut, created.ProjectKey) {
		t.Fatalf("projects missing %s: %s", created.ProjectKey, projOut)
	}
	evOut := run("events", "--db", dbPath, "--id", created.ID, "--json")
	if !strings.Contains(evOut, `"reopen"`) || !strings.Contains(evOut, `"complete"`) {
		t.Fatalf("events missing actions: %s", evOut)
	}

	// create with --status waiting, filter list --status waiting, and delete
	waitRaw := run("create", "--db", dbPath, "--project", projDir, "--title", "Wait confirmation", "--status", "waiting", "--agent", "cli-a", "--json")
	var waiting core.Todo
	if err := json.Unmarshal([]byte(waitRaw), &waiting); err != nil {
		t.Fatalf("unmarshal waiting create: %v (%s)", err, waitRaw)
	}
	if waiting.Status != core.StatusWaiting {
		t.Fatalf("waiting.Status = %q, want waiting", waiting.Status)
	}
	waitListRaw := run("list", "--db", dbPath, "--project", projDir, "--status", "waiting", "--json")
	var waitList []core.Todo
	if err := json.Unmarshal([]byte(waitListRaw), &waitList); err != nil {
		t.Fatalf("unmarshal waiting list: %v", err)
	}
	if len(waitList) != 1 || waitList[0].ID != waiting.ID {
		t.Fatalf("unexpected waiting list: %+v", waitList)
	}
	projText := run("projects", "--db", dbPath)
	if !strings.Contains(projText, "waiting=1") {
		t.Fatalf("projects output missing waiting=1: %s", projText)
	}
	delRaw := run("delete", "--db", dbPath, "--id", waiting.ID, "--agent", "cli-a", "--version", "1", "--json")
	if !strings.Contains(delRaw, `"deleted": true`) {
		t.Fatalf("unexpected delete output: %s", delRaw)
	}

	// install dry-run in isolated temp home
	isoHome := t.TempDir()
	instOut := run("install", "--home", isoHome, "--dry-run")
	if !strings.Contains(instOut, "project-todo install (dry-run)") {
		t.Fatalf("expected dry-run install output, got %q", instOut)
	}
}
