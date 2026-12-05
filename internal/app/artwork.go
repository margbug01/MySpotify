package app

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"vinyl/internal/spotify"
)

// artwork is a cover, decoded and ready to draw, with what the player
// derives from it: its color, and a blurred copy to fill a backdrop.
type artwork struct {
	bmp      *ui.Bitmap
	backdrop *ui.Bitmap
	tint     ui.Color      // the cover's most vivid color
	pal      *coverPalette // its colors, for the backdrop
	failed   bool
	used     time.Time // when it was last asked for
}

// artCache loads covers on goroutines and keeps them while they show, and
// for a while after: their pixels on the GPU, and on the CPU only their
// data, which takes a fraction of the pixels. Its methods run on the main
// thread; post runs a function there.
type artCache struct {
	art   map[string]*artwork
	busy  map[string]bool
	sem   chan struct{}
	post  func(func())
	now   func() time.Time
	swept time.Time
	dir   string // where the covers fetched are kept on disk, "" to keep none
}

// artKeep is how long a cover not asked for stays: the pages scrolled
// through over a session show thousands.
const artKeep = 5 * time.Minute

// artMaxEntries caps how many decoded covers stay in memory/VRAM at once.
const artMaxEntries = 180

func newArtCache(post func(func())) *artCache {
	return &artCache{art: map[string]*artwork{}, busy: map[string]bool{}, sem: make(chan struct{}, 8), post: post, now: time.Now, swept: time.Now()}
}

// sweep drops the covers not asked for in artKeep, once a minute.
func (c *artCache) sweep(now time.Time) {
	if now.Sub(c.swept) < time.Minute {
		return
	}
	c.swept = now
	for key, a := range c.art {
		if now.Sub(a.used) > artKeep {
			delete(c.art, key)
		}
	}
}

// evictLRU trims c.art down to artMaxEntries by dropping the least recently
// used entries.
func (c *artCache) evictLRU() {
	for len(c.art) > artMaxEntries {
		var oldestKey string
		var oldestUsed time.Time
		for k, a := range c.art {
			if oldestKey == "" || a.used.Before(oldestUsed) {
				oldestKey, oldestUsed = k, a.used
			}
		}
		if oldestKey == "" {
			break
		}
		delete(c.art, oldestKey)
	}
}

// get returns the cover at url, or nil while it loads.
func (c *artCache) get(url string, backdrop bool) *artwork {
	return c.getOpt(url, backdrop, backdrop)
}

// getTint returns the cover at url with its dominant tint color computed,
// or nil while it loads.
func (c *artCache) getTint(url string) *artwork {
	return c.getOpt(url, false, true)
}

func (c *artCache) getOpt(url string, backdrop, needPalette bool) *artwork {
	if url == "" {
		return nil
	}
	key := url
	if backdrop {
		key += "#backdrop"
	}
	now := c.now()
	c.sweep(now)
	if a, ok := c.art[key]; ok {
		a.used = now
		if !needPalette || a.pal != nil || a.failed {
			return a
		}
		// Previously loaded without palette; reload once with palette.
	}
	if c.busy[key] {
		return c.art[key]
	}
	c.busy[key] = true
	go func() {
		c.sem <- struct{}{}
		bmp, img, err := loadArtOpt(c.dir, url, needPalette, backdrop)
		<-c.sem
		var blurred *image.RGBA
		var pal coverPalette
		var hasPal bool
		if err == nil && img != nil && (needPalette || backdrop) {
			pal = paletteOf(img)
			hasPal = true
			if backdrop {
				blurred = blurImage(img)
			}
		}
		c.post(func() {
			delete(c.busy, key)
			if err != nil {
				c.art[key] = &artwork{failed: true, used: c.now()}
				c.evictLRU()
				return
			}
			a := &artwork{bmp: bmp, used: c.now()}
			if hasPal {
				a.tint = pal.c1
				a.pal = &pal
			}
			if blurred != nil {
				a.backdrop = ui.NewBitmap(blurred)
			}
			c.art[key] = a
			c.evictLRU()
			// Shown by the frame post draws, the cover drops its pixels,
			// which its data decodes again if they are needed.
			if !keepArtPixels {
				time.AfterFunc(artRelease, func() { mygo.RunOnMain(bmp.ReleasePixels) })
			}
		})
	}()
	return c.art[key]
}

