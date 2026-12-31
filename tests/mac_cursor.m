#import <CoreGraphics/CoreGraphics.h>
#include <assert.h>

// 只替换系统调用。编译时不链接 CoreGraphics，测试不会操作真实指针。
static CGPoint position;
static int depth;
static bool connected = true;
static bool failAssociation, failVisibility;
static int associations;
static CGError associate(bool value) {
    ++associations;
    if (failAssociation) return kCGErrorFailure;
    connected = value;
    return kCGErrorSuccess;
}
static CGError visibility(int change) {
    if (failVisibility) return kCGErrorFailure;
    depth += change;
    return kCGErrorSuccess;
}
#define CGAssociateMouseAndMouseCursorPosition(value) associate(value)
#define CGDisplayHideCursor(display) visibility(1)
#define CGDisplayShowCursor(display) visibility(-1)
#define CGWarpMouseCursorPosition(p) ((void)(position = (p)))
#include "../cursor_darwin.m"

int main(void) {
    position = CGPointMake(0, 600);
    mf_cursor(1, 1279, 719);
    assert(depth == 1);
    // 从左边缘继续往左推时，不能混入指针移到屏幕中心的反向位移。
    assert(position.x == 0 && position.y == 600);
    // 向右微调远端指针时，本机系统指针不应跟着移动。
    if (connected) position.x += 3;
    assert(position.x == 0);
    mf_cursor(1, 1279, 719);
    assert(depth == 1 && associations == 1);
    mf_cursor(0, 10, 600);
    assert(connected && depth == 0 && position.x == 10 && position.y == 600);
    assert(associations == 2);
    mf_cursor(1, 1279, 719);
    mf_cursor(0, 1279, 719);
    assert(connected && !depth && associations == 4);
    // 系统临时拒绝时，仅重试失败的调用，不重置用户已经移动过的指针位置。
    failVisibility = true;
    mf_cursor(1, 1279, 719);
    assert(!connected && !depth);
    failVisibility = false;
    mf_sync_cursor(1);
    assert(!connected && depth == 1 && associations == 5);
    failAssociation = true;
    mf_cursor(0, 10, 600);
    assert(!connected && !depth);
    failAssociation = false;
    position.x = 47;
    mf_sync_cursor(0);
    mf_sync_cursor(0);
    assert(connected && !depth && position.x == 47 && associations == 7);
    return 0;
}
