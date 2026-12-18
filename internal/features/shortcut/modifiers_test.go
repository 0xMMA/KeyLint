package shortcut

import "testing"

// fakeKeyboard is the physical key state a modState reads on sync.
type fakeKeyboard map[uint16]bool

func (k fakeKeyboard) down(vk uint16) bool { return k[vk] }

// TestModStateSyncDropsMissedKeyUps: Windows does not call a low-level hook
// for input to an elevated window (Task Manager, an installer's UAC prompt) or
// on the secure desktop, so a key-up can go unseen. The hook then believed
// Shift was still held, Ctrl+G no longer matched, and the focused app got its
// own Ctrl+G (Notepad's Go To) — until Shift was pressed again. A sync before
// matching a trigger key reads what the keyboard reports instead.
func TestModStateSyncDropsMissedKeyUps(t *testing.T) {
	kb := fakeKeyboard{}
	m := modState{physical: kb.down}

	// Ctrl+Shift+Esc opens Task Manager (elevated): both downs are seen …
	m.event(vkLControl, true, false)
	m.event(vkLShift, true, false)
	// … both ups go to Task Manager and are not.
	if m.mods != ModCtrl|ModShift {
		t.Fatalf("tracked = %v, want Ctrl+Shift (the missed key-ups)", m.mods)
	}

	// Back in Notepad the user presses Ctrl+G: only Ctrl is physically held.
	kb[vkLControl] = true
	m.event(vkLControl, true, false)
	if got := m.sync(); got != ModCtrl {
		t.Errorf("sync() = %v, want Ctrl — the stale Shift must not survive", got)
	}
	if m.mods != ModCtrl {
		t.Errorf("tracked after sync = %v, want Ctrl", m.mods)
	}
}

// TestModStateSyncSeesEitherSide: left and right of a modifier are one
// modifier, as in a combo ("Ctrl+G" is either Ctrl).
func TestModStateSyncSeesEitherSide(t *testing.T) {
	cases := []struct {
		held []uint16
		want Modifier
	}{
		{nil, 0},
		{[]uint16{vkRControl}, ModCtrl},
		{[]uint16{vkRShift}, ModShift},
		{[]uint16{vkLMenu}, ModAlt},
		{[]uint16{vkRMenu}, ModAlt},
		{[]uint16{vkRWin}, ModWin},
		{[]uint16{vkLControl, vkRControl, vkLWin}, ModCtrl | ModWin},
	}
	for _, c := range cases {
		kb := fakeKeyboard{}
		for _, vk := range c.held {
			kb[vk] = true
		}
		m := modState{physical: kb.down}
		if got := m.sync(); got != c.want {
			t.Errorf("held %v: sync() = %v, want %v", c.held, got, c.want)
		}
	}
}

// TestModStateEventTracksAndReports: between syncs the state follows the
// events, which the double-tap path needs (a modifier released mid-tap fires
// the fix).
func TestModStateEventTracksAndReports(t *testing.T) {
	m := modState{physical: fakeKeyboard{}.down}
	if mod, ok := m.event(0x47 /* G */, true, false); ok || mod != 0 {
		t.Errorf("G reported as modifier %v", mod)
	}
	if mod, ok := m.event(vkRShift, true, false); !ok || mod != ModShift || m.mods != ModShift {
		t.Errorf("Shift down: mod=%v ok=%v tracked=%v", mod, ok, m.mods)
	}
	if _, ok := m.event(vkRShift, false, true); !ok || m.mods != 0 {
		t.Errorf("Shift up: ok=%v tracked=%v", ok, m.mods)
	}
}

// TestModStateWithoutKeyboardKeepsTracking: no physical reader (tests, a
// platform without one) leaves the tracked state as it is.
func TestModStateWithoutKeyboardKeepsTracking(t *testing.T) {
	m := modState{}
	m.event(vkLControl, true, false)
	if got := m.sync(); got != ModCtrl {
		t.Errorf("sync() without a reader = %v, want the tracked Ctrl", got)
	}
}
