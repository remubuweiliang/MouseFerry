#import <CoreGraphics/CoreGraphics.h>
#include <assert.h>

// 只替换系统调用。编译时不链接 CoreGraphics，测试不会操作真实指针。
static CGPoint position;
static int depth;
#define CGDisplayHideCursor(display) (++depth, kCGErrorSuccess)
#define CGDisplayShowCursor(display) (--depth, kCGErrorSuccess)
#define CGWarpMouseCursorPosition(p) ((void)(position = (p)))
#include "../cursor_darwin.m"

int main(void) {
    position = CGPointMake(0, 600);
    mf_cursor(1, 1279, 719);
    assert(depth == 1);
    // 从左边缘继续往左推时，不能混入指针移到屏幕中心的反向位移。
    assert(position.x == 0 && position.y == 600);
    mf_cursor(0, 10, 600);
    assert(depth == 0 && position.x == 10 && position.y == 600);
    return 0;
}
