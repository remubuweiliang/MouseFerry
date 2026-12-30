#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#import <Carbon/Carbon.h>
#import <WebKit/WebKit.h>
#import "mac_darwin.h"
#import "_cgo_export.h"

char *mf_languages(void) {
    @autoreleasepool {
        return strdup([[NSLocale.preferredLanguages componentsJoinedByString:@","] UTF8String]);
    }
}

static NSString *label(NSString *key) {
    char *value = mfText((char *)key.UTF8String);
    NSString *text = [NSString stringWithUTF8String:value];
    free(value);
    return text;
}

static CFMachPortRef tap;
static CFRunLoopSourceRef source;
static EventHotKeyRef shortcut;
static bool hidden;

void mf_screen(int *w, int *h) {
    CGRect frame = CGDisplayBounds(CGMainDisplayID());
    *w = (int)frame.size.width;
    *h = (int)frame.size.height;
}

void mf_cursor(int hide, int x, int y) {
    if (hide) {
        if (!hidden) hidden = CGDisplayHideCursor(CGMainDisplayID()) == kCGErrorSuccess;
        // 跨屏时把已隐藏的本机指针移离屏幕边缘，避免一直停在 Dock 或热区。
        if (hidden) CGWarpMouseCursorPosition(CGPointMake(x, y));
    } else {
        CGWarpMouseCursorPosition(CGPointMake(x, y));
        if (hidden) CGDisplayShowCursor(CGMainDisplayID());
        hidden = false;
    }
}

static CGEventRef mouseEvent(CGEventTapProxy proxy, CGEventType type, CGEventRef e, void *ctx) {
    if (type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput) {
        int w, h;
        mf_screen(&w, &h);
        mfEnvironment(w, h, 0);
        if (tap && type == kCGEventTapDisabledByTimeout) CGEventTapEnable(tap, true);
        return e;
    }
    if (!e) return e;
    CGPoint p = CGEventGetLocation(e);
    int button = 0, down = 0, drag = 0, dx = 0, dy = 0;
    int lx = 0, ly = 0, px = 0, py = 0, precise = 0;
    switch (type) {
        case kCGEventScrollWheel:
            precise = CGEventGetIntegerValueField(e, kCGScrollWheelEventIsContinuous);
            lx = (int)CGEventGetIntegerValueField(e, kCGScrollWheelEventDeltaAxis2);
            ly = (int)CGEventGetIntegerValueField(e, kCGScrollWheelEventDeltaAxis1);
            px = (int)CGEventGetIntegerValueField(e, kCGScrollWheelEventPointDeltaAxis2);
            py = (int)CGEventGetIntegerValueField(e, kCGScrollWheelEventPointDeltaAxis1);
            break;
        case kCGEventLeftMouseDown: case kCGEventRightMouseDown: case kCGEventOtherMouseDown:
        case kCGEventLeftMouseUp: case kCGEventRightMouseUp: case kCGEventOtherMouseUp:
            button = (int)CGEventGetIntegerValueField(e, kCGMouseEventButtonNumber) + 1;
            down = type == kCGEventLeftMouseDown || type == kCGEventRightMouseDown || type == kCGEventOtherMouseDown;
            break;
        case kCGEventMouseMoved: case kCGEventLeftMouseDragged:
        case kCGEventRightMouseDragged: case kCGEventOtherMouseDragged:
            drag = type != kCGEventMouseMoved;
            if (!shortcut && (CGEventGetFlags(e) & (kCGEventFlagMaskControl | kCGEventFlagMaskAlternate)) == (kCGEventFlagMaskControl | kCGEventFlagMaskAlternate) && mfFallback()) return NULL;
            dx = (int)CGEventGetIntegerValueField(e, kCGMouseEventDeltaX);
            dy = (int)CGEventGetIntegerValueField(e, kCGMouseEventDeltaY);
            break;
        default: return e;
    }
    return mfMouse((int)floor(p.x), (int)floor(p.y), dx, dy, button, down, drag, precise, lx, ly, px, py) ? NULL : e;
}

static void stopTap(void) {
    if (source) {
        CFRunLoopRemoveSource(CFRunLoopGetMain(), source, kCFRunLoopCommonModes);
        CFRelease(source);
        source = NULL;
    }
    if (tap) {
        CFMachPortInvalidate(tap);
        CFRelease(tap);
        tap = NULL;
    }
}

static bool installTap(void) {
    if (tap && CGEventTapIsEnabled(tap)) return true;
    stopTap();
    CGEventMask mask = CGEventMaskBit(kCGEventMouseMoved) | CGEventMaskBit(kCGEventScrollWheel)
        | CGEventMaskBit(kCGEventLeftMouseDragged) | CGEventMaskBit(kCGEventRightMouseDragged)
        | CGEventMaskBit(kCGEventOtherMouseDragged) | CGEventMaskBit(kCGEventLeftMouseDown)
        | CGEventMaskBit(kCGEventLeftMouseUp) | CGEventMaskBit(kCGEventRightMouseDown)
        | CGEventMaskBit(kCGEventRightMouseUp) | CGEventMaskBit(kCGEventOtherMouseDown)
        | CGEventMaskBit(kCGEventOtherMouseUp);
    tap = CGEventTapCreate(kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionDefault, mask, mouseEvent, NULL);
    if (!tap) return false;
    source = CFMachPortCreateRunLoopSource(NULL, tap, 0);
    if (!source) { stopTap(); return false; }
    CFRunLoopAddSource(CFRunLoopGetMain(), source, kCFRunLoopCommonModes);
    CGEventTapEnable(tap, true);
    return CGEventTapIsEnabled(tap);
}

