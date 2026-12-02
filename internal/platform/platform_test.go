package platform

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDefaultDBPathOverride(t *testing.T) {
	custom := filepath.Join(t.TempDir(), "nested", "custom.db")
	t.Setenv("TODO_DB_PATH", custom)

	got, err := DefaultDBPath()
	if err != nil {
		t.Fatalf("DefaultDBPath: %v", err)
	}
	if got != filepath.Clean(custom) {
		t.Fatalf("got %q, want %q", got, filepath.Clean(custom))
	}

	t.Setenv("TODO_DB_PATH", "")
	def, err := DefaultDBPath()
	if err != nil {
		t.Fatalf("DefaultDBPath default: %v", err)
	}
	if filepath.Base(def) != "todos.db" {
		t.Fatalf("expected todos.db basename, got %q", def)
	}
}

func TestAcquireFileLockMutualExclusion(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "todos.db.lock")
	const workers = 8
	const iters = 15

	var active atomic.Int32
	var violations atomic.Int32
	var wg sync.WaitGroup

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				unlock, err := AcquireFileLock(context.Background(), lockPath, 5*time.Second)
				if err != nil {
					t.Errorf("AcquireFileLock: %v", err)
					return
				}
				if cur := active.Add(1); cur != 1 {
					violations.Add(1)
				}
				time.Sleep(500 * time.Microsecond)
				active.Add(-1)
				if err := unlock(); err != nil {
					t.Errorf("unlock: %v", err)
				}
			}
		}()
	}
	wg.Wait()

	if v := violations.Load(); v != 0 {
		t.Fatalf("observed %d mutual exclusion violations", v)
	}
}
