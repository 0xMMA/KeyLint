package instance

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestASecondStartShowsTheRunningKeyLint(t *testing.T) {
	// The main thread is busy, so show does not return yet. The callback has
	// to all the same, or it takes no further start off Wails' queue.
	shown, busy := make(chan struct{}, 3), make(chan struct{})
	defer close(busy)
	opts := optionsFor("windows", "5.1.0", func() { shown <- struct{}{}; <-busy })
	if opts == nil {
		t.Fatal("no single-instance guard on Windows")
	}
	returned := make(chan struct{})
	go func() {
		for range 3 {
			opts.OnSecondInstanceLaunch(application.SecondInstanceData{Args: []string{"KeyLint.exe"}})
		}
		close(returned)
	}()
	for _, wait := range []struct {
		what string
		on   <-chan struct{}
	}{{"the callback to return", returned}, {"show to be called", shown}} {
		select {
		case <-wait.on:
		case <-time.After(5 * time.Second):
			t.Fatalf("waited 5 s for %s", wait.what)
		}
	}
}

func TestTheSignInEntryDoesNotBringARunningKeyLintUp(t *testing.T) {
	shown := make(chan struct{}, 1)
	opts := optionsFor("windows", "5.1.0", func() { shown <- struct{}{} })
	opts.OnSecondInstanceLaunch(application.SecondInstanceData{Args: []string{"KeyLint.exe", "autostart"}})
	select {
	case <-shown:
		t.Error("the window came up although nobody asked for it")
	case <-time.After(50 * time.Millisecond):
	}
}

// The installer runs as administrator. A KeyLint it starts itself is elevated
// too, and Windows keeps an ordinary start from reaching that one: the second
// start would end without a window or a word.
func TestTheInstallerStartsKeyLintAsTheUser(t *testing.T) {
	script, err := os.ReadFile("../../../build/windows/nsis/project.nsi")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`!define MUI_FINISHPAGE_RUN "$WINDIR\explorer.exe"`,
		`!define MUI_FINISHPAGE_RUN_PARAMETERS "$\"$INSTDIR\${PRODUCT_EXECUTABLE}$\""`,
	} {
		if !strings.Contains(string(script), "\n"+line) {
			t.Errorf("project.nsi lacks %s", line)
		}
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
