package lyrics

import (
	_ "embed"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// stPhrases and stCharacters are OpenCC's simplified-to-traditional phrase and
// character tables, the commonest candidate first (Apache-2.0, licenses/OpenCC-LICENSE).
//
//go:embed STPhrases.txt
var stPhrases string

//go:embed STCharacters.txt
var stCharacters string

// twVariants is OpenCC's table of the forms Taiwan writes (為, 著, 裡 rather
// than 爲, 着, 裏), applied after the two above as OpenCC's s2tw does.
//
//go:embed TWVariants.txt
var twVariants string

type trieEdge struct {
	r    rune
	next int32
}

type flatNode struct {
	edgeStart uint32
	edgeLen   uint16
	replLen   uint16
	replOff   uint32
}

type s2tDict struct {
	bmpChar   [65536]rune
	extraChar map[rune]rune
	bmpRoot   [65536]int32
	extraRoot map[rune]int32
	nodes     []flatNode
	edges     []trieEdge
	replBuf   string
}

func (d *s2tDict) charOf(r rune) (rune, bool) {
	if uint32(r) < 65536 {
		if c := d.bmpChar[r]; c != 0 {
			return c, true
		}
		return r, false
	}
	if c, ok := d.extraChar[r]; ok {
		return c, true
	}
	return r, false
}

func (d *s2tDict) phraseRoot(r rune) int32 {
	if uint32(r) < 65536 {
		return d.bmpRoot[r]
	}
	return d.extraRoot[r]
}

func (d *s2tDict) findEdge(cur int32, r rune) int32 {
	n := d.nodes[cur]
	if n.edgeLen == 0 {
		return 0
	}
	edges := d.edges[n.edgeStart : n.edgeStart+uint32(n.edgeLen)]
	if len(edges) <= 8 {
		for _, e := range edges {
			if e.r == r {
				return e.next
			}
		}
		return 0
	}
	lo, hi := 0, len(edges)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if edges[mid].r < r {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(edges) && edges[lo].r == r {
		return edges[lo].next
	}
	return 0
}

func (d *s2tDict) nodeRepl(cur int32) string {
	n := d.nodes[cur]
	if n.replLen == 0 {
		return ""
	}
	return d.replBuf[n.replOff : n.replOff+uint32(n.replLen)]
}

func parseOpenCC(table string, yield func(from, first string)) {
	for table != "" {
		var rawLine string
		rawLine, table, _ = strings.Cut(table, "\n")
		line := strings.TrimRight(rawLine, "\r")
		if line == "" || line[0] == '#' {
			continue
		}
		k, v, ok := strings.Cut(line, "\t")
		if !ok || k == "" {
			continue
		}
		v = strings.TrimLeft(v, " \t")
		if v == "" {
			continue
		}
		if sp := strings.IndexAny(v, " \t"); sp >= 0 {
			v = v[:sp]
		}
		yield(k, v)
	}
}

var loadS2T = sync.OnceValue(func() *s2tDict {
	type buildNode struct {
		repl  string
		edges []trieEdge
	}
	d := &s2tDict{}
	buildNodes := make([]buildNode, 1, 90000) // node 0 is unused sentinel
	tw := make(map[rune]rune, 64)
	parseOpenCC(twVariants, func(k, to string) {
		kr, ks := utf8.DecodeRuneInString(k)
		vr, vs := utf8.DecodeRuneInString(to)
		if ks == len(k) && vs == len(to) {
			tw[kr] = vr
		}
	})
	setChar := func(k, v rune) {
		if uint32(k) < 65536 {
			d.bmpChar[k] = v
		} else {
			if d.extraChar == nil {
				d.extraChar = make(map[rune]rune)
			}
			d.extraChar[k] = v
		}
	}
	applyTW := func(s string) string {
		for i, r := range s {
			if _, ok := tw[r]; ok {
				var b strings.Builder
				b.Grow(len(s))
				b.WriteString(s[:i])
				for _, rr := range s[i:] {
					if tv, ok := tw[rr]; ok {
						b.WriteRune(tv)
					} else {
						b.WriteRune(rr)
					}
				}
				return b.String()
			}
		}
		return s
	}
	parseOpenCC(stCharacters, func(k, to string) {
		kr, ks := utf8.DecodeRuneInString(k)
		vr, vs := utf8.DecodeRuneInString(to)
		if ks == len(k) && vs == len(to) {
			if tv, ok := tw[vr]; ok {
				vr = tv
			}
			setChar(kr, vr)
		}
	})
	for k, v := range tw {
		if _, exists := d.charOf(k); !exists {
			setChar(k, v)
		}
	}
	totalEdges := 0
	totalRepl := 0
	parseOpenCC(stPhrases, func(k, to string) {
		first, w := utf8.DecodeRuneInString(k)
		if w == len(k) {
			return
		}
		cur := d.phraseRoot(first)
		if cur == 0 {
			cur = int32(len(buildNodes))
			buildNodes = append(buildNodes, buildNode{})
			if uint32(first) < 65536 {
				d.bmpRoot[first] = cur
			} else {
				if d.extraRoot == nil {
					d.extraRoot = make(map[rune]int32)
				}
				d.extraRoot[first] = cur
			}
		}
		for rest := k[w:]; rest != ""; {
			r, rw := utf8.DecodeRuneInString(rest)
			rest = rest[rw:]
			next := int32(0)
			for _, e := range buildNodes[cur].edges {
				if e.r == r {
					next = e.next
					break
				}
			}
			if next == 0 {
				next = int32(len(buildNodes))
				buildNodes = append(buildNodes, buildNode{})
				buildNodes[cur].edges = append(buildNodes[cur].edges, trieEdge{r: r, next: next})
				totalEdges++
			}
			cur = next
		}
		repl := applyTW(to)
		if buildNodes[cur].repl != "" {
			totalRepl -= len(buildNodes[cur].repl)
		}
		buildNodes[cur].repl = repl
		totalRepl += len(repl)
	})
	d.nodes = make([]flatNode, len(buildNodes))
	d.edges = make([]trieEdge, 0, totalEdges)
	var replBuf strings.Builder
	replBuf.Grow(totalRepl)
	for i := range buildNodes {
		bn := &buildNodes[i]
		var fn flatNode
		if len(bn.edges) > 0 {
			if len(bn.edges) > 1 {
				sort.Slice(bn.edges, func(a, b int) bool { return bn.edges[a].r < bn.edges[b].r })
			}
			fn.edgeStart = uint32(len(d.edges))
			fn.edgeLen = uint16(len(bn.edges))
			d.edges = append(d.edges, bn.edges...)
		}
		if bn.repl != "" {
			fn.replOff = uint32(replBuf.Len())
			fn.replLen = uint16(len(bn.repl))
			replBuf.WriteString(bn.repl)
		}
		d.nodes[i] = fn
	}
	d.replBuf = replBuf.String()
	return d
})

// Traditional converts Simplified Chinese text to Traditional Chinese as
// Taiwan writes it: OpenCC phrase-level longest match (STPhrases) with
// single-character fallback (STCharacters), then Taiwan's variant forms
// (TWVariants), without regional vocabulary substitution.
func Traditional(s string) string {
	if s == "" {
		return ""
	}
	d := loadS2T()
	var b strings.Builder
	written := 0
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		if root := d.phraseRoot(r); root != 0 {
			cur := root
			bestEnd := 0
			var bestRepl string
			for j := i + w; j < len(s); {
				nr, nw := utf8.DecodeRuneInString(s[j:])
				next := d.findEdge(cur, nr)
				if next == 0 {
					break
				}
				cur = next
				j += nw
				if repl := d.nodeRepl(cur); repl != "" {
					bestEnd = j
					bestRepl = repl
				}
			}
			if bestEnd > 0 {
				if bestRepl != s[i:bestEnd] {
					if b.Len() == 0 {
						b.Grow(len(s))
					}
					b.WriteString(s[written:i])
					b.WriteString(bestRepl)
					written = bestEnd
				}
				i = bestEnd
				continue
			}
		}
		if c, ok := d.charOf(r); ok && c != r {
			if b.Len() == 0 {
				b.Grow(len(s))
			}
			b.WriteString(s[written:i])
			b.WriteRune(c)
			written = i + w
		}
		i += w
	}
	if written == 0 {
		return s
	}
	b.WriteString(s[written:])
	return b.String()
}

func convertS2TRunes(in []rune) []rune {
	d := loadS2T()
	out := make([]rune, 0, len(in))
	for i := 0; i < len(in); {
		r := in[i]
		if root := d.phraseRoot(r); root != 0 {
			cur := root
			bestLen := 0
			var bestRepl string
			for j := i + 1; j < len(in); j++ {
				next := d.findEdge(cur, in[j])
				if next == 0 {
					break
				}
				cur = next
				if repl := d.nodeRepl(cur); repl != "" {
					bestLen = j - i + 1
					bestRepl = repl
				}
			}
			if bestLen > 0 {
				for _, rr := range bestRepl {
					out = append(out, rr)
				}
				i += bestLen
				continue
			}
		}
		c, _ := d.charOf(r)
		out = append(out, c)
		i++
	}
	return out
}

func convertWordsToTraditional(words []Word) {
	if len(words) == 0 {
		return
	}
	lengths := make([]int, len(words))
	total := 0
	for i, w := range words {
		n := utf8.RuneCountInString(w.Text)
		lengths[i] = n
		total += n
	}
	if total == 0 {
		return
	}
	all := make([]rune, 0, total)
	for _, w := range words {
		all = append(all, []rune(w.Text)...)
	}
	converted := convertS2TRunes(all)
	if len(converted) != len(all) {
		for i := range words {
			words[i].Text = Traditional(words[i].Text)
		}
		return
	}
	offset := 0
	for i, n := range lengths {
		words[i].Text = string(converted[offset : offset+n])
		offset += n
	}
}

// ToTraditional converts Chinese lyrics (line text, word tokens, and any
// translation) to Traditional Chinese characters via phrase-level OpenCC s2t.
func ToTraditional(lines []Line) {
	for i := range lines {
		lines[i].Text = Traditional(lines[i].Text)
		if lines[i].Translation != "" {
			lines[i].Translation = Traditional(lines[i].Translation)
		}
		convertWordsToTraditional(lines[i].Words)
	}
}

// ToTraditionalTranslations converts only Line.Translation to Traditional
// Chinese characters via phrase-level OpenCC s2t, leaving foreign-language
// lyrics intact.
func ToTraditionalTranslations(lines []Line) {
	for i := range lines {
		if lines[i].Translation != "" {
			lines[i].Translation = Traditional(lines[i].Translation)
		}
	}
}
