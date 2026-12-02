package platform

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var processLockMu sync.Map // map[string]*sync.Mutex

func getProcessMutex(lockPath string) *sync.Mutex {
	clean := filepath.Clean(lockPath)
	v, _ := processLockMu.LoadOrStore(clean, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// AcquireFileLock acquires both an in-process mutex and an OS-level exclusive
// advisory file lock on lockPath, waiting up to timeout or until ctx is canceled.
// The returned unlock function must always be called to release both locks.
func AcquireFileLock(ctx context.Context, lockPath string, timeout time.Duration) (func() error, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		return nil, fmt.Errorf("create lock dir: %w", err)
	}

	mu := getProcessMutex(lockPath)

	// Acquire in-process mutex while respecting context/timeout.
	lockedCh := make(chan struct{})
	cancelWait := make(chan struct{})
	go func() {
		mu.Lock()
		select {
		case <-cancelWait:
			mu.Unlock()
		default:
			close(lockedCh)
		}
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-lockedCh:
	case <-ctx.Done():
		close(cancelWait)
		return nil, ctx.Err()
	case <-timer.C:
		close(cancelWait)
		return nil, fmt.Errorf("timeout waiting for in-process lock %s: %w", lockPath, context.DeadlineExceeded)
	}

	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		mu.Unlock()
		return nil, fmt.Errorf("open lock file %s: %w", lockPath, err)
	}

	deadline := time.Now().Add(timeout)
	if err := acquireOSLock(ctx, f, deadline); err != nil {
		_ = f.Close()
		mu.Unlock()
		return nil, err
	}

	var once sync.Once
	return func() error {
		var releaseErr error
		once.Do(func() {
			err1 := releaseOSLock(f)
			err2 := f.Close()
			mu.Unlock()
			if err1 != nil {
				releaseErr = err1
			} else {
				releaseErr = err2
			}
		})
		return releaseErr
	}, nil
}
