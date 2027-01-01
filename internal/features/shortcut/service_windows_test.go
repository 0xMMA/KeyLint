package shortcut

import (
	"testing"
	"time"
)

func testConfig() ShortcutConfig {
	return ShortcutConfig{Mode: "double_tap", FixCombo: "ctrl+g", DoubleTapDelay: 200 * time.Millisecond}
}

// The hook thread used to stay behind after Unregister, blocked in GetMessageW
// for the life of the process (#44).
func TestUnregisterEndsTheHookThread(t *testing.T) {
	s := NewPlatformService().(*windowsService)
	// Three rounds: installing it again after a stop has to work as well.
	for round := 1; round <= 3; round++ {
		if err := s.Register(testConfig()); err != nil {
			t.Fatalf("round %d: Register: %v", round, err)
		}
		if s.threadID.Load() == 0 {
			t.Fatalf("round %d: no hook thread after Register", round)
		}
		s.Unregister()
		select {
		case <-s.done:
		default:
			t.Fatalf("round %d: the hook thread is still running after Unregister", round)
		}
		if s.threadID.Load() != 0 {
			t.Errorf("round %d: the stopped thread is still addressed", round)
		}
	}
}

func TestStoppedOrNeverStartedServiceIsSafeToCall(t *testing.T) {
	s := NewPlatformService().(*windowsService)
	s.Unregister()
	s.SetPaused(true)
	if err := s.UpdateConfig(testConfig()); err != nil {
		t.Errorf("UpdateConfig without a hook: %v", err)
	}
	if err := s.Register(testConfig()); err != nil {
		t.Fatalf("Register: %v", err)
	}
	s.Unregister()
	s.Unregister()
}

// A posted action must come out of the channel: the message loop is running
// and addressed by the right thread ID.
func TestThePumpThreadDeliversActions(t *testing.T) {
	s := NewPlatformService().(*windowsService)
	if err := s.Register(testConfig()); err != nil {
		t.Fatalf("Register: %v", err)
	}
	defer s.Unregister()
	s.postAction(1)
	select {
	case ev := <-s.Triggered():
		if ev.Action != "pyramidize" {
			t.Errorf("action = %q, want pyramidize", ev.Action)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no event within 5 s")
	}
}
