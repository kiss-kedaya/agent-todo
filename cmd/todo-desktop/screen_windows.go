//go:build windows

package main

import (
	"sync"
	"syscall"
	"unsafe"
)

const monitorInfoFPrimary uint32 = 0x00000001

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type winMonitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

var (
	procEnumDisplayMonitors = user32DLL.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32DLL.NewProc("GetMonitorInfoW")

	enumMonitorsOnce     sync.Once
	enumMonitorsCallback uintptr
	monitorEnumMu        sync.Mutex
	activeMonitorRects   *[]screenRect
)

func getEnumMonitorsCallback() uintptr {
	enumMonitorsOnce.Do(func() {
		enumMonitorsCallback = syscall.NewCallback(func(hMonitor uintptr, _ uintptr, _ uintptr, _ uintptr) uintptr {
			rects := activeMonitorRects
			if rects == nil {
				return 0
			}
			var info winMonitorInfo
			info.CbSize = uint32(unsafe.Sizeof(info))
			r1, _, _ := procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(&info)))
			if r1 == 0 {
				return 1
			}
			bounds := info.RcWork
			if bounds.Right <= bounds.Left || bounds.Bottom <= bounds.Top {
				bounds = info.RcMonitor
			}
			w := int(bounds.Right - bounds.Left)
			h := int(bounds.Bottom - bounds.Top)
			if w <= 0 || h <= 0 {
				return 1
			}
			*rects = append(*rects, screenRect{
				X:         int(bounds.Left),
				Y:         int(bounds.Top),
				Width:     w,
				Height:    h,
				WorkX:     int(info.RcWork.Left),
				WorkY:     int(info.RcWork.Top),
				IsPrimary: info.DwFlags&monitorInfoFPrimary != 0,
			})
			return 1
		})
	})
	return enumMonitorsCallback
}

func listMonitorRects() []screenRect {
	var rects []screenRect
	monitorEnumMu.Lock()
	defer func() {
		activeMonitorRects = nil
		monitorEnumMu.Unlock()
	}()
	activeMonitorRects = &rects
	r1, _, _ := procEnumDisplayMonitors.Call(0, 0, getEnumMonitorsCallback(), 0)
	if r1 == 0 && len(rects) == 0 {
		return nil
	}
	return rects
}

func adjustWindowPositionForSet(x, y int) (int, int) {
	for _, r := range listMonitorRects() {
		if r.IsPrimary {
			return x - r.WorkX, y - r.WorkY
		}
	}
	return x, y
}
