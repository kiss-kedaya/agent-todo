//go:build windows

package main

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func hasShellTrayWindow() bool {
	cls, err := syscall.UTF16PtrFromString("Shell_TrayWnd")
	if err != nil {
		return false
	}
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
	return hwnd != 0
}

func TestWindowsTrayStructSizesAndStickyIcon(t *testing.T) {
	if runtime.GOARCH == "amd64" {
		if got := unsafe.Sizeof(notifyIconDataW{}); got != 976 {
			t.Fatalf("sizeof(notifyIconDataW) = %d, want 976 on windows/amd64", got)
		}
		if got := unsafe.Sizeof(wndClassExW{}); got != 80 {
			t.Fatalf("sizeof(wndClassExW) = %d, want 80 on windows/amd64", got)
		}
		if got := unsafe.Sizeof(winMsg{}); got != 48 {
			t.Fatalf("sizeof(winMsg) = %d, want 48 on windows/amd64", got)
		}
	}

	hicon, own := buildStickyNoteHIcon()
	if hicon == 0 || !own {
		t.Fatalf("buildStickyNoteHIcon returned hicon=%d own=%v, want non-zero owned HICON", hicon, own)
	}
	_, _, _ = procDestroyIcon.Call(hicon)

	for _, sz := range []int{16, 20, 24, 32, 48} {
		h, owned := buildStickyNoteHIconSized(sz)
		if h == 0 || !owned {
			t.Fatalf("buildStickyNoteHIconSized(%d) returned h=%d owned=%v", sz, h, owned)
		}
		_, _, _ = procDestroyIcon.Call(h)
	}
}

func TestWindowsTrayStartAndStop(t *testing.T) {
	if !hasShellTrayWindow() {
		t.Skip("Shell_TrayWnd unavailable in headless/sandbox session; skipping live Shell_NotifyIconW test")
	}
	tc := startPlatformTray(&App{})
	if tc == nil {
		t.Fatal("startPlatformTray returned nil despite Shell_TrayWnd present")
	}
	tc.SetTooltip("Agent Todo — 测试提示")
	tc.Stop()
}
