package settings_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"keylint/internal/features/settings"
)

// newServiceAt creates a Service pointed at a specific directory — used in tests
// to avoid writing to the real user config directory.
func newServiceAt(t *testing.T, dir string) *settings.Service {
	t.Helper()
	// os.UserConfigDir() reads XDG_CONFIG_HOME on Linux/macOS and APPDATA on Windows.
	var envKey string
	if runtime.GOOS == "windows" {
		envKey = "APPDATA"
	} else {
		envKey = "XDG_CONFIG_HOME"
	}
	original := os.Getenv(envKey)
	t.Cleanup(func() { os.Setenv(envKey, original) })
	os.Setenv(envKey, dir)

	svc, err := settings.NewService()
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc
}

func TestDefault_HasSensibleValues(t *testing.T) {
	d := settings.Default()
	if d.ActiveProvider != "openai" {
		t.Errorf("expected active_provider=openai, got %q", d.ActiveProvider)
	}
	if d.ShortcutKey != "ctrl+g" {
		t.Errorf("expected shortcut_key=ctrl+g, got %q", d.ShortcutKey)
	}
	if d.ThemePreference != "dark" {
		t.Errorf("expected theme_preference=dark, got %q", d.ThemePreference)
	}
	if d.CompletedSetup {
		t.Error("expected completed_setup=false by default")
	}
}

func TestNewService_ReturnsDefaults_WhenNoFileExists(t *testing.T) {
	tmp := t.TempDir()
	svc := newServiceAt(t, tmp)

	got := svc.Get()
	want := settings.Default()

	if got.ActiveProvider != want.ActiveProvider {
		t.Errorf("active_provider: got %q, want %q", got.ActiveProvider, want.ActiveProvider)
	}
	if got.ShortcutKey != want.ShortcutKey {
		t.Errorf("shortcut_key: got %q, want %q", got.ShortcutKey, want.ShortcutKey)
	}
}

func TestSave_PersistsToDisk(t *testing.T) {
	tmp := t.TempDir()
	svc := newServiceAt(t, tmp)

	updated := settings.Default()
	updated.ActiveProvider = "claude"

	if err := svc.Save(updated); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got := svc.Get()
	if got.ActiveProvider != "claude" {
		t.Errorf("after Save: active_provider=%q, want claude", got.ActiveProvider)
	}
}

