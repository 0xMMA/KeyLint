// Package instance keeps KeyLint to one running copy per user session.
//
// Closing the window hides KeyLint in the tray, so starting it again from the
// Start menu is an ordinary thing to do. Without a guard that is a second
// process with a second tray icon and a second keyboard hook, and one press of
// the shortcut runs two fixes (#113).
package instance

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"keylint/internal/features/autostart"
	"keylint/internal/logger"
)

// id names the running copy to Windows (a mutex and a hidden window). Never
// change it: an old and a new version would no longer see each other.
const id = "KeyLint"

// Options is the single-instance setup for this build. A second start calls
// show in the copy that is already running, and exits.
//
// show can be called before the window exists; it has to cope with that.
func Options(version string, show func()) *application.SingleInstanceOptions {
	return optionsFor(runtime.GOOS, version, show)
}

func optionsFor(goos, version string, show func()) *application.SingleInstanceOptions {
	// Windows only: it is the platform KeyLint is for, and Linux, where it is
	// developed, does without. (Up to Wails v3.1.0 the app would also end there
	// when it finds no session bus to hold the lock on.)
	if goos != "windows" {
		return nil
	}
	uniqueID := id
	if version == "dev" {
		// A build from a working copy may run next to the installed KeyLint.
		// Dev-channel builds carry a version and replace the installed one,
		// so they share its ID.
		uniqueID += "-dev"
	}
	return &application.SingleInstanceOptions{
		UniqueID: uniqueID,
		OnSecondInstanceLaunch: func(second application.SecondInstanceData) {
			// Windows got round to the sign-in entry after the user had
			// started KeyLint by hand. Nobody asked for the window now.
			if autostart.StartedAtSignIn(second.Args) {
				logger.Info("instance: started at sign-in, already running")
				return
			}
			// The arguments stay out of the log: they are not KeyLint's.
			logger.Info("instance: started again, showing the running KeyLint")
			// Not on this goroutine: it is the only one that takes further
			// starts off Wails' queue of one, which the main thread fills. show
			// waits for the main thread, so a few quick starts would leave
			// each waiting for the other, for good.
			go show()
		},
	}
}
