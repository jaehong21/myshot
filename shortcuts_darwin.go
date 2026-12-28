package main

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var (
	copySymbolicHotKeys func(*objc.ID) int32
	pushHotKeyMode      func(uint32) uintptr
	popHotKeyMode       func(uintptr)
)

func init() {
	lib, err := purego.Dlopen("/System/Library/Frameworks/Carbon.framework/Carbon", purego.RTLD_LAZY)
	if err != nil {
		return
	}
	purego.RegisterLibFunc(&copySymbolicHotKeys, lib, "CopySymbolicHotKeys")
	purego.RegisterLibFunc(&pushHotKeyMode, lib, "PushSymbolicHotKeyMode")
	purego.RegisterLibFunc(&popHotKeyMode, lib, "PopSymbolicHotKeyMode")
}

// Carbon virtual key codes, using the same ANSI positions as MyGo.
var macKeys = map[ui.Key]int{
	ui.KeyA: 0, ui.KeyS: 1, ui.KeyD: 2, ui.KeyF: 3, ui.KeyH: 4, ui.KeyG: 5, ui.KeyZ: 6, ui.KeyX: 7,
	ui.KeyC: 8, ui.KeyV: 9, ui.KeyB: 11, ui.KeyQ: 12, ui.KeyW: 13, ui.KeyE: 14, ui.KeyR: 15,
	ui.KeyY: 16, ui.KeyT: 17, ui.Key1: 18, ui.Key2: 19, ui.Key3: 20, ui.Key4: 21, ui.Key6: 22,
	ui.Key5: 23, ui.KeyEqual: 24, ui.Key9: 25, ui.Key7: 26, ui.KeyMinus: 27, ui.Key8: 28,
	ui.Key0: 29, ui.KeyBracketRight: 30, ui.KeyO: 31, ui.KeyU: 32, ui.KeyBracketLeft: 33,
	ui.KeyI: 34, ui.KeyP: 35, ui.KeyEnter: 36, ui.KeyL: 37, ui.KeyJ: 38, ui.KeyQuote: 39,
	ui.KeyK: 40, ui.KeySemicolon: 41, ui.KeyBackslash: 42, ui.KeyComma: 43, ui.KeySlash: 44,
	ui.KeyN: 45, ui.KeyM: 46, ui.KeyPeriod: 47, ui.KeyTab: 48, ui.KeySpace: 49, ui.KeyBackquote: 50, ui.KeyBackspace: 51,
	ui.KeyEscape: 53, ui.KeyInsert: 114, ui.KeyHome: 115, ui.KeyPageUp: 116, ui.KeyDelete: 117,
	ui.KeyEnd: 119, ui.KeyPageDown: 121, ui.KeyLeft: 123, ui.KeyRight: 124, ui.KeyDown: 125, ui.KeyUp: 126,
	ui.KeyF1: 122, ui.KeyF2: 120, ui.KeyF3: 99, ui.KeyF4: 118, ui.KeyF5: 96, ui.KeyF6: 97,
	ui.KeyF7: 98, ui.KeyF8: 100, ui.KeyF9: 101, ui.KeyF10: 109, ui.KeyF11: 103, ui.KeyF12: 111,
}

func systemShortcut(k ui.KeyShortcut) bool {
	code, ok := macKeys[k.Key]
	if !ok || copySymbolicHotKeys == nil {
		return false
	}
	mods := 0
	for mask, bit := range map[ui.Modifiers]int{ui.Cmd: 256, ui.Shift: 512, ui.Alt: 2048, ui.Ctrl: 4096} {
		if k.Mods&mask != 0 {
			mods |= bit
		}
	}
	found := false
	mygo.RunOnMain(func() {
		var keys objc.ID
		if copySymbolicHotKeys(&keys) != 0 || keys == 0 {
			return
		}
		defer keys.Send(objc.RegisterName("release"))
		str := func(s string) objc.ID {
			return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
		}
		enabled, key, mod := str("kHISymbolicHotKeyEnabled"), str("kHISymbolicHotKeyCode"), str("kHISymbolicHotKeyModifiers")
		for i := uintptr(0); i < uintptr(keys.Send(objc.RegisterName("count"))); i++ {
			entry := keys.Send(objc.RegisterName("objectAtIndex:"), i)
			value := func(name objc.ID) int {
				return int(entry.Send(objc.RegisterName("objectForKey:"), name).Send(objc.RegisterName("integerValue")))
			}
			if value(enabled) != 0 && value(key) == code && value(mod)&0x1b00 == mods {
				found = true
				break
			}
		}
	})
	return found
}

// Only while a recorder has focus. Keep accessibility shortcuts enabled.
func (c *settings) recording(on bool) {
	mygo.RunOnMain(func() {
		c.listening = on
		c.message.Set("")
		if on {
			if pushHotKeyMode != nil && c.mode == 0 {
				c.mode = pushHotKeyMode(2)
			}
		} else if c.mode != 0 {
			popHotKeyMode(c.mode)
			c.mode = 0
		}
	})
}
