#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#import <Carbon/Carbon.h>
#import <WebKit/WebKit.h>
#import "mac_darwin.h"
#import "keyboard_darwin.h"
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
static const int64_t injectedTag = 0x4d6f757365467279;

int mf_displays(MFDisplay *out, int capacity) {
    CGDirectDisplayID ids[32];
    uint32_t count = 0;
    if (CGGetActiveDisplayList(32, ids, &count) != kCGErrorSuccess) return 0;
    int n = 0;
    for (uint32_t i = 0; i < count && n < capacity; i++) {
        CGDirectDisplayID id = ids[i];
        if (CGDisplayMirrorsDisplay(id) != kCGNullDirectDisplay) continue;
        CGRect r = CGDisplayBounds(id);
        CGSize mm = CGDisplayScreenSize(id);
        out[n++] = (MFDisplay){(int)r.origin.x,(int)r.origin.y,(int)r.size.width,(int)r.size.height,
            (int)lround(mm.width),(int)lround(mm.height),CGDisplayVendorNumber(id),
            CGDisplayModelNumber(id),CGDisplaySerialNumber(id),CGDisplayUnitNumber(id)};
    }
    return n;
}

double mf_double_click(void) { return [NSEvent doubleClickInterval]; }

// 私有事件源和标记用于阻止本机接收的移动再次转发。
int mf_post(int kind, int button, int x, int y, int clicks, int vertical, int horizontal, int mods) {
    @autoreleasepool {
        static CGEventSourceRef source;
        if (!source) {
            source = CGEventSourceCreate(kCGEventSourceStatePrivate);
            if (!source) return 0;
            CGEventSourceSetLocalEventsSuppressionInterval(source, 0);
            CGEventSourceSetUserData(source, injectedTag);
        }
        CGEventRef event = NULL;
        if (kind == 4) {
            event = CGEventCreateScrollWheelEvent2(source, kCGScrollEventUnitPixel, 2, vertical, horizontal, 0);
            if (event) CGEventSetLocation(event, CGPointMake(x,y));
        } else {
            static const CGEventType types[][3] = {
                {kCGEventMouseMoved, kCGEventMouseMoved, kCGEventMouseMoved},
                {kCGEventLeftMouseDown, kCGEventRightMouseDown, kCGEventOtherMouseDown},
                {kCGEventLeftMouseUp, kCGEventRightMouseUp, kCGEventOtherMouseUp},
                {kCGEventLeftMouseDragged, kCGEventRightMouseDragged, kCGEventOtherMouseDragged}
            };
            if (kind < 0 || kind > 3 || button < 0 || button > 4) return 0;
            event = CGEventCreateMouseEvent(source, types[kind][MIN(button,2)], CGPointMake(x,y), (CGMouseButton)button);
            if (event && kind) {
                CGEventSetIntegerValueField(event, kCGMouseEventButtonNumber, button);
                CGEventSetIntegerValueField(event, kCGMouseEventClickState, clicks);
            }
        }
        if (!event) return 0;
        if (mods >= 0) mfAddMouseModifiers(event, mods, CGEventSourceFlagsState(kCGEventSourceStateHIDSystemState));
        CGEventSetIntegerValueField(event,kCGEventSourceUserData,injectedTag);
        CGEventPost(kCGHIDEventTap, event);
        CFRelease(event);
        return 1;
    }
}


int mf_post_key(int code, int down, int mods, int repeat) {
    @autoreleasepool {
        if (down && IsSecureEventInputEnabled()) return 0;
        static CGEventSourceRef keyboard;
        if (!keyboard) {
            keyboard = CGEventSourceCreate(kCGEventSourceStatePrivate);
            if (!keyboard) return 0;
            CGEventSourceSetLocalEventsSuppressionInterval(keyboard, 0);
            CGEventSourceSetUserData(keyboard, injectedTag);
        }
        CGEventRef event = mfMakeKey(keyboard, code, down, mods, repeat);
        if (!event) return 0;
        CGEventSetIntegerValueField(event, kCGEventSourceUserData, injectedTag);
        CGEventPost(kCGHIDEventTap, event);
        CFRelease(event);
        return 1;
    }
}

static CFMachPortRef keyTap;
static CFRunLoopSourceRef keySource;

