package player

import "vinyl/internal/spotify"

// AudioBackend plays audio tracks and applies shared audio settings.
// *Web implements it for the WebView player; on macOS a native AVPlayer
// backend can also implement it, playing without any WebView.
type AudioBackend interface {
	Open(m *spotify.Media) Output
	SetCrossfade(secs float64)
	SetLead(lead float64)
	Close()
}

func isWebBackend(b AudioBackend) bool {
	_, ok := b.(*Web)
	return ok
}

// audioBackend is the backend playing audio now: Web when it is borrowed
// for effects, else Backend when set, else Web.
func (p *Player) audioBackend() AudioBackend {
	if p.Backend != nil && !p.audioEffectsWantWeb() {
		return p.Backend
	}
	// Not a nil *Web in the interface, which is not nil: with an effect on
	// and no page yet, setting the crossfade crashed.
	if p.Web != nil {
		return p.Web
	}
	return nil
}

// isNativeAudio reports whether a non-Web audio backend is (or is to be)
// used, rather than the page's player.
func (p *Player) isNativeAudio() bool {
	if p.audioEffectsWantWeb() {
		return false
	}
	return (p.Backend != nil && !isWebBackend(p.Backend)) || (p.Backend == nil && p.NewBackend != nil)
}

// audioEffectsWantWeb reports that the native backend cannot serve a
// listener setting the Web player implements (equalizer or loudness
// normalizing) and a Web backend is available to take over cleanly instead
// of leaving the setting silently unheard.
func (p *Player) audioEffectsWantWeb() bool {
	if p.NewBackend == nil || (p.eq == nil && p.norm == 0) {
		return false
	}
	return p.NewWeb != nil || p.Web != nil
}

// ensureAudioBackend makes sure an audio backend of the preferred kind is
// open, closing the other kind when switching between native and Web for
// effects.
func (p *Player) ensureAudioBackend() error {
	if p.audioEffectsWantWeb() {
		if p.Web != nil {
			if p.Backend != nil && !isWebBackend(p.Backend) {
				p.Backend.Close()
				p.Backend = nil
			}
			return nil
		}
		if p.NewWeb != nil {
			w, err := p.NewWeb()
			if err != nil {
				return err
			}
			if p.Backend != nil && !isWebBackend(p.Backend) {
				p.Backend.Close()
				p.Backend = nil
			}
			p.Web = w
			return nil
		}
		if p.Backend != nil {
			return nil
		}
		return errNoWeb
	}
	if p.Backend != nil {
		return nil
	}
	if p.NewBackend != nil {
		b, err := p.NewBackend()
		if err != nil {
			return err
		}
		if b == nil {
			return errNoWeb
		}
		p.Backend = b
		if w, ok := b.(*Web); ok {
			p.Web = w
		} else if p.Web != nil {
			p.Web.Close()
			p.Web = nil
		}
		return nil
	}
	if p.Web != nil {
		return nil
	}
	if p.NewWeb != nil {
		w, err := p.NewWeb()
		if err != nil {
			return err
		}
		p.Web = w
		return nil
	}
	return errNoWeb
}

// closeAudioBackend closes and forgets both the native and Web audio
// backends, whichever of them is open.
func (p *Player) closeAudioBackend() {
	// Both Close methods are idempotent, so closing both never double-closes.
	if p.Backend != nil {
		p.Backend.Close()
	}
	if p.Web != nil {
		p.Web.Close()
	}
	p.Backend = nil
	p.Web = nil
}

// switchAudioBackendIfNeeded moves an open song between native and Web audio
// when EQ/normalizing changed which backend can honour the settings.
func (p *Player) switchAudioBackendIfNeeded() {
	if p.NewBackend == nil || p.showsVideo || p.out == nil || p.media == nil || p.Backend != nil && isWebBackend(p.Backend) {
		return // or the page already stands in for a native one that would not start
	}
	_, onWebNow := p.out.(*webOut)
	if p.audioEffectsWantWeb() == onWebNow {
		return
	}
	m, gen, from := p.media, p.gen, p.SongPosition()
	p.stop()
	p.closeAudioBackend()
	p.pending = from
	p.open(gen, m, nil)
}
