package shazam

import (
	"math"
	"testing"
)

func benchStereo(rate int, secs int) []float32 {
	n := rate * secs
	s := make([]float32, 2*n)
	for i := range n {
		v := float32(0.5 * math.Sin(2*math.Pi*1000*float64(i)/float64(rate)))
		s[2*i], s[2*i+1] = v, v
	}
	return s
}

func BenchmarkMono16k48k(b *testing.B) {
	s := benchStereo(48000, Seconds)
	b.ResetTimer()
	for range b.N {
		_ = Mono16k(s, 48000, 2)
	}
}

func BenchmarkMono16k44k1(b *testing.B) {
	s := benchStereo(44100, Seconds)
	b.ResetTimer()
	for range b.N {
		_ = Mono16k(s, 44100, 2)
	}
}

func BenchmarkGenerate(b *testing.B) {
	pcm := tone(1000, Seconds)
	b.ResetTimer()
	for range b.N {
		_ = Generate(pcm)
	}
}
