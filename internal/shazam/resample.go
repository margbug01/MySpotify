package shazam

import "math"

// taps is how many input samples on either side of it each output sample
// is made of.
const taps = 16

// Mono16k turns interleaved samples, from -1 to 1, of channels channels at
// rate Hz into mono at SampleRate, as a signature is made of: averaging the
// channels, then filtering away what is above 16 kHz's 8 kHz limit and
// taking samples between those of the input by a windowed sinc.
func Mono16k(samples []float32, rate, channels int) []int16 {
	if rate <= 0 || channels <= 0 {
		return nil
	}
	mono := make([]float64, len(samples)/channels)
	for i := range mono {
		var sum float64
		for c := range channels {
			sum += float64(samples[i*channels+c])
		}
		mono[i] = sum / float64(channels)
	}
	step := float64(rate) / SampleRate // input samples per output sample
	cutoff := 0.9 * min(1, 1/step)     // of the input's Nyquist frequency
	span := taps * max(1, step)        // input samples either side
	out := make([]int16, int(float64(len(mono))/step))
	for i := range out {
		t := float64(i) * step
		lo, hi := int(math.Ceil(t-span)), int(math.Floor(t+span))
		var sum, weight float64
		for k := max(lo, 0); k <= min(hi, len(mono)-1); k++ {
			x := t - float64(k)
			w := cutoff * sinc(cutoff*x) * (0.5 + 0.5*math.Cos(math.Pi*x/span))
			sum += mono[k] * w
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
