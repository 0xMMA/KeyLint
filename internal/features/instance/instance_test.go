package instance

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestASecondStartShowsTheRunningKeyLint(t *testing.T) {
	shown := 0
	opts := optionsFor("windows", "5.1.0", func() { shown++ })
	if opts == nil {
		t.Fatal("no single-instance guard on Windows")
	}
	opts.OnSecondInstanceLaunch(application.SecondInstanceData{Args: []string{"KeyLint.exe"}})
	if shown != 1 {
		t.Errorf("show called %d times, want 1", shown)
	}
}

func TestWhichBuildsShareAnInstance(t *testing.T) {
	idOf := func(version string) string { return optionsFor("windows", version, func() {}).UniqueID }
	release := idOf("5.1.0")
	for _, version := range []string{"5.2.0-beta1", "0.0.0-pr.12+abc1234", "0.0.0-main+abc1234"} {
		if got := idOf(version); got != release {
			t.Errorf("version %q has instance ID %q, want the release's %q: it replaces that install", version, got, release)
		}
	}
	if got := idOf("dev"); got == release {
		t.Error("a local dev build shares the installed KeyLint's instance ID, so it could not run next to it")
	}
}

func TestNoGuardOnLinux(t *testing.T) {
	if optionsFor("linux", "5.1.0", func() {}) != nil {
		t.Error("the guard is on for Linux, where Wails v3.1.0 exits without a session bus")
	}
}
