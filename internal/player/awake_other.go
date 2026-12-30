//go:build !darwin || ios

package player

import mygo "vinyl/internal/player/desktop"

// keepAwake does nothing: only WebKit, on macOS, suspends a hidden page
// that pauses.
func keepAwake(*mygo.Window) {}
