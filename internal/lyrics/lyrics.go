package lyrics

import (
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A Line is a line of timed lyrics, with its translation if any, and
// when each of its words is sung.
type Line struct {
	At          time.Duration
	End         time.Duration
	Text        string
	Translation string
	Words       []Word
	// Timed says the words carry their own times, as NetEase's word-timed
	// lyrics give them; else they share the line's time evenly.
	Timed    bool
	Unsynced bool
}

// A Word is a word of a line, or a character of Chinese or Japanese,
// with when it is sung.
type Word struct {
	Text       string
	Start, End time.Duration
}

// parseDigits reads one or more ASCII digits from s starting at i.
func parseDigits(s string, i int) (val int, next int, ok bool) {
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		val = val*10 + int(s[i]-'0')
		i++
	}
	return val, i, i > start
}

// parseLRC reads lyrics in the LRC format, as NetEase serves them: a line
// may carry several times, and credits come as lines of their own.
func parseLRC(lrc string) []Line {
	var out []Line
	var times [8]time.Duration
	for lrc != "" {
		var raw string
		raw, lrc, _ = strings.Cut(lrc, "\n")
		var ts []time.Duration
		lastEnd := -1
		for i := 0; i < len(raw); {
			if raw[i] != '[' {
				i++
				continue
			}
			minVal, j, ok := parseDigits(raw, i+1)
			if !ok || j >= len(raw) || raw[j] != ':' {
				i++
				continue
			}
			secVal, j, ok := parseDigits(raw, j+1)
			if !ok || j >= len(raw) {
				i++
				continue
			}
			var frac time.Duration
			if raw[j] == '.' || raw[j] == ':' {
				fStart := j + 1
				n, k, fok := parseDigits(raw, fStart)
				if !fok || k >= len(raw) {
					i++
					continue
				}
				frac = time.Duration(n) * time.Second
				for range k - fStart {
					frac /= 10
				}
				j = k
			}
			if j >= len(raw) || raw[j] != ']' {
				i++
				continue
			}
			at := time.Duration(minVal)*time.Minute + time.Duration(secVal)*time.Second + frac
			if ts == nil {
				ts = times[:0]
			}
			ts = append(ts, at)
			lastEnd = j + 1
			i = lastEnd
		}
		if len(ts) == 0 {
			continue
		}
		text := strings.TrimSpace(raw[lastEnd:])
		for _, at := range ts {
			out = append(out, Line{At: at, Text: text})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// parseYRC reads NetEase's word-timed lyrics: a line is
// "[start,length](start,length,0)word(start,length,0)word…", in
// milliseconds. Credits come as lines of JSON, which it leaves out.
func parseYRC(yrc string) []Line {
	var out []Line
	var tb strings.Builder
	for yrc != "" {
		var raw string
		raw, yrc, _ = strings.Cut(yrc, "\n")
		if len(raw) < 5 || raw[0] != '[' {
			continue
		}
		startMS, j, ok := parseDigits(raw, 1)
		if !ok || j >= len(raw) || raw[j] != ',' {
			continue
		}
		durMS, j, ok := parseDigits(raw, j+1)
		if !ok || j >= len(raw) || raw[j] != ']' {
			continue
		}
		l := Line{At: time.Duration(startMS) * time.Millisecond, Timed: true}
		l.End = l.At + time.Duration(durMS)*time.Millisecond
		for i := j + 1; i < len(raw); {
			if raw[i] != '(' {
				i++
				continue
			}
			ws, k, ok := parseDigits(raw, i+1)
			if !ok || k >= len(raw) || raw[k] != ',' {
				i++
				continue
			}
			wd, k, ok := parseDigits(raw, k+1)
			if !ok || k >= len(raw) || raw[k] != ',' {
				i++
				continue
			}
			_, k, ok = parseDigits(raw, k+1)
			if !ok || k >= len(raw) || raw[k] != ')' {
				i++
				continue
			}
			textStart := k + 1
			textEnd := textStart
			for textEnd < len(raw) && raw[textEnd] != '(' {
				textEnd++
			}
			start := time.Duration(ws) * time.Millisecond
			word := Word{Text: raw[textStart:textEnd], Start: start, End: start + time.Duration(wd)*time.Millisecond}
			i = textEnd
			if strings.TrimSpace(word.Text) == "" {
				// A space between words: it belongs to the word before.
				if n := len(l.Words); n > 0 {
					l.Words[n-1].Text += " "
				}
				continue
			}
			l.Words = append(l.Words, word)
		}
		tb.Reset()
		for _, w := range l.Words {
			tb.WriteString(w.Text)
		}
		l.Text = strings.TrimSpace(tb.String())
		if l.Text != "" {
			out = append(out, l)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// Build makes the lines to show from what NetEase serves: the
// word-timed lyrics where there are some, else the timed lines, with the
// translation of each.
func Build(lrc, translation, yrc string) []Line {
	var lines []Line
	if yrc != "" {
		lines = parseYRC(yrc)
	}
	if len(lines) == 0 {
		for _, l := range parseLRC(lrc) {
			if l.Text != "" {
				lines = append(lines, l)
			}
		}
		for i := range lines {
			end := lines[i].At + 6*time.Second
			if i+1 < len(lines) {
				end = min(end, lines[i+1].At)
			}
			lines[i].End = end
			lines[i].Words = SpreadWords(lines[i].Text, lines[i].At, end)
		}
	}
	// Translations go to the line nearest their time: word-timed lines
	// start a little off the timed lines the translation follows.
	if len(lines) > 0 && translation != "" {
		pos := 0
		for _, t := range parseLRC(translation) {
			if t.Text == "" {
				continue
			}
			for pos < len(lines) && lines[pos].At < t.At {
				pos++
			}
			best, bestGap := -1, 1500*time.Millisecond
			if pos > 0 {
				left := pos - 1
				for left > 0 && lines[left-1].At == lines[left].At {
					left--
				}
				if gap := t.At - lines[left].At; gap < bestGap {
					best, bestGap = left, gap
				}
			}
			if pos < len(lines) {
				if gap := lines[pos].At - t.At; gap < bestGap {
					best, bestGap = pos, gap
				}
			}
			if best >= 0 && lines[best].Translation == "" {
				lines[best].Translation = t.Text
			}
		}
	}
	return lines
}

// mergeLyrics pairs timed lines with their translations, without words'
// own times.
func mergeLyrics(lrc, translation string) []Line {
	return Build(lrc, translation, "")
}

// SpreadWords splits text into words, each Chinese, Japanese or Korean
// character one of them, and shares the time from start to end among them
// by their lengths, for lines whose words have no times of their own.
func SpreadWords(text string, start, end time.Duration) []Word {
	var words []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			words = append(words, cur.String())
			cur.Reset()
		}
	}
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			if cur.Len() > 0 {
				cur.WriteRune(' ')
				flush()
			}
		case isCJK(r):
			flush()
			words = append(words, string(r))
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	if len(words) == 0 {
		return nil
	}
	total := 0
	for _, w := range words {
		total += utf8.RuneCountInString(strings.TrimSpace(w))
	}
	// Singing takes most of the line, not the pause before the next.
	span := time.Duration(float64(end-start) * 0.85)
	out := make([]Word, len(words))
	at := start
	for i, w := range words {
		d := span * time.Duration(utf8.RuneCountInString(strings.TrimSpace(w))) / time.Duration(max(total, 1))
		out[i] = Word{Text: w, Start: at, End: at + d}
		at += d
	}
	return out
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// Index returns the line sung at pos, or -1 before the first.
func Index(lines []Line, pos time.Duration) int {
	if len(lines) > 0 && lines[0].Unsynced {
		return -1
	}
	i := sort.Search(len(lines), func(i int) bool { return lines[i].At > pos })
	return i - 1
}

// A Quiet is a stretch of a song with nothing sung: its intro, an
// interlude, or its outro.
type Quiet struct {
	From, To time.Duration
}

// Quiets returns the stretches of a song length long, of at least least,
// in which none of lines is sung. Credits, as 作词 and 作曲, are not sung.
func Quiets(lines []Line, length, least time.Duration) []Quiet {
	if len(lines) > 0 && lines[0].Unsynced {
		return nil
	}
	var out []Quiet
	add := func(from, to time.Duration) {
		if to-from >= least {
			out = append(out, Quiet{from, to})
		}
	}
	at := time.Duration(0)
	sung := false
	for _, l := range lines {
		if IsCredit(l.Text) {
			continue
		}
		add(at, l.At)
		at, sung = max(at, l.End), true
	}
	if sung && length > 0 {
		add(at, length)
	}
	return out
}

// creditNames are what credit lines begin with.
var creditNames = []string{
	"作词", "作詞", "作曲", "编曲", "編曲", "制作", "製作", "监制", "監製", "混音",
	"录音", "錄音", "母带", "母帶", "和声", "和聲", "吉他", "贝斯", "貝斯", "鼓",
	"键盘", "鍵盤", "弦乐", "弦樂", "出品", "发行", "發行", "OP", "SP", "词", "詞", "曲",
	"Lyrics", "Music", "Composer", "Arranger", "Producer",
}

// IsCredit reports whether a line names who made the song, as "作词 :
// 林夕", rather than being sung.
func IsCredit(text string) bool {
	i := strings.IndexAny(text, ":：")
	if i <= 0 || utf8.RuneCountInString(text[:i]) > 12 {
		return false
	}
	head := strings.TrimSpace(text[:i])
	for _, n := range creditNames {
		// A name of one character, as 词, is the whole of the head.
		if head == n || utf8.RuneCountInString(n) > 1 && strings.HasPrefix(head, n) {
			return true
		}
	}
	return false
}
