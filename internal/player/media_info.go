package player

// MediaInfo returns the track-playback sub_state fields of the audio that is
// loaded: numeric format ID (e.g. 10), bitrate in bits per second and audio
// quality label, zero values when nothing is resolved yet.
func (p *Player) MediaInfo() (format, bitrate int, quality string) {
	if p.media == nil {
		return 0, 0, ""
	}
	return p.media.Format, p.media.Bitrate, p.media.AudioQuality
}
