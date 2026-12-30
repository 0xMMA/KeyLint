//go:build !windows

package instance

// YieldForeground is needed on Windows only.
func YieldForeground() {}
