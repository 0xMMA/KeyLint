package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain gives the tests a temp folder of their own: their stubbed installs
// leave the downloaded file behind, which used to pile up in the real one.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "keylint-updater-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		os.Setenv(name, dir)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// Elsewhere KeyLint replaces itself. The download is only left when that
// failed, and then the error told the user to install that very file.
func TestADownloadStaysWhereTheUserInstallsItByHand(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
	file, err := os.CreateTemp("", installerPattern)
	if err != nil {
		t.Fatal(err)
	}
	file.Close()

	removeOldInstallers("linux")

	if _, err := os.Stat(file.Name()); err != nil {
		t.Errorf("the download is gone: %v", err)
	}
}

func TestRemoveOldInstallersTakesOnlyKeyLintsOwn(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
	// Made the way a download makes it, so the two cannot drift apart.
	old, err := os.CreateTemp("", installerPattern)
	if err != nil {
		t.Fatal(err)
	}
	old.Close()
	others := []string{"KeyLint-amd64-installer.exe", "other-update-1.exe", "KeyLint-update-notes.txt"}
	for _, name := range others {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	removeOldInstallers("windows")

	if _, err := os.Stat(old.Name()); !os.IsNotExist(err) {
		t.Errorf("the old installer is still there (%v)", err)
	}
	for _, name := range others {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("removed %s, which is not one of KeyLint's downloads", name)
		}
	}
}