static OSStatus emergency(EventHandlerCallRef call, EventRef e, void *ctx) {
    EventHotKeyID key;
    if (GetEventParameter(e, kEventParamDirectObject, typeEventHotKeyID, NULL, sizeof(key), NULL, &key) == noErr && key.signature == 'MFRY') {
        mfPause();
        return noErr;
    }
    return eventNotHandledErr;
}

@interface MFDelegate : NSObject <NSApplicationDelegate, NSWindowDelegate, WKScriptMessageHandler, WKNavigationDelegate>
@property (strong) NSWindow *window;
@property (strong) NSStatusItem *status;
@property (strong) WKWebView *web;
@property (strong) NSMenuItem *pauseItem;
@property (copy) NSString *html;
@property (copy) NSString *language;
@end

@implementation MFDelegate
- (void)show:(id)sender {
    [NSApp activateIgnoringOtherApps:YES];
    [self.window makeKeyAndOrderFront:nil];
}
- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)flag {
    [self show:nil];
    return YES;
}
- (BOOL)windowShouldClose:(NSWindow *)window {
    [window orderOut:nil];
    return NO;
}
- (void)togglePause:(id)sender {
    char *reply = mfRequest(mfMenuState() == 1 ? "{\"op\":\"resume\"}" : "{\"op\":\"pause\"}");
    free(reply);
    [self tick];
}
- (void)tick {
    bool ready = AXIsProcessTrusted();
    if (mfNeedsTap() && ready) ready = installTap();
    else stopTap();
    int w, h;
    mf_screen(&w, &h);
    mfEnvironment(w, h, ready);
    [self refreshMenus];
    int state = mfMenuState();
    self.pauseItem.title = state == 1 ? label(@"resume") : label(@"pause");
    NSArray *icons = @[@"cursorarrow", @"pause.circle", @"cursorarrow.motionlines", @"cursorarrow.rays"];
    NSArray *labels = @[@"waiting", @"paused", @"controlling", @"connected"];
    self.status.button.image = [NSImage imageWithSystemSymbolName:icons[state] accessibilityDescription:@"MouseFerry"];
    self.status.button.toolTip = [@"MouseFerry · " stringByAppendingString:label(labels[state])];
}
- (void)systemChanged:(NSNotification *)n {
    NSString *name = n.name;
    if ([name isEqual:NSWorkspaceWillSleepNotification]) mfSuspend(1,1);
    if ([name isEqual:NSWorkspaceDidWakeNotification]) mfSuspend(1,0);
    if ([name isEqual:NSWorkspaceScreensDidSleepNotification]) mfSuspend(2,1);
    if ([name isEqual:NSWorkspaceScreensDidWakeNotification]) mfSuspend(2,0);
    if ([name isEqual:NSWorkspaceSessionDidResignActiveNotification]) mfSuspend(4,1);
    if ([name isEqual:NSWorkspaceSessionDidBecomeActiveNotification]) mfSuspend(4,0);
    if ([name isEqual:@"com.apple.screenIsLocked"]) mfSuspend(8,1);
    if ([name isEqual:@"com.apple.screenIsUnlocked"]) mfSuspend(8,0);
    [self tick];
}
- (void)webView:(WKWebView *)view decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))handler {
    handler([action.request.URL.absoluteString isEqual:@"about:blank"] ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}
- (void)userContentController:(WKUserContentController *)ctl didReceiveScriptMessage:(WKScriptMessage *)message {
    if (!message.frameInfo.isMainFrame || ![message.body isKindOfClass:NSString.class]) return;
    NSString *raw = message.body;
    if ([raw isEqual:@"permission"]) {
        CFDictionaryRef opts = (__bridge CFDictionaryRef)@{(__bridge NSString *)kAXTrustedCheckOptionPrompt:@YES};
        if (AXIsProcessTrustedWithOptions(opts)) [self tick];
        [[NSWorkspace sharedWorkspace] openURL:[NSURL URLWithString:@"x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"]];
        return;
    }
    if ([raw isEqual:@"network"]) {
        [[NSWorkspace sharedWorkspace] openURL:[NSURL URLWithString:@"x-apple.systempreferences:com.apple.preference.security?Privacy_LocalNetwork"]];
        return;
    }
    if ([raw isEqual:@"quit"]) { [NSApp terminate:nil]; return; }
    char *reply = mfRequest((char *)raw.UTF8String);
    NSString *script = [NSString stringWithFormat:@"window.receive(%@)", [NSString stringWithUTF8String:reply]];
    free(reply);
    [self.web evaluateJavaScript:script completionHandler:nil];
}
- (void)refreshMenus {
    NSString *language = label(@"languageName");
    if ([self.language isEqual:language]) return;
    self.language = language;
    NSMenu *bar = [NSMenu new];
    NSMenu *app = [NSMenu new];
    [app addItemWithTitle:label(@"showApp") action:@selector(show:) keyEquivalent:@"0"].target = self;
    [app addItemWithTitle:label(@"closeWindow") action:@selector(performClose:) keyEquivalent:@"w"];
    [app addItemWithTitle:label(@"hideApp") action:@selector(hide:) keyEquivalent:@"h"];
    [app addItem:[NSMenuItem separatorItem]];
    [app addItemWithTitle:label(@"quit") action:@selector(terminate:) keyEquivalent:@"q"];
    [bar addItemWithTitle:@"MouseFerry" action:NULL keyEquivalent:@""].submenu = app;
    NSMenu *edit = [[NSMenu alloc] initWithTitle:label(@"edit")];
    [edit addItemWithTitle:label(@"cut") action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:label(@"copy") action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:label(@"paste") action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:label(@"selectAll") action:@selector(selectAll:) keyEquivalent:@"a"];
    [bar addItemWithTitle:label(@"edit") action:NULL keyEquivalent:@""].submenu = edit;
    NSApp.mainMenu = bar;

    NSMenu *menu = [NSMenu new];
    [menu addItemWithTitle:label(@"showApp") action:@selector(show:) keyEquivalent:@""].target = self;
    self.pauseItem = [menu addItemWithTitle:label(@"pause") action:@selector(togglePause:) keyEquivalent:@""];
    self.pauseItem.target = self;
    [menu addItem:[NSMenuItem separatorItem]];
    [menu addItemWithTitle:label(@"quit") action:@selector(terminate:) keyEquivalent:@""];
    self.status.menu = menu;
}
- (void)applicationDidFinishLaunching:(NSNotification *)n {
    self.status = [[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength];
    [self refreshMenus];

    NSUInteger style = NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable;
    self.window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,1000,690) styleMask:style backing:NSBackingStoreBuffered defer:NO];
    self.window.title = @"MouseFerry";
    self.window.contentMinSize = NSMakeSize(750,550);
    self.window.delegate = self;
    self.window.releasedWhenClosed = NO;
    [self.window center];
    [self.window setFrameAutosaveName:@"MouseFerry"];
    WKWebViewConfiguration *config = [WKWebViewConfiguration new];
    config.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];
    [config.userContentController addScriptMessageHandler:self name:@"mouseferry"];
    self.web = [[WKWebView alloc] initWithFrame:self.window.contentView.bounds configuration:config];
    self.web.navigationDelegate = self;
    self.window.contentView = self.web;
    [self.web loadHTMLString:self.html baseURL:nil];
    [self show:nil];

    NSNotificationCenter *center = [NSWorkspace sharedWorkspace].notificationCenter;
    for (NSString *name in @[NSWorkspaceWillSleepNotification,NSWorkspaceDidWakeNotification,NSWorkspaceSessionDidResignActiveNotification,
                           NSWorkspaceSessionDidBecomeActiveNotification,NSWorkspaceScreensDidSleepNotification,NSWorkspaceScreensDidWakeNotification]) {
        [center addObserver:self selector:@selector(systemChanged:) name:name object:nil];
    }
    for (NSString *name in @[@"com.apple.screenIsLocked",@"com.apple.screenIsUnlocked"]) {
        [[NSDistributedNotificationCenter defaultCenter] addObserver:self selector:@selector(systemChanged:) name:name object:nil];
    }
    [[NSNotificationCenter defaultCenter] addObserver:self selector:@selector(systemChanged:) name:NSApplicationDidChangeScreenParametersNotification object:nil];
    EventTypeSpec spec = {kEventClassKeyboard,kEventHotKeyPressed};
    InstallApplicationEventHandler(emergency, 1, &spec, NULL, NULL);
    if (RegisterEventHotKey(kVK_ANSI_M, controlKey | optionKey, (EventHotKeyID){'MFRY',1}, GetApplicationEventTarget(), 0, &shortcut) != noErr) shortcut = NULL;
    mfHotkey(shortcut != NULL);
    [self tick];
    [NSTimer scheduledTimerWithTimeInterval:1.0 repeats:YES block:^(NSTimer *t){[self tick];}];
}
- (void)applicationWillTerminate:(NSNotification *)n {
    mfQuit();
    stopTap();
    if (shortcut) UnregisterEventHotKey(shortcut);
}
@end

void mf_error(const char *message) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSAlert *alert = [NSAlert new];
        alert.messageText = @"MouseFerry";
        alert.informativeText = [NSString stringWithUTF8String:message];
        [alert runModal];
    }
}
void mf_run(const char *html) {
    @autoreleasepool {
        NSApplication *app = [NSApplication sharedApplication];
        [app setActivationPolicy:NSApplicationActivationPolicyRegular];
        __attribute__((objc_precise_lifetime)) MFDelegate *delegate = [MFDelegate new];
        delegate.html = [NSString stringWithUTF8String:html];
        app.delegate = delegate;
        [app run];
    }
}
