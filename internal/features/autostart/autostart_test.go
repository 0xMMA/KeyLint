package autostart

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type fakeRegistry struct {
	enabled  []application.AutostartOptions
	disabled int
	err      error
}

func (f *fakeRegistry) EnableWithOptions(o application.AutostartOptions) error {
	f.enabled = append(f.enabled, o)
	return f.err
}
func (f *fakeRegistry) Disable() error { f.disabled++; return f.err }

func TestTheSwitchRegistersAndUnregisters(t *testing.T) {
	reg := &fakeRegistry{}
	s := New(reg, "5.2.0")

	s.Saved(false, true)
	if len(reg.enabled) != 1 {
		t.Fatalf("switched on: registered %d times, want 1", len(reg.enabled))
	}
	if got := reg.enabled[0].Arguments; !StartedAtSignIn(got) {
		t.Errorf("registered with arguments %q, which a start does not recognise as one at sign-in", got)
	}
	s.Saved(true, false)
	if reg.disabled != 1 {
		t.Errorf("switched off: unregistered %d times, want 1", reg.disabled)
	}
}

func TestASaveThatLeavesTheSwitchAloneTouchesNothing(t *testing.T) {
	reg := &fakeRegistry{}
	s := New(reg, "5.2.0")
	s.Saved(false, false)
	s.Saved(true, true)
	if len(reg.enabled)+reg.disabled != 0 {
		t.Errorf("registry touched: %+v", reg)
	}
}

// The switch did nothing for a long time, so there are users with it on and no
// registration, and others who helped themselves with an entry of their own.
func TestAtStartUp(t *testing.T) {
	reg := &fakeRegistry{}
	New(reg, "5.2.0").Started(true)
	if len(reg.enabled) != 1 {
		t.Errorf("switch on: registered %d times, want 1", len(reg.enabled))
	}
	reg = &fakeRegistry{}
	New(reg, "5.2.0").Started(false)
	if reg.disabled != 0 {
		t.Error("switch off: removed an entry KeyLint may not have made")
	}
}

func TestALocalBuildNeverRegistersItself(t *testing.T) {
	reg := &fakeRegistry{}
	s := New(reg, "dev")
	s.Started(true)
	s.Saved(false, true)
	if len(reg.enabled) != 0 {
		t.Error("a build from a working copy would start at every sign-in")
	}
}

// The uninstaller knows the entry by its name only.
func TestTheUninstallerRemovesTheEntry(t *testing.T) {
	script, err := os.ReadFile("../../../build/windows/nsis/project.nsi")
	if err != nil {
		t.Fatal(err)
	}
	want := `DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "` + identifier + `"`
	if !strings.Contains(string(script), want) {
		t.Errorf("project.nsi lacks %s", want)
	}
}

func TestAFailureIsNotFatal(t *testing.T) {
	New(&fakeRegistry{err: errors.New("access denied")}, "5.2.0").Saved(false, true)
}

// An older KeyLint may be installed over this one and be started with the same
// arguments. It exits on a flag it does not know, so this must not look like one.
func TestTheArgumentIsNoFlag(t *testing.T) {
	if slices.ContainsFunc([]string{argument}, func(a string) bool { return a == "" || a[0] == '-' || a[0] == '/' }) {
		t.Errorf("argument %q looks like a flag", argument)
	}
	if StartedAtSignIn([]string{"-Embedding"}) || StartedAtSignIn(nil) {
		t.Error("an ordinary start is taken for one at sign-in")
	}
}
