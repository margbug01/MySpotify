package shazam

import (
	"math"
	"sync"
)

// taps is how many input samples on either side of it each output sample
// is made of.
const taps = 16

type polyPhase struct {
	lo0  int
	raw  []float64
	norm []float64
}

type polyTable struct {
	num, den int
	phases   []polyPhase
}

var polyCache sync.Map // rate (int) -> *polyTable

func getPolyTable(rate int) *polyTable {
	if v, ok := polyCache.Load(rate); ok {
		return v.(*polyTable)
	}
	g := gcd(rate, SampleRate)
	num, den := rate/g, SampleRate/g
	if den > 1024 {
		return nil
	}
	step := float64(rate) / SampleRate
	cutoff := 0.9 * min(1, 1/step)
	span := taps * max(1, step)
	phases := make([]polyPhase, den)
	for p := range den {
		t0 := float64(p*num) / float64(den)
		lo0 := int(math.Ceil(t0 - span))
		hi0 := int(math.Floor(t0 + span))
		m := hi0 - lo0 + 1
		raw := make([]float64, m)
		norm := make([]float64, m)
		var wsum float64
		for j := range m {
			x := t0 - float64(lo0+j)
			w := cutoff * sinc(cutoff*x) * (0.5 + 0.5*math.Cos(math.Pi*x/span))
			raw[j] = w
			wsum += w
		}
		if wsum != 0 {
			inv := 1 / wsum
			for j, w := range raw {
				norm[j] = w * inv
			}
		}
		phases[p] = polyPhase{lo0: lo0, raw: raw, norm: norm}
	}
	tbl := &polyTable{num: num, den: den, phases: phases}
	polyCache.Store(rate, tbl)
	return tbl
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func monoAt(samples []float32, k, channels int, invCh float64) float64 {
	switch channels {
	case 1:
		return float64(samples[k])
	case 2:
		return 0.5 * (float64(samples[2*k]) + float64(samples[2*k+1]))
	default:
		var sum float64
		base := k * channels
		for c := range channels {
			sum += float64(samples[base+c])
		}
		return sum * invCh
	}
}

// Mono16k turns interleaved samples, from -1 to 1, of channels channels at
// rate Hz into mono at SampleRate, as a signature is made of: averaging the
// channels, then filtering away what is above 16 kHz's 8 kHz limit and
// taking samples between those of the input by a windowed sinc.
func Mono16k(samples []float32, rate, channels int) []int16 {
	if rate <= 0 || channels <= 0 {
		return nil
	}
	nMono := len(samples) / channels
	invCh := 1 / float64(channels)
	step := float64(rate) / SampleRate // input samples per output sample
	out := make([]int16, int(float64(nMono)/step))
	if len(out) == 0 || nMono == 0 {
		return out
	}
	if tbl := getPolyTable(rate); tbl != nil {
		num, den, phases := tbl.num, tbl.den, tbl.phases
		for i := range out {
			q, p := i/den, i%den
			ph := &phases[p]
			lo := q*num + ph.lo0
			hi := lo + len(ph.raw) - 1
			var sum float64
			if lo >= 0 && hi < nMono {
				nw := ph.norm
				switch channels {
				case 1:
					src := samples[lo : hi+1]
					_ = src[len(nw)-1]
					for j, w := range nw {
						sum += float64(src[j]) * w
					}
				case 2:
					src := samples[2*lo : 2*(hi+1)]
					_ = src[2*len(nw)-1]
					for j, w := range nw {
						sum += 0.5 * (float64(src[2*j]) + float64(src[2*j+1])) * w
					}
				default:
					for j, w := range nw {
						sum += monoAt(samples, lo+j, channels, invCh) * w
					}
				}
			} else {
				var weight float64
				k0, k1 := max(lo, 0), min(hi, nMono-1)
				for k := k0; k <= k1; k++ {
					w := ph.raw[k-lo]
					sum += monoAt(samples, k, channels, invCh) * w
					weight += w
				}
				if weight != 0 {
					sum /= weight
				}
			}
			out[i] = int16(max(-32768, min(32767, math.Round(sum*32767))))
		}
		return out
	}
	cutoff := 0.9 * min(1, 1/step) // of the input's Nyquist frequency
	span := taps * max(1, step)    // input samples either side
	for i := range out {
		t := float64(i) * step
		lo, hi := int(math.Ceil(t-span)), int(math.Floor(t+span))
		var sum, weight float64
		for k := max(lo, 0); k <= min(hi, nMono-1); k++ {
			x := t - float64(k)
			w := cutoff * sinc(cutoff*x) * (0.5 + 0.5*math.Cos(math.Pi*x/span))
			sum += monoAt(samples, k, channels, invCh) * w
			weight += w
		}
		if weight != 0 {
			sum /= weight
		}
		out[i] = int16(max(-32768, min(32767, math.Round(sum*32767))))
	}
	return out
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	return math.Sin(math.Pi*x) / (math.Pi * x)
}
