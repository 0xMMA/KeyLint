package updater

import (
	"os"
	"path/filepath"
	"runtime"

	"keylint/internal/logger"
)

// installerPattern names the file a download is written to. CreateTemp puts a
// random number where the * is.
const installerPattern = "KeyLint-update-*.exe"

// RemoveOldInstallers deletes the installers of earlier updates from the temp
// folder. On Windows the installer is still running when KeyLint quits for it,
// so nothing but a later start can clean up (#97).
//
// Call it once at start-up, before an update can be downloaded. An installer
// that is still open cannot be deleted; the next start gets it.
//
// A package function rather than a method: Wails would offer a method of the
// registered service to the frontend.
func RemoveOldInstallers() { removeOldInstallers(runtime.GOOS) }

func removeOldInstallers(goos string) {
	// Elsewhere KeyLint replaces itself and deletes the download. One that is
	// left failed to apply, and the error told the user to install that file.
	if goos != "windows" {
		return
	}
	files, err := filepath.Glob(filepath.Join(os.TempDir(), installerPattern))
	if err != nil {
		return
	}
	for _, file := range files {
		if err := os.Remove(file); err != nil {
			logger.Debug("updater: an old installer stays for now", "err", err)
			continue
		}
		logger.Info("updater: removed an old installer", "file", filepath.Base(file))
	}
}
