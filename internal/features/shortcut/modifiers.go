package shortcut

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

// modState is the keyboard hook's idea of which modifiers are held.
//
// It follows the key events the hook sees, which is not all of them: Windows
// does not call a low-level hook for input to an elevated window (Task
// Manager, an installer's UAC prompt) or on the secure desktop. A key-up lost
// there left the modifier "held" until it was pressed again, so Ctrl+G no
// longer matched and the focused app got its own Ctrl+G. sync replaces the
// tracked state with what the keyboard reports; the hook calls it before it
// matches a trigger key. AutoHotkey resynchronises its modifier state from
// GetAsyncKeyState for the same reason.
type modState struct {
	mods Modifier
	// physical reports whether a key is held right now (GetAsyncKeyState on
	// Windows). Nil keeps the tracked state.
	physical func(vk uint16) bool
}

// event records a key event. It reports the key's modifier flag and whether
// the key is a modifier at all.
func (m *modState) event(vk uint16, down, up bool) (Modifier, bool) {
	mod := vkToModifier(vk)
	if mod == 0 {
		return 0, false
	}
	if down {
		m.mods |= mod
	} else if up {
		m.mods &^= mod
	}
	return mod, true
}

// sync reads the modifiers held right now, keeps them as the tracked state
// and returns them.
func (m *modState) sync() Modifier {
	if m.physical == nil {
		return m.mods
	}
	var held Modifier
	for _, k := range modifierKeys {
		if m.physical(k.vk) {
			held |= k.mod
		}
	}
	m.mods = held
	return held
}
