package shazam

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// decode reads a signature as Encode writes it, for the tests.
func decode(t *testing.T, b []byte) *Signature {
	t.Helper()
	le := binary.LittleEndian
	s := &Signature{Samples: le.Uint32(b[40:]) - 3840}
	for i := 56; i < len(b); {
		band, size := le.Uint32(b[i:])-0x60030040, int(le.Uint32(b[i+4:]))
		p := b[i+8 : i+8+size]
		var pass uint32
		for j := 0; j < len(p); j += 5 {
			if p[j] == 0xff {
				pass = le.Uint32(p[j+1:])
				continue
			}
			pass += uint32(p[j])
			s.Bands[band] = append(s.Bands[band], Peak{pass, le.Uint16(p[j+1:]), le.Uint16(p[j+3:])})
		}
		i += 8 + size + (4-size%4)%4
	}
	return s
}

// tone is secs seconds of a note of hz at SampleRate struck twice a
// second, swelling and fading over 150 ms: a peak is louder than the
// moments around it as well as the frequencies, which a steady tone never
// is.
func tone(hz float64, secs float64) []int16 {
	pcm := make([]int16, int(secs*SampleRate))
	const note = 0.15 * SampleRate
	for i := range pcm {
		if at := i % (SampleRate / 2); at < note {
			env := math.Sin(math.Pi * float64(at) / note)
			pcm[i] = int16(16000 * env * math.Sin(2*math.Pi*hz*float64(i)/SampleRate))
		}
	}
	return pcm
}

// A signature encodes byte for byte as SongRec's does: testdata/tones.sig
// is shazamio-core's (SongRec's code) of 12 s of tones coming and going,
// and its peaks encode back to it, header, CRC, the long jumps between
// passes and all.
func TestEncodeIsSongRecs(t *testing.T) {
	raw, err := os.ReadFile("testdata/tones.sig")
	if err != nil {
		t.Fatal(err)
	}
	uri := strings.TrimSpace(string(raw))
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "data:audio/vnd.shazam.sig;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	s := decode(t, b)
	if s.Peaks() < 1000 {
		t.Fatalf("decoded %d peaks", s.Peaks())
	}
	if got := s.URI(); got != uri {
		t.Fatalf("encoded differently: %d bytes of URI, want %d", len(got), len(uri))
	}
}

// A note peaks at its frequency, in its band, once each time it is
// struck, louder than anything else the signature keeps (the faint
// harmonics of rounding to 16 bits); and silence has no peaks at all.
func TestToneIsItsPeaks(t *testing.T) {
	s := Generate(tone(1000, Seconds))
	near, quietest, loudestElse := 0, uint16(math.MaxUint16), uint16(0)
	for b, peaks := range s.Bands {
		for _, p := range peaks {
			if hz := float64(p.Bin) * 16000 / 2 / 1024 / 64; b == 1 && math.Abs(hz-1000) <= 8 {
				near++
				quietest = min(quietest, p.Magnitude)
			} else {
				loudestElse = max(loudestElse, p.Magnitude)
			}
		}
	}
	if near != 2*Seconds || quietest < 2*loudestElse {
		t.Fatalf("%d peaks at 1 kHz, the quietest %d; elsewhere up to %d", near, quietest, loudestElse)
	}
	if n := Generate(make([]int16, Seconds*SampleRate)).Peaks(); n != 0 {
		t.Fatalf("silence: %d peaks", n)
	}
}

// A long recording is heard from its middle: a tone in its first quarter
// leaves no peak, and a short one is padded to Seconds.
func TestRecordingIsCutToItsMiddle(t *testing.T) {
	pcm := append(tone(700, 6), tone(2000, 18)...)
	s := Generate(pcm)
	if s.Samples != Seconds*SampleRate {
		t.Fatalf("%d samples", s.Samples)
	}
	if len(s.Bands[1]) != 0 || len(s.Bands[2]) == 0 {
		t.Fatalf("peaks per band: %d %d %d %d", len(s.Bands[0]), len(s.Bands[1]), len(s.Bands[2]), len(s.Bands[3]))
	}
	if s := Generate(tone(1000, 3)); s.Samples != Seconds*SampleRate || s.Duration() != 12000 {
		t.Fatalf("short: %d samples, %d ms", s.Samples, s.Duration())
	}
}

