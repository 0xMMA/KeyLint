package shortcut

import "testing"

// fakeKeyboard is the key state Windows reports, as a modState reads it on sync.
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
	m := modState{held: kb.down}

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
		m := modState{held: kb.down}
		if got := m.sync(); got != c.want {
			t.Errorf("held %v: sync() = %v, want %v", c.held, got, c.want)
		}
	}
}

// TestModStateEventTracksAndReports: between syncs the state follows the
// events, which the double-tap path needs (a modifier released mid-tap fires
// the fix).
func TestModStateEventTracksAndReports(t *testing.T) {
	m := modState{held: fakeKeyboard{}.down}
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

// TestModStateWithoutKeyboardKeepsTracking: no key-state reader (tests, a
// platform without one) leaves the tracked state as it is.
func TestModStateWithoutKeyboardKeepsTracking(t *testing.T) {
	m := modState{}
	m.event(vkLControl, true, false)
	if got := m.sync(); got != ModCtrl {
		t.Errorf("sync() without a reader = %v, want the tracked Ctrl", got)
	}
}

// sendCopy is what CopyFromForeground (and SendPaste, with V) sends: Shift
// and Alt up, Ctrl down, C, Ctrl up — all tagged as KeyLint's own. Windows'
// key state follows it, so Ctrl reads as up afterwards whatever the user
// holds. vkCtrl is the code the hook is handed for Ctrl.
func sendCopy(m *modState, kb fakeKeyboard, vkCtrl uint16) {
	m.injected(vkShift, true)
	m.injected(vkMenu, true)
	m.injected(vkCtrl, false)
	m.injected(0x43 /* C */, false)
	m.injected(0x43, true)
	m.injected(vkCtrl, true)
	kb[vkLShift], kb[vkRShift], kb[vkLMenu], kb[vkRMenu] = false, false, false, false
	kb[vkLControl] = false
}

// TestModStateKeepsCtrlKeyLintReleased: the default shortcut is a double tap
// of Ctrl+G. The user holds Ctrl, taps G, and taps it again just after the
// double-tap window: the fix has already gone out, and its Ctrl+C ended with
// a Ctrl key-up that Windows' key state took for real. A sync that believed
// it dropped Ctrl, the second G passed through, and Notepad typed "g" over
// the selection before the fixed text was pasted.
func TestModStateKeepsCtrlKeyLintReleased(t *testing.T) {
	for _, c := range []struct {
		name   string
		vkCtrl uint16
	}{
		{"generic code", vkControl},
		{"left code", vkLControl},
	} {
		t.Run(c.name, func(t *testing.T) {
			kb := fakeKeyboard{}
			m := modState{held: kb.down}
			kb[vkLControl] = true
			m.event(vkLControl, true, false)
			if got := m.forKey(0x47 /* G */, true, 0x47); got != ModCtrl {
				t.Fatalf("first G: forKey = %v, want Ctrl", got)
			}

			sendCopy(&m, kb, c.vkCtrl) // the timer fired the fix

			if got := m.forKey(0x47, true, 0x47); got != ModCtrl {
				t.Errorf("second G with Ctrl still held: forKey = %v, want Ctrl", got)
			}
		})
	}
}

// TestModStateUserReleaseEndsKeyLintsHold: once the user's own event for the
// modifier arrives, Windows' key state is right again and wins.
func TestModStateUserReleaseEndsKeyLintsHold(t *testing.T) {
	kb := fakeKeyboard{}
	m := modState{held: kb.down}
	kb[vkLControl] = true
	m.event(vkLControl, true, false)
	sendCopy(&m, kb, vkControl)

	m.event(vkLControl, false, true) // the user lets go of Ctrl
	if got := m.sync(); got != 0 {
		t.Errorf("after the user's Ctrl-up: sync() = %v, want none", got)
	}

	// A later stale state is resynced as before: Ctrl down seen, its up lost
	// to an elevated window.
	m.event(vkLControl, true, false)
	if got := m.sync(); got != 0 {
		t.Errorf("Ctrl-up lost: sync() = %v, want none — KeyLint released nothing this time", got)
	}
}

// TestModStateKeepsOnlyWhatTheUserHolds: KeyLint's copy releases Shift and
// Alt whether or not the user holds them. Only a modifier the user holds is
// kept — anything more would be a stale modifier of KeyLint's own making.
func TestModStateKeepsOnlyWhatTheUserHolds(t *testing.T) {
	kb := fakeKeyboard{}
	m := modState{held: kb.down}
	kb[vkLControl] = true
	m.event(vkLControl, true, false)
	sendCopy(&m, kb, vkControl)
	if got := m.sync(); got != ModCtrl {
		t.Errorf("sync() = %v, want Ctrl alone — Shift and Alt were never held", got)
	}
}

// TestModStateForKeySyncsOnlyTriggerDowns: the resync happens where a match
// is decided — a trigger key going down — and nowhere else; a trigger code of
// 0 (no combo configured) is no trigger.
func TestModStateForKeySyncsOnlyTriggerDowns(t *testing.T) {
	const g, h = 0x47, 0x48
	stale := func() (*modState, fakeKeyboard) {
		kb := fakeKeyboard{vkLControl: true}
		m := &modState{held: kb.down}
		m.event(vkLShift, true, false) // up lost to Task Manager
		m.event(vkLControl, true, false)
		return m, kb
	}

	m, _ := stale()
	if got := m.forKey(g, true, g, h); got != ModCtrl {
		t.Errorf("trigger G down: forKey = %v, want Ctrl (stale Shift dropped)", got)
	}
	m, _ = stale()
	if got := m.forKey(h, true, g, h); got != ModCtrl {
		t.Errorf("second trigger H down: forKey = %v, want Ctrl", got)
	}
	m, _ = stale()
	if got := m.forKey(g, false, g); got != ModCtrl|ModShift {
		t.Errorf("trigger key-up: forKey = %v, want the tracked Ctrl+Shift", got)
	}
	m, _ = stale()
	if got := m.forKey(0x41 /* A */, true, g, 0); got != ModCtrl|ModShift {
		t.Errorf("other key: forKey = %v, want the tracked Ctrl+Shift", got)
	}
	m, _ = stale()
	if got := m.forKey(0, true, g, 0); got != ModCtrl|ModShift {
		t.Errorf("key 0 against an unset trigger: forKey = %v, want the tracked state", got)
	}
}