static CGEventRef keyEvent(CGEventTapProxy proxy, CGEventType type, CGEventRef e, void *ctx) {
    if (type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput) {
        mfKeyboardReady(0);
        return e;
    }
    if (!e || CGEventGetIntegerValueField(e, kCGEventSourceUserData) == injectedTag ||
        IsSecureEventInputEnabled()) return e;
    CGKeyCode code = (CGKeyCode)CGEventGetIntegerValueField(e, kCGKeyboardEventKeycode);
    bool down = type == kCGEventFlagsChanged ? mfModifierDown(code, CGEventGetFlags(e)) : type == kCGEventKeyDown;
    return mfKey(code, down) ? NULL : e;
}

static void stopKeyTap(void) {
    if (keySource) {
        CFRunLoopRemoveSource(CFRunLoopGetMain(), keySource, kCFRunLoopCommonModes);
        CFRelease(keySource);
        keySource = NULL;
    }
    if (keyTap) {
        CFMachPortInvalidate(keyTap);
        CFRelease(keyTap);
        keyTap = NULL;
    }
}

// 与鼠标独立，未选择键盘共享时不安装键盘事件监听器。
static bool updateKeyTap(bool enabled) {
    if (enabled && keyTap && CGEventTapIsEnabled(keyTap)) return true;
    stopKeyTap();
    if (!enabled) return false;
    CGEventMask mask = CGEventMaskBit(kCGEventKeyDown) | CGEventMaskBit(kCGEventKeyUp)
        | CGEventMaskBit(kCGEventFlagsChanged);
    keyTap = CGEventTapCreate(kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionDefault, mask, keyEvent, NULL);
    if (!keyTap) return false;
    keySource = CFMachPortCreateRunLoopSource(NULL, keyTap, 0);
    if (!keySource) { stopKeyTap(); return false; }
    CFRunLoopAddSource(CFRunLoopGetMain(), keySource, kCFRunLoopCommonModes);
    CGEventTapEnable(keyTap, true);
    return CGEventTapIsEnabled(keyTap);
}

void mf_screen(int *w, int *h) {
    CGRect frame = CGDisplayBounds(CGMainDisplayID());
    *w = (int)frame.size.width;
    *h = (int)frame.size.height;
}

static CGEventRef mouseEvent(CGEventTapProxy proxy, CGEventType type, CGEventRef e, void *ctx) {
    if (type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput) {
        mfEnvironment(0);
        if (tap && type == kCGEventTapDisabledByTimeout) CGEventTapEnable(tap, true);
        return e;
    }
    if (!e || CGEventGetIntegerValueField(e,kCGEventSourceUserData) == injectedTag) return e;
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
@property (strong) NSMenuItem *stopKeyboardItem;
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
- (void)stopKeyboard:(id)sender {
    free(mfRequest("{\"op\":\"keyboard\",\"key_peers\":[]}"));
    [self tick];
}
- (void)tick {
    bool ready = AXIsProcessTrusted();
    if (mfNeedsTap() && ready) ready = installTap();
    else stopTap();
    mfEnvironment(ready);
    mfKeyboardReady(updateKeyTap(ready && mfNeedsKeyboard() && !IsSecureEventInputEnabled()));
    [self refreshMenus];
    int state = mfMenuState();
    self.pauseItem.title = state == 1 ? label(@"resume") : label(@"pause");
    NSArray *icons = @[@"cursorarrow", @"pause.circle", @"cursorarrow.motionlines", @"cursorarrow.rays", @"hand.point.up.left"];
    NSArray *labels = @[@"waiting", @"paused", @"controlling", @"connected", @"receiving"];
    int keyboardEnabled, slot;
    char *input = mfKeyboardLabel(&keyboardEnabled, &slot);
    self.stopKeyboardItem.hidden = !keyboardEnabled;
    self.status.button.title = slot ? [NSString stringWithFormat:@" %d", slot] : @"";
    NSString *destination = [NSString stringWithUTF8String:input];
    free(input);
    NSString *symbol = destination.length ? @"keyboard" : icons[state];
    self.status.button.image = [NSImage imageWithSystemSymbolName:symbol accessibilityDescription:@"MouseFerry"];
    self.status.button.toolTip = [@"MouseFerry · " stringByAppendingString:destination.length ? destination : label(labels[state])];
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
    self.stopKeyboardItem = [menu addItemWithTitle:label(@"keyboardStop") action:@selector(stopKeyboard:) keyEquivalent:@""];
    self.stopKeyboardItem.target = self;
    [menu addItem:[NSMenuItem separatorItem]];
    [menu addItemWithTitle:label(@"quit") action:@selector(terminate:) keyEquivalent:@""];
    self.status.menu = menu;
}
- (void)applicationDidFinishLaunching:(NSNotification *)n {
    self.status = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
    self.status.button.imagePosition = NSImageLeft;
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
    stopKeyTap();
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
