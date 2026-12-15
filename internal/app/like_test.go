package app

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func TestLikeFromPlayerBar(t *testing.T) {
	calls := make(chan bool, 4)
	likeSong = func(id string, like bool) error { calls <- like; return nil }
	defer func() { likeSong = spotify.Like }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &spotify.Profile{UserID: "1", Nickname: "小明"}
	tr := spotify.Track{ID: "7", Name: "宝船", Artists: []spotify.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]spotify.Track{tr})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("喜欢"); err != nil {
		t.Fatal(err)
	}
	if !a.liked["7"] {
		t.Fatal("the heart did not fill at once")
	}
	if like := <-calls; !like {
		t.Error("asked Spotify to unlike")
	}
	tt.Frame()
	if err := tt.Click("取消喜欢"); err != nil {
		t.Fatal(err)
	}
	if a.liked["7"] {
		t.Error("still liked after unliking")
	}
	if like := <-calls; like {
		t.Error("asked Spotify to like again")
	}
}

// With NM_FRAMES set to a directory, saves the like burst at moments after
// the click there, side by side, to look at.
func TestLikeBurstFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	likeSong = func(string, bool) error { return nil }
	defer func() { likeSong = spotify.Like }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &spotify.Profile{UserID: "1"}
	tr := spotify.Track{ID: "7", Name: "宝船", Duration: 200000}
	a.pl.Cue([]spotify.Track{tr})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(true)
	tt.Advance(time.Second)
	tt.Frame()
	r, ok := tt.Find("喜欢")
	if !ok {
		t.Fatal("no heart")
	}
	tt.Click("喜欢")
	moments := []time.Duration{0, 60, 120, 200, 300, 420, 600}
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 1200
	cell := int(90 * scale)
	strip := image.NewRGBA(image.Rect(0, 0, cell*len(moments), cell))
	at := time.Duration(0)
	for i, m := range moments {
		tt.Advance(m*time.Millisecond - at)
		at = m * time.Millisecond
		tt.Frame()
		img := tt.Image()
		cx, cy := int((r.X+r.W/2)*scale), int((r.Y+r.H/2)*scale)
		draw.Draw(strip, image.Rect(i*cell, 0, (i+1)*cell, cell), img, image.Pt(cx-cell/2, cy-cell/2), draw.Src)
	}
	f, _ := os.Create(filepath.Join(dir, "burst.png"))
	defer f.Close()
	png.Encode(f, strip)
}

// With NM_FRAMES set, saves the lyrics stage at moments through a line.
func TestStageFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	a := newTestApp()
	a.settings = defaultSettings()
	tr := spotify.Track{ID: "7", Name: "海屿你", Artists: []spotify.Artist{{Name: "马也_Crabbit"}}, Duration: 200000}
	a.pl.Cue([]spotify.Track{tr})
	a.pl.SetLyrics(lyrics.Build("[00:13.00]我从不主动示弱\n[00:30.56]曾经的那些发生过的开心和难过",
		"[00:13.00]I never show weakness first\n[00:30.56]The joy and sorrow that once happened",
		`[13010,4780](13010,660,0)从(13670,670,0)不(14340,30,0) (14370,480,0)主(14850,610,0)动(15460,30,0) (15490,330,0)示(15820,1070,0)弱
[17790,1770](17790,170,0)我(17960,450,0)们(18410,290,0)的(18700,470,0)过(19170,390,0)去
[30560,6580](30560,220,0)曾(30780,430,0)经(31210,340,0)的(31550,350,0)那(31900,470,0)些(32370,400,0)发(32770,320,0)生(33090,470,0)过(33560,30,0) (33590,210,0)的(33800,550,0)开(34350,250,0)心(34600,360,0)和(34960,640,0)难(35600,1500,0)过`))
	a.nowPlaying, a.npPane = true, paneStage
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(true)
	tt.Advance(time.Second)
	moments := []time.Duration{12900, 13300, 13800, 14600, 15900, 17300, 17900, 18500, 26000}
	img := tt.Image()
	cw, ch := img.Bounds().Dx()/3, img.Bounds().Dy()/3
	grid := image.NewRGBA(image.Rect(0, 0, cw*3, ch*3))
	for i, m := range moments {
		a.pl.Seek(m * time.Millisecond)
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		shot := tt.Image()
		small := image.NewRGBA(image.Rect(0, 0, cw, ch))
		for y := range ch {
			for x := range cw {
				small.Set(x, y, shot.At(x*3, y*3))
			}
		}
		draw.Draw(grid, image.Rect((i%3)*cw, (i/3)*ch, (i%3+1)*cw, (i/3+1)*ch), small, image.Point{}, draw.Src)
	}
	f, _ := os.Create(filepath.Join(dir, "stage.png"))
	defer f.Close()
	png.Encode(f, grid)
}

