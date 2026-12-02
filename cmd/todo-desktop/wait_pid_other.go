//go:build !windows

package main

import (
	"syscall"
	"time"
)

// waitForProcessExit polls pid until it exits or timeout elapses on Unix/macOS.
func waitForProcessExit(pid int, timeout time.Duration) {
	if pid <= 0 {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			time.Sleep(150 * time.Millisecond)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}
