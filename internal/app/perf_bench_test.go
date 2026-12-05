package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"vinyl/internal/spotify"
)

func benchPlaylist(n int) []spotify.Track {
	tracks := make([]spotify.Track, n)
	for i := range tracks {
		name := fmt.Sprintf("Track Title %d 晴天", i)
		artist := "Various Artists"
		album := fmt.Sprintf("Album Collection %d", i%100)
		if i%50 == 0 {
			name = fmt.Sprintf("Under the Weather %d", i)
			artist = "Jay Chou"
			album = "叶惠美"
		}
		tracks[i] = spotify.Track{
			ID:       fmt.Sprintf("id-%d", i),
			Name:     name,
			Artists:  []spotify.Artist{{ID: "a", Name: artist}},
			Album:    spotify.Album{ID: "al", Name: album},
			Duration: int64(180000 + (i%120)*1000),
		}
	}
	return tracks
}

func benchCoverYCbCr(b *testing.B) image.Image {
	b.Helper()
	src := image.NewRGBA(image.Rect(0, 0, 640, 640))
	for y := range 640 {
		for x := range 640 {
			src.SetRGBA(x, y, color.RGBA{uint8(x * 255 / 640), uint8(y * 255 / 640), uint8((x + y) * 255 / 1280), 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 90}); err != nil {
		b.Fatal(err)
	}
	img, err := jpeg.Decode(&buf)
	if err != nil {
		b.Fatal(err)
	}
	return img
}

func BenchmarkPlaylistOrderWarm(b *testing.B) {
	tracks := benchPlaylist(5000)
	b.Run("FilterOnly", func(b *testing.B) {
		a := newTestApp()
		a.plFilter = "jay"
		a.plSort = sortNone
		_ = a.playlistOrder(tracks)
		b.ResetTimer()
		for range b.N {
			_ = a.playlistOrder(tracks)
		}
	})
	b.Run("FilterAndSort", func(b *testing.B) {
		a := newTestApp()
		a.plFilter = "jay"
		a.plSort = sortTitle
		_ = a.playlistOrder(tracks)
		b.ResetTimer()
		for range b.N {
			_ = a.playlistOrder(tracks)
		}
	})
}

func BenchmarkFilterTracksCold(b *testing.B) {
	tracks := benchPlaylist(5000)
	b.ResetTimer()
	for range b.N {
		_ = filterTracks(tracks, "jay chou")
	}
}

func BenchmarkArtworkShrinkYCbCr(b *testing.B) {
	img := benchCoverYCbCr(b)
	b.ResetTimer()
	for range b.N {
		_ = shrink(img, 48)
	}
}

func BenchmarkArtworkBlurImage(b *testing.B) {
	img := benchCoverYCbCr(b)
	b.ResetTimer()
	for range b.N {
		_ = blurImage(img)
	}
}

func BenchmarkArtworkPaletteOf(b *testing.B) {
	img := benchCoverYCbCr(b)
	b.ResetTimer()
	for range b.N {
		_ = paletteOf(img)
	}
}