// artRelease is how long a cover keeps its pixels once loaded: past the
// frame that first shows it, and the smaller copies it shows from there.
const artRelease = 2 * time.Second

// keepArtPixels keeps the covers' pixels, for the scenes that take
// screenshots: CapturePage draws in software, whose helpers can sample a
// cover as ReleasePixels drops its pixels, and panic (raster.sample, MyGo
// v0.6.5-0.20261026). Windows draw on the GPU, which samples none.
var keepArtPixels bool

// loadArt fetches the cover at url, kept in dir or not, as a bitmap to draw
// and an image to measure.
func loadArt(dir, url string) (*ui.Bitmap, image.Image, error) {
	return loadArtOpt(dir, url, true, true)
}

func loadArtOpt(dir, url string, needPalette, backdrop bool) (*ui.Bitmap, image.Image, error) {
	// spotify.Sized says the size wanted after "#".
	url, size, _ := strings.Cut(url, "#")
	want, _ := strconv.Atoi(size)
	b, err := fetchCover(dir, url)
	if err != nil {
		return nil, nil, err
	}
	if !needPalette && !backdrop {
		b = stillCover(b)
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil && (want <= 0 || max(cfg.Width, cfg.Height) <= want*5/4) {
			bmp, err := ui.DecodeBitmap(b)
			return bmp, nil, err
		}
	}
	return decodeArt(b, want)
}

// decodeArt decodes a cover twice: as a bitmap, which keeps the data to
// decode its pixels again after it drops them, and as an image.
// decodeArt decodes a cover, shrunk to want pixels across if larger: its
// pixels take a quarter of the 640 the CDN serves for 400 a card shows.
func decodeArt(b []byte, want int) (*ui.Bitmap, image.Image, error) {
	b = stillCover(b)
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, nil, err
	}
	if small := downscale(img, want); small != nil {
		// Kept as a JPEG of its own, which the bitmap decodes again
		// after dropping its pixels.
		var buf bytes.Buffer
		if jpeg.Encode(&buf, small, &jpeg.Options{Quality: 92}) == nil {
			img, b = small, buf.Bytes()
		}
	}
	bmp, err := ui.DecodeBitmap(b)
	return bmp, img, err
}

// downscale returns img scaled to want pixels along its longer side, or nil
// if it is no larger, or has transparency, which a JPEG would lose.
func downscale(img image.Image, want int) *image.RGBA {
	r := img.Bounds()
	long := max(r.Dx(), r.Dy())
	if want <= 0 || long <= want*5/4 {
		return nil
	}
	if o, ok := img.(interface{ Opaque() bool }); !ok || !o.Opaque() {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, max(1, r.Dx()*want/long), max(1, r.Dy()*want/long)))
	draw.CatmullRom.Scale(out, out.Bounds(), img, r, draw.Src, nil)
	return out
}

func fetchImage(url string) (image.Image, error) {
	b, err := spotify.Fetch(url)
	if err != nil {
		return nil, err
	}
	return decodeImage(b)
}

func decodeImage(b []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(stillCover(b)))
	return img, err
}

// stillCover returns the data of a cover that the decoders read. Some
// covers are animated WebP, whatever their name says, which they cannot:
// those show their first frame.
func stillCover(b []byte) []byte {
	if still := firstWebPFrame(b); still != nil {
		return still
	}
	return b
}

