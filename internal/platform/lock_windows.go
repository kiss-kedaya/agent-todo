//go:build windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func acquireOSLock(ctx context.Context, f *os.File, deadline time.Time) error {
	h := windows.Handle(f.Fd())
	const flags = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	var ol windows.Overlapped

	for {
		err := windows.LockFileEx(h, flags, 0, 1, 0, &ol)
		if err == nil {
			return nil
		}
		if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) && !errors.Is(err, windows.ERROR_IO_PENDING) {
			return fmt.Errorf("LockFileEx %s: %w", f.Name(), err)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout acquiring LockFileEx on %s: %w", f.Name(), err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func releaseOSLock(f *os.File) error {
	h := windows.Handle(f.Fd())
	var ol windows.Overlapped
	if err := windows.UnlockFileEx(h, 0, 1, 0, &ol); err != nil {
		return fmt.Errorf("UnlockFileEx %s: %w", f.Name(), err)
	}
	return nil
}
