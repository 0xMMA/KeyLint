package shortcut

import "keylint/internal/logger"

// Handlers is what a detected shortcut can start.
type Handlers struct {
	// Fix starts the silent fix. It drops a press while a fix is running.
	Fix func()
	// Pyramidize copies the selection and opens the Pyramidize page.
	Pyramidize func(source string)
	// FixRunning reports whether a silent fix is in flight.
	FixRunning func() bool
}

// Route hands ev to its handler.
//
// A Pyramidize press while a fix is running is dropped, as a second fix press
// is (#44): it would copy into the clipboard the fix is about to write, and
// bring KeyLint to the front, so the fix could no longer be pasted where it
// belongs. The tray icon shows that a fix is running.
func Route(ev ShortcutEvent, h Handlers) {
	logger.Info("shortcut: action", "action", ev.Action, "source", ev.Source)
	switch ev.Action {
	case "fix":
		h.Fix()
	case "pyramidize":
		if h.FixRunning() {
			logger.Info("shortcut: a fix is running, pyramidize press ignored")
			return
		}
		h.Pyramidize(ev.Source)
	}
}