// firstWebPFrame returns the first frame of an animated WebP as a still
// WebP of its own, or nil if b is not one.
func firstWebPFrame(b []byte) []byte {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return nil
	}
	chunk := func(b []byte) (name string, body, rest []byte, ok bool) {
		if len(b) < 8 {
			return "", nil, nil, false
		}
		n := int(binary.LittleEndian.Uint32(b[4:8]))
		if n > len(b)-8 {
			return "", nil, nil, false
		}
		end := min(len(b), 8+n+n&1)
		return string(b[:4]), b[8 : 8+n], b[end:], true
	}
	riff := func(chunks ...[]byte) []byte {
		body := []byte("WEBP")
		for _, c := range chunks {
			body = append(body, c...)
		}
		out := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body)))
		return append(out, body...)
	}
	for rest := b[12:]; ; {
		name, body, next, ok := chunk(rest)
		if !ok {
			return nil
		}
		rest = next
		if name != "ANMF" || len(body) < 16 {
			continue
		}
		// A frame: where it sits, its size, how long it shows, then its
		// image as the chunks of a still WebP, its alpha first if any.
		w, h := body[6:9], body[9:12]
		frame := body[16:]
		var alpha []byte
		for len(frame) > 0 {
			name, _, after, ok := chunk(frame)
			if !ok {
				return nil
			}
			whole := frame[:len(frame)-len(after)]
			switch name {
			case "ALPH":
				alpha = whole
			case "VP8L":
				return riff(whole)
			case "VP8 ":
				if alpha == nil {
					return riff(whole)
				}
				// Alpha needs the extended header, which carries the size.
				vp8x := []byte{'V', 'P', '8', 'X', 10, 0, 0, 0, 0x10, 0, 0, 0}
				vp8x = append(append(vp8x, w...), h...)
				return riff(vp8x, alpha, whole)
			}
			frame = after
		}
		return nil
	}
}

