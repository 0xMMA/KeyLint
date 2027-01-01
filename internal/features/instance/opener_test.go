package instance

import (
	"slices"
	"testing"
	"time"
)

func TestAnEarlyRequestIsCarriedOutOnceTheWindowExists(t *testing.T) {
	visible, built := false, false
	// What Wails does: before the window is built, Show is a no-op.
	show := func() { visible = visible || built }

	var o Opener
	o.Open() // a second start while the first is still starting
	o.Attach(show)
	o.Open() // and one just before Wails has the window
	if visible {
		t.Fatal("this test needs a window that cannot be shown yet")
	}
	built = true
	o.Ready()
	if !visible {
		t.Error("the window stays hidden although it was asked for")
	}
}

// Shown before Wails has registered it, the window is blank, and closing it ends
// KeyLint instead of sending it to the tray.
func TestTheWindowIsNotShownBeforeItsPage(t *testing.T) {
	shown := 0
	var o Opener
	o.Attach(func() { shown++ })
	o.Open()
	o.Open()
	if shown != 0 {
		t.Fatal("shown while the page is still loading")
	}
	o.Ready()
	if shown != 1 {
		t.Errorf("shown %d times, want once", shown)
	}
}

// A page that never loads must not leave KeyLint without a window for good.
func TestTheWindowIsShownAnywayWhenThePageDoesNotCome(t *testing.T) {
	shown := make(chan struct{}, 2)
	o := Opener{patience: 10 * time.Millisecond}
	o.Attach(func() { shown <- struct{}{} })
	o.Open()
	select {
	case <-shown:
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting for the page")
	}
	// Late, but it came: the window is up already and is not raised again.
	o.Ready()
	select {
	case <-shown:
		t.Error("shown a second time")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestAnEventWaitsForThePage(t *testing.T) {
	var got []string
	var o Opener
	o.Attach(func() { got = append(got, "show") })
	o.WhenReady(func() { got = append(got, "early") })
	if len(got) != 0 {
		t.Fatalf("sent before there is a page: %v", got)
	}
	o.Open()
	got = nil
	o.Ready()
	o.WhenReady(func() { got = append(got, "late") })
	if want := []string{"show", "early", "late"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	// A page that is loaded again is not sent the old event.
	o.Ready()
	if len(got) != 3 {
		t.Errorf("sent again: %v", got)
	}
}

func TestReadyAloneShowsNothing(t *testing.T) {
	shown := 0
	var o Opener
	o.Attach(func() { shown++ })
	o.Ready()
	if shown != 0 {
		t.Error("a start at sign-in brought the window up")
	}
	o.Open()
	// The page was reloaded, say.
	o.Ready()
	if shown != 1 {
		t.Errorf("shown %d times, want once, for the one request", shown)
	}
}
