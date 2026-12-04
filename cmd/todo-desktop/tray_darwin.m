#import <Cocoa/Cocoa.h>

extern void goDarwinTrayAction(int actionId);

@interface AgentTodoTrayDelegate : NSObject
@end

@implementation AgentTodoTrayDelegate
- (void)onShow:(id)sender { (void)sender; goDarwinTrayAction(1001); }
- (void)onHide:(id)sender { (void)sender; goDarwinTrayAction(1002); }
- (void)onPin:(id)sender { (void)sender; goDarwinTrayAction(1003); }
- (void)onMini:(id)sender { (void)sender; goDarwinTrayAction(1004); }
- (void)onUpdate:(id)sender { (void)sender; goDarwinTrayAction(1005); }
- (void)onIssues:(id)sender { (void)sender; goDarwinTrayAction(1006); }
- (void)onQuit:(id)sender { (void)sender; goDarwinTrayAction(1007); }
- (void)onRestart:(id)sender { (void)sender; goDarwinTrayAction(1008); }
@end

static NSStatusItem *gStatusItem = nil;
static AgentTodoTrayDelegate *gTrayDelegate = nil;

void darwinTrayStart(const char *tooltipCStr) {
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

        NSMenuItem *restartItem = [[NSMenuItem alloc] initWithTitle:@"重新启动 Agent Todo" action:@selector(onRestart:) keyEquivalent:@""];
        restartItem.target = gTrayDelegate;
        [menu addItem:restartItem];

        NSMenuItem *quitItem = [[NSMenuItem alloc] initWithTitle:@"彻底退出 Agent Todo" action:@selector(onQuit:) keyEquivalent:@"q"];
        quitItem.target = gTrayDelegate;
        [menu addItem:quitItem];

        gStatusItem.menu = menu;
    });
}

void darwinTraySetTooltip(const char *tooltipCStr) {
    NSString *tip = tooltipCStr ? [NSString stringWithUTF8String:tooltipCStr] : @"Agent Todo";
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gStatusItem != nil && gStatusItem.button != nil) {
            gStatusItem.button.toolTip = tip;
        }
    });
}

void darwinTrayStop(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gStatusItem != nil) {
            [[NSStatusBar systemStatusBar] removeStatusItem:gStatusItem];
            gStatusItem = nil;
        }
        gTrayDelegate = nil;
    });
}