// shrink averages img down to n×n pixels.
func shrink(img image.Image, n int) *image.RGBA {
	b := img.Bounds()
	bw, bh := b.Dx(), b.Dy()
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	pix := out.Pix
	switch m := img.(type) {
	case *image.RGBA:
		for y := range n {
			y0, y1 := b.Min.Y+y*bh/n, b.Min.Y+(y+1)*bh/n
			yEnd, yStep := max(y1, y0+1), max(1, (y1-y0)/4)
			for x := range n {
				x0, x1 := b.Min.X+x*bw/n, b.Min.X+(x+1)*bw/n
				xEnd, xStep := max(x1, x0+1), max(1, (x1-x0)/4)
				var r, g, bl, cnt uint32
				for yy := y0; yy < yEnd; yy += yStep {
					row := (yy - m.Rect.Min.Y) * m.Stride
					for xx := x0; xx < xEnd; xx += xStep {
						off := row + (xx-m.Rect.Min.X)*4
						r += uint32(m.Pix[off])
						g += uint32(m.Pix[off+1])
						bl += uint32(m.Pix[off+2])
						cnt++
					}
				}
				o := (y*n + x) * 4
				pix[o], pix[o+1], pix[o+2], pix[o+3] = uint8(r/cnt), uint8(g/cnt), uint8(bl/cnt), 255
			}
		}
	case *image.NRGBA:
		for y := range n {
			y0, y1 := b.Min.Y+y*bh/n, b.Min.Y+(y+1)*bh/n
			yEnd, yStep := max(y1, y0+1), max(1, (y1-y0)/4)
			for x := range n {
				x0, x1 := b.Min.X+x*bw/n, b.Min.X+(x+1)*bw/n
				xEnd, xStep := max(x1, x0+1), max(1, (x1-x0)/4)
				var r, g, bl, cnt uint32
				for yy := y0; yy < yEnd; yy += yStep {
					row := (yy - m.Rect.Min.Y) * m.Stride
					for xx := x0; xx < xEnd; xx += xStep {
						off := row + (xx-m.Rect.Min.X)*4
						a := uint32(m.Pix[off+3])
						if a == 255 {
							r += uint32(m.Pix[off])
							g += uint32(m.Pix[off+1])
							bl += uint32(m.Pix[off+2])
						} else if a > 0 {
							r += (uint32(m.Pix[off]) * 0x101 * a / 0xff) >> 8
							g += (uint32(m.Pix[off+1]) * 0x101 * a / 0xff) >> 8
							bl += (uint32(m.Pix[off+2]) * 0x101 * a / 0xff) >> 8
						}
						cnt++
					}
				}
				o := (y*n + x) * 4
				pix[o], pix[o+1], pix[o+2], pix[o+3] = uint8(r/cnt), uint8(g/cnt), uint8(bl/cnt), 255
			}
		}
	case *image.YCbCr:
		for y := range n {
			y0, y1 := b.Min.Y+y*bh/n, b.Min.Y+(y+1)*bh/n
			yEnd, yStep := max(y1, y0+1), max(1, (y1-y0)/4)
			for x := range n {
				x0, x1 := b.Min.X+x*bw/n, b.Min.X+(x+1)*bw/n
				xEnd, xStep := max(x1, x0+1), max(1, (x1-x0)/4)
				var r, g, bl, cnt uint32
				for yy := y0; yy < yEnd; yy += yStep {
					for xx := x0; xx < xEnd; xx += xStep {
						yi := m.YOffset(xx, yy)
						ci := m.COffset(xx, yy)
						cr, cg, cb := color.YCbCrToRGB(m.Y[yi], m.Cb[ci], m.Cr[ci])
						r += uint32(cr)
						g += uint32(cg)
						bl += uint32(cb)
						cnt++
					}
				}
				o := (y*n + x) * 4
				pix[o], pix[o+1], pix[o+2], pix[o+3] = uint8(r/cnt), uint8(g/cnt), uint8(bl/cnt), 255
			}
		}
	default:
		for y := range n {
			y0, y1 := b.Min.Y+y*bh/n, b.Min.Y+(y+1)*bh/n
			yEnd, yStep := max(y1, y0+1), max(1, (y1-y0)/4)
			for x := range n {
				x0, x1 := b.Min.X+x*bw/n, b.Min.X+(x+1)*bw/n
				xEnd, xStep := max(x1, x0+1), max(1, (x1-x0)/4)
				var r, g, bl, cnt uint32
				for yy := y0; yy < yEnd; yy += yStep {
					for xx := x0; xx < xEnd; xx += xStep {
						cr, cg, cb, _ := img.At(xx, yy).RGBA()
						r, g, bl, cnt = r+cr>>8, g+cg>>8, bl+cb>>8, cnt+1
					}
				}
				o := (y*n + x) * 4
				pix[o], pix[o+1], pix[o+2], pix[o+3] = uint8(r/cnt), uint8(g/cnt), uint8(bl/cnt), 255
			}
		}
	}
	return out
}

// coverPalette is a cover's colors: up to three hues that cover much of
// it, the first the most, with where the first two sit on it (0 to 1
// across and down); how much of it is colored at all, from 0 for black,
// white and gray to 1; and how light it is.
type coverPalette struct {
	c1, c2, c3 ui.Color
	p1, p2     [2]float32
	vivid      float64
	lightness  float64
}

