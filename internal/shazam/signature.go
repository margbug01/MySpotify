// Package shazam tells what song a recording is, as Shazam does: it makes
// the recording's signature, the peaks of its spectrum, and asks Shazam's
// servers whose song they are.
//
// The signature is SongRec's (github.com/marin-m/SongRec, GPL-3.0), which
// takes it after Shazam's own Android app, ported from Rust step for step.
package shazam

import (
	"math"
	"math/bits"
)

// SampleRate is the rate of the samples a signature is made of, in Hz.
const SampleRate = 16000

// Seconds is how long a recording a signature takes: a longer one is cut
// to its middle this long, a shorter one padded with silence to it.
const Seconds = 12

// Bands are the four frequency bands a signature keeps the peaks of, in
// Hz, from each band's lowest to the next band's.
var bands = [4][2]int{{250, 520}, {520, 1450}, {1450, 3500}, {3500, 5501}}

// Peak is a peak of the spectrum, in the band it is in.
type Peak struct {
	Pass      uint32 // the FFT pass it is in, one every 128 samples (8 ms)
	Magnitude uint16 // its log-magnitude, scaled
	Bin       uint16 // its frequency, in 64ths of the FFT's 7.8125 Hz bins
}

// Signature is what Shazam matches a recording by: the peaks of its
// spectrum in each of four bands.
type Signature struct {
	Samples uint32 // how many samples at SampleRate it was made of
	Bands   [4][]Peak
}

// Duration is how long the recording the signature is of lasts, in ms.
func (s *Signature) Duration() uint32 {
	return uint32(float32(s.Samples) / SampleRate * 1000)
}

// Peaks is how many peaks the signature holds: next to none for silence.
func (s *Signature) Peaks() int {
	n := 0
	for _, b := range s.Bands {
		n += len(b)
	}
	return n
}

// window is the Hann window the FFT applies, of 2048 points with the
// zeros at either end left out.
var window = func() (w [2048]float32) {
	for i := range w {
		w[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i+1)/2049))
	}
	return
}()

// generator holds what making a signature keeps between FFT passes: the
// last 2048 samples, and the last 256 spectra as they were and spread.
type generator struct {
	samples  [2048]int16
	sampleAt int
	ffts     [256][1025]float32
	fftAt    uint8
	spread   [256][1025]float32
	spreadAt uint8
	passes   uint32
	sig      Signature
	windowed [2048]float64
	re, im   [2048]float64
}

// Generate makes the signature of pcm, mono at SampleRate: of its middle
// Seconds, or of all of it and silence after, if it is shorter.
func Generate(pcm []int16) *Signature {
	const n = Seconds * SampleRate
	if len(pcm) > n {
		mid := len(pcm) / 2
		pcm = pcm[mid-n/2 : mid+n/2]
	} else if len(pcm) < n {
		pcm = append(pcm[:len(pcm):len(pcm)], make([]int16, n-len(pcm))...)
	}
	g := &generator{sig: Signature{Samples: uint32(len(pcm))}}
	for i := 0; i+128 <= len(pcm); i += 128 {
		g.fft(pcm[i : i+128])
		g.spreadPeaks()
		g.passes++
		if g.passes >= 46 {
			g.recognizePeaks()
		}
	}
	sig := g.sig
	return &sig
}

// fft adds 128 samples to the last 2048, and keeps the power spectrum of
// those, windowed.
func (g *generator) fft(chunk []int16) {
	copy(g.samples[g.sampleAt:], chunk)
	g.sampleAt = (g.sampleAt + 128) & 2047
	for i, m := range window {
		g.windowed[i] = float64(float32(g.samples[(i+g.sampleAt)&2047]) * m)
	}
	transform(&g.windowed, &g.re, &g.im)
	out := &g.ffts[g.fftAt]
	for i := range out {
		p := float32((g.re[i]*g.re[i] + g.im[i]*g.im[i]) / (1 << 17))
		out[i] = max(p, 1e-10)
	}
	g.fftAt++
}

