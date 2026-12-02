//go:build windows

package main

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmDestroy    = 0x0002
	wmClose      = 0x0010
	wmCommand    = 0x0111
	wmNull       = 0x0000
	wmApp        = 0x8000
	wmTrayIcon   = wmApp + 1
	wmSetIcon    = 0x0080
	iconSmall    = 0
	iconBig      = 1
	wmLButtonUp  = 0x0202
	wmLButtonDbl = 0x0203
	wmRButtonUp  = 0x0205
	wmContextMnu = 0x007B

	nimAdd        = 0x00000000
	nimModify     = 0x00000001
	nimDelete     = 0x00000002
	nifMessage    = 0x00000001
	nifIcon       = 0x00000002
	nifTip        = 0x00000004
	nifInfo       = 0x00000010
	niifInfo      = 0x00000001
	niifNoSound   = 0x00000010
	mfString      = 0x00000000
	mfSeparator   = 0x00000800
	mfChecked     = 0x00000008
	mfUnchecked   = 0x00000000
	tpmLeftAlign  = 0x0000
	tpmBottomAlgn = 0x0020
	tpmRightBtn   = 0x0002

	trayMenuShow        = 1001
	trayMenuHide        = 1002
	trayMenuPin         = 1003
	trayMenuMini        = 1004
	trayMenuCheckUpdate = 1005
	trayMenuIssues      = 1006
	trayMenuQuit        = 1007
)

var (
	shell32DLL                 = syscall.NewLazyDLL("shell32.dll")
	gdi32DLL                   = syscall.NewLazyDLL("gdi32.dll")
	ole32DLL                   = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx         = ole32DLL.NewProc("CoInitializeEx")
	procCoUninitialize         = ole32DLL.NewProc("CoUninitialize")
	procShellNotifyIconW       = shell32DLL.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW       = kernel32DLL.NewProc("GetModuleHandleW")
	procRegisterClassExW       = user32DLL.NewProc("RegisterClassExW")
	procUnregisterClassW       = user32DLL.NewProc("UnregisterClassW")
	procCreateWindowExW        = user32DLL.NewProc("CreateWindowExW")
	procDestroyWindow          = user32DLL.NewProc("DestroyWindow")
	procDefWindowProcW         = user32DLL.NewProc("DefWindowProcW")
	procGetMessageW            = user32DLL.NewProc("GetMessageW")
	procTranslateMessage       = user32DLL.NewProc("TranslateMessage")
	procDispatchMessageW       = user32DLL.NewProc("DispatchMessageW")
	procPostMessageW           = user32DLL.NewProc("PostMessageW")
	procPostQuitMessage        = user32DLL.NewProc("PostQuitMessage")
	procRegisterWindowMessageW = user32DLL.NewProc("RegisterWindowMessageW")
	procCreatePopupMenu        = user32DLL.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32DLL.NewProc("AppendMenuW")
	procSetMenuDefaultItem     = user32DLL.NewProc("SetMenuDefaultItem")
	procTrackPopupMenu         = user32DLL.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32DLL.NewProc("DestroyMenu")
	procGetCursorPos           = user32DLL.NewProc("GetCursorPos")
	procLoadIconW              = user32DLL.NewProc("LoadIconW")
	procCreateIconIndirect     = user32DLL.NewProc("CreateIconIndirect")
	procDestroyIcon            = user32DLL.NewProc("DestroyIcon")
	procSendMessageW           = user32DLL.NewProc("SendMessageW")
	procCreateDIBSection       = gdi32DLL.NewProc("CreateDIBSection")
	procCreateBitmap           = gdi32DLL.NewProc("CreateBitmap")
	procDeleteObject           = gdi32DLL.NewProc("DeleteObject")
)

type winPoint struct {
	X int32
	Y int32
}

type winMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type notifyIconDataW struct {
	CbSize            uint32
	HWnd              uintptr
	UID               uint32
	UFlags            uint32
	UCallbackMessage  uint32
	HIcon             uintptr
	SzTip             [128]uint16
	DwState           uint32
	DwStateMask       uint32
	SzInfo            [256]uint16
	UTimeoutOrVersion uint32
	SzInfoTitle       [64]uint16
	DwInfoFlags       uint32
	GuidItem          [16]byte
	HBalloonIcon      uintptr
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type iconInfo struct {
	FIcon    uint32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type trayController struct {
	app          *App
	mu           sync.Mutex
	hwnd         uintptr
	hicon        uintptr
	ownIcon      bool
	taskbarMsg   uint32
	tooltip      string
	stopped      bool
	lastDblClick time.Time
	doneCh       chan struct{}
	classNamePtr *uint16
	hInstance    uintptr
}

var (
	winTrayMu      sync.Mutex
	activeWinTray  *trayController
	trayWndProcCB  uintptr
	trayWndProcSet sync.Once
)

func getTrayWndProc() uintptr {
	trayWndProcSet.Do(func() {
		trayWndProcCB = syscall.NewCallback(func(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
			winTrayMu.Lock()
			tc := activeWinTray
			winTrayMu.Unlock()
			if tc != nil {
				if handled, res := tc.handleMessage(hwnd, msg, wParam, lParam); handled {
					return res
				}
			}
			r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
			return r
		})
	})
	return trayWndProcCB
}

func startPlatformTray(app *App) *trayController {
	tc := &trayController{
		app:     app,
		tooltip: "Agent Todo — 单击显示/隐藏，右键打开菜单",
		doneCh:  make(chan struct{}),
	}

	readyCh := make(chan bool, 1)
	go tc.runLoop(readyCh)

	if ok := <-readyCh; !ok {
		return nil
	}
	return tc
}

func (tc *trayController) runLoop(readyCh chan<- bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(tc.doneCh)

	// COINIT_APARTMENTTHREADED (0x2) is required on dedicated Go threads before Shell_NotifyIconW.
	hr, _, _ := procCoInitializeEx.Call(0, 2)
	if hr == 0 || hr == 1 {
		defer func() { _, _, _ = procCoUninitialize.Call() }()
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	tc.hInstance = hInst

	className := fmt.Sprintf("AgentTodoTrayWnd_%d", currentProcessID())
	classPtr, err := syscall.UTF16PtrFromString(className)
	if err != nil {
		readyCh <- false
		return
	}
	tc.classNamePtr = classPtr

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   getTrayWndProc(),
		HInstance:     hInst,
		LpszClassName: classPtr,
	}
	if r, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		readyCh <- false
		return
	}
	defer func() {
		_, _, _ = procUnregisterClassW.Call(uintptr(unsafe.Pointer(classPtr)), hInst)
	}()

	winTrayMu.Lock()
	activeWinTray = tc
	winTrayMu.Unlock()
	defer func() {
		winTrayMu.Lock()
		if activeWinTray == tc {
			activeWinTray = nil
		}
		winTrayMu.Unlock()
	}()

	titlePtr, _ := syscall.UTF16PtrFromString("Agent Todo Tray")
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(classPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		0, 0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		readyCh <- false
		return
	}

	hicon, ownIcon := buildStickyNoteHIcon()
	if hicon == 0 {
		// Fallback to default application icon (IDI_APPLICATION = 32512).
		hicon, _, _ = procLoadIconW.Call(0, 32512)
		ownIcon = false
	}

	tbPtr, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	tbMsg, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(tbPtr)))

	tc.mu.Lock()
	tc.hwnd = hwnd
	tc.hicon = hicon
	tc.ownIcon = ownIcon
	tc.taskbarMsg = uint32(tbMsg)
	tc.mu.Unlock()

	if !tc.addTrayIcon() {
		_, _, _ = procDestroyWindow.Call(hwnd)
		if ownIcon && hicon != 0 {
			_, _, _ = procDestroyIcon.Call(hicon)
		}
		readyCh <- false
		return
	}

	// Apply the crisp sticky-note icon to the main Wails window (Taskbar & Alt+Tab).
	if hicon != 0 {
		applyMainWindowIcon(windowTitle, hicon)
	}

	readyCh <- true

	var m winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	tc.removeTrayIcon()
	if ownIcon && hicon != 0 {
		_, _, _ = procDestroyIcon.Call(hicon)
	}
}

func (tc *trayController) addTrayIcon() bool {
	tc.mu.Lock()
	hwnd := tc.hwnd
	hicon := tc.hicon
	tip := tc.tooltip
	tc.mu.Unlock()
	if hwnd == 0 {
		return false
	}
	nid := notifyIconDataW{
		CbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		HWnd:             hwnd,
		UID:              1,
		UFlags:           nifMessage | nifIcon | nifTip,
		UCallbackMessage: wmTrayIcon,
		HIcon:            hicon,
	}
	copyUTF16(nid.SzTip[:], tip)
	r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	return r != 0
}

