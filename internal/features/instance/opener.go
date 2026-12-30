package instance

import (
	"sync"
	"time"
)

// defaultPatience is how long a request waits for a page that does not load.
const defaultPatience = 15 * time.Second

// Opener brings KeyLint's window up when something asks for it: a second
// start, the Pyramidize shortcut, the tray, a click on a notification.
//
// At sign-in the window starts hidden, and for a moment it cannot be used. At
// first asking it to show does nothing and an event sent to its page is
// dropped. Then, while WebView2 starts, it would show blank, and closing it
// would end KeyLint, because Wails does not know the window yet. What comes that
// early is kept, and carried out once the page is there. The zero value is ready
// to use.
type Opener struct {
	mu      sync.Mutex
	show    func()
	ready   bool
	asked   bool
	waiting []func()
	// patience is how long Open waits for the page; 0 means defaultPatience.
	patience time.Duration
}

// Attach sets what shows the window.
func (o *Opener) Attach(show func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.show = show
}

// Open shows the window, now or as soon as its page is there.
func (o *Opener) Open() {
	o.mu.Lock()
	show, ready := o.show, o.ready
	if !ready && !o.asked {
		o.asked = true
		patience := o.patience
		if patience == 0 {
			patience = defaultPatience
		}
		time.AfterFunc(patience, o.showAnyway)
	}
	o.mu.Unlock()
	if ready && show != nil {
		show()
	}
}

// showAnyway ends the wait for a page that has not come.
func (o *Opener) showAnyway() {
	o.mu.Lock()
	show, asked := o.show, o.asked
	o.asked = false
	o.mu.Unlock()
	if asked && show != nil {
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