// completed_setup belongs to the welcome service. A whole settings object
// from the screen carries whatever the screen loaded — defaults after a reset,
// or the frontend's fallback after a failed Get — and must not move it either
// way.
func TestSave_LeavesCompletedSetupAlone(t *testing.T) {
	svc := newServiceAt(t, t.TempDir())
	if err := settings.Update(svc, func(c *settings.Settings) { c.CompletedSetup = true }); err != nil {
		t.Fatal(err)
	}

	stale := settings.Default() // completed_setup false
	stale.LogLevel = "debug"
	if err := svc.Save(stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := svc.Get(); !got.CompletedSetup || got.LogLevel != "debug" {
		t.Errorf("after Save: completed_setup=%v log_level=%q, want true and debug", got.CompletedSetup, got.LogLevel)
	}

	if err := svc.SetActiveProvider("claude-code"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ResetToDefaults(); err != nil {
		t.Fatalf("ResetToDefaults: %v", err)
	}
	got := svc.Get()
	if !got.CompletedSetup {
		t.Error("Reset to Defaults sent a configured user back to the setup wizard")
	}
	// The provider in use is what works with the keys that survive a reset.
	if got.ActiveProvider != "claude-code" || got.LogLevel != "off" {
		t.Errorf("after reset: active_provider=%q log_level=%q, want claude-code kept and off", got.ActiveProvider, got.LogLevel)
	}

	// And the other way: Save cannot skip the wizard on its own.
	fresh := newServiceAt(t, t.TempDir())
	claimed := settings.Default()
	claimed.CompletedSetup = true
	if err := fresh.Save(claimed); err != nil {
		t.Fatal(err)
	}
	if fresh.Get().CompletedSetup {
		t.Error("Save set completed_setup; only the welcome service may")
	}
}

// A save that cannot be written must not take effect in memory either. The
// settings screen puts a provider switch back when Save fails; had the switch
// already been applied, Fix would keep using a provider the screen no longer
// shows.
func TestSave_LeavesSettingsUnchangedWhenTheFileCannotBeWritten(t *testing.T) {
	tmp := t.TempDir()
	svc := newServiceAt(t, tmp)

	// A directory where the file should be makes the write fail on every OS.
	filePath := filepath.Join(tmp, "KeyLint", "settings.json")
	if err := os.RemoveAll(filePath); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	if err := os.MkdirAll(filePath, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	before := svc.Get().ActiveProvider
	updated := settings.Default()
	updated.ActiveProvider = "claude-code"
	if before == updated.ActiveProvider {
		t.Fatalf("test needs a different starting provider than %q", before)
	}

	if err := svc.Save(updated); err == nil {
		t.Fatal("Save: expected an error writing over a directory")
	}
	if got := svc.Get().ActiveProvider; got != before {
		t.Errorf("after a failed Save: active_provider=%q, want %q unchanged", got, before)
	}
}

// The one-click switch saves the provider and nothing else: whatever the
// settings screen still has pending must not reach the file with it.
func TestSetActiveProvider_ChangesOnlyTheProvider(t *testing.T) {
	tmp := t.TempDir()
	svc := newServiceAt(t, tmp)
	saved := settings.Default()
	saved.ActiveProvider = "openai"
	saved.LogLevel = "off"
	saved.Providers.OllamaURL = "http://gpu-box:11434"
	if err := svc.Save(saved); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if err := svc.SetActiveProvider("claude-code"); err != nil {
		t.Fatalf("SetActiveProvider: %v", err)
	}

	got := svc.Get()
	if got.ActiveProvider != "claude-code" {
		t.Errorf("active_provider = %q, want claude-code", got.ActiveProvider)
	}
	if got.LogLevel != "off" || got.Providers.OllamaURL != "http://gpu-box:11434" {
		t.Errorf("other fields changed: log_level=%q ollama_url=%q", got.LogLevel, got.Providers.OllamaURL)
	}

	// And on disk, so a restart sees the switch.
	data, err := os.ReadFile(filepath.Join(tmp, "KeyLint", "settings.json"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var onDisk settings.Settings
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if onDisk.ActiveProvider != "claude-code" || onDisk.Providers.OllamaURL != "http://gpu-box:11434" {
		t.Errorf("on disk: active_provider=%q ollama_url=%q", onDisk.ActiveProvider, onDisk.Providers.OllamaURL)
	}
}

// Every provider the AI Providers tab offers can be made the one in use.
func TestSetActiveProvider_AcceptsEveryOfferedProvider(t *testing.T) {
	svc := newServiceAt(t, t.TempDir())
	for _, p := range []string{"openai", "claude", "openrouter", "bedrock", "claude-code", "ollama"} {
		if err := svc.SetActiveProvider(p); err != nil {
			t.Errorf("SetActiveProvider(%q): %v", p, err)
			continue
		}
		if got := svc.Get().ActiveProvider; got != p {
			t.Errorf("active_provider = %q, want %q", got, p)
		}
	}
}

func TestSetActiveProvider_RejectsProvidersItCannotUse(t *testing.T) {
	svc := newServiceAt(t, t.TempDir())
	before := svc.Get().ActiveProvider

	for _, p := range []string{"", "vertex", "gemini", "toString"} {
		if err := svc.SetActiveProvider(p); err == nil {
			t.Errorf("SetActiveProvider(%q): want an error", p)
		}
	}
	if got := svc.Get().ActiveProvider; got != before {
		t.Errorf("active_provider = %q after rejected switches, want %q", got, before)
	}
}

// Switches and full saves racing each other run one at a time, so whatever
// order they land in, the file ends up holding exactly what memory holds.
// (Which of them wins is not the point: Save sends a whole form.)
func TestSetActiveProvider_KeepsFileAndMemoryInStepUnderConcurrentSaves(t *testing.T) {
	tmp := t.TempDir()
	svc := newServiceAt(t, tmp)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 50; i++ {
			s := svc.Get()
			s.LogLevel = "debug"
			_ = svc.Save(s)
		}
	}()
	for i := 0; i < 50; i++ {
		if err := svc.SetActiveProvider("ollama"); err != nil {
			t.Fatalf("SetActiveProvider: %v", err)
		}
	}
	<-done

	data, err := os.ReadFile(filepath.Join(tmp, "KeyLint", "settings.json"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var onDisk settings.Settings
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if mem := svc.Get(); onDisk.ActiveProvider != mem.ActiveProvider || onDisk.LogLevel != mem.LogLevel {
		t.Errorf("disk (%q, %q) differs from memory (%q, %q)", onDisk.ActiveProvider, onDisk.LogLevel, mem.ActiveProvider, mem.LogLevel)
	}
}

// Update holds the save lock from its read to its write. A provider switch
// arriving while another update is in progress therefore lands after it
// instead of being overwritten by settings read before it — which is what
// Get-then-Save in CompleteSetup or the preset writers used to allow.
func TestUpdate_DoesNotOverwriteASwitchThatArrivesMeanwhile(t *testing.T) {
	svc := newServiceAt(t, t.TempDir())
	if err := svc.SetActiveProvider("openai"); err != nil {
		t.Fatal(err)
	}

	inside := make(chan struct{})
	release := make(chan struct{})
	updated := make(chan error)
	go func() {
		updated <- settings.Update(svc, func(c *settings.Settings) {
			close(inside)
			<-release
			c.CompletedSetup = true
		})
	}()
	<-inside
	switched := make(chan error)
	go func() { switched <- svc.SetActiveProvider("ollama") }()
	// Long enough for an unguarded switch to finish before the update writes.
	time.Sleep(50 * time.Millisecond)
	close(release)
	if err := <-updated; err != nil {
		t.Fatalf("Update: %v", err)
	}
	if err := <-switched; err != nil {
		t.Fatalf("SetActiveProvider: %v", err)
	}

	got := svc.Get()
	if got.ActiveProvider != "ollama" || !got.CompletedSetup {
		t.Errorf("active_provider=%q completed_setup=%v, want ollama and true", got.ActiveProvider, got.CompletedSetup)
	}
}

func TestSave_WritesValidJSON(t *testing.T) {
	tmp := t.TempDir()
	svc := newServiceAt(t, tmp)

	updated := settings.Default()
	updated.ActiveProvider = "ollama"
	if err := svc.Save(updated); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Find and parse the written file.
	filePath := filepath.Join(tmp, "KeyLint", "settings.json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	var parsed settings.Settings
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if parsed.ActiveProvider != "ollama" {
		t.Errorf("parsed active_provider=%q, want ollama", parsed.ActiveProvider)
	}
}

func TestNewService_LoadsExistingFile(t *testing.T) {
	tmp := t.TempDir()

	// Write a settings file before creating the service.
	dir := filepath.Join(tmp, "KeyLint")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	existing := settings.Settings{
		ActiveProvider:  "bedrock",
		ShortcutKey:     "ctrl+shift+f",
		ThemePreference: "dark",
		CompletedSetup:  true,
	}
	data, _ := json.Marshal(existing)
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), data, 0600); err != nil {
		t.Fatal(err)
	}

	svc := newServiceAt(t, tmp)
	got := svc.Get()

	if got.ActiveProvider != "bedrock" {
		t.Errorf("active_provider: got %q, want bedrock", got.ActiveProvider)
	}
	if got.ThemePreference != "dark" {
		t.Errorf("theme_preference: got %q, want dark", got.ThemePreference)
	}
	if !got.CompletedSetup {
		t.Error("expected completed_setup=true from loaded file")
	}
}

// --- LogLevel migration tests ---

// writeLegacySettings writes raw JSON to the settings file for a temp-dir-based service.
func writeLegacySettings(t *testing.T, dir string, rawJSON string) {
	t.Helper()
	settingsDir := filepath.Join(dir, "KeyLint")
	if err := os.MkdirAll(settingsDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "settings.json"), []byte(rawJSON), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestMigration_LegacyDebugLoggingTrue_SetsLogLevelDebug(t *testing.T) {
	tmp := t.TempDir()
	writeLegacySettings(t, tmp, `{"debug_logging": true}`)

	svc := newServiceAt(t, tmp)
	got := svc.Get()

	if got.LogLevel != "debug" {
		t.Errorf("expected LogLevel=debug for legacy debug_logging=true, got %q", got.LogLevel)
	}
}

func TestMigration_LegacyDebugLoggingFalse_SetsLogLevelOff(t *testing.T) {
	tmp := t.TempDir()
	writeLegacySettings(t, tmp, `{"debug_logging": false}`)

	svc := newServiceAt(t, tmp)
	got := svc.Get()

	if got.LogLevel != "off" {
		t.Errorf("expected LogLevel=off for legacy debug_logging=false, got %q", got.LogLevel)
	}
}

func TestMigration_NewLogLevel_LoadsCorrectly(t *testing.T) {
	tmp := t.TempDir()
	writeLegacySettings(t, tmp, `{"log_level": "warning"}`)

	svc := newServiceAt(t, tmp)
	got := svc.Get()

	if got.LogLevel != "warning" {
		t.Errorf("expected LogLevel=warning, got %q", got.LogLevel)
	}
}

func TestMigration_BothFields_LogLevelTakesPrecedence(t *testing.T) {
	tmp := t.TempDir()
	writeLegacySettings(t, tmp, `{"debug_logging": true, "log_level": "warning"}`)

	svc := newServiceAt(t, tmp)
	got := svc.Get()

	if got.LogLevel != "warning" {
		t.Errorf("expected LogLevel=warning (log_level takes precedence), got %q", got.LogLevel)
	}
}

func TestMigration_RoundTrip_LegacyToNewFormat(t *testing.T) {
	tmp := t.TempDir()
	writeLegacySettings(t, tmp, `{"debug_logging": true, "active_provider": "openai"}`)

	svc := newServiceAt(t, tmp)
	got := svc.Get()

	// Save the migrated settings.
	if err := svc.Save(got); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Read the raw file and check the JSON.
	filePath := filepath.Join(tmp, "KeyLint", "settings.json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	raw := string(data)

	if !strings.Contains(raw, `"log_level"`) {
		t.Error("saved file should contain log_level field")
	}
	if strings.Contains(raw, `"debug_logging"`) {
		t.Error("saved file should NOT contain legacy debug_logging field")
	}

	// Reload and verify.
	svc2 := newServiceAt(t, tmp)
	got2 := svc2.Get()
	if got2.LogLevel != "debug" {
		t.Errorf("after round-trip, expected LogLevel=debug, got %q", got2.LogLevel)
	}
}

func TestDefault_LogLevel_IsOff(t *testing.T) {
	d := settings.Default()
	if d.LogLevel != "off" {
		t.Errorf("expected Default().LogLevel=off, got %q", d.LogLevel)
	}
}

// TestModelsSurviveARoundTrip covers what #33 step 4 adds to the settings file.
func TestModelsSurviveARoundTrip(t *testing.T) {
	dir := t.TempDir()
	svc := newServiceAt(t, dir)

	updated := settings.Default()
	updated.Models = map[string]settings.FeatureModels{
		"claude": {Fix: "claude-haiku-4-5-20251001", Pyramidize: "claude-opus-4-6"},
		"openai": {Pyramidize: "gpt-5.2-pro"},
	}
	if err := svc.Save(updated); err != nil {
		t.Fatalf("Save: %v", err)
	}

	reloaded := newServiceAt(t, dir).Get()
	if got := reloaded.Models["claude"].Pyramidize; got != "claude-opus-4-6" {
		t.Errorf("claude pyramidize model = %q, want claude-opus-4-6", got)
	}
	if got := reloaded.ModelFor("openai", "pyramidize"); got != "gpt-5.2-pro" {
		t.Errorf("ModelFor(openai, pyramidize) = %q, want the saved value", got)
	}
	// Only one feature was set for openai; the other falls back.
	if got := reloaded.ModelFor("openai", "fix"); got != "gpt-6-luna" {
		t.Errorf("ModelFor(openai, fix) = %q, want the built-in default", got)
	}
}

// TestSettingsWithoutModelsNeedNoMigration: an older file simply has no key,
// and every lookup falls through to the built-in default.
func TestSettingsWithoutModelsNeedNoMigration(t *testing.T) {
	dir := t.TempDir()
	newServiceAt(t, dir) // creates the directory the settings file lives in
	path := filepath.Join(dir, "KeyLint", "settings.json")
	if err := os.WriteFile(path, []byte(`{"active_provider":"claude"}`), 0600); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	reloaded := newServiceAt(t, dir).Get()
	if reloaded.Models != nil {
		t.Errorf("Models = %v, want nil for a file that has no such key", reloaded.Models)
	}
	if got := reloaded.ModelFor("claude", "fix"); got != "haiku" {
		t.Errorf("ModelFor = %q, want the built-in default", got)
	}
	// No effort either: an older file sends none, which is what it did before.
	if got := reloaded.EffortFor("claude", "fix"); got != "" {
		t.Errorf("EffortFor = %q, want none for a file that has no such key", got)
	}
}

// TestEffortSurvivesARoundTripPerProvider: effort is kept per provider and
// feature, so switching providers and back restores each one's choice.
func TestEffortSurvivesARoundTripPerProvider(t *testing.T) {
	dir := t.TempDir()
	svc := newServiceAt(t, dir)

	updated := settings.Default()
	updated.Models = map[string]settings.FeatureModels{
		"claude":      {Fix: "haiku", FixEffort: "low", PyramidizeEffort: "high"},
		"claude-code": {PyramidizeEffort: "xhigh"},
	}
	if err := svc.Save(updated); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reloaded := newServiceAt(t, dir).Get()
	for _, c := range []struct{ provider, feature, want string }{
		{"claude", "fix", "low"},
		{"claude", "pyramidize", "high"},
		{"claude-code", "pyramidize", "xhigh"},
		{"claude-code", "fix", ""},
		{"openai", "fix", ""},
	} {
		if got := reloaded.EffortFor(c.provider, c.feature); got != c.want {
			t.Errorf("EffortFor(%s, %s) = %q, want %q", c.provider, c.feature, got, c.want)
		}
	}
}

// TestUnknownEffortReadsAsUnset: a hand-edited level that no provider knows
// must not reach one as a guaranteed 400.
func TestUnknownEffortReadsAsUnset(t *testing.T) {
	cfg := settings.Default()
	cfg.Models = map[string]settings.FeatureModels{"claude": {FixEffort: "turbo"}}
	if got := cfg.EffortFor("claude", "fix"); got != "" {
		t.Errorf("EffortFor = %q, want an unknown level read as unset", got)
	}
}

func TestSetDeveloperOptions_ChangesOnlyThatFieldAndPersists(t *testing.T) {
	tmp := t.TempDir()
	svc := newServiceAt(t, tmp)
	saved := settings.Default()
	saved.UpdateChannel = "stable"
	saved.ActiveProvider = "claude"
	if err := svc.Save(saved); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if err := svc.SetDeveloperOptions(true); err != nil {
		t.Fatalf("SetDeveloperOptions: %v", err)
	}
	got := svc.Get()
	if !got.DeveloperOptions {
		t.Errorf("developer_options = false after turning it on")
	}
	if got.UpdateChannel != "stable" || got.ActiveProvider != "claude" {
		t.Errorf("other fields changed: update_channel=%q active_provider=%q", got.UpdateChannel, got.ActiveProvider)
	}

	data, err := os.ReadFile(filepath.Join(tmp, "KeyLint", "settings.json"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var onDisk settings.Settings
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !onDisk.DeveloperOptions {
		t.Errorf("developer_options not written to disk")
	}

	if err := svc.SetDeveloperOptions(false); err != nil {
		t.Fatalf("SetDeveloperOptions(false): %v", err)
	}
	if svc.Get().DeveloperOptions {
		t.Errorf("developer_options still on after turning it off")
	}
}

// The channel takes effect when it is picked (Michael, 2026-12-19): picking
// Stable and pressing "Check for updates" must ask about Stable, not about
// whatever was saved before, so the pick is saved at once like the developer
// options switch.
func TestSetUpdateChannel_ChangesOnlyThatFieldAndPersists(t *testing.T) {
	tmp := t.TempDir()
	svc := newServiceAt(t, tmp)
	saved := settings.Default()
	saved.UpdateChannel = "pre-release"
	saved.ActiveProvider = "claude"
	saved.DeveloperOptions = true
	if err := svc.Save(saved); err != nil {
		t.Fatalf("Save: %v", err)
	}

	for _, ch := range []string{"stable", "", "pre-release"} {
		if err := svc.SetUpdateChannel(ch); err != nil {
			t.Fatalf("SetUpdateChannel(%q): %v", ch, err)
		}
		got := svc.Get()
		if got.UpdateChannel != ch {
			t.Errorf("update_channel = %q, want %q", got.UpdateChannel, ch)
		}
		if got.ActiveProvider != "claude" || !got.DeveloperOptions {
			t.Errorf("other fields changed: active_provider=%q developer_options=%v", got.ActiveProvider, got.DeveloperOptions)
		}
		data, err := os.ReadFile(filepath.Join(tmp, "KeyLint", "settings.json"))
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		var onDisk settings.Settings
		if err := json.Unmarshal(data, &onDisk); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if onDisk.UpdateChannel != ch {
			t.Errorf("on disk update_channel = %q, want %q", onDisk.UpdateChannel, ch)
		}
	}
}

func TestSetUpdateChannel_RefusesAnUnknownChannel(t *testing.T) {
	svc := newServiceAt(t, t.TempDir())
	if err := svc.SetUpdateChannel("stable"); err != nil {
		t.Fatalf("SetUpdateChannel: %v", err)
	}
	if err := svc.SetUpdateChannel("nightly"); err == nil {
		t.Error("SetUpdateChannel(\"nightly\") succeeded")
	}
	if got := svc.Get().UpdateChannel; got != "stable" {
		t.Errorf("update_channel = %q after a refused change, want stable", got)
	}
}

func TestDefault_DeveloperOptionsOff(t *testing.T) {
	if settings.Default().DeveloperOptions {
		t.Error("developer options must be off by default")
	}
}

// A settings.json written by v4.5.0-beta and earlier has shortcut_key and none
// of the shortcut_* fields. That key was free text nothing read — the hotkey
// was Ctrl+G whatever it said — so the user keeps Ctrl+G, and a value the hook
// cannot use does not get to switch every shortcut off.
func TestLegacyShortcutKey_IsNotApplied(t *testing.T) {
	for _, legacy := range []string{"ctrl+g", "strg+g", "g", "ctrl+shift+f"} {
		tmp := t.TempDir()
		writeLegacySettings(t, tmp, `{"active_provider": "claude", "shortcut_key": "`+legacy+`", "log_level": "off"}`)

		got := newServiceAt(t, tmp).Get()

		if got.ShortcutFix != "ctrl+g" || got.ShortcutMode != "double_tap" ||
			got.ShortcutPyramidize != "ctrl+shift+g" || got.ShortcutDoubleTapDelay != 200 {
			t.Errorf("shortcut_key %q: got fix=%q mode=%q pyr=%q delay=%d, want the defaults",
				legacy, got.ShortcutFix, got.ShortcutMode, got.ShortcutPyramidize, got.ShortcutDoubleTapDelay)
		}
	}
}

// Once shortcut_fix is in the file, it is the user's choice and shortcut_key —
// still written alongside it — is ignored.
func TestMigration_ShortcutFixPresent_LegacyKeyIgnored(t *testing.T) {
	tmp := t.TempDir()
	writeLegacySettings(t, tmp, `{"shortcut_key": "ctrl+g", "shortcut_mode": "independent", "shortcut_fix": "ctrl+alt+k", "shortcut_pyramidize": "ctrl+alt+p", "shortcut_double_tap_delay": 300}`)

	got := newServiceAt(t, tmp).Get()

	if got.ShortcutFix != "ctrl+alt+k" || got.ShortcutMode != "independent" ||
		got.ShortcutPyramidize != "ctrl+alt+p" || got.ShortcutDoubleTapDelay != 300 {
		t.Errorf("saved shortcut settings changed on load: %+v", got)
	}
}
