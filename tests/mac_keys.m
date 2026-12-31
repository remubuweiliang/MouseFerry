// 只构造事件并检查字段，不安装监听器，不向当前桌面投递事件。
#import "../keyboard_darwin.h"
#include <assert.h>

int main(void) {
    CGEventSourceRef input = CGEventSourceCreate(kCGEventSourceStatePrivate);
    assert(input);
    CGEventRef shift = mfMakeKey(input, kVK_RightShift, true, 1<<5, false);
    assert(shift && CGEventGetType(shift) == kCGEventFlagsChanged);
    assert(mfModifierDown(kVK_RightShift, CGEventGetFlags(shift)));
    assert(!mfModifierDown(kVK_Shift, CGEventGetFlags(shift)));
    CFRelease(shift);
    CGEventRef chord = mfMakeKey(input, kVK_ANSI_C, true, (1<<3)|(1<<5), true);
    assert(chord && CGEventGetType(chord) == kCGEventKeyDown);
    assert(CGEventGetIntegerValueField(chord, kCGKeyboardEventKeycode) == kVK_ANSI_C);
    assert(CGEventGetIntegerValueField(chord, kCGKeyboardEventAutorepeat) == 1);
    assert((CGEventGetFlags(chord)&kCGEventFlagMaskCommand)!=0);
    assert((CGEventGetFlags(chord)&kCGEventFlagMaskShift)!=0);
    assert((CGEventGetFlags(chord)&kCGEventFlagMaskControl)==0);
    CFRelease(chord);
    CGEventRef click = CGEventCreateMouseEvent(input, kCGEventLeftMouseDown, CGPointMake(37,49), kCGMouseButtonLeft);
    assert(click);
    mfAddMouseModifiers(click, 1<<5, kCGEventFlagMaskCommand);
    assert((CGEventGetFlags(click) & kCGEventFlagMaskCommand) != 0);
    assert(mfModifierDown(kVK_RightShift, CGEventGetFlags(click)));
    assert(!mfModifierDown(kVK_Shift, CGEventGetFlags(click)));
    CFRelease(click);
    CGEventRef end = mfMakeKey(input, kVK_Command, false, 0, false);
    assert(end && !mfModifierDown(kVK_Command, CGEventGetFlags(end)));
    CFRelease(end);
    CFRelease(input);
    return 0;
}
