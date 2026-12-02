//go:build windows

package main

import (
	"syscall"
	"time"
)

// waitForProcessExit waits up to timeout for pid to terminate on Windows using
// kernel SYNCHRONIZE wait (zero busy polling), followed by a brief grace delay
// so WebView2 file handles are fully released before re-opening.
func waitForProcessExit(pid int, timeout time.Duration) {
	if pid <= 0 {
		return
	}
	handle, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// Process already exited (or inaccessible).
		return
	}
	defer func() { _ = syscall.CloseHandle(handle) }()

	waitMs := uint32(timeout.Milliseconds())
	if waitMs == 0 {
		waitMs = 5000
	}
	_, _ = syscall.WaitForSingleObject(handle, waitMs)
	time.Sleep(150 * time.Millisecond)
}