func (tc *trayController) removeTrayIcon() {
	tc.mu.Lock()
	hwnd := tc.hwnd
	tc.mu.Unlock()
	if hwnd == 0 {
		return
	}
	nid := notifyIconDataW{
		CbSize: uint32(unsafe.Sizeof(notifyIconDataW{})),
		HWnd:   hwnd,
		UID:    1,
	}
	_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func (tc *trayController) SetTooltip(tip string) {
	if tc == nil {
		return
	}
	tc.mu.Lock()
	if tc.stopped || tc.hwnd == 0 {
		tc.mu.Unlock()
		return
	}
	tc.tooltip = tip
	hwnd := tc.hwnd
	tc.mu.Unlock()

	nid := notifyIconDataW{
		CbSize: uint32(unsafe.Sizeof(notifyIconDataW{})),
		HWnd:   hwnd,
		UID:    1,
		UFlags: nifTip,
	}
	copyUTF16(nid.SzTip[:], tip)
	_, _, _ = procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (tc *trayController) ShowBalloon(title, body string) {
	if tc == nil {
		return
	}
	tc.mu.Lock()
	if tc.stopped || tc.hwnd == 0 {
		tc.mu.Unlock()
		return
	}
	hwnd := tc.hwnd
	tc.mu.Unlock()

	nid := notifyIconDataW{
		CbSize:      uint32(unsafe.Sizeof(notifyIconDataW{})),
		HWnd:        hwnd,
		UID:         1,
		UFlags:      nifInfo,
		DwInfoFlags: niifInfo | niifNoSound,
	}
	copyUTF16(nid.SzInfoTitle[:], title)
	copyUTF16(nid.SzInfo[:], body)
	_, _, _ = procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (tc *trayController) Stop() {
	if tc == nil {
		return
	}
	tc.mu.Lock()
	if tc.stopped {
		tc.mu.Unlock()
		return
	}
	tc.stopped = true
	hwnd := tc.hwnd
	tc.mu.Unlock()

	tc.removeTrayIcon()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
	<-tc.doneCh
}

func (tc *trayController) handleMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) (bool, uintptr) {
	tc.mu.Lock()
	tbMsg := tc.taskbarMsg
	tc.mu.Unlock()

	if tbMsg != 0 && msg == tbMsg {
		// Explorer restarted; re-register tray icon automatically.
		tc.addTrayIcon()
		return true, 0
	}

	switch msg {
	case wmDestroy:
		tc.removeTrayIcon()
		_, _, _ = procPostQuitMessage.Call(0)
		return true, 0

	case wmTrayIcon:
		ev := uint32(lParam & 0xFFFF)
		switch ev {
		case wmLButtonUp:
			tc.mu.Lock()
			recentDbl := time.Since(tc.lastDblClick) < 350*time.Millisecond
			tc.mu.Unlock()
			if !recentDbl {
				go tc.app.ToggleWindowFromTray()
			}
			return true, 0
		case wmLButtonDbl:
			tc.mu.Lock()
			tc.lastDblClick = time.Now()
			tc.mu.Unlock()
			go tc.app.ShowAndFocus()
			return true, 0
		case wmRButtonUp, wmContextMnu:
			tc.showContextMenu(hwnd)
			return true, 0
		}
		return true, 0

	case wmCommand:
		cmdID := int(wParam & 0xFFFF)
		switch cmdID {
		case trayMenuShow:
			go tc.app.ShowAndFocus()
		case trayMenuHide:
			go tc.app.HideToTray()
		case trayMenuPin:
			go tc.app.TogglePinnedFromTray()
		case trayMenuMini:
			go tc.app.ToggleMiniModeFromTray()
		case trayMenuCheckUpdate:
			go tc.app.ShowAndCheckUpdates()
		case trayMenuIssues:
			go func() { _, _ = tc.app.OpenIssues() }()
		case trayMenuQuit:
			go tc.app.QuitApp()
		}
		return true, 0
	}

	return false, 0
}

func (tc *trayController) showContextMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer func() { _, _, _ = procDestroyMenu.Call(menu) }()

	prefs := tc.app.GetPreferences()
	pinFlags := uintptr(mfString | mfUnchecked)
	if prefs.Pinned {
		pinFlags = mfString | mfChecked
	}
	miniFlags := uintptr(mfString | mfUnchecked)
	if prefs.MiniMode {
		miniFlags = mfString | mfChecked
	}

	appendMenuStr(menu, mfString, trayMenuShow, "显示 / 唤出 Agent Todo")
	appendMenuStr(menu, mfString, trayMenuHide, "缩小到右下角托盘")
	_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendMenuStr(menu, pinFlags, trayMenuPin, "窗口置顶")
	appendMenuStr(menu, miniFlags, trayMenuMini, "迷你便签模式")
	_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendMenuStr(menu, mfString, trayMenuCheckUpdate, "检查 GitHub 更新")
	appendMenuStr(menu, mfString, trayMenuIssues, "反馈建议 / GitHub Issues")
	_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendMenuStr(menu, mfString, trayMenuQuit, "彻底退出 Agent Todo")
	_, _, _ = procSetMenuDefaultItem.Call(menu, trayMenuShow, 0)

	var pt winPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	_, _, _ = procTrackPopupMenu.Call(
		menu,
		tpmLeftAlign|tpmBottomAlgn|tpmRightBtn,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		hwnd,
		0,
	)
	_, _, _ = procPostMessageW.Call(hwnd, wmNull, 0, 0)
}

func appendMenuStr(menu uintptr, flags uintptr, id uintptr, label string) {
	ptr, err := syscall.UTF16PtrFromString(label)
	if err != nil {
		return
	}
	_, _, _ = procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(ptr)))
}

