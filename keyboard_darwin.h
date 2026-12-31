#pragma once
#import <ApplicationServices/ApplicationServices.h>
#import <Carbon/Carbon.h>
#import <IOKit/hidsystem/IOLLEvent.h>

// 顺序与 USB HID E0–E7 相同，左右键共享系统标志，但设备标志不同。
static const struct {
    CGKeyCode code;
    CGEventFlags common, side;
} mfModifiers[] = {
    {kVK_Control,      kCGEventFlagMaskControl,   NX_DEVICELCTLKEYMASK},
    {kVK_Shift,        kCGEventFlagMaskShift,     NX_DEVICELSHIFTKEYMASK},
    {kVK_Option,       kCGEventFlagMaskAlternate, NX_DEVICELALTKEYMASK},
    {kVK_Command,      kCGEventFlagMaskCommand,   NX_DEVICELCMDKEYMASK},
    {kVK_RightControl, kCGEventFlagMaskControl,   NX_DEVICERCTLKEYMASK},
    {kVK_RightShift,   kCGEventFlagMaskShift,     NX_DEVICERSHIFTKEYMASK},
    {kVK_RightOption,  kCGEventFlagMaskAlternate, NX_DEVICERALTKEYMASK},
    {kVK_RightCommand, kCGEventFlagMaskCommand,   NX_DEVICERCMDKEYMASK}
};

static bool mfModifierDown(CGKeyCode code, CGEventFlags flags) {
    for (int i = 0; i < 8; ++i) {
        if (mfModifiers[i].code != code) continue;
        if (flags & (mfModifiers[i].side | mfModifiers[i^4].side))
            return (flags & mfModifiers[i].side) != 0;
        return (flags & mfModifiers[i].common) != 0;
    }
    return false;
}

static CGEventFlags mfKeyFlags(int mods) {
    CGEventFlags flags = 0;
    for (int i = 0; i < 8; ++i) {
        if (mods & (1 << i)) flags |= mfModifiers[i].common | mfModifiers[i].side;
    }
    return flags;
}

// 鼠标和键盘可以分接在两台电脑上。组合点击要保留本机和已接收的修饰键。
static void mfAddMouseModifiers(CGEventRef event, int mods, CGEventFlags local) {
    CGEventFlags allowed = kCGEventFlagMaskShift | kCGEventFlagMaskAlternate |
        kCGEventFlagMaskCommand | kCGEventFlagMaskControl;
    CGEventSetFlags(event, CGEventGetFlags(event) | mfKeyFlags(mods) | (local & allowed));
}

static CGEventRef mfMakeKey(CGEventSourceRef input, CGKeyCode code, bool down, int mods, bool repeat) {
    CGEventRef event = CGEventCreateKeyboardEvent(input, code, down);
    if (!event) return NULL;
    for (int i = 0; i < 8; ++i) {
        if (code == mfModifiers[i].code) CGEventSetType(event, kCGEventFlagsChanged);
    }
    CGEventSetFlags(event, mfKeyFlags(mods));
    CGEventSetIntegerValueField(event, kCGKeyboardEventAutorepeat, repeat);
    return event;
}
