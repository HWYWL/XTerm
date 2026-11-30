package app

import (
	"finallyshell/internal/vnc"

	"github.com/egoist/mygo/ui"
)

// desktopKey is what a key sends to a desktop: its PC scancode, for
// RDP; its X11 keysym, for VNC; and the character it types unshifted,
// which the view's text event sends as it is, whatever the remote
// layout is.
type desktopKey struct {
	sc   uint16 // the scancode, 0 for a key RDP has none for
	sym  uint32 // the keysym, 0 for a key VNC has none for
	text rune   // the character, 0 for a key that types none
	lock bool   // Caps Lock, Num Lock or Scroll Lock: a press toggles
}

// The keysyms of the keypad, which vnc does not name.
const (
	kp0        = 0xffb0
	kpEnter    = 0xff8d
	kpDecimal  = 0xffae
	kpDivide   = 0xffaf
	kpMultiply = 0xffaa
	kpSubtract = 0xffad
	kpAdd      = 0xffab
)

// desktopKeys are the keys the view passes on, by their position, which
// is the same on every layout: the letters, the digits, the punctuation,
// the function keys, the arrows and the rest of a full keyboard.
var desktopKeys = map[ui.KeyCode]desktopKey{
	ui.CodeKeyA: {0x1e, 'a', 'a', false},
	ui.CodeKeyB: {0x30, 'b', 'b', false},
	ui.CodeKeyC: {0x2e, 'c', 'c', false},
	ui.CodeKeyD: {0x20, 'd', 'd', false},
	ui.CodeKeyE: {0x12, 'e', 'e', false},
	ui.CodeKeyF: {0x21, 'f', 'f', false},
	ui.CodeKeyG: {0x22, 'g', 'g', false},
	ui.CodeKeyH: {0x23, 'h', 'h', false},
	ui.CodeKeyI: {0x17, 'i', 'i', false},
	ui.CodeKeyJ: {0x24, 'j', 'j', false},
	ui.CodeKeyK: {0x25, 'k', 'k', false},
	ui.CodeKeyL: {0x26, 'l', 'l', false},
	ui.CodeKeyM: {0x32, 'm', 'm', false},
	ui.CodeKeyN: {0x31, 'n', 'n', false},
	ui.CodeKeyO: {0x18, 'o', 'o', false},
	ui.CodeKeyP: {0x19, 'p', 'p', false},
	ui.CodeKeyQ: {0x10, 'q', 'q', false},
	ui.CodeKeyR: {0x13, 'r', 'r', false},
	ui.CodeKeyS: {0x1f, 's', 's', false},
	ui.CodeKeyT: {0x14, 't', 't', false},
	ui.CodeKeyU: {0x16, 'u', 'u', false},
	ui.CodeKeyV: {0x2f, 'v', 'v', false},
	ui.CodeKeyW: {0x11, 'w', 'w', false},
	ui.CodeKeyX: {0x2d, 'x', 'x', false},
	ui.CodeKeyY: {0x15, 'y', 'y', false},
	ui.CodeKeyZ: {0x2c, 'z', 'z', false},

	ui.CodeDigit1: {0x02, '1', '1', false},
	ui.CodeDigit2: {0x03, '2', '2', false},
	ui.CodeDigit3: {0x04, '3', '3', false},
	ui.CodeDigit4: {0x05, '4', '4', false},
	ui.CodeDigit5: {0x06, '5', '5', false},
	ui.CodeDigit6: {0x07, '6', '6', false},
	ui.CodeDigit7: {0x08, '7', '7', false},
	ui.CodeDigit8: {0x09, '8', '8', false},
	ui.CodeDigit9: {0x0a, '9', '9', false},
	ui.CodeDigit0: {0x0b, '0', '0', false},

	ui.CodeSpace:         {0x39, ' ', ' ', false},
	ui.CodeMinus:         {0x0c, '-', '-', false},
	ui.CodeEqual:         {0x0d, '=', '=', false},
	ui.CodeBracketLeft:   {0x1a, '[', '[', false},
	ui.CodeBracketRight:  {0x1b, ']', ']', false},
	ui.CodeBackslash:     {0x2b, '\\', '\\', false},
	ui.CodeSemicolon:     {0x27, ';', ';', false},
	ui.CodeQuote:         {0x28, '\'', '\'', false},
	ui.CodeBackquote:     {0x29, '`', '`', false},
	ui.CodeComma:         {0x33, ',', ',', false},
	ui.CodePeriod:        {0x34, '.', '.', false},
	ui.CodeSlash:         {0x35, '/', '/', false},
	ui.CodeIntlBackslash: {0x56, '\\', '\\', false},

	ui.CodeEnter:     {0x1c, vnc.KeyReturn, 0, false},
	ui.CodeEscape:    {0x01, vnc.KeyEscape, 0, false},
	ui.CodeBackspace: {0x0e, vnc.KeyBackspace, 0, false},
	ui.CodeTab:       {0x0f, vnc.KeyTab, 0, false},
	ui.CodeCapsLock:  {0x3a, vnc.KeyCapsLock, 0, true},

	ui.CodeF1:  {0x3b, vnc.KeyF1, 0, false},
	ui.CodeF2:  {0x3c, vnc.KeyF2, 0, false},
	ui.CodeF3:  {0x3d, vnc.KeyF3, 0, false},
	ui.CodeF4:  {0x3e, vnc.KeyF4, 0, false},
	ui.CodeF5:  {0x3f, vnc.KeyF5, 0, false},
	ui.CodeF6:  {0x40, vnc.KeyF6, 0, false},
	ui.CodeF7:  {0x41, vnc.KeyF7, 0, false},
	ui.CodeF8:  {0x42, vnc.KeyF8, 0, false},
	ui.CodeF9:  {0x43, vnc.KeyF9, 0, false},
	ui.CodeF10: {0x44, vnc.KeyF10, 0, false},
	ui.CodeF11: {0x57, vnc.KeyF11, 0, false},
	ui.CodeF12: {0x58, vnc.KeyF12, 0, false},

	ui.CodeInsert:     {0x52, vnc.KeyInsert, 0, false},
	ui.CodeDelete:     {0x53, vnc.KeyDelete, 0, false},
	ui.CodeHome:       {0x47, vnc.KeyHome, 0, false},
	ui.CodeEnd:        {0x4f, vnc.KeyEnd, 0, false},
	ui.CodePageUp:     {0x49, vnc.KeyPageUp, 0, false},
	ui.CodePageDown:   {0x51, vnc.KeyPageDown, 0, false},
	ui.CodeArrowLeft:  {0x4b, vnc.KeyLeft, 0, false},
	ui.CodeArrowUp:    {0x48, vnc.KeyUp, 0, false},
	ui.CodeArrowRight: {0x4d, vnc.KeyRight, 0, false},
	ui.CodeArrowDown:  {0x50, vnc.KeyDown, 0, false},

	ui.CodeControlLeft:  {0x1d, vnc.KeyControlL, 0, false},
	ui.CodeControlRight: {0x1d, vnc.KeyControlR, 0, false},
	ui.CodeShiftLeft:    {0x2a, vnc.KeyShiftL, 0, false},
	ui.CodeShiftRight:   {0x36, vnc.KeyShiftR, 0, false},
	ui.CodeAltLeft:      {0x38, vnc.KeyAltL, 0, false},
	ui.CodeAltRight:     {0x38, vnc.KeyAltR, 0, false},
	ui.CodeSuperLeft:    {0x5b, vnc.KeySuperL, 0, false},
	ui.CodeSuperRight:   {0x5c, vnc.KeySuperR, 0, false},
	ui.CodeContextMenu:  {0x5d, 0xff67, 0, false},

	ui.CodeNumLock:        {0x45, 0xff7f, 0, true},
	ui.CodeScrollLock:     {0x46, 0xff14, 0, true},
	ui.CodeNumpadEnter:    {0x1c, kpEnter, 0, false},
	ui.CodeNumpadDivide:   {0x35, kpDivide, 0, false},
	ui.CodeNumpadMultiply: {0x37, kpMultiply, 0, false},
	ui.CodeNumpadSubtract: {0x4a, kpSubtract, 0, false},
	ui.CodeNumpadAdd:      {0x4e, kpAdd, 0, false},
	ui.CodeNumpad1:        {0x4f, kp0 + 1, 0, false},
	ui.CodeNumpad2:        {0x50, kp0 + 2, 0, false},
	ui.CodeNumpad3:        {0x51, kp0 + 3, 0, false},
	ui.CodeNumpad4:        {0x4b, kp0 + 4, 0, false},
	ui.CodeNumpad5:        {0x4c, kp0 + 5, 0, false},
	ui.CodeNumpad6:        {0x4d, kp0 + 6, 0, false},
	ui.CodeNumpad7:        {0x47, kp0 + 7, 0, false},
	ui.CodeNumpad8:        {0x48, kp0 + 8, 0, false},
	ui.CodeNumpad9:        {0x49, kp0 + 9, 0, false},
	ui.CodeNumpad0:        {0x52, kp0, 0, false},
	ui.CodeNumpadDecimal:  {0x53, kpDecimal, 0, false},
}

// desktopKeyExtended tells whether the key's scan code carries the
// extended flag, as the arrows, Insert/Delete/Home/End/Page Up/Page Down,
// the right-hand modifiers and the Windows keys do.
func desktopKeyExtended(code ui.KeyCode) bool {
	switch code {
	case ui.CodeControlRight, ui.CodeAltRight, ui.CodeSuperLeft, ui.CodeSuperRight,
		ui.CodeContextMenu, ui.CodeInsert, ui.CodeDelete, ui.CodeHome, ui.CodeEnd,
		ui.CodePageUp, ui.CodePageDown, ui.CodeArrowLeft, ui.CodeArrowUp,
		ui.CodeArrowRight, ui.CodeArrowDown, ui.CodeNumpadEnter, ui.CodeNumpadDivide:
		return true
	}
	return false
}

// desktopKeyOf is the key of code, false for one the desktop is not
// given: a key the app does not pass on.
func desktopKeyOf(code ui.KeyCode) (desktopKey, bool) {
	k, ok := desktopKeys[code]
	return k, ok
}