// Shazam's answer reads as the song, the album and year from its section
// of the song, and where in it the recording is; no track is no match, and
// 429 is Shazam being busy.
func TestRecognizeReadsTheAnswer(t *testing.T) {
	answer := `{"matches":[{"id":"1","offset":83.52}],"track":{"key":"5933917","title":"Song","subtitle":"Artist feat. Other","isrc":"USUM71703861","images":{"coverart":"https://is1.example/cover.jpg"},"sections":[{"type":"SONG","metadata":[{"title":"Album","text":"Record"},{"title":"Label","text":"L"},{"title":"Released","text":"2017"}]},{"type":"LYRICS"}]}}`
	status := http.StatusOK
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(status)
		w.Write([]byte(answer))
	}))
	defer srv.Close()
	oldURL, oldClient, oldNow := tagURL, Client, now
	defer func() { tagURL, Client, now = oldURL, oldClient, oldNow }()
	tagURL, Client = srv.URL+"/tag/", srv.Client()
	now = func() time.Time { return time.UnixMilli(1700000000000) }

	m, err := Recognize(context.Background(), Generate(tone(1000, Seconds)))
	if err != nil {
		t.Fatal(err)
	}
	want := Match{Title: "Song", Artist: "Artist feat. Other", Album: "Record", Year: "2017", Cover: "https://is1.example/cover.jpg"}
	if *m != want {
		t.Fatalf("got %+v", *m)
	}
	sig := got["signature"].(map[string]any)
	if sig["samplems"] != 12000.0 || sig["timestamp"] != 1700000000000.0 || !strings.HasPrefix(sig["uri"].(string), "data:audio/vnd.shazam.sig;base64,") {
		t.Fatalf("sent %v", sig)
	}

	answer = `{"matches":[],"tagid":"x","retryms":12000}`
	if _, err := Recognize(context.Background(), Generate(tone(1000, Seconds))); !errors.Is(err, ErrNoMatch) {
		t.Fatalf("no match: %v", err)
	}
	status = http.StatusTooManyRequests
	var busy *BusyError
	if _, err := Recognize(context.Background(), Generate(tone(1000, Seconds))); !errors.As(err, &busy) {
		t.Fatalf("429: %v", err)
	}
}

// Recorded audio comes down to mono at 16 kHz with its pitch kept, and
// what is above 8 kHz, which 16 kHz can't hold, filtered away rather than
// folded back down.
func TestMono16k(t *testing.T) {
	const rate = 48000
	stereo := func(hz float64) []float32 {
		s := make([]float32, 2*rate) // one second, two channels
		for i := 0; i < rate; i++ {
			v := float32(0.5 * math.Sin(2*math.Pi*hz*float64(i)/rate))
			s[2*i], s[2*i+1] = v, v
		}
		return s
	}
	out := Mono16k(stereo(1000), rate, 2)
	if len(out) != SampleRate {
		t.Fatalf("%d samples", len(out))
	}
	crossings := 0
	for i := 1; i < len(out); i++ {
		if (out[i-1] < 0) != (out[i] < 0) {
			crossings++
		}
	}
	if crossings < 1990 || crossings > 2010 {
		t.Fatalf("1 kHz crossed zero %d times in a second", crossings)
	}
	if r := rms(out[100 : len(out)-100]); r < 0.3 {
		t.Fatalf("1 kHz at %.3f", r)
	}
	if r := rms(Mono16k(stereo(12000), rate, 2)[100 : SampleRate-100]); r > 0.02 {
		t.Fatalf("12 kHz came through at %.3f", r)
	}
}

func rms(pcm []int16) float64 {
	var sum float64
	for _, v := range pcm {
		f := float64(v) / 32767
		sum += f * f
	}
	return math.Sqrt(sum / float64(len(pcm)))
}

// Mono16k produces accurate 16 kHz mono for rational rates (44.1 kHz) and
// arbitrary non-cached rates (44101 Hz) as well as empty inputs.
func TestMono16kRatesAndEdges(t *testing.T) {
	if got := Mono16k(nil, 48000, 2); len(got) != 0 {
		t.Fatalf("empty input: got %d samples", len(got))
	}
	for _, rate := range []int{44100, 44101} {
		s := make([]float32, rate)
		for i := range s {
			s[i] = float32(0.5 * math.Sin(2*math.Pi*1000*float64(i)/float64(rate)))
		}
		out := Mono16k(s, rate, 1)
		if len(out) < SampleRate-2 || len(out) > SampleRate+2 {
			t.Fatalf("rate %d: got %d samples", rate, len(out))
		}
		if r := rms(out[100 : len(out)-100]); r < 0.3 {
			t.Fatalf("rate %d: 1 kHz rms %.3f", rate, r)
		}
	}
}
