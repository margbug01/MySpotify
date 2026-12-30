package player

import (
	"testing"

	"vinyl/internal/spotify"
)

type fxFakeBackend struct {
	closed   bool
	crossSec float64
	lead     float64
}

func (*fxFakeBackend) Open(*spotify.Media) Output { return nil }
func (f *fxFakeBackend) SetCrossfade(s float64)   { f.crossSec = s }
func (f *fxFakeBackend) SetLead(l float64)        { f.lead = l }
func (f *fxFakeBackend) Close()                   { f.closed = true }

// Equalizer or loudness normalizing that only the page serves must pick the
// Web backend over the native one, and turning both off must hand playback
// back to native and close the page.
func TestNativeAudioYieldsToEffectsAndBack(t *testing.T) {
	p := &Player{}
	var natives []*fxFakeBackend
	p.NewBackend = func() (AudioBackend, error) {
		b := &fxFakeBackend{}
		natives = append(natives, b)
		return b, nil
	}
	var pages []*Web
	p.NewWeb = func() (*Web, error) {
		w := &Web{}
		pages = append(pages, w)
		return w, nil
	}

	if err := p.ensureAudioBackend(); err != nil || !p.isNativeAudio() || len(natives) != 1 {
		t.Fatalf("initial native backend: err=%v native=%v made=%d", err, p.isNativeAudio(), len(natives))
	}

	p.SetEqualizer(true, [6]float64{1, 2, 3, 4, 5, 6})
	if p.isNativeAudio() {
		t.Fatal("EQ on still claims native audio backend")
	}
	if err := p.ensureAudioBackend(); err != nil || p.Web == nil || p.audioBackend() != p.Web {
		t.Fatalf("EQ on did not pick Web backend: err=%v web=%v", err, p.Web != nil)
	}
	if !natives[0].closed {
		t.Fatal("native backend not closed when Web took over for EQ")
	}

	p.SetEqualizer(false, [6]float64{})
	if err := p.ensureAudioBackend(); err != nil || !p.isNativeAudio() || len(natives) != 2 || p.Web != nil {
		t.Fatalf("EQ off did not return to native: err=%v native=%v made=%d web=%v", err, p.isNativeAudio(), len(natives), p.Web != nil)
	}

	p.SetNormalize(-14)
	if p.audioEffectsWantWeb() != true {
		t.Fatal("loudness normalizing on did not request Web backend")
	}
	p.SetNormalize(0)
	if p.audioEffectsWantWeb() {
		t.Fatal("loudness normalizing off still requests Web backend")
	}
}

// Setting the crossfade with an effect on and no page yet, as a start does
// from the settings, sets it for the page to come: it crashed on the page
// that wasn't there.
func TestCrossfadeSetBeforeTheEffectsPage(t *testing.T) {
	p := New(func(func()) {})
	p.NewBackend = func() (AudioBackend, error) { return &fxFakeBackend{}, nil }
	p.NewWeb = func() (*Web, error) { return nil, errNoWeb }
	p.SetNormalize(-14)
	p.SetCrossfade(5)
	p.Cue([]spotify.Track{{ID: "1"}})
	p.open(p.gen, &spotify.Media{}, nil)
	if p.crossfade != 5 || p.out != nil || p.Err() == "" {
		t.Fatalf("crossfade %v; with no page to be had: out %v, err %q", p.crossfade, p.out, p.Err())
	}
}
