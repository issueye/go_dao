package app

import mygoui "github.com/egoist/mygo/ui"

// linuxKeyCode maps a MyGo physical key code (USB HID keyboard page,
// by position) to a Linux evdev key code (input-event-codes.h) for
// the guest keyboard. It covers letters, digits, punctuation,
// editing/navigation keys, F1-F24, modifiers (sides told apart),
// CapsLock/NumLock/ScrollLock, PrintScreen/Pause and the keypad.
// Not covered: media/volume keys, international keys (IntlRo,
// IntlYen, KanaMode, Convert, Lang1-4), Power and ContextMenu is
// mapped; anything unmapped reports false and is not sent.
func linuxKeyCode(code mygoui.KeyCode) (uint16, bool) {
	if c, ok := linuxKeyCodes[code]; ok {
		return c, true
	}
	return 0, false
}

var linuxKeyCodes = map[mygoui.KeyCode]uint16{
	// Letters (evdev KEY_Q..KEY_P row, KEY_A.. row, KEY_Z.. row).
	mygoui.CodeKeyQ: 16, mygoui.CodeKeyW: 17, mygoui.CodeKeyE: 18,
	mygoui.CodeKeyR: 19, mygoui.CodeKeyT: 20, mygoui.CodeKeyY: 21,
	mygoui.CodeKeyU: 22, mygoui.CodeKeyI: 23, mygoui.CodeKeyO: 24,
	mygoui.CodeKeyP: 25,
	mygoui.CodeKeyA: 30, mygoui.CodeKeyS: 31, mygoui.CodeKeyD: 32,
	mygoui.CodeKeyF: 33, mygoui.CodeKeyG: 34, mygoui.CodeKeyH: 35,
	mygoui.CodeKeyJ: 36, mygoui.CodeKeyK: 37, mygoui.CodeKeyL: 38,
	mygoui.CodeKeyZ: 44, mygoui.CodeKeyX: 45, mygoui.CodeKeyC: 46,
	mygoui.CodeKeyV: 47, mygoui.CodeKeyB: 48, mygoui.CodeKeyN: 49,
	mygoui.CodeKeyM: 50,
	// Digits.
	mygoui.CodeDigit1: 2, mygoui.CodeDigit2: 3, mygoui.CodeDigit3: 4,
	mygoui.CodeDigit4: 5, mygoui.CodeDigit5: 6, mygoui.CodeDigit6: 7,
	mygoui.CodeDigit7: 8, mygoui.CodeDigit8: 9, mygoui.CodeDigit9: 10,
	mygoui.CodeDigit0: 11,
	// Punctuation and editing.
	mygoui.CodeEscape:        1,  // KEY_ESC
	mygoui.CodeMinus:         12, // KEY_MINUS
	mygoui.CodeEqual:         13, // KEY_EQUAL
	mygoui.CodeBackspace:     14, // KEY_BACKSPACE
	mygoui.CodeTab:           15, // KEY_TAB
	mygoui.CodeBracketLeft:   26, // KEY_LEFTBRACE
	mygoui.CodeBracketRight:  27, // KEY_RIGHTBRACE
	mygoui.CodeEnter:         28, // KEY_ENTER
	mygoui.CodeSemicolon:     39, // KEY_SEMICOLON
	mygoui.CodeQuote:         40, // KEY_APOSTROPHE
	mygoui.CodeBackquote:     41, // KEY_GRAVE
	mygoui.CodeBackslash:     43, // KEY_BACKSLASH
	mygoui.CodeComma:         51, // KEY_COMMA
	mygoui.CodePeriod:        52, // KEY_DOT
	mygoui.CodeSlash:         53, // KEY_SLASH
	mygoui.CodeSpace:         57, // KEY_SPACE
	mygoui.CodeCapsLock:      58, // KEY_CAPSLOCK
	mygoui.CodeIntlBackslash: 86, // KEY_102ND
	// Modifiers.
	mygoui.CodeShiftLeft:    42,  // KEY_LEFTSHIFT
	mygoui.CodeShiftRight:   54,  // KEY_RIGHTSHIFT
	mygoui.CodeControlLeft:  29,  // KEY_LEFTCTRL
	mygoui.CodeControlRight: 97,  // KEY_RIGHTCTRL
	mygoui.CodeAltLeft:      56,  // KEY_LEFTALT
	mygoui.CodeAltRight:     100, // KEY_RIGHTALT
	mygoui.CodeSuperLeft:    125, // KEY_LEFTMETA
	mygoui.CodeSuperRight:   126, // KEY_RIGHTMETA
	mygoui.CodeContextMenu:  139, // KEY_COMPOSE
	// Navigation.
	mygoui.CodeHome:       102, // KEY_HOME
	mygoui.CodeArrowUp:    103, // KEY_UP
	mygoui.CodePageUp:     104, // KEY_PAGEUP
	mygoui.CodeArrowLeft:  105, // KEY_LEFT
	mygoui.CodeArrowRight: 106, // KEY_RIGHT
	mygoui.CodeEnd:        107, // KEY_END
	mygoui.CodeArrowDown:  108, // KEY_DOWN
	mygoui.CodePageDown:   109, // KEY_PAGEDOWN
	mygoui.CodeInsert:     110, // KEY_INSERT
	mygoui.CodeDelete:     111, // KEY_DELETE
	// Locks and system.
	mygoui.CodeNumLock:     69,  // KEY_NUMLOCK
	mygoui.CodeScrollLock:  70,  // KEY_SCROLLLOCK
	mygoui.CodePrintScreen: 99,  // KEY_SYSRQ
	mygoui.CodePause:       119, // KEY_PAUSE
	// Function keys.
	mygoui.CodeF1: 59, mygoui.CodeF2: 60, mygoui.CodeF3: 61,
	mygoui.CodeF4: 62, mygoui.CodeF5: 63, mygoui.CodeF6: 64,
	mygoui.CodeF7: 65, mygoui.CodeF8: 66, mygoui.CodeF9: 67,
	mygoui.CodeF10: 68, mygoui.CodeF11: 87, mygoui.CodeF12: 88,
	mygoui.CodeF13: 183, mygoui.CodeF14: 184, mygoui.CodeF15: 185,
	mygoui.CodeF16: 186, mygoui.CodeF17: 187, mygoui.CodeF18: 188,
	mygoui.CodeF19: 189, mygoui.CodeF20: 190, mygoui.CodeF21: 191,
	mygoui.CodeF22: 192, mygoui.CodeF23: 193, mygoui.CodeF24: 194,
	// Keypad.
	mygoui.CodeNumpad7: 71, mygoui.CodeNumpad8: 72, mygoui.CodeNumpad9: 73,
	mygoui.CodeNumpadSubtract: 74, // KEY_KPMINUS
	mygoui.CodeNumpad4:        75, mygoui.CodeNumpad5: 76, mygoui.CodeNumpad6: 77,
	mygoui.CodeNumpadAdd: 78, // KEY_KPPLUS
	mygoui.CodeNumpad1:   79, mygoui.CodeNumpad2: 80, mygoui.CodeNumpad3: 81,
	mygoui.CodeNumpad0:        82,
	mygoui.CodeNumpadDecimal:  83,  // KEY_KPDOT
	mygoui.CodeNumpadEnter:    96,  // KEY_KPENTER
	mygoui.CodeNumpadDivide:   98,  // KEY_KPSLASH
	mygoui.CodeNumpadMultiply: 55,  // KEY_KPASTERISK
	mygoui.CodeNumpadEqual:    117, // KEY_KPEQUAL
	mygoui.CodeNumpadComma:    121, // KEY_KPCOMMA
}
