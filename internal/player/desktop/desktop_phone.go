//go:build android || ios

// On a phone none of this runs: on Android the page plays in the playback
// service's web view (player.NewPageWeb), on iOS AVPlayer does
// (player.NewAVPlayerBackend), and the app shows the system what plays itself.
// These stand in so that the player compiles without MyGo.
package desktop

import (
	"context"
	"errors"
	"time"
)

type Window struct{}

type WindowOptions struct {
	Title               string
	Width, Height       int
	Hidden, SkipTaskbar bool
	URL                 string
}

func NewWindow(WindowOptions) *Window { return &Window{} }

func (*Window) Close()      {}
func (*Window) Page() *Page { return &Page{} }

func (*Window) NewWebView(WebViewOptions) (*WebView, error) { return nil, errNoView }

type WebView struct{}

type WebViewOptions struct{ URL, BackgroundColor string }

func (*WebView) Destroy()    {}
func (*WebView) Page() *Page { return &Page{} }

type Page struct{}

func (*Page) EvalContext(context.Context, string) (any, error) { return nil, errNoView }

var errNoView = errors.New("no MyGo web view on a phone")

type MediaCommand uint32

const (
	MediaPlay MediaCommand = 1 << iota
	MediaPause
	MediaNext
	MediaPrevious
	MediaSeek
)

type PlaybackState int

const (
	PlaybackPlaying PlaybackState = iota
	PlaybackPaused
)

type NowPlayingInfo struct {
	Title, Artist, Album string
	Artwork              []byte
	Duration, Position   time.Duration
	Rate                 float64
	State                PlaybackState
	Commands             MediaCommand
}

type nowPlaying struct{}

var NowPlaying nowPlaying

func (nowPlaying) OnCommand(func(MediaCommand, time.Duration)) {}
func (nowPlaying) Set(NowPlayingInfo)                          {}
func (nowPlaying) SetPlayback(PlaybackState, time.Duration)    {}
func (nowPlaying) Clear()                                      {}