// spreadPeaks spreads each value of the last spectrum over the two bins
// above it, and over the spectra 1, 3 and 6 passes before.
func (g *generator) spreadPeaks() {
	s := &g.spread[g.spreadAt]
	*s = g.ffts[g.fftAt-1]
	for p := 0; p <= 1022; p++ {
		s[p] = max(s[p], s[p+1], s[p+2])
	}
	for _, back := range [3]uint8{1, 3, 6} {
		former := &g.spread[g.spreadAt-back]
		for p := range former {
			former[p] = max(former[p], s[p])
		}
	}
	g.spreadAt++
}

// recognizePeaks keeps the peaks of the spectrum 46 passes ago: bins
// louder than the spread values around them, in frequency and in time.
func (g *generator) recognizePeaks() {
	f46 := &g.ffts[g.fftAt-46]
	s49 := &g.spread[g.spreadAt-49]
	for bin := 10; bin <= 1014; bin++ {
		v := f46[bin]
		if v < 1.0/64 || v < s49[bin-1] {
			continue
		}
		var near float32
		for _, off := range [...]int{-10, -7, -4, -3, 1, 2, 5, 8} {
			near = max(near, s49[bin+off])
		}
		if v <= near {
			continue
		}
		around := near
		for _, off := range [...]int{-53, -45, 165, 172, 179, 186, 193, 200, 214, 221, 228, 235, 242, 249} {
			around = max(around, g.spread[(int(g.spreadAt)+off)&255][bin-1])
		}
		if v <= around {
			continue
		}
		mag := logMagnitude(v)
		before, after := logMagnitude(f46[bin-1]), logMagnitude(f46[bin+1])
		curve := mag*2 - before - after
		shift := (after - before) * 32 / curve
		corrected := uint16(int32(bin*64) + saturate(shift))
		hz := int(float32(corrected) * (16000.0 / 2 / 1024 / 64))
		for b, r := range bands {
			if hz >= r[0] && hz < r[1] {
				g.sig.Bands[b] = append(g.sig.Bands[b], Peak{Pass: g.passes - 46, Magnitude: uint16(mag), Bin: corrected})
				break
			}
		}
	}
}

// logMagnitude is the scaled log of a power, as a peak keeps it.
func logMagnitude(v float32) float32 {
	return max(float32(math.Log(float64(v))), 1.0/64)*1477.3 + 6144
}

// saturate is f as an int32, as Rust casts it: toward zero, NaN as 0 and
// beyond the range as its end. A flat top over three bins divides by zero.
func saturate(f float32) int32 {
	switch {
	case f != f:
		return 0
	case f >= math.MaxInt32:
		return math.MaxInt32
	case f <= math.MinInt32:
		return math.MinInt32
	}
	return int32(f)
}

// twiddles are the FFT's roots of unity, cos and -sin of 2πk/2048.
var twiddleRe, twiddleIm = func() (re, im [1024]float64) {
	for k := range re {
		a := 2 * math.Pi * float64(k) / 2048
		re[k], im[k] = math.Cos(a), -math.Sin(a)
	}
	return
}()

// transform is the discrete Fourier transform of x, 2048 real values,
// into re and im: radix 2, in place, its first 1025 bins all that count.
func transform(x, re, im *[2048]float64) {
	for i := range x {
		j := bits.Reverse16(uint16(i)) >> 5
		re[j], im[j] = x[i], 0
	}
	// Stage size == 2: im is all zero and twiddle is (1, 0).
	for start := 0; start < 2048; start += 2 {
		a, b := re[start], re[start+1]
		re[start], re[start+1] = a+b, a-b
	}
	for size := 4; size <= 2048; size <<= 1 {
		half, step := size>>1, 2048/size
		for start := 0; start < 2048; start += size {
			for k := 0; k < half; k++ {
				wr, wi := twiddleRe[k*step], twiddleIm[k*step]
				a, b := start+k, start+k+half
				rb, ib := re[b], im[b]
				tr := rb*wr - ib*wi
				ti := rb*wi + ib*wr
				ra, ia := re[a], im[a]
				re[b], im[b] = ra-tr, ia-ti
				re[a], im[a] = ra+tr, ia+ti
			}
		}
	}
}
