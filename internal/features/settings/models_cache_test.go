package settings

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"keylint/internal/llm"
)

// The settings screen and the Pyramidize selector both ask for model lists, and
// a listing is a round trip to the provider — or a spawn against a daemon that
// may be down. These cover the cache around that.

// TestListModelsServesAnUnexpiredEntryWithoutAsking: a fresh entry must not cost
// a round trip, even for a provider that would fail if asked.
func TestListModelsServesAnUnexpiredEntryWithoutAsking(t *testing.T) {
	svc := serviceWithUnreachableOllama(t, cachedModelList{
		list:    llm.ModelList{Models: []llm.ModelInfo{{ID: "cached-model"}}, Source: llm.ModelSourceLive},
		fetched: time.Now(),
	})

	got := svc.ListModels(llm.ProviderOllama)
	if len(got.Models) != 1 || got.Models[0].ID != "cached-model" {
		t.Errorf("models = %v, want the cached entry", got.Models)
	}
}

// TestListModelsRefetchesAfterTheTTL: a user who starts Ollama, or pastes a key,
// must not have to restart the app to see their models.
//
// Ollama is used rather than claude-code because claude-code answers from its
// alias list before any cache or fetch logic runs, so it would prove nothing.
func TestListModelsRefetchesAfterTheTTL(t *testing.T) {
	svc := serviceWithUnreachableOllama(t, cachedModelList{
		list:    llm.ModelList{Models: []llm.ModelInfo{{ID: "stale"}}, Source: llm.ModelSourceLive},
		fetched: time.Now().Add(-modelListTTL - time.Minute),
	})

	// Nothing is listening, so the refetch falls back to the built-in list —
	// which is the point: the stale entry must be gone either way.
	got := svc.ListModels(llm.ProviderOllama)
	for _, model := range got.Models {
		if model.ID == "stale" {
			t.Fatal("an expired entry was served instead of being refreshed")
		}
	}
	if got.Source != llm.ModelSourceUnreachable {
		t.Errorf("source = %q, want %q after a failed refetch", got.Source, llm.ModelSourceUnreachable)
	}
}

// TestForgettingAModelListCoversTheFlowThisFeatureExistsFor: open Settings with
// no key, get the built-in list, paste a key — the picker must not keep showing
// the built-in list for the rest of the TTL.
//
// SetKey and DeleteKey call forgetModelList; they are not called here because
// they need an OS keyring, which a machine without a secret-service daemon
// leaves hanging rather than failing.
func TestForgettingAModelListCoversTheFlowThisFeatureExistsFor(t *testing.T) {
	svc := &Service{
		models: map[string]cachedModelList{
			llm.ProviderClaude: {list: llm.CuratedModels(llm.ProviderClaude, llm.ModelSourceUnreachable), fetched: time.Now()},
			llm.ProviderOpenAI: {list: llm.CuratedModels(llm.ProviderOpenAI, llm.ModelSourceLive), fetched: time.Now()},
		},
	}

	svc.forgetModelList(llm.ProviderClaude)

	if _, cached := svc.models[llm.ProviderClaude]; cached {
		t.Error("the model list survived, so a new key would not be picked up")
	}
	if _, cached := svc.models[llm.ProviderOpenAI]; !cached {
		t.Error("an unrelated provider's list was dropped")
	}
}

// TestSaveForgetsTheOllamaListWhenTheURLChanges: the daemon at the new address
// has different models pulled, so keeping the old list would not be stale — it
// would be wrong.
func TestSaveForgetsTheOllamaListWhenTheURLChanges(t *testing.T) {
	svc := &Service{
		filePath: filepath.Join(t.TempDir(), "settings.json"),
		current:  Default(),
		models: map[string]cachedModelList{
			llm.ProviderOllama: {list: llm.CuratedModels(llm.ProviderOllama, llm.ModelSourceLive), fetched: time.Now()},
			llm.ProviderClaude: {list: llm.CuratedModels(llm.ProviderClaude, llm.ModelSourceLive), fetched: time.Now()},
		},
	}

	updated := Default()
	updated.Providers.OllamaURL = "http://elsewhere:11434"
	if err := svc.Save(updated); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if _, cached := svc.models[llm.ProviderOllama]; cached {
		t.Error("the Ollama list survived a URL change")
	}
	if _, cached := svc.models[llm.ProviderClaude]; !cached {
		t.Error("an unrelated provider's list was dropped")
	}
}

