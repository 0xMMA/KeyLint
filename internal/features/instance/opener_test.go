package instance

import (
	"slices"
	"testing"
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