// With NM_FRAMES set, saves Now Playing with a real cover, to look at its
// backdrop.
func TestBackdropFrame(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	hits, err := spotify.Search("春日影 MyGO", 1)
	if err != nil || len(hits) == 0 {
		t.Fatal(err)
	}
	tr := hits[0]
	a := newTestApp()
	a.settings = defaultSettings()
	for _, size := range []int{600, 120, 96} {
		img, err := fetchImage(spotify.Sized(tr.Album.PicURL, size))
		if err != nil {
			t.Fatal(err)
		}
		pal := paletteOf(img)
		art := &artwork{bmp: ui.NewBitmap(img), tint: pal.c1, pal: &pal}
		t.Logf("palette %+v", pal)
		a.art.art[spotify.Sized(tr.Album.PicURL, size)] = art
		if size == 600 {
			bd := *art
			bd.backdrop = ui.NewBitmap(blurImage(img))
			a.art.art[spotify.Sized(tr.Album.PicURL, size)+"#backdrop"] = &bd
		}
	}
	a.pl.Cue([]spotify.Track{tr})
	a.pl.SetLyrics(lyrics.Build("[00:00.00]作词: 織田あすか\n[00:01.00]作曲: 藤田淳平(Elements Garden)\n[00:02.00]编曲: 藤田淳平(Elements Garden)\n[00:15.00]悴んだ心 ふるえる眼差し\n[00:20.00]世界で 僕は ひとりぼっちだった\n[00:25.00]散ることしか知らない春は\n[00:30.00]毎年 冷たくあしらう",
		"[00:15.00]内心满是憔悴 眼神颤抖不止\n[00:20.00]我在这世界孤独一人\n[00:25.00]在不断凋零的春季中\n[00:30.00]每年都只感受到冰冷", ""))
	a.pl.Seek(2500 * time.Millisecond)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1000, 680)
	tt.SetDark(true)
	tt.Advance(2 * time.Second)
	tt.Frame()
	f, _ := os.Create(filepath.Join(dir, "backdrop.png"))
	defer f.Close()
	png.Encode(f, tt.Image())
}

// With NM_FRAMES set, saves the progress bar's comet at moments, in Now
// Playing and in the player bar.
func TestSmokeFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	hits, err := spotify.Search("春日影 MyGO", 1)
	if err != nil || len(hits) == 0 {
		t.Fatal(err)
	}
	tr := hits[0]
	a := newTestApp()
	a.settings = defaultSettings()
	for _, size := range []int{600, 120, 96} {
		img, err := fetchImage(spotify.Sized(tr.Album.PicURL, size))
		if err != nil {
			t.Fatal(err)
		}
		pal := paletteOf(img)
		art := &artwork{bmp: ui.NewBitmap(img), tint: pal.c1, pal: &pal}
		a.art.art[spotify.Sized(tr.Album.PicURL, size)] = art
		if size == 600 {
			bd := *art
			bd.backdrop = ui.NewBitmap(blurImage(img))
			a.art.art[spotify.Sized(tr.Album.PicURL, size)+"#backdrop"] = &bd
		}
	}
	a.pl.Cue([]spotify.Track{tr})
	a.pl.SetLyrics(nil)
	a.pl.Hold(75 * time.Second)
	a.settings.Smoke = true
	shots := func(name string, dark bool) {
		tt := ui.NewTester(a.view, 1000, 680)
		tt.SetDark(dark)
		tt.Advance(2 * time.Second)
		tt.Frame()
		r, ok := tt.Find("播放进度")
		if !ok {
			t.Fatal("no progress bar")
		}
		img := tt.Image()
		scale := float32(img.Bounds().Dx()) / 1000
		frac := float32(75.0 / tr.Length().Seconds())
		cx, cy := int((r.X+r.W*frac)*scale), int((r.Y+r.H/2)*scale)
		w, h := int(200*scale), int(70*scale)
		moments := 4
		strip := image.NewRGBA(image.Rect(0, 0, w, h*moments))
		for i := range moments {
			tt.Advance(170 * time.Millisecond)
			tt.Frame()
			draw.Draw(strip, image.Rect(0, i*h, w, (i+1)*h), tt.Image(), image.Pt(cx-w*3/4, cy-h*2/3), draw.Src)
		}
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, strip)
		f.Close()
	}
	a.nowPlaying = true
	shots("smoke-np", true)
	a.nowPlaying = false
	shots("smoke-bar", false)
}

