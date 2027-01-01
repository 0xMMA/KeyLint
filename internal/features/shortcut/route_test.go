package shortcut

import (
	"slices"
	"testing"
)

func TestRoute(t *testing.T) {
	for _, tc := range []struct {
		name       string
		action     string
		fixRunning bool
		want       []string
	}{
		{"fix", "fix", false, []string{"fix"}},
		{"fix during a fix is the silent fix's own call", "fix", true, []string{"fix"}},
		{"pyramidize", "pyramidize", false, []string{"pyramidize:hotkey"}},
		{"pyramidize during a fix copies nothing and takes no focus", "pyramidize", true, nil},
		{"unknown", "other", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			Route(ShortcutEvent{Source: "hotkey", Action: tc.action}, Handlers{
				Fix:        func() { got = append(got, "fix") },
				Pyramidize: func(source string) { got = append(got, "pyramidize:"+source) },
				FixRunning: func() bool { return tc.fixRunning },
			})
			if !slices.Equal(got, tc.want) {
				t.Errorf("handlers called = %v, want %v", got, tc.want)
			}
		})
	}
}
