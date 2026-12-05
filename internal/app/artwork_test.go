package app

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"testing"
	"time"
)

// An animated WebP cover, as some playlists have, shows its first frame,
// in the bitmap too, which decodes its data again once it drops its pixels.
func TestAnimatedWebPCover(t *testing.T) {
	b, err := os.ReadFile("testdata/animated.webp")
	if err != nil {
		t.Fatal(err)
	}
	bmp, img, err := decodeArt(b, 0)
	if err != nil {
		t.Fatal(err)
	}
	if r := img.Bounds(); r.Dx() != 24 || r.Dy() != 24 {
		t.Errorf("first frame is %v, want 24×24", r)
	}
	if w, h := bmp.Size(); w != 24 || h != 24 {
		t.Errorf("bitmap is %d×%d, want 24×24", w, h)
	}
}

// A cover larger than the size asked for is shrunk to it, keeping its
// shape, and so is the bitmap; one with transparency stays as it is.
func TestCoverShrunkToSizeAsked(t *testing.T) {
	encode := func(img image.Image, enc func(io.Writer, image.Image) error) []byte {
		var buf bytes.Buffer
		if err := enc(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	photo := image.NewRGBA(image.Rect(0, 0, 640, 480))
	draw.Draw(photo, photo.Bounds(), image.NewUniform(color.RGBA{200, 40, 60, 255}), image.Point{}, draw.Src)
	b := encode(photo, func(w io.Writer, m image.Image) error { return jpeg.Encode(w, m, nil) })
	bmp, img, err := decodeArt(b, 400)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := bmp.Size(); w != 400 || h != 300 || img.Bounds().Dx() != 400 {
		t.Errorf("shrunk to %d×%d (image %v), want 400×300", w, h, img.Bounds())
	}
	if bmp, _, _ := decodeArt(b, 800); bmp == nil {
		t.Fatal("no bitmap")
	} else if w, _ := bmp.Size(); w != 640 {
		t.Errorf("enlarged to %d, want it left at 640", w)
	}
	clear := image.NewNRGBA(image.Rect(0, 0, 640, 640))
	bmp, _, err = decodeArt(encode(clear, png.Encode), 400)
	if err != nil {
		t.Fatal(err)
	}
	if w, _ := bmp.Size(); w != 640 {
		t.Errorf("transparent cover shrunk to %d", w)
	}
}

// Covers not asked for in a while go, so that a long session does not
// keep every cover it showed; the ones still showing stay.
func TestArtCacheDropsUnusedCovers(t *testing.T) {
	now := time.Unix(1e9, 0)
	c := newArtCache(func(func()) {})
	c.now, c.swept = func() time.Time { return now }, now
	c.art["shown"] = &artwork{used: now}
	c.art["gone"] = &artwork{used: now}
	for range 6 {
		now = now.Add(time.Minute)
		c.get("shown", false)
	}
	if _, ok := c.art["gone"]; ok {
		t.Error("kept a cover not asked for in 6 minutes")
	}
	if _, ok := c.art["shown"]; !ok {
		t.Error("dropped a cover asked for every minute")
	}
}

// shrink matches generic At().RGBA() sampling across RGBA, NRGBA (with alpha)
// and YCbCr images, and blurImage preserves dimensions with opaque pixels.
func TestShrinkAndBlurConcreteTypes(t *testing.T) {
	type genericImg struct{ image.Image }
	rgba := image.NewRGBA(image.Rect(0, 0, 96, 96))
	nrgba := image.NewNRGBA(image.Rect(0, 0, 96, 96))
	for y := range 96 {
		for x := range 96 {
			rgba.SetRGBA(x, y, color.RGBA{uint8(x * 2), uint8(y * 2), 100, 255})
			nrgba.SetNRGBA(x, y, color.NRGBA{uint8(x * 2), uint8(y * 2), 100, uint8(128 + (x+y)%128)})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, rgba, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	ycbcr, err := jpeg.Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	for name, img := range map[string]image.Image{"rgba": rgba, "nrgba": nrgba, "ycbcr": ycbcr} {
		got := shrink(img, 24)
		want := shrink(genericImg{img}, 24)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("%s: shrink diverged from generic At().RGBA()", name)
		}
	}
	blurred := blurImage(ycbcr)
	if r := blurred.Bounds(); r.Dx() != 48 || r.Dy() != 48 {
		t.Fatalf("blurImage bounds = %v, want 48x48", r)
	}
	if blurred.Pix[3] != 255 {
		t.Errorf("blurImage alpha = %d, want 255", blurred.Pix[3])
	}
}

// artCache evicts least-recently-used covers once it exceeds artMaxEntries.
func TestArtCacheLRUCap(t *testing.T) {
	c := newArtCache(func(func()) {})
	base := time.Unix(1e9, 0)
	for i := range artMaxEntries + 20 {
		key := "k-" + string(rune('a'+i%26)) + "-" + time.Duration(i).String()
		c.art[key] = &artwork{used: base.Add(time.Duration(i) * time.Second)}
	}
	c.evictLRU()
	if len(c.art) != artMaxEntries {
		t.Fatalf("len(c.art) = %d, want %d", len(c.art), artMaxEntries)
	}
}