func copyUTF16(dst []uint16, s string) {
	u, err := syscall.UTF16FromString(s)
	if err != nil || len(dst) == 0 {
		return
	}
	maxLen := len(dst) - 1
	if len(u)-1 < maxLen {
		maxLen = len(u) - 1
	}
	copy(dst[:maxLen], u[:maxLen])
	dst[maxLen] = 0
}

func applyMainWindowIcon(title string, hicon uintptr) {
	hwnd := findProcessWindow(title)
	if hwnd == 0 || hicon == 0 {
		return
	}
	_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, hicon)
	_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconBig, hicon)
}

// buildStickyNoteHIcon draws a crisp 32x32 ARGB warm-amber sticky-note icon
// matching the Agent Todo header emblem, with zero external .ico dependency.
func buildStickyNoteHIcon() (uintptr, bool) {
	const size = 32
	bmi := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       size,
		BiHeight:      -size, // top-down DIB
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: 0, // BI_RGB
	}
	var bits unsafe.Pointer
	hbmColor, _, _ := procCreateDIBSection.Call(
		0,
		uintptr(unsafe.Pointer(&bmi)),
		0,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hbmColor == 0 || bits == nil {
		return 0, false
	}
	defer func() { _, _, _ = procDeleteObject.Call(hbmColor) }()

	buf := unsafe.Slice((*byte)(bits), size*size*4)
	setPx := func(x, y int, r, g, b, a byte) {
		if x < 0 || x >= size || y < 0 || y >= size {
			return
		}
		i := (y*size + x) * 4
		// Pre-multiplied BGRA for crisp alpha blending in Windows shell tray.
		buf[i+0] = byte(uint16(b) * uint16(a) / 255)
		buf[i+1] = byte(uint16(g) * uint16(a) / 255)
		buf[i+2] = byte(uint16(r) * uint16(a) / 255)
		buf[i+3] = a
	}

	// Draw rounded warm-amber sticky note with folded bottom-right corner.
	for y := 2; y <= 29; y++ {
		for x := 2; x <= 29; x++ {
			// Rounded corners (radius 5)
			dx, dy := 0, 0
			if x < 7 {
				dx = 7 - x
			} else if x > 24 {
				dx = x - 24
			}
			if y < 7 {
				dy = 7 - y
			} else if y > 24 {
				dy = y - 24
			}
			if dx*dx+dy*dy > 28 {
				continue
			}

			// Folded corner triangle in bottom-right (x >= 21, y >= 21, x+y > 49)
			if x >= 21 && y >= 21 && (x+y) > 50 {
				continue
			}
			if x >= 21 && y >= 21 && (x+y) <= 50 {
				// Cream/light-amber fold highlight
				setPx(x, y, 253, 230, 138, 255)
				continue
			}

			// Subtle vertical warm-amber gradient (#c25e12 -> #9a3f07)
			t := float64(y-2) / 27.0
			r := byte(194 - t*34)
			g := byte(94 - t*26)
			b := byte(18 - t*10)
			setPx(x, y, r, g, b, 255)
		}
	}

	// Crisp cream checklist lines inside the note
	for y := 9; y <= 11; y++ {
		for x := 8; x <= 23; x++ {
			setPx(x, y, 255, 251, 235, 255)
		}
	}
	for y := 15; y <= 17; y++ {
		for x := 8; x <= 21; x++ {
			setPx(x, y, 255, 251, 235, 235)
		}
	}
	for y := 21; y <= 23; y++ {
		for x := 8; x <= 17; x++ {
			setPx(x, y, 254, 243, 199, 220)
		}
	}

	// All-zero monochrome mask (32bpp alpha handles transparency)
	hbmMask, _, _ := procCreateBitmap.Call(size, size, 1, 1, 0)
	if hbmMask == 0 {
		return 0, false
	}
	defer func() { _, _, _ = procDeleteObject.Call(hbmMask) }()

	ii := iconInfo{
		FIcon:    1,
		HbmMask:  hbmMask,
		HbmColor: hbmColor,
	}
	hicon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if hicon == 0 {
		return 0, false
	}
	return hicon, true
}
