//go:build !android

// Package desktop is the part of MyGo the player drives: the window or web
// view its page plays in, and the system's media controls. An Android app has
// its own of each, in Kotlin, and must not link MyGo itself: MyGo's phone
// runtime brings a JNI_OnLoad that wants MyGo's own Java host, and the Go
// library then fails to load (2026-12-27).
package desktop

import "github.com/egoist/mygo"

type (
	Window         = mygo.Window
	WindowOptions  = mygo.WindowOptions
	WebView        = mygo.WebView
	WebViewOptions = mygo.WebViewOptions
	MediaCommand   = mygo.MediaCommand
	NowPlayingInfo = mygo.NowPlayingInfo
)

const (
	MediaPlay       = mygo.MediaPlay
	MediaPause      = mygo.MediaPause
	MediaNext       = mygo.MediaNext
	MediaPrevious   = mygo.MediaPrevious
	MediaSeek       = mygo.MediaSeek
	PlaybackPlaying = mygo.PlaybackPlaying
	PlaybackPaused  = mygo.PlaybackPaused
)

var (
	NewWindow  = mygo.NewWindow
	NowPlaying = mygo.NowPlaying
)