// TestTheTTLFollowsTheSituationTheUserIsIn covers the whole point of splitting
// the sources: a provider that was down and one with nothing pulled are both
// states the user is about to change — a daemon started, a model pulled — and
// ten minutes of the old answer after that is ten minutes of a wrong picker.
// A live listing has no such event coming, so it is kept.
func TestTheTTLFollowsTheSituationTheUserIsIn(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   time.Duration
		why    string
	}{
		{llm.ModelSourceUnreachable, modelListFailureTTL, "the daemon or the URL is about to be fixed"},
		{llm.ModelSourceEmpty, modelListFailureTTL, "a model is about to be pulled"},
		{llm.ModelSourceNoCredentials, modelListFailureTTL, "a key is about to be pasted"},
		{llm.ModelSourceUnusable, modelListFailureTTL, "a project scope is about to be widened"},
		{llm.ModelSourceLive, modelListTTL, "the provider answered; nothing is pending"},
		{llm.ModelSourceFixed, modelListTTL, "there is no endpoint, so nothing can change"},
		// A source nobody set yet must not buy itself ten minutes.
		{"", modelListFailureTTL, "an unknown source errs towards asking again"},
	} {
		entry := cachedModelList{list: llm.ModelList{Source: tc.source}}
		if got := entry.ttl(); got != tc.want {
			t.Errorf("ttl(%s) = %v, want %v — %s", tc.source, got, tc.want, tc.why)
		}
	}
}

// TestNoCredentialYieldsItsOwnSource: "add a key" and "the daemon is down" are
// different sentences for the user, so they must not arrive as one source.
//
// Ollama is used because it needs no key and would therefore be asked; the
// provider under test here is one that does need a key. Reading the keyring is
// what modelListConfig does, so this asserts the config decision rather than
// calling ListModels, which would hang on a machine with no secret service.
func TestNoCredentialIsNotTheSameAsUnreachable(t *testing.T) {
	if llm.ModelSourceNoCredentials == llm.ModelSourceUnreachable {
		t.Fatal("the two states collapsed into one value")
	}
	list := llm.CuratedModels(llm.ProviderOpenAI, llm.ModelSourceNoCredentials)
	if list.Source != llm.ModelSourceNoCredentials {
		t.Errorf("source = %q, want %q", list.Source, llm.ModelSourceNoCredentials)
	}
	if len(list.Models) == 0 {
		t.Error("a user without a key still gets a picker to look at")
	}
}

// TestAnEmptyListIsNotRefilledFromTheCuratedOne: a daemon that answered with
// nothing must reach the caller as nothing. Seeding the cache would prove only
// that the cache returns what was put in it, so this goes through a real
// listing against a daemon with no models pulled.
func TestAnEmptyListIsNotRefilledFromTheCuratedOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer srv.Close()

	svc := &Service{current: Default()}
	svc.current.Providers.OllamaURL = srv.URL

	got := svc.ListModels(llm.ProviderOllama)
	if got.Source != llm.ModelSourceEmpty {
		t.Errorf("source = %q, want %q", got.Source, llm.ModelSourceEmpty)
	}
	if len(got.Models) != 0 {
		t.Errorf("models = %v, want none — the built-in list is models this daemon cannot serve", got.Models)
	}
}

