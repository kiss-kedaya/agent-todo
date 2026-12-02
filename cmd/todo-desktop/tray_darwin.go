//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>
#include <stdlib.h>

extern void goDarwinTrayAction(int actionId);

@interface AgentTodoTrayDelegate : NSObject
@end

@implementation AgentTodoTrayDelegate
- (void)onShow:(id)sender { goDarwinTrayAction(1001); }
- (void)onHide:(id)sender { goDarwinTrayAction(1002); }
- (void)onPin:(id)sender { goDarwinTrayAction(1003); }
- (void)onMini:(id)sender { goDarwinTrayAction(1004); }
- (void)onUpdate:(id)sender { goDarwinTrayAction(1005); }
- (void)onIssues:(id)sender { goDarwinTrayAction(1006); }
- (void)onQuit:(id)sender { goDarwinTrayAction(1007); }
@end

static NSStatusItem *gStatusItem = nil;
static AgentTodoTrayDelegate *gTrayDelegate = nil;

static void darwinTrayStart(const char *tooltipCStr) {
    NSString *tip = tooltipCStr ? [NSString stringWithUTF8String:tooltipCStr] : @"Agent Todo";
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gStatusItem != nil) {
            return;
        }
        gTrayDelegate = [[AgentTodoTrayDelegate alloc] init];
        gStatusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
        if (@available(macOS 11.0, *)) {
            NSImage *img = [NSImage imageWithSystemSymbolName:@"note.text" accessibilityDescription:@"Agent Todo"];
            if (img != nil) {
                [img setTemplate:YES];
                gStatusItem.button.image = img;
            } else {
                gStatusItem.button.title = @"Todo";
            }
        } else {
            gStatusItem.button.title = @"Todo";
        }
        gStatusItem.button.toolTip = tip;

        NSMenu *menu = [[NSMenu alloc] initWithTitle:@"Agent Todo"];
        NSMenuItem *showItem = [[NSMenuItem alloc] initWithTitle:@"显示 / 唤出 Agent Todo" action:@selector(onShow:) keyEquivalent:@""];
        showItem.target = gTrayDelegate;
        [menu addItem:showItem];

        NSMenuItem *hideItem = [[NSMenuItem alloc] initWithTitle:@"隐藏到状态栏" action:@selector(onHide:) keyEquivalent:@""];
        hideItem.target = gTrayDelegate;
        [menu addItem:hideItem];

        [menu addItem:[NSMenuItem separatorItem]];

        NSMenuItem *pinItem = [[NSMenuItem alloc] initWithTitle:@"切换窗口置顶" action:@selector(onPin:) keyEquivalent:@""];
        pinItem.target = gTrayDelegate;
        [menu addItem:pinItem];

        NSMenuItem *miniItem = [[NSMenuItem alloc] initWithTitle:@"切换迷你便签模式" action:@selector(onMini:) keyEquivalent:@""];
        miniItem.target = gTrayDelegate;
        [menu addItem:miniItem];

        [menu addItem:[NSMenuItem separatorItem]];

        NSMenuItem *updItem = [[NSMenuItem alloc] initWithTitle:@"检查 GitHub 更新" action:@selector(onUpdate:) keyEquivalent:@""];
        updItem.target = gTrayDelegate;
        [menu addItem:updItem];

        NSMenuItem *issItem = [[NSMenuItem alloc] initWithTitle:@"反馈建议 / GitHub Issues" action:@selector(onIssues:) keyEquivalent:@""];
        issItem.target = gTrayDelegate;
        [menu addItem:issItem];

        [menu addItem:[NSMenuItem separatorItem]];

        NSMenuItem *quitItem = [[NSMenuItem alloc] initWithTitle:@"彻底退出 Agent Todo" action:@selector(onQuit:) keyEquivalent:@"q"];
        quitItem.target = gTrayDelegate;
        [menu addItem:quitItem];

        gStatusItem.menu = menu;
    });
}

static void darwinTraySetTooltip(const char *tooltipCStr) {
    NSString *tip = tooltipCStr ? [NSString stringWithUTF8String:tooltipCStr] : @"Agent Todo";
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gStatusItem != nil && gStatusItem.button != nil) {
            gStatusItem.button.toolTip = tip;
        }
    });
}

static void darwinTrayStop(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gStatusItem != nil) {
            [[NSStatusBar systemStatusBar] removeStatusItem:gStatusItem];
            gStatusItem = nil;
        }
        gTrayDelegate = nil;
    });
}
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

func (tc *trayController) Stop() {
	if tc == nil {
		return
	}
	darwinTrayMu.Lock()
	activeDarTray = nil
	darwinTrayMu.Unlock()
	C.darwinTrayStop()
}
