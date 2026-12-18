package shortcut

import "strings"

// Virtual-key codes of the modifier keys, left and right. Windows' values;
// here rather than in service_windows.go so the modifier logic is testable on
// every platform.
const (
	vkLControl = 0xA2
	vkRControl = 0xA3
	vkLShift   = 0xA0
	vkRShift   = 0xA1
	vkLMenu    = 0xA4 // Left Alt
	vkRMenu    = 0xA5 // Right Alt
	vkLWin     = 0x5B
	vkRWin     = 0x5C
)

// modifierKeys lists every modifier virtual key with the flag it sets.
var modifierKeys = []struct {
	vk  uint16
	mod Modifier
}{
	{vkLControl, ModCtrl}, {vkRControl, ModCtrl},
	{vkLShift, ModShift}, {vkRShift, ModShift},
	{vkLMenu, ModAlt}, {vkRMenu, ModAlt},
	{vkLWin, ModWin}, {vkRWin, ModWin},
}

// vkToModifier maps a virtual key code to its modifier flag, 0 for any other key.
func vkToModifier(vk uint16) Modifier {
	for _, k := range modifierKeys {
		if k.vk == vk {
			return k.mod
		}
	}
	return 0
}

// injectedModifier maps a virtual key in input KeyLint sends itself to its
// modifier flag. Its Ctrl+C and Ctrl+V go out with the generic codes
// (VK_SHIFT, VK_CONTROL, VK_MENU); Windows may hand the hook either those or
// the left/right codes, so both are read.
func injectedModifier(vk uint16) Modifier {
	switch vk {
	case vkShift:
		return ModShift
	case vkControl:
		return ModCtrl
	case vkMenu:
		return ModAlt
	}
	return vkToModifier(vk)
}

// Generic modifier virtual keys, as KeyLint's own SendInput uses them.
const (
	vkShift   = 0x10
	vkControl = 0x11
	vkMenu    = 0x12 // Alt
)

// String names the modifiers, "Ctrl+Shift", or "none".
func (m Modifier) String() string {
	var parts []string
	for _, md := range modifierDisplay {
		if m&md.Flag != 0 {
			parts = append(parts, md.Name)
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, "+")
}

// modState is the keyboard hook's idea of which modifiers the user holds.
//
// It follows the key events the hook sees, which is not all of them: Windows
// does not call a low-level hook for input to an elevated window (Task
// Manager, an installer's UAC prompt) or on the secure desktop. A key-up lost
// there left the modifier "held" until it was pressed again, so Ctrl+G no
// longer matched and the focused app got its own Ctrl+G. And a stale Ctrl
// made a plain G match Ctrl+G, so the letter was swallowed and a fix ran.
// sync replaces the tracked state with what Windows reports as held; the hook
// calls it before it matches a trigger key.
//
// What Windows reports includes injected input, KeyLint's own among it: the
// Ctrl+C before a fix and the Ctrl+V after it (and Pyramidize's Send back)
// end with a Ctrl key-up, so a Ctrl the user is still holding reads as up
// afterwards. own remembers the modifiers KeyLint released under the user's
// finger, and sync keeps them until the user's next event for that modifier.
// (AutoHotkey keeps the same distinction: its "physical" state comes from the
// hook and leaves out injected input.)
type modState struct {
	mods Modifier
	// own holds modifiers that KeyLint's own input released while the user
	// held them. Cleared, per modifier, by the user's next event for it.
	own Modifier
	// pressed holds modifiers KeyLint's own input pressed and has not
	// released yet; pressedHeld those of them the user held at that moment.
	// Between the two, Windows' state for the key is KeyLint's, not the
	// user's.
	pressed, pressedHeld Modifier
	// held reports whether Windows holds a key down right now
	// (GetAsyncKeyState), injected input included. Nil keeps the tracked
	// state.
	held func(vk uint16) bool
}

// event records a key event of the user's. It reports the key's modifier
// flag and whether the key is a modifier at all.
func (m *modState) event(vk uint16, down, up bool) (Modifier, bool) {
	mod := vkToModifier(vk)
	if mod == 0 {
		return 0, false
	}
	// The user's own event for this modifier: what Windows reports for it
	// is the user's again.
	m.own &^= mod
	m.pressed &^= mod
	m.pressedHeld &^= mod
	if down {
		m.mods |= mod
	} else if up {
		m.mods &^= mod
	}
	return mod, true
}

// injected records a key event KeyLint sent itself. It does not change what
// the user holds, but Windows' key state follows it: a modifier it releases
// reads as up from then on, whatever the user's finger does.
//
// Whether the user holds the modifier is read from Windows' key state, not
// from the tracked state, which may be stale here — Send back pastes with no
// trigger key (and so no sync) before it. The hook runs before Windows
// updates the state of the key being processed, and KeyLint's events go in
// as one batch, so the state read is the user's: for a key KeyLint has not
// pressed itself it is the state before this event, and for one it has, the
// state read when it pressed it.
//
// own lasts until the user's next event for the modifier. A release the hook
// never sees (the secure desktop, an elevated window) leaves it held until
// the user presses that modifier again — the old behaviour, for a modifier
// held from KeyLint's own copy or paste into one of those windows.
func (m *modState) injected(vk uint16, down, up bool) {
	mod := injectedModifier(vk)
	if mod == 0 || !(down || up) {
		return
	}
	var user bool
	if m.pressed&mod != 0 {
		user = m.pressedHeld&mod != 0
	} else {
		user = m.userHolds(mod)
	}
	switch {
	case down && m.pressed&mod == 0:
		m.pressed |= mod
		if user {
			m.pressedHeld |= mod
		}
	case up:
		m.pressed &^= mod
		m.pressedHeld &^= mod
		if user {
			m.own |= mod
		} else {
			m.own &^= mod
		}
	}
	if user {
		m.mods |= mod
	} else {
		m.mods &^= mod
	}
}

// userHolds reports whether the user holds mod, read before KeyLint's own
// event changes Windows' key state: Windows holds either side of it, or
// KeyLint released it earlier under the user's finger (own).
func (m *modState) userHolds(mod Modifier) bool {
	if m.own&mod != 0 {
		return true
	}
	if m.held == nil {
		return m.mods&mod != 0
	}
	for _, k := range modifierKeys {
		if k.mod == mod && m.held(k.vk) {
			return true
		}
	}
	return false
}

// forKey returns the modifiers to match a key event against. A trigger key
// going down is matched against the modifiers held right now (sync); every
// other event against the tracked state.
func (m *modState) forKey(vk uint16, down bool, triggers ...uint16) Modifier {
	if down {
		for _, t := range triggers {
			if t != 0 && vk == t {
				return m.sync()
			}
		}
	}
	return m.mods
}

// sync reads the modifiers held right now, keeps them as the tracked state
// and returns them.
func (m *modState) sync() Modifier {
	if m.held == nil {
		return m.mods
	}
	held := m.mods & m.own
	for _, k := range modifierKeys {
		if m.held(k.vk) {
			held |= k.mod
		}
	}
	m.mods = held
	return held
}
