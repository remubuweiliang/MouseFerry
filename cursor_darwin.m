#import <CoreGraphics/CoreGraphics.h>
#import "mac_darwin.h"

void mf_cursor(int hide, int x, int y) {
    static bool hidden;
    if (hide) {
        // 跨出时只隐藏。把指针移到屏幕中央会让下一次移动带上反向位移，刚跨屏就折返。
        if (!hidden) hidden = CGDisplayHideCursor(CGMainDisplayID()) == kCGErrorSuccess;
    } else {
        CGWarpMouseCursorPosition(CGPointMake(x, y));
        if (hidden) CGDisplayShowCursor(CGMainDisplayID());
        hidden = false;
    }
}