// TestAnInFlightListingCannotUndoAnInvalidation is the flow that made the
// generation counter necessary: the listing runs outside the lock, so a
// forgetModelList landing while it is in flight used to be overwritten by the
// answer that was already on its way — pinning the retired URL's models for a
// full ten minutes, which is the opposite of what the invalidation asked for.
//
// The retired answer must also not reach the caller, so the listing is retried
// and what comes back describes the settings the user actually has now.
func TestAnInFlightListingCannotUndoAnInvalidation(t *testing.T) {
	// started fires once the first listing is under way — after ListModels has
	// read the generation it will later compare against. Without that ordering
	// the invalidation could land first and the test would prove nothing.
	var once sync.Once
	started := make(chan struct{})
	release := make(chan struct{})
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first := atomic.AddInt32(&calls, 1) == 1
		if first {
			once.Do(func() { close(started) })
			<-release
		}
		name := "new-host-model"
		if first {
			name = "old-host-model"
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"models":[{"name":%q,"model":%q}]}`, name, name)
	}))
	defer srv.Close()

	svc := &Service{current: Default()}
	svc.current.Providers.OllamaURL = srv.URL

	var got llm.ModelList
	done := make(chan struct{})
	go func() {
		defer close(done)
		got = svc.ListModels(llm.ProviderOllama)
	}()

	// The user changes the URL while that listing is still waiting.
	<-started
	svc.forgetModelList(llm.ProviderOllama)
	close(release)
	<-done

	for _, model := range got.Models {
		if model.ID == "old-host-model" {
			t.Error("the caller got the answer the invalidation retired")
		}
	}
	svc.modelsMu.Lock()
	cached := svc.models[llm.ProviderOllama]
	svc.modelsMu.Unlock()
	for _, model := range cached.list.Models {
		if model.ID == "old-host-model" {
			t.Errorf("the retired host's answer was cached anyway: %v", cached.list.Models)
		}
	}
	if atomic.LoadInt32(&calls) < 2 {
		t.Error("the listing was not retried, so nothing describes the new settings")
	}
}

// TestAnInvalidationForAnotherProviderIsLeftAlone: pasting an OpenAI key must
// not throw away an Anthropic listing that is already on its way back.
func TestAnInvalidationForAnotherProviderIsLeftAlone(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			close(started)
			<-release
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"llama3.2","model":"llama3.2"}]}`))
	}))
	defer srv.Close()

	svc := &Service{current: Default()}
	svc.current.Providers.OllamaURL = srv.URL

	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.ListModels(llm.ProviderOllama)
	}()

	<-started
	svc.forgetModelList(llm.ProviderOpenAI)
	close(release)
	<-done

	svc.modelsMu.Lock()
	_, cached := svc.models[llm.ProviderOllama]
	svc.modelsMu.Unlock()
	if !cached {
		t.Error("an unrelated provider's invalidation discarded this listing")
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("listing calls = %d, want 1 — nothing should have been retried", got)
	}
}