// paletteOf returns img's palette. Black shadows, however warm, count as
// gray, and faces weigh little, so that a portrait in black on white stays
// gray rather than turning brown; a cover with little color keeps its own
// grays, light above and dark below.
func paletteOf(img image.Image) coverPalette {
	const n = 28
	small := shrink(img, n)
	tot := float64(n * n)
	const buckets = 18
	var weight [buckets]float64
	var sumRGB [buckets][3]float64
	var sumPos [buckets][2]float64
	var gray, top, foot [3]float64
	var light, colored, neutral float64
	for y := range n {
		for x := range n {
			i := (y*n + x) * 4
			r, g, b := float64(small.Pix[i])/255, float64(small.Pix[i+1])/255, float64(small.Pix[i+2])/255
			gray[0], gray[1], gray[2] = gray[0]+r, gray[1]+g, gray[2]+b
			half := &top
			if y >= n/2 {
				half = &foot
			}
			half[0], half[1], half[2] = half[0]+r, half[1]+g, half[2]+b
			h, s, v := hsv(r, g, b)
			light += v
			// Chroma, not HSV's saturation, which runs high in the dark: a
			// black suit, RGB(44, 24, 19), has 0.57 of it but 0.1 of chroma.
			ch := math.Max(r, math.Max(g, b)) - math.Min(r, math.Min(g, b))
			if ch < 0.085 || v < 0.15 || v < 0.26 && ch < 0.16 && (h < 38 || h > 340) {
				neutral++
				continue
			}
			w := math.Pow(ch, 0.9) * math.Pow(s, 0.6)
			if h >= 4 && h <= 34 && ch < 0.36 && s < 0.56 {
				w *= 0.22 // skin
			}
			colored += w
			k := int(h/360*buckets) % buckets
			weight[k] += w
			sumRGB[k][0], sumRGB[k][1], sumRGB[k][2] = sumRGB[k][0]+r*w, sumRGB[k][1]+g*w, sumRGB[k][2]+b*w
			sumPos[k][0] += (float64(x) + 0.5) / n * w
			sumPos[k][1] += (float64(y) + 0.5) / n * w
		}
	}
	mean := func(c [3]float64, of float64) ui.Color {
		return ui.RGB(uint8(c[0]/of*255), uint8(c[1]/of*255), uint8(c[2]/of*255))
	}
	grayCol := mean(gray, tot)
	vivid := min(1, max(0, (colored/tot-0.012)/0.025))
	if neutral/tot > 0.78 && colored/tot < 0.03 {
		vivid *= 0.25
	}
	pal := coverPalette{
		c1: mean(top, tot/2), c2: mean(foot, tot/2), c3: grayCol,
		p1: [2]float32{0.3, 0.25}, p2: [2]float32{0.6, 0.75},
		vivid: vivid, lightness: light / tot,
	}

	// The hues, each with its neighbors', as far apart as two buckets.
	var score [buckets]float64
	for k := range buckets {
		score[k] = weight[k] + 0.35*(weight[(k+buckets-1)%buckets]+weight[(k+1)%buckets])
	}
	var picks []int
	for range 3 {
		best := -1
	bucket:
		for k := range buckets {
			for _, p := range picks {
				if d := (k - p + buckets) % buckets; d < 2 || d > buckets-2 {
					continue bucket
				}
			}
			if best < 0 || score[k] > score[best] {
				best = k
			}
		}
		if best < 0 || weight[best] <= 0.15 {
			break
		}
		picks = append(picks, best)
	}
	if len(picks) == 0 || vivid <= 0.05 {
		return pal
	}
	// hue is bucket k's color, toward the gray as the cover has less color,
	// and where it sits.
	hue := func(k int) (ui.Color, [2]float32) {
		prev, next := (k+buckets-1)%buckets, (k+1)%buckets
		w := weight[k] + 0.5*(weight[prev]+weight[next])
		at := func(s [][2]float64, i int) float64 { return (s[k][i] + 0.5*(s[prev][i]+s[next][i])) / w }
		var c [3]float64
		for i := range 3 {
			m := gray[i] / tot
			c[i] = m + ((sumRGB[k][i]+0.5*(sumRGB[prev][i]+sumRGB[next][i]))/w-m)*vivid
		}
		return ui.RGB(uint8(c[0]*255+0.5), uint8(c[1]*255+0.5), uint8(c[2]*255+0.5)), [2]float32{float32(at(sumPos[:], 0)), float32(at(sumPos[:], 1))}
	}
	pal.c1, pal.p1 = hue(picks[0])
	pal.c2, pal.p2 = pal.c1, [2]float32{1 - pal.p1[0], 1 - pal.p1[1]}
	if len(picks) >= 2 && score[picks[1]] >= score[picks[0]]*0.18 {
		pal.c2, pal.p2 = hue(picks[1])
	}
	pal.c3 = pal.c1.Mix(pal.c2, 0.5)
	if len(picks) >= 3 && score[picks[2]] >= score[picks[0]]*0.15 {
		pal.c3, _ = hue(picks[2])
	}
	return pal
}

