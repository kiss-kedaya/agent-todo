//go:build windows

package main

import (
	"fmt"
	"math"
	"sync"
	"syscall"
	"unsafe"
)

const (
	gwlExStyle  int     = -20
	wsExLayered uintptr = 0x00080000
	lwaAlpha    uintptr = 0x00000002
	swShow      uintptr = 5
	swRestore   uintptr = 9
)

var (
	kernel32DLL                    = syscall.NewLazyDLL("kernel32.dll")
	user32DLL                      = syscall.NewLazyDLL("user32.dll")
	procGetCurrentProcessId        = kernel32DLL.NewProc("GetCurrentProcessId")
	procGetCurrentThreadId         = kernel32DLL.NewProc("GetCurrentThreadId")
	procEnumWindows                = user32DLL.NewProc("EnumWindows")
	procFindWindowW                = user32DLL.NewProc("FindWindowW")
	procGetWindowThreadProcessId   = user32DLL.NewProc("GetWindowThreadProcessId")
	procGetWindowTextW             = user32DLL.NewProc("GetWindowTextW")
	procIsWindowVisible            = user32DLL.NewProc("IsWindowVisible")
	procIsIconic                   = user32DLL.NewProc("IsIconic")
	procShowWindow                 = user32DLL.NewProc("ShowWindow")
	procGetForegroundWindow        = user32DLL.NewProc("GetForegroundWindow")
	procAttachThreadInput          = user32DLL.NewProc("AttachThreadInput")
	procBringWindowToTop           = user32DLL.NewProc("BringWindowToTop")
	procSetForegroundWindow        = user32DLL.NewProc("SetForegroundWindow")
	procGetWindowLongPtrW          = user32DLL.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW          = user32DLL.NewProc("SetWindowLongPtrW")
	procGetWindowLongW             = user32DLL.NewProc("GetWindowLongW")
	procSetWindowLongW             = user32DLL.NewProc("SetWindowLongW")
	procSetLayeredWindowAttributes = user32DLL.NewProc("SetLayeredWindowAttributes")
)

func bringWindowToFront(title string) {
	hwnd := findProcessWindow(title)
	if hwnd == 0 {
		return
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
	} else {
		_, _, _ = procShowWindow.Call(hwnd, swShow)
	}
	fgWnd, _, _ := procGetForegroundWindow.Call()
	curTID, _, _ := procGetCurrentThreadId.Call()
	var fgTID uintptr
	if fgWnd != 0 {
		fgTID, _, _ = procGetWindowThreadProcessId.Call(fgWnd, 0)
	}
	attached := false
	if fgTID != 0 && fgTID != curTID {
		r, _, _ := procAttachThreadInput.Call(fgTID, curTID, 1)
		attached = r != 0
	}
	_, _, _ = procBringWindowToTop.Call(hwnd)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	if attached {
		_, _, _ = procAttachThreadInput.Call(fgTID, curTID, 0)
	}
}

func isWindowVisibleAndForeground(title string) bool {
	hwnd := findProcessWindow(title)
	if hwnd == 0 {
		return false
	}
	if vis, _, _ := procIsWindowVisible.Call(hwnd); vis == 0 {
		return false
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		return false
	}
	fg, _, _ := procGetForegroundWindow.Call()
	return fg == hwnd
}

func setWindowOpacity(title string, opacity float64) error {
	opacity = ClampOpacity(opacity)
	hwnd := findProcessWindow(title)
	if hwnd == 0 {
		return nil
	}

	exStyle, err := getWindowLongPtr(hwnd, gwlExStyle)
	if err != nil {
		return err
	}

	if opacity >= 0.999 {
		if exStyle&wsExLayered != 0 {
			_, _, _ = procSetLayeredWindowAttributes.Call(hwnd, 0, 255, lwaAlpha)
			if err := setWindowLongPtr(hwnd, gwlExStyle, exStyle&^wsExLayered); err != nil {
				return err
			}
		}
		return nil
	}

	alpha := byte(math.Round(opacity * 255.0))
	if alpha < 1 {
		alpha = 1
	}

	if exStyle&wsExLayered == 0 {
		if err := setWindowLongPtr(hwnd, gwlExStyle, exStyle|wsExLayered); err != nil {
			return err
		}
	}

	r1, _, callErr := procSetLayeredWindowAttributes.Call(hwnd, 0, uintptr(alpha), lwaAlpha)
	if r1 == 0 {
		return fmt.Errorf("SetLayeredWindowAttributes: %w", callErr)
	}
	return nil
}

type windowSearchState struct {
	pid          uint32
	title        string
	visibleMatch uintptr
	anyMatch     uintptr
}

var (
	enumWindowsOnce     sync.Once
	enumWindowsCallback uintptr
	windowSearchMu      sync.Mutex
	activeWindowSearch  *windowSearchState
)

func getEnumWindowsCallback() uintptr {
	enumWindowsOnce.Do(func() {
		enumWindowsCallback = syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
			state := activeWindowSearch
			if state == nil {
				return 0
			}
			if state.pid != 0 && windowProcessID(hwnd) != state.pid {
				return 1
			}
			if state.title != "" && getWindowText(hwnd) != state.title {
				return 1
			}
			if state.anyMatch == 0 {
				state.anyMatch = hwnd
			}
			vis, _, _ := procIsWindowVisible.Call(hwnd)
			if vis != 0 {
				state.visibleMatch = hwnd
				return 0
			}
			return 1
		})
	})
	return enumWindowsCallback
}

func findProcessWindow(title string) uintptr {
	pid := currentProcessID()
	search := &windowSearchState{
		pid:   pid,
		title: title,
	}

	func() {
		windowSearchMu.Lock()
		defer func() {
			activeWindowSearch = nil
			windowSearchMu.Unlock()
		}()
		activeWindowSearch = search
		_, _, _ = procEnumWindows.Call(getEnumWindowsCallback(), 0)
	}()

	if search.visibleMatch != 0 {
		return search.visibleMatch
	}
	if search.anyMatch != 0 {
		return search.anyMatch
	}

	if title != "" {
		ptr, err := syscall.UTF16PtrFromString(title)
		if err == nil {
			hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(ptr)))
			if hwnd != 0 && (pid == 0 || windowProcessID(hwnd) == pid) {
				return hwnd
			}
		}
	}
	return 0
}

func currentProcessID() uint32 {
	r1, _, _ := procGetCurrentProcessId.Call()
	return uint32(r1)
}

func windowProcessID(hwnd uintptr) uint32 {
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func getWindowText(hwnd uintptr) string {
	var buf [256]uint16
	r1, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r1 == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:r1])
}

func getWindowLongPtr(hwnd uintptr, index int) (uintptr, error) {
	proc := procGetWindowLongPtrW
	if proc.Find() != nil {
		proc = procGetWindowLongW
	}
	r1, _, err := proc.Call(hwnd, uintptr(index))
	if r1 == 0 && err != nil && err != syscall.Errno(0) {
		return 0, fmt.Errorf("GetWindowLongPtrW: %w", err)
	}
	return r1, nil
}

func setWindowLongPtr(hwnd uintptr, index int, value uintptr) error {
	proc := procSetWindowLongPtrW
	if proc.Find() != nil {
		proc = procSetWindowLongW
	}
	r1, _, err := proc.Call(hwnd, uintptr(index), value)
	if r1 == 0 && err != nil && err != syscall.Errno(0) {
		return fmt.Errorf("SetWindowLongPtrW: %w", err)
	}
	return nil
}
