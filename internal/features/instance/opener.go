package instance

import "sync"

// Opener brings KeyLint's window up when something asks for it: a second
// start, the Pyramidize shortcut.
//
// At sign-in the window starts hidden, and until Wails has built it, asking it
// to show does nothing and an event sent to its page is dropped. What comes
// that early is kept, and carried out once the page is there. The zero value is
// ready to use.
type Opener struct {
	mu      sync.Mutex
	show    func()
	ready   bool
	asked   bool
	waiting []func()
}

// Attach sets what shows the window.
func (o *Opener) Attach(show func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.show = show
}

// Open shows the window, now or as soon as there is one.
func (o *Opener) Open() {
	o.mu.Lock()
	show := o.show
	o.asked = !o.ready
	o.mu.Unlock()
	// Also before Ready: it works from some point in between.
	if show != nil {
		show()
	}
}

// WhenReady runs f, now or as soon as the page can receive events.
func (o *Opener) WhenReady(f func()) {
	o.mu.Lock()
	if !o.ready {
		o.waiting = append(o.waiting, f)
		o.mu.Unlock()
		return
	}
	o.mu.Unlock()
	f()
}

// Ready says that the window exists and its page can receive events.
func (o *Opener) Ready() {
	o.mu.Lock()
	show, asked, waiting := o.show, o.asked, o.waiting
	o.ready, o.asked, o.waiting = true, false, nil
	o.mu.Unlock()
	if asked && show != nil {
		show()
	}
	for _, f := range waiting {
		f()
	}
}
