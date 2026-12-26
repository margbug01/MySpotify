//go:build !windows

package shazam

import (
	"context"
	"time"
)

// CanRecord is whether Record records on this system: only on Windows,
// for now. A Mac would record through ScreenCaptureKit and AVAudioEngine.
const CanRecord = false

// Record records nothing here.
func Record(ctx context.Context, src Source, d time.Duration, level func(float32)) ([]float32, int, int, error) {
	return nil, 0, 0, ErrNoRecording
}