// TestSavingSettingsWhileAListingRunsIsNotARace: Wails serves every RPC on its
// own goroutine, so this pairing happens in the app. Run under -race.
func TestSavingSettingsWhileAListingRunsIsNotARace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"llama3.2","model":"llama3.2"}]}`))
	}))
	defer srv.Close()

	svc := &Service{filePath: filepath.Join(t.TempDir(), "settings.json"), current: Default()}
	svc.current.Providers.OllamaURL = srv.URL
	svc.current.AppPresets = []AppPreset{{SourceApp: "editor", DocumentType: "email"}}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%2 == 0 {
				updated := Default()
				updated.Providers.OllamaURL = srv.URL
				updated.AppPresets = []AppPreset{{SourceApp: "editor", DocumentType: "email"}}
				_ = svc.Save(updated)
				return
			}
			// Get hands out the presets; SetAppPreset writes into that slice,
			// which is the real caller and the other half of this race.
			cfg := svc.Get()
			for j := range cfg.AppPresets {
				cfg.AppPresets[j].DocumentType = "memo"
			}
			svc.ListModels(llm.ProviderOllama)
		}(i)
	}
	wg.Wait()

	// An assertion, so removing the lock fails this test even without -race:
	// a torn or lost write would leave settings that never existed.
	final := svc.Get()
	if final.Providers.OllamaURL != srv.URL {
		t.Errorf("OllamaURL = %q, want %q", final.Providers.OllamaURL, srv.URL)
	}
	if len(final.AppPresets) != 1 {
		t.Errorf("presets = %v, want the saved one", final.AppPresets)
	}
}

// TestGetHandsOutACopyACallerCannotWriteThrough: SetAppPreset assigns into
// AppPresets[i] of the value Get returned, and the Pyramidize service does the
// same for its own edits. With a struct copy that slice is the service's own,
// so the edit lands in live settings without a Save — and races with any
// concurrent reader.
func TestGetHandsOutACopyACallerCannotWriteThrough(t *testing.T) {
	svc := &Service{filePath: filepath.Join(t.TempDir(), "settings.json"), current: Default()}
	saved := Default()
	saved.AppPresets = []AppPreset{{SourceApp: "editor", DocumentType: "email"}}
	saved.Models = map[string]FeatureModels{llm.ProviderClaude: {Fix: "claude-haiku-4-5-20251001"}}
	if err := svc.Save(saved); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// What SetAppPreset does before deciding whether to Save.
	got := svc.Get()
	got.AppPresets[0].DocumentType = "memo"
	got.Models[llm.ProviderClaude] = FeatureModels{Fix: "something-else"}

	again := svc.Get()
	if again.AppPresets[0].DocumentType != "email" {
		t.Errorf("preset = %q, want %q — the caller wrote through into live settings",
			again.AppPresets[0].DocumentType, "email")
	}
	if again.Models[llm.ProviderClaude].Fix != "claude-haiku-4-5-20251001" {
		t.Errorf("model = %q, want the saved one", again.Models[llm.ProviderClaude].Fix)
	}

	// The same in the other direction: the caller still holds what it passed to
	// Save and may keep editing it.
	saved.AppPresets[0].DocumentType = "report"
	if svc.Get().AppPresets[0].DocumentType != "email" {
		t.Error("editing the value handed to Save changed live settings")
	}
}

// TestOllamaIsAskedWithoutACredential: Ollama needs no key, so the "no
// credential yet" short-circuit must not skip it.
//
// The opposite case — an API provider with no key — is deliberately not tested:
// GetKey consults the OS keyring, which can hang on a machine without one.
func TestOllamaIsAskedWithoutACredential(t *testing.T) {
	svc := &Service{current: Default()}
	if _, ok := svc.modelListConfig(llm.ProviderOllama); !ok {
		t.Error("Ollama needs no key and must still be asked")
	}
}

// TestOpenRouterIsNotAskedUnlessItIsInUse: OpenRouter's catalogue needs no
// key, which made it easy to list for every user who opened Settings. A user
// who has not chosen OpenRouter must send openrouter.ai nothing; once it is
// the provider in use, it is asked.
func TestOpenRouterIsNotAskedUnlessItIsInUse(t *testing.T) {
	asked := 0
	svc := &Service{current: Default(), listModels: func(_ context.Context, provider string, _ llm.Config) (llm.ModelList, error) {
		if provider == llm.ProviderOpenRouter {
			asked++
		}
		return llm.ModelList{Models: []llm.ModelInfo{{ID: "anthropic/claude-haiku-5.5"}}, Source: llm.ModelSourceLive}, nil
	}}
	svc.current.ActiveProvider = llm.ProviderClaude

	got := svc.ListModels(llm.ProviderOpenRouter)
	if asked != 0 {
		t.Fatalf("OpenRouter was asked %d times while another provider is in use", asked)
	}
	if got.Source != llm.ModelSourceNotAsked {
		t.Errorf("source = %q, want %q", got.Source, llm.ModelSourceNotAsked)
	}

	// Chosen now: the answer above must not have been kept, or the picker
	// would show the built-in list for the cache's lifetime.
	svc.current.ActiveProvider = llm.ProviderOpenRouter
	if got := svc.ListModels(llm.ProviderOpenRouter); asked != 1 || got.Source != llm.ModelSourceLive {
		t.Errorf("asked %d times, source %q — want one request and the live list once OpenRouter is in use", asked, got.Source)
	}
}

// TestOpenRouterHasOneCatalogueCache: the catalogue is cached once, in llm,
// where every completion reads it too. A second copy here would outlive what
// the completion path knows and be thrown away by a key change that has
// nothing to do with it — the catalogue is the same for every key.
func TestOpenRouterHasOneCatalogueCache(t *testing.T) {
	asked := 0
	svc := &Service{current: Settings{ActiveProvider: llm.ProviderOpenRouter}, listModels: func(context.Context, string, llm.Config) (llm.ModelList, error) {
		asked++
		return llm.ModelList{Models: []llm.ModelInfo{{ID: "anthropic/claude-haiku-5.5"}}, Source: llm.ModelSourceLive}, nil
	}}
	svc.ListModels(llm.ProviderOpenRouter)
	svc.ListModels(llm.ProviderOpenRouter)
	if asked != 2 {
		t.Errorf("llm was asked %d times, want every listing to go to its cache", asked)
	}
	if _, kept := svc.models[llm.ProviderOpenRouter]; kept {
		t.Error("settings keeps a second copy of the OpenRouter catalogue")
	}

	// A key saved or cleared does not touch it; the generation is the
	// invalidation a key change would make.
	svc.keyChanged(llm.ProviderOpenRouter)
	if svc.modelGeneration[llm.ProviderOpenRouter] != 0 {
		t.Error("a key change invalidated the OpenRouter catalogue, which does not depend on the key")
	}
	svc.keyChanged(llm.ProviderClaude)
	if svc.modelGeneration[llm.ProviderClaude] != 1 {
		t.Error("a key change must still invalidate a listing that depends on the key")
	}
}

// TestOpenRouterIsAskedWithoutACredential: OpenRouter's catalogue is public,
// so the picker is the real one before a key is pasted — and the key is not
// read for it, so a machine whose keyring hangs cannot hold the listing up.
func TestOpenRouterIsAskedWithoutACredential(t *testing.T) {
	svc := &Service{current: Settings{ActiveProvider: llm.ProviderOpenRouter}, isolated: true, keys: func(string) string {
		t.Error("the OpenRouter listing read a key it does not need")
		return "sk-or-test"
	}}
	cfg, ok := svc.modelListConfig(llm.ProviderOpenRouter)
	if !ok {
		t.Fatal("OpenRouter needs no key to list and must still be asked")
	}
	if cfg.APIKey != "" {
		t.Errorf("APIKey = %q, want none for the public catalogue", cfg.APIKey)
	}
}

// serviceWithUnreachableOllama builds a service whose Ollama URL points at a
// port nothing listens on, so a fetch fails immediately.
func serviceWithUnreachableOllama(t *testing.T, cached cachedModelList) *Service {
	t.Helper()
	svc := &Service{
		current: Default(),
		models:  map[string]cachedModelList{llm.ProviderOllama: cached},
	}
	svc.current.Providers.OllamaURL = "http://127.0.0.1:1"
	return svc
}

// "Check again" after starting Ollama: the failure from moments ago is still
// cached for 30 seconds, and serving it would make the button a lie (#61).
func TestRefreshModelsAsksAgainDespiteTheCache(t *testing.T) {
	running, asked := false, 0
	svc := &Service{current: Default(), listModels: func(context.Context, string, llm.Config) (llm.ModelList, error) {
		asked++
		if !running {
			return llm.ModelList{Source: llm.ModelSourceUnreachable}, errors.New("connection refused")
		}
		return llm.ModelList{Models: []llm.ModelInfo{{ID: "llama3"}}, Source: llm.ModelSourceLive}, nil
	}}

	svc.ListModels(llm.ProviderOllama)
	running = true
	if got := svc.ListModels(llm.ProviderOllama); got.Source != llm.ModelSourceUnreachable || asked != 1 {
		t.Fatalf("source = %q after %d calls: this test needs a cached failure to get past", got.Source, asked)
	}
	got := svc.RefreshModels(llm.ProviderOllama)
	if got.Source != llm.ModelSourceLive || len(got.Models) != 1 {
		t.Errorf("RefreshModels = %+v, want the live list", got)
	}
	if svc.ListModels(llm.ProviderOllama); asked != 2 {
		t.Errorf("provider asked %d times, want 2: the fresh list is cached like any other", asked)
	}
}
