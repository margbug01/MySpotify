package shazam

import (
	"errors"
	"math"
)

// Source is what a recording hears.
type Source int

const (
	// System is what the computer plays, every app's sound together.
	System Source = iota
	// Microphone is the default microphone.
	Microphone
)

// ErrNoRecording is recording being something this system doesn't do.
var ErrNoRecording = errors.New("shazam: no recording on this system")

// ErrNoDevice is there being no device to record from: no output to hear,
// or no microphone.
var ErrNoDevice = errors.New("shazam: no device to record from")

// loudness is the RMS of samples, from 0 to 1.
func loudness(samples []float32) float32 {
	if len(samples) == 0 {
		return 0
	}
	var sum float64
	for _, v := range samples {
		sum += float64(v) * float64(v)
	}
	return float32(math.Sqrt(sum / float64(len(samples))))
}

// Silent is whether a recording, mono at SampleRate, heard next to
// nothing: about -54 dBFS throughout, or nothing at all.
func Silent(pcm []int16) bool {
	var sum float64
	for _, v := range pcm {
		sum += float64(v) * float64(v)
	}
	return len(pcm) == 0 || math.Sqrt(sum/float64(len(pcm))) < 64
}
