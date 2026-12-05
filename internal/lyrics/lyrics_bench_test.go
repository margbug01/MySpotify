package lyrics

import (
	"fmt"
	"strings"
	"testing"
)

func benchLRCData(n int) (lrc, trans string) {
	var lb, tb strings.Builder
	for i := range n {
		sec := i * 3
		fmt.Fprintf(&lb, "[%02d:%02d.50]皇后之后头发干燥看着你在心里因为爱情\n", sec/60, sec%60)
		fmt.Fprintf(&tb, "[%02d:%02d.55]软件工程师在视频里默认登录发现头发干燥\n", sec/60, sec%60)
	}
	return lb.String(), tb.String()
}

func benchYRCData(n int) (yrc, trans string) {
	var yb, tb strings.Builder
	words := []string{"皇", "后", "之", "后", "头", "发", "干", "燥", "看", "着"}
	for i := range n {
		start := i * 3000
		fmt.Fprintf(&yb, "[%d,2500]", start)
		for j, w := range words {
			fmt.Fprintf(&yb, "(%d,200,0)%s", start+j*200, w)
		}
		yb.WriteByte('\n')
		sec := i * 3
		fmt.Fprintf(&tb, "[%02d:%02d.05]软件工程师在视频里默认登录\n", sec/60, sec%60)
	}
	return yb.String(), tb.String()
}

func BenchmarkTraditional(b *testing.B) {
	// Warm OpenCC dictionary before timing steady-state conversion.
	_ = Traditional("预热")
	const sample = "皇后之后头发干燥看着你在心里因为爱情软件工程师在视频里默认登录"
	b.ResetTimer()
	for range b.N {
		_ = Traditional(sample)
	}
}

func BenchmarkToTraditional(b *testing.B) {
	_ = Traditional("预热")
	lrc, trans := benchLRCData(60)
	base := Build(lrc, trans, "")
	buf := make([]Line, len(base))
	b.ResetTimer()
	for range b.N {
		for i := range base {
			buf[i] = base[i]
			buf[i].Words = append([]Word(nil), base[i].Words...)
		}
		ToTraditional(buf)
	}
}

func BenchmarkBuildLRC(b *testing.B) {
	lrc, trans := benchLRCData(80)
	b.ResetTimer()
	for range b.N {
		_ = Build(lrc, trans, "")
	}
}

func BenchmarkBuildYRC(b *testing.B) {
	yrc, trans := benchYRCData(80)
	b.ResetTimer()
	for range b.N {
		_ = Build("", trans, yrc)
	}
}
