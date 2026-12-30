// Package autostart keeps the "Start on boot" setting and the operating
// system's list of programs to start at sign-in in step.
package autostart

import (
	"slices"

	"github.com/wailsapp/wails/v3/pkg/application"

	"keylint/internal/logger"
)

const (
	// identifier names KeyLint's entry in that list. The Windows uninstaller
	// deletes it by this name (build/windows/nsis/project.nsi).
	identifier = "KeyLint"
	// argument tells a start at sign-in from one the user made. A plain word
	// rather than a flag: a KeyLint that does not know it, installed over this
	// one, ignores it, where an unknown flag would end that start.
	argument = "autostart"
)

// Registry is the part of Wails' autostart manager this uses.
type Registry interface {
	EnableWithOptions(application.AutostartOptions) error
	Disable() error
}

// Service applies the setting.
type Service struct {
	registry Registry
	version  string
}

// New returns the service for this build. A local build ("dev") never
// registers itself: it would start at every sign-in from a working copy.
func New(registry Registry, version string) *Service {
	return &Service{registry: registry, version: version}
}

// Started brings the entry up to date when KeyLint starts. Off changes
// nothing: an entry that is there all the same is not KeyLint's to remove.
func (s *Service) Started(on bool) {
	if on {
		s.apply(true)
	}
}

// Saved applies a change of the setting.
func (s *Service) Saved(before, after bool) {
	if before != after {
		s.apply(after)
	}
}

func (s *Service) apply(on bool) {
	if s.version == "dev" {
		logger.Info("autostart: a local build does not register itself", "on", on)
		return
	}
	var err error
	if on {
		err = s.registry.EnableWithOptions(application.AutostartOptions{
			Identifier: identifier,
			Arguments:  []string{argument},
		})
	} else {
		err = s.registry.Disable()
	}
	if err != nil {
		logger.Warn("autostart: applying the setting failed", "on", on, "err", err)
		return
	}
	logger.Info("autostart: applied", "on", on)
}

// StartedAtSignIn reports whether args, without the program name, are those of
// a start at sign-in.
func StartedAtSignIn(args []string) bool { return slices.Contains(args, argument) }
