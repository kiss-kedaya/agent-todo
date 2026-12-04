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
	imageIcon    = 1
	lrDefaultClr = 0x0000
	smCxIcon     = 11
	smCyIcon     = 12
	smCxSmIcon   = 49
	smCySmIcon   = 50
	gclpHIcon    = -14
	gclpHIconSm  = -34
	appIconResID = 3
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
	trayMenuRestart     = 1008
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
	procLoadImageW             = user32DLL.NewProc("LoadImageW")
	procGetSystemMetrics       = user32DLL.NewProc("GetSystemMetrics")
	procSetClassLongPtrW       = user32DLL.NewProc("SetClassLongPtrW")
	procSetClassLongW          = user32DLL.NewProc("SetClassLongW")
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
	hiconBig     uintptr
	ownIconBig   bool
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

	smW, smH := getSystemIconMetrics(smCxSmIcon, smCySmIcon, 16)
	bigW, bigH := getSystemIconMetrics(smCxIcon, smCyIcon, 32)

	hicon, ownIcon := loadAppHIcon(hInst, smW, smH)
	if hicon == 0 {
		// Fallback to default application icon (IDI_APPLICATION = 32512).
		hicon, _, _ = procLoadIconW.Call(0, 32512)
		ownIcon = false
	}
	hiconBig, ownIconBig := loadAppHIcon(hInst, bigW, bigH)
	if hiconBig == 0 {
		hiconBig = hicon
		ownIconBig = false
	}

	tbPtr, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	tbMsg, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(tbPtr)))

	tc.mu.Lock()
	tc.hwnd = hwnd
	tc.hicon = hicon
	tc.ownIcon = ownIcon
	tc.hiconBig = hiconBig
	tc.ownIconBig = ownIconBig
	tc.taskbarMsg = uint32(tbMsg)
	tc.mu.Unlock()

	if !tc.addTrayIcon() {
		_, _, _ = procDestroyWindow.Call(hwnd)
		if ownIcon && hicon != 0 {
			_, _, _ = procDestroyIcon.Call(hicon)
		}
		if ownIconBig && hiconBig != 0 {
			_, _, _ = procDestroyIcon.Call(hiconBig)
		}
		readyCh <- false
		return
	}

	// Apply crisp small + large sticky-note icons to the main Wails window (Taskbar & Alt+Tab).
	applyMainWindowIcons(windowTitle, hicon, hiconBig)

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
	if ownIconBig && hiconBig != 0 {
		_, _, _ = procDestroyIcon.Call(hiconBig)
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

func (tc *trayController) RefreshWindowIcon() {
	if tc == nil {
		return
	}
	tc.mu.Lock()
	if tc.stopped {
		tc.mu.Unlock()
		return
	}
	small := tc.hicon
	big := tc.hiconBig
	tc.mu.Unlock()
	applyMainWindowIcons(windowTitle, small, big)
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
		case trayMenuRestart:
			go func() { _ = tc.app.RestartApp() }()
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
	appendMenuStr(menu, mfString, trayMenuRestart, "重新启动 Agent Todo")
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

func getSystemIconMetrics(cxMetric, cyMetric uintptr, fallback int) (int, int) {
	cx, _, _ := procGetSystemMetrics.Call(cxMetric)
	cy, _, _ := procGetSystemMetrics.Call(cyMetric)
	w, h := int(cx), int(cy)
	if w <= 0 || h <= 0 {
		return fallback, fallback
	}
	return w, h
}

func loadAppHIcon(hInst uintptr, cx, cy int) (uintptr, bool) {
	if hInst != 0 {
		if h, _, _ := procLoadImageW.Call(
			hInst,
			uintptr(appIconResID),
			imageIcon,
			uintptr(cx),
			uintptr(cy),
			lrDefaultClr,
		); h != 0 {
			return h, true
		}
	}
	size := cx
	if cy > size {
		size = cy
	}
	if size <= 0 {
		size = 32
	}
	return buildStickyNoteHIconSized(size)
}

func setClassLongPtr(hwnd uintptr, index int, value uintptr) {
	proc := procSetClassLongPtrW
	if proc.Find() != nil {
		proc = procSetClassLongW
	}
	_, _, _ = proc.Call(hwnd, uintptr(index), value)
}

func applyMainWindowIcons(title string, smallIcon, bigIcon uintptr) {
	hwnd := findProcessWindow(title)
	if hwnd == 0 {
		return
	}
	if smallIcon != 0 {
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, smallIcon)
		setClassLongPtr(hwnd, gclpHIconSm, smallIcon)
	}
	if bigIcon != 0 {
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconBig, bigIcon)
		setClassLongPtr(hwnd, gclpHIcon, bigIcon)
	}
}

// buildStickyNoteHIcon draws a crisp 32x32 ARGB warm-amber sticky-note icon
// matching the Agent Todo header emblem, with zero external .ico dependency.
func buildStickyNoteHIcon() (uintptr, bool) {
	return buildStickyNoteHIconSized(32)
}

func buildStickyNoteHIconSized(size int) (uintptr, bool) {
	if size < 16 {
		size = 16
	}
	bmi := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       int32(size),
		BiHeight:      -int32(size), // top-down DIB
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

	// Render normalized sticky note + folded corner + checklist lines at any DPI size.
	for py := 0; py < size; py++ {
		v := (float64(py) + 0.5) / float64(size)
		for px := 0; px < size; px++ {
			u := (float64(px) + 0.5) / float64(size)
			if u < 0.06 || u > 0.94 || v < 0.06 || v > 0.94 {
				continue
			}
			// Rounded corners (radius 0.16)
			dx, dy := 0.0, 0.0
			if u < 0.22 {
				dx = 0.22 - u
			} else if u > 0.78 {
				dx = u - 0.78
			}
			if v < 0.22 {
				dy = 0.22 - v
			} else if v > 0.78 {
				dy = v - 0.78
			}
			if dx*dx+dy*dy > 0.16*0.16 {
				continue
			}

			// Folded corner cut in bottom-right
			if u >= 0.66 && v >= 0.66 && (u+v) > 1.56 {
				continue
			}
			if u >= 0.66 && v >= 0.66 && (u+v) <= 1.56 {
				setPx(px, py, 253, 230, 138, 255)
				continue
			}

			// Warm-amber vertical gradient
			t := (v - 0.06) / 0.88
			r := byte(230 - t*68)
			g := byte(130 - t*66)
			b := byte(22 - t*14)
			setPx(px, py, r, g, b, 255)

			// Crisp cream checklist bars
			if (v >= 0.28 && v <= 0.37 && u >= 0.24 && u <= 0.76) ||
				(v >= 0.49 && v <= 0.58 && u >= 0.24 && u <= 0.74) ||
				(v >= 0.69 && v <= 0.78 && u >= 0.24 && u <= 0.56) {
				setPx(px, py, 255, 251, 235, 255)
			}
		}
	}

	// Explicitly zero-initialized monochrome AND mask (never pass NULL to CreateBitmap).
	maskStride := ((size + 15) / 16) * 2
	maskBits := make([]byte, maskStride*size)
	hbmMask, _, _ := procCreateBitmap.Call(
		uintptr(size),
		uintptr(size),
		1,
		1,
		uintptr(unsafe.Pointer(&maskBits[0])),
	)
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
