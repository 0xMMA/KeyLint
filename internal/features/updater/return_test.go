package updater

import (
	"net/http"
	"strings"
	"testing"

	"keylint/internal/features/settings"
)

// The way back from a beta (Michael, 2026-12-19): on v5.0.2-beta1 with the
// channel on Stable, the check said "already on the latest version" and
// offered nothing, because the newest stable, v5.0.1, is older than the beta.

func returnService(f *fakeGitHub, version, channel string) *Service {
	cfg := settings.Default()
	cfg.UpdateChannel = channel
	s := NewService(version, settings.NewServiceFrom(cfg, settings.EnvOnlyKeys))
	s.releasesAPIURL = f.srv.URL + "/releases?per_page=100"
	return s
}

func betaReleases(f *fakeGitHub) []githubRelease {
	return []githubRelease{
		f.devRelease("v0.0.0-main", "", "1111111bbbbbbb"),
		f.realRelease("v5.0.2-beta1", true),
		f.realRelease("v5.0.1", false),
		f.realRelease("v4.9.0-beta", true),
	}
}

func TestCheckForUpdate_BetaOnStableOffersTheWayBack(t *testing.T) {
	f := newFakeGitHub(t, nil)
	f.releases = betaReleases(f)

	info, err := returnService(f, "5.0.2-beta1", "stable").CheckForUpdate()
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	if info.IsAvailable {
		t.Errorf("IsAvailable = true: an older release is not an update")
	}
	if info.ReturnVersion != "5.0.1" {
		t.Errorf("ReturnVersion = %q, want 5.0.1", info.ReturnVersion)
	}
}

func TestCheckForUpdate_WayBackOnlyFromAPreReleaseOnStable(t *testing.T) {
	f := newFakeGitHub(t, nil)
	f.releases = betaReleases(f)

	cases := []struct {
		name, version, channel, want string
	}{
		{"beta, Auto on 5.x checks stable", "5.0.2-beta1", "", "5.0.1"},
		{"beta, Pre-release", "5.0.2-beta1", "pre-release", ""},
		{"the stable itself", "5.0.1", "stable", ""},
		{"an older stable gets an update, not a way back", "5.0.0", "stable", ""},
		{"a beta older than the stable gets an update", "5.0.1-beta2", "stable", ""},
		{"4.x beta, Auto checks pre-releases", "4.9.0-beta", "", ""},
		{"dev build", "0.0.0-main+1111111", "stable", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			info, err := returnService(f, c.version, c.channel).CheckForUpdate()
			if err != nil {
				t.Fatalf("CheckForUpdate: %v", err)
			}
			if info.ReturnVersion != c.want {
				t.Errorf("ReturnVersion = %q, want %q", info.ReturnVersion, c.want)
			}
		})
	}
}

func TestReturnToRelease_InstallsTheNewestStable(t *testing.T) {
	f := newFakeGitHub(t, nil)
	f.releases = betaReleases(f)
	// Developer options off: the way back is not a dev-channel feature.
	svc := returnService(f, "5.0.2-beta1", "stable")
	var downloaded []string
	f.srv.Config.Handler = func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/download/") {
				downloaded = append(downloaded, r.URL.Path)
			}
			next.ServeHTTP(w, r)
		})
	}(f.srv.Config.Handler)
	var applied bool
	svc.applyFunc = func(*Service, string) (InstallResult, error) {
		applied = true
		return InstallResult{RestartRequired: true}, nil
	}

	res, err := svc.ReturnToRelease()
	if err != nil {
		t.Fatalf("ReturnToRelease: %v", err)
	}
	if !applied || len(downloaded) != 1 || !strings.Contains(downloaded[0], "/v5.0.1-") {
		t.Errorf("applied=%v downloaded=%v, want the v5.0.1 asset once", applied, downloaded)
	}
	if !res.RestartRequired {
		t.Errorf("RestartRequired not passed through")
	}
}

func TestReturnToRelease_RefusesWhenTheCheckOffersNoWayBack(t *testing.T) {
	f := newFakeGitHub(t, nil)
	f.releases = betaReleases(f)
	for _, c := range []struct{ version, channel string }{
		{"5.0.2-beta1", "pre-release"}, // the beta is the newest there
		{"5.0.1", "stable"},            // nothing to go back to
		{"5.0.0", "stable"},            // that is an update, not a way back
		{"0.0.0-main+1111111", "stable"},
	} {
		svc := returnService(f, c.version, c.channel)
		svc.applyFunc = func(*Service, string) (InstallResult, error) {
			t.Errorf("%s on %q: installed something", c.version, c.channel)
			return InstallResult{}, nil
		}
		if _, err := svc.ReturnToRelease(); err == nil {
			t.Errorf("%s on %q: no error", c.version, c.channel)
		}
	}
}

// Review of #150: no button that can only fail.
func TestCheckForUpdate_NoWayBackWithoutAnInstallerForThisPlatform(t *testing.T) {
	f := newFakeGitHub(t, nil)
	f.releases = betaReleases(f)
	for i := range f.releases {
		if f.releases[i].TagName == "v5.0.1" {
			f.releases[i].Assets = []githubAsset{{Name: "KeyLint-v5.0.1-plan9-mips", BrowserDownloadURL: f.srv.URL + "/download/x"}}
		}
	}
	info, err := returnService(f, "5.0.2-beta1", "stable").CheckForUpdate()
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	if info.ReturnVersion != "" {
		t.Errorf("ReturnVersion = %q with nothing to install", info.ReturnVersion)
	}
}

// Review of #150: a pre-release tag whose prerelease flag was cleared by hand
// is still a pre-release, and never a release to go back to.
func TestCheckForUpdate_NoWayBackToAPreReleaseTagFlaggedStable(t *testing.T) {
	f := newFakeGitHub(t, nil)
	mislabelled := f.realRelease("v5.0.2-beta1", false)
	f.releases = []githubRelease{mislabelled, f.realRelease("v5.0.1", false)}
	for _, v := range []string{"5.0.2-beta2", "5.0.2-beta1"} {
		info, err := returnService(f, v, "stable").CheckForUpdate()
		if err != nil {
			t.Fatalf("CheckForUpdate: %v", err)
		}
		if info.ReturnVersion != "" {
			t.Errorf("running %s: ReturnVersion = %q, want none", v, info.ReturnVersion)
		}
	}
}
