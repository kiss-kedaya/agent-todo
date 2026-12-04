//go:build darwin && cgo

package main

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>

extern void darwinTrayStart(const char *tooltipCStr);
extern void darwinTraySetTooltip(const char *tooltipCStr);
extern void darwinTrayStop(void);
*/
import "C"

import (
	"sync"
	"unsafe"
)

type trayController struct {
	app *App
}

var (
	darwinTrayMu  sync.Mutex
	activeDarTray *App
)

//export goDarwinTrayAction
func goDarwinTrayAction(actionID C.int) {
	darwinTrayMu.Lock()
	app := activeDarTray
	darwinTrayMu.Unlock()
	if app == nil {
		return
	}
	switch int(actionID) {
	case 1001:
		go app.ShowAndFocus()
	case 1002:
		go app.HideToTray()
	case 1003:
		go app.TogglePinnedFromTray()
	case 1004:
		go app.ToggleMiniModeFromTray()
	case 1005:
		go app.ShowAndCheckUpdates()
	case 1006:
		go func() { _, _ = app.OpenIssues() }()
	case 1007:
		go app.QuitApp()
	case 1008:
		go func() { _ = app.RestartApp() }()
	}
}

func startPlatformTray(app *App) *trayController {
	darwinTrayMu.Lock()
	activeDarTray = app
	darwinTrayMu.Unlock()

	cTip := C.CString("Agent Todo — 点击状态栏菜单管理便签")
	defer C.free(unsafe.Pointer(cTip))
	C.darwinTrayStart(cTip)
	return &trayController{app: app}
}

func (tc *trayController) SetTooltip(tip string) {
	if tc == nil {
		return
	}
	cTip := C.CString(tip)
	defer C.free(unsafe.Pointer(cTip))
	C.darwinTraySetTooltip(cTip)
}

func (tc *trayController) ShowBalloon(_, _ string) {}

func (tc *trayController) RefreshWindowIcon() {}

func (tc *trayController) Stop() {
	if tc == nil {
		return
	}
	darwinTrayMu.Lock()
	activeDarTray = nil
	darwinTrayMu.Unlock()
	C.darwinTrayStop()
}
