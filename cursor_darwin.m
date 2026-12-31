#import <CoreGraphics/CoreGraphics.h>
#import "mac_darwin.h"

void mf_cursor(int hide, int x, int y) {
    if (!hide) CGWarpMouseCursorPosition(CGPointMake(x, y));
    mf_sync_cursor(hide);
}

void mf_sync_cursor(int hide) {
    static bool hidden, detached;
    if (hide) {
        // 继续接收相对位移，同时让本机指针停在原处。移回中心会混入一次反向位移。
        if (!hidden) hidden = CGDisplayHideCursor(CGMainDisplayID()) == kCGErrorSuccess;
        if (!detached) detached = CGAssociateMouseAndMouseCursorPosition(false) == kCGErrorSuccess;
    } else {
        if (detached) detached = CGAssociateMouseAndMouseCursorPosition(true) != kCGErrorSuccess;
        if (hidden) hidden = CGDisplayShowCursor(CGMainDisplayID()) != kCGErrorSuccess;
    }
}