// With NM_FRAMES set, saves the player bar from the narrowest window up, including device and video track states in each language.
func TestPlayerBarWidths(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, variant := range []struct {
		locale string
		dark   bool
		scale  float32
	}{
		{locale: "zh-Hans", scale: 1},
		{locale: "zh-Hans", dark: true, scale: 2},
		{locale: "en", scale: 1.25},
		{locale: "it", dark: true, scale: 1.5},
	} {
		theme := "light"
		if variant.dark {
			theme = "dark"
		}
		name := fmt.Sprintf("%s-%s-%gx", variant.locale, theme, variant.scale)
		t.Run(name, func(t *testing.T) {
			testLanguage(t, variant.locale)
			for _, tc := range playerBarCases {
				a := playerBarTestApp(tc)
				if !tc.empty {
					a.pl.Seek(25 * time.Second)
				}
				widths := []int{880, 935, 1000, 1180}
				tt := ui.NewTester(a.view, widths[0], 600)
				tt.SetDark(variant.dark)
				tt.SetScale(variant.scale)
				var strip *image.RGBA
				y := 0
				for i, width := range widths {
					tt.SetSize(width, 600)
					img := tt.Image()
					s := float32(img.Bounds().Dx()) / float32(width)
					bar := image.Rect(int(float32(sidebarWidth)*s), int(float32(600-playerBarHeight)*s), img.Bounds().Dx(), img.Bounds().Dy())
					if i == 0 {
						strip = image.NewRGBA(image.Rect(0, 0, int(float32(1180-sidebarWidth)*s), bar.Dy()*len(widths)))
						draw.Draw(strip, strip.Bounds(), image.NewUniform(color.RGBA{60, 60, 60, 255}), image.Point{}, draw.Src)
					}
					draw.Draw(strip, image.Rect(0, y, bar.Dx(), y+bar.Dy()), img, bar.Min, draw.Src)
					y += bar.Dy()
				}
				f, err := os.Create(filepath.Join(dir, "bar-widths-"+name+"-"+tc.name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, strip); err != nil {
					f.Close()
					t.Fatal(err)
				}
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// With NM_FRAMES set, saves the volume popover open, light and dark.
func TestVolumePopoverFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		tr := spotify.Track{ID: "7", Name: "春日影", Artists: []spotify.Artist{{Name: "MyGO!!!!!"}}, Duration: 199000}
		a.pl.Cue([]spotify.Track{tr})
		a.volume = 0.63
		tt := ui.NewTester(a.view, 1000, 600)
		tt.SetDark(dark)
		tt.Frame()
		r, ok := tt.Find("音量")
		if !ok {
			t.Fatal("no volume button")
		}
		tt.Click("音量")
		tt.Advance(time.Second)
		tt.Frame()
		if !a.volumeOpen || !tt.HasText("63%") {
			t.Fatalf("popover not open: %v %q", a.volumeOpen, tt.Texts())
		}
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / 1000
		cx := int((r.X + r.W/2) * s)
		crop := image.Rect(cx-int(70*s), int((r.Y-240)*s), cx+int(70*s), int((r.Y+r.H+6)*s))
		out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(out, out.Bounds(), img, crop.Min, draw.Src)
		name := "volume-light.png"
		if dark {
			name = "volume-dark.png"
		}
		f, _ := os.Create(filepath.Join(dir, name))
		png.Encode(f, out)
		f.Close()
	}
}

// With NM_FRAMES set, saves the segmented control of the settings, light
// and dark, at twice the scale.
func TestSegmentedFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.Appearance = "light"
		a.open(route{page: pageSettings})
		tt := ui.NewTester(a.view, 1200, 640)
		tt.SetScale(2)
		tt.SetDark(dark)
		tt.Frame()
		r, ok := tt.Find("跟随系统")
		if !ok {
			t.Fatal("no segmented control")
		}
		img := tt.Image()
		crop := image.Rect(int((r.X-30)*2), int((r.Y-14)*2), int((r.X+250)*2), int((r.Y+r.H+14)*2))
		out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(out, out.Bounds(), img, crop.Min, draw.Src)
		name := "segmented-light.png"
		if dark {
			name = "segmented-dark.png"
		}
		f, _ := os.Create(filepath.Join(dir, name))
		png.Encode(f, out)
		f.Close()
	}
}

// ⌘D likes the song playing, and again unlikes it, saying so in a toast.
func TestLikeCurrent(t *testing.T) {
	likeSong = func(string, bool) error { return nil }
	defer func() { likeSong = spotify.Like }()
	a := newTestApp()
	a.pl.Cue([]spotify.Track{{ID: "7", Name: "宝船"}})
	a.profile = &spotify.Profile{UserID: "1"}
	a.likeCurrent()
	if !a.liked["7"] || a.toast != "已添加到我喜欢的音乐" {
		t.Fatalf("liked %v, toast %q", a.liked["7"], a.toast)
	}
	a.likeCurrent()
	if a.liked["7"] || a.toast != "已取消喜欢" {
		t.Fatalf("unliked: liked %v, toast %q", a.liked["7"], a.toast)
	}
}