// tintPalette is the palette of a cover of one color, tint.
func tintPalette(tint ui.Color) coverPalette {
	_, s, v := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	vivid := 0.0
	if s > 0.12 {
		vivid = 1
	}
	return coverPalette{c1: tint, c2: tint, c3: tint, p1: [2]float32{0.3, 0.25}, p2: [2]float32{0.6, 0.75}, vivid: vivid, lightness: v}
}

func hsv(r, g, b float64) (h, s, v float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	v = mx
	if mx == 0 {
		return 0, 0, 0
	}
	s = (mx - mn) / mx
	d := mx - mn
	switch {
	case d == 0:
		h = 0
	case mx == r:
		h = math.Mod((g-b)/d, 6) * 60
	case mx == g:
		h = ((b-r)/d + 2) * 60
	default:
		h = ((r-g)/d + 4) * 60
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}

// blurImage returns img shrunk and blurred, more saturated, to fill a
// backdrop behind what plays, scaled up as smooth as it is.
func blurImage(img image.Image) *image.RGBA {
	const n = 48
	small := shrink(img, n)
	px := make([][3]float64, n*n)
	for i := range px {
		r, g, b := float64(small.Pix[4*i]), float64(small.Pix[4*i+1]), float64(small.Pix[4*i+2])
		// More saturated, as light through colored glass.
		l := 0.3*r + 0.59*g + 0.11*b
		px[i] = [3]float64{l + (r-l)*1.5, l + (g-l)*1.5, l + (b-l)*1.5}
	}
	tmp := make([][3]float64, n*n)
	for range 3 {
		boxBlur(px, tmp, n, 5)
	}
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for i, p := range px {
		for c := range 3 {
			out.Pix[4*i+c] = uint8(math.Max(0, math.Min(255, p[c])))
		}
		out.Pix[4*i+3] = 255
	}
	return out
}

// boxBlur blurs px of n×n pixels by a box of radius r, across then down,
// clamping at the edges.
func boxBlur(px, tmp [][3]float64, n, r int) {
	inv := 1.0 / float64(2*r+1)
	for y := range n {
		row := px[y*n : y*n+n]
		dst := tmp[y*n : y*n+n]
		s := [3]float64{row[0][0] * float64(r+1), row[0][1] * float64(r+1), row[0][2] * float64(r+1)}
		for k := 1; k <= r; k++ {
			p := row[min(n-1, k)]
			s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
		}
		for x := range n {
			dst[x] = [3]float64{s[0] * inv, s[1] * inv, s[2] * inv}
			add := row[min(n-1, x+r+1)]
			sub := row[max(0, x-r)]
			s[0] += add[0] - sub[0]
			s[1] += add[1] - sub[1]
			s[2] += add[2] - sub[2]
		}
	}
	for x := range n {
		p0 := tmp[x]
		s := [3]float64{p0[0] * float64(r+1), p0[1] * float64(r+1), p0[2] * float64(r+1)}
		for k := 1; k <= r; k++ {
			p := tmp[min(n-1, k)*n+x]
			s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
		}
		for y := range n {
			px[y*n+x] = [3]float64{s[0] * inv, s[1] * inv, s[2] * inv}
			add := tmp[min(n-1, y+r+1)*n+x]
			sub := tmp[max(0, y-r)*n+x]
			s[0] += add[0] - sub[0]
			s[1] += add[1] - sub[1]
			s[2] += add[2] - sub[2]
		}
	}
}
