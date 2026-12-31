package player

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

// videoPlayer sets up a player as licensed does, but for songs that have
// music videos, which play in a Web of their own, with no page either:
// tracks 1 and 2, the first loaded and playing. It returns what the player
// posts, the player, and the videos it resolved.
func videoPlayer(t *testing.T, licence http.HandlerFunc, tracks ...spotify.Track) (chan func(), *Player, func() []string) {
	t.Helper()
	srv := httptest.NewServer(licence)
	origin, res, resVideo := licenseOrigin, resolve, resolveVideo
	licenseOrigin = srv.URL
	resolve = func(uri string) (*spotify.Media, error) {
		return &spotify.Media{Manifest: "#EXTM3U\nhttps://cdn.test/a.mp4\n", Duration: 3 * time.Minute, Video: "video of " + uri}, nil
	}
	var mu sync.Mutex
	var videos []string
	resolveVideo = func(id string) (*spotify.Video, error) {
		mu.Lock()
		videos = append(videos, id)
		mu.Unlock()
		return &spotify.Video{
			Master:    "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\np1.m3u8\n",
			Playlists: map[string]string{"p1.m3u8": "#EXTM3U\n#EXTINF:4.000,\nhttps://video.test/1/0.mp4\n#EXT-X-ENDLIST\n"},
			Duration:  4 * time.Minute,
			License:   "/widevine-license/v1/video/license",
		}, nil
	}
	spotify.SetIdentity(spotify.Identity{Token: "old", Expires: time.Now().Add(time.Hour)})
	t.Cleanup(func() {
		srv.Close()
		licenseOrigin, resolve, resolveVideo = origin, res, resVideo
		spotify.SetIdentity(spotify.Identity{})
	})
	web := func() *Web {
		return &Web{addr: "127.0.0.1:1", cmds: make(chan string, 256), vol: make(chan float64, 1), outs: map[int]*webOut{}}
	}
	ch := make(chan func(), 16)
	p := New(func(fn func()) { ch <- fn })
	p.Web = web()
	p.NewVideo = func() (*Web, error) { return web(), nil }
	if tracks == nil {
		tracks = []spotify.Track{{ID: "1"}, {ID: "2"}}
	}
	p.PlayQueue(tracks, 0)
	until(t, ch, func() bool { return p.out != nil })
	if p.out == nil || p.ShowsVideo() || !p.HasVideo() {
		t.Fatal("the song did not load")
	}
	return ch, p, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(videos)
	}
}

// until runs what the player posts until done.
func until(t *testing.T, ch chan func(), done func() bool) {
	t.Helper()
	for !done() {
		next(t, ch)
	}
}

// sent returns what w asked its page to do since last asked.
func sent(w *Web) []string {
	var cmds []string
	for {
		select {
		case c := <-w.cmds:
			cmds = append(cmds, c)
		default:
			return cmds
		}
	}
}

// ask asks w what its page would, and returns the answer.
func ask(w *Web, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, httptest.NewRequest(method, "http://"+w.addr+path, strings.NewReader(body)))
	return rec
}

// Turned on, the music video plays from where the song is, in the video's
// page, and the progress runs to the video's end; turned off, the song
// plays on from where the video is.
func TestVideoPicksUpWhereTheSongIs(t *testing.T) {
	ch, p, _ := videoPlayer(t, func(http.ResponseWriter, *http.Request) {})
	p.out.Seek(30 * time.Second)
	p.SetVideo(true)
	until(t, ch, p.ShowsVideo)
	if !p.ShowsVideo() || p.Video == nil || p.out != Output(p.Video.out(1)) {
		t.Fatal("the video does not play")
	}
	if p.Position() != 30*time.Second || p.Duration() != 4*time.Minute {
		t.Fatalf("video at %v of %v", p.Position(), p.Duration())
	}
	if cmds := sent(p.Video); !slices.Contains(cmds, "vinyl.seek(1,30.000)") || !slices.Contains(cmds, "vinyl.play(1,1)") {
		t.Fatalf("the video's page was asked %q", cmds)
	}
	p.out.Seek(50 * time.Second)
	p.SetVideo(false)
	if p.ShowsVideo() || p.out != Output(p.Web.out(2)) || p.Position() != 50*time.Second || p.Duration() != 0 {
		t.Fatalf("song: video %v, at %v of %v", p.ShowsVideo(), p.Position(), p.Duration())
	}
}

// A music video that cannot play gives way to the song, from where it was,
// saying so; the queue doesn't skip on, as for a song that cannot play.
func TestVideoThatFailsGivesWayToTheSong(t *testing.T) {
	ch, p, _ := videoPlayer(t, func(http.ResponseWriter, *http.Request) {})
	p.SetVideo(true)
	until(t, ch, p.ShowsVideo)
	p.out.Seek(42 * time.Second)
	ask(p.Video, http.MethodPost, "/event", `{"gen":1,"type":"error","msg":"keySystemError keySystemLicenseRequestFailed http=403"}`)
	until(t, ch, func() bool { return !p.ShowsVideo() })
	if p.Current().ID != "1" || p.ShowsVideo() || p.VideoOn() || !p.Playing() {
		t.Fatalf("track %s, video %v, on %v, playing %v", p.Current().ID, p.ShowsVideo(), p.VideoOn(), p.Playing())
	}
	if p.Err() != "MV 暂时无法播放" || p.Position() != 42*time.Second {
		t.Fatalf("err %q, at %v", p.Err(), p.Position())
	}
}

// Locking during a video lookup used to let its late answer replace the background audio.
func TestVideoBackgroundDuringSwitch(t *testing.T) {
	ch, p, _ := videoPlayer(t, func(http.ResponseWriter, *http.Request) {}, spotify.Track{ID: "1", Duration: 236000})
	song := p.out
	p.SetVideo(true)
	p.SetVideoBackground(true)
	next(t, ch)
	if p.out != song || !p.Playing() || !p.VideoOn() || p.Video != nil {
		t.Fatal("an outstanding video request interrupted the song")
	}
	p.SetVideoBackground(false)
	p.out.Seek(30 * time.Second)
	until(t, ch, p.ShowsVideo)
	if p.Position() != 32*time.Second || p.SongPosition() != 30*time.Second {
		t.Fatalf("foreground at %v, song at %v", p.Position(), p.SongPosition())
	}
	p.out.Seek(52 * time.Second)
	p.SetVideoBackground(true)
	if p.ShowsVideo() || !p.Playing() || p.Position() != 50*time.Second {
		t.Fatalf("background playing %v at %v", p.Playing(), p.Position())
	}
	p.SetPlaying(false)
	p.SetVideoBackground(false)
	until(t, ch, p.ShowsVideo)
	if p.Playing() || p.Position() != 52*time.Second {
		t.Fatalf("unlocked playing %v at %v", p.Playing(), p.Position())
	}
}

// A missing video key system used to stop playback even when the audio worked.
func TestVideoNoEMEPlaysAudio(t *testing.T) {
	ch, p, _ := videoPlayer(t, func(http.ResponseWriter, *http.Request) {})
	p.NewVideo = func() (*Web, error) { return NewVideoPage(func(string) {}) }
	defer p.closeVideo()
	p.SetVideo(true)
	until(t, ch, p.ShowsVideo)
	ask(p.Video, http.MethodPost, "/event", `{"gen":1,"type":"error","msg":"keySystemError keySystemNoEME"}`)
	next(t, ch)
	if p.VideoOn() || !p.Playing() || p.out != Output(p.Web.out(2)) || p.Current().ID != "1" {
		t.Fatal("the audio did not take over after DRM was denied")
	}
	ask(p.Web, http.MethodPost, "/event", `{"gen":2,"type":"error","msg":"keySystemError keySystemNoEME"}`)
	next(t, ch)
	if p.Playing() || p.Current().ID != "1" || p.VideoUnavailable() {
		t.Fatal("the audio also lacked EME but playback did not stop on this track")
	}
}

// The phone page must receive its video commands, and a crashed renderer must be replaced on retry.
func TestVideoPageOnPhone(t *testing.T) {
	ch, p, _ := videoPlayer(t, func(http.ResponseWriter, *http.Request) {})
	var page string
	p.NewVideo = func() (*Web, error) { return NewVideoPage(func(address string) { page = address }) }
	defer p.closeVideo()
	p.SetVideo(true)
	until(t, ch, p.ShowsVideo)
	u, err := url.Parse(page)
	if err != nil || u.Query().Get("video") != "1" || u.Query().Get("ks") != keySystem {
		t.Fatal("the phone did not open a video page")
	}
	r := httptest.NewRequest(http.MethodGet, "http://"+u.Host+"/commands", nil)
	r.Header.Set("X-Vinyl-Key", strings.TrimPrefix(u.Fragment, "control="))
	response := httptest.NewRecorder()
	p.Video.ServeHTTP(response, r)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "vinyl.") {
		t.Fatal("the video page could not receive playback commands")
	}
	p.VideoPageFailed()
	if page != "" || p.Video != nil || p.ShowsVideo() || !p.Playing() {
		t.Fatal("the broken page was kept or the song stopped")
	}
	p.SetVideo(true)
	until(t, ch, p.ShowsVideo)
	if page == "" || page == u.String() {
		t.Fatal("retry did not get a fresh page")
	}
}

// The video's page gets its playlists, their segments pointed at the
// server, and its licence comes from where the manifest says, not where a
// song's does.
func TestVideoPageGetsItsPlaylistsAndLicence(t *testing.T) {
	var paths []string
	ch, p, _ := videoPlayer(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Write([]byte("licence"))
	})
	p.SetVideo(true)
	until(t, ch, p.ShowsVideo)
	if r := ask(p.Video, http.MethodGet, "/m/1/track.m3u8", ""); r.Code != 200 || !strings.Contains(r.Body.String(), "\np1.m3u8\n") {
		t.Fatalf("master: %d %q", r.Code, r.Body)
	}
	if r := ask(p.Video, http.MethodGet, "/m/1/p1.m3u8", ""); r.Code != 200 || !strings.Contains(r.Body.String(), "\n/m/1/0\n") {
		t.Fatalf("playlist: %d %q", r.Code, r.Body)
	}
	if r := ask(p.Video, http.MethodPost, "/license?gen=1", "challenge"); r.Code != 200 || r.Body.String() != "licence" {
		t.Fatalf("licence: %d %q", r.Code, r.Body)
	}
	if len(paths) != 1 || paths[0] != "/widevine-license/v1/video/license" {
		t.Fatalf("licence asked of %q", paths)
	}
}

// A licence the video's page asks for late, the video closed as the song
// took its place, isn't asked of Spotify: once, it went to the song's
// licence address, which turned the video's request down (400), one more
// request on an account Spotify was throttling.
func TestClosedVideoAsksNoLicence(t *testing.T) {
	var asked int
	ch, p, _ := videoPlayer(t, func(http.ResponseWriter, *http.Request) { asked++ })
	host := licenseHost
	licenseHost = licenseOrigin
	defer func() { licenseHost = host }()
	p.SetVideo(true)
	until(t, ch, p.ShowsVideo)
	p.SetVideo(false)
	for i := 0; p.Video.out(1) != nil; i++ {
		if i > 100 {
			t.Fatal("the video did not close")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if r := ask(p.Video, http.MethodPost, "/license?gen=1", "challenge"); r.Code != http.StatusGone || asked != 0 {
		t.Fatalf("answered %d, Spotify asked %d times", r.Code, asked)
	}
}

// With music videos on, the next track plays its video too.
func TestVideoGoesOnWithTheNextTrack(t *testing.T) {
	ch, p, videos := videoPlayer(t, func(http.ResponseWriter, *http.Request) {})
	p.SetVideo(true)
	until(t, ch, p.ShowsVideo)
	p.Next()
	until(t, ch, func() bool { return !p.Loading() })
	if p.Current().ID != "2" || !p.ShowsVideo() || p.out != Output(p.Video.out(2)) {
		t.Fatalf("track %s, video %v", p.Current().ID, p.ShowsVideo())
	}
	if v := videos(); len(v) != 2 || v[1] != "video of "+(&spotify.Track{ID: "2"}).URI() {
		t.Fatalf("videos resolved: %q", v)
	}
}

// A music video a few seconds longer than its song is taken to open with
// half of them: it picks up that much further on than the song is, back to
// the song the song plays on that much less far, and the lyrics follow the
// song. A lead the listener set goes first.
func TestVideoRunsAheadOfTheSong(t *testing.T) {
	// Four seconds shorter than its video.
	ch, p, _ := videoPlayer(t, func(http.ResponseWriter, *http.Request) {}, spotify.Track{ID: "1", Duration: 236000}, spotify.Track{ID: "2"})
	p.out.Seek(30 * time.Second)
	p.SetVideo(true)
	until(t, ch, p.ShowsVideo)
	if p.VideoLead() != 2*time.Second || p.Position() != 32*time.Second || p.SongPosition() != 30*time.Second {
		t.Fatalf("video ahead by %v, at %v, the song at %v", p.VideoLead(), p.Position(), p.SongPosition())
	}
	if cmds := sent(p.Video); !slices.Contains(cmds, "vinyl.seek(1,32.000)") {
		t.Fatalf("the video's page was asked %q", cmds)
	}
	p.Leads = func(id string) (time.Duration, bool) { return 6 * time.Second, id == "1" }
	if p.VideoLead() != 6*time.Second || p.SongPosition() != 26*time.Second {
		t.Fatalf("the listener's lead: ahead by %v, the song at %v", p.VideoLead(), p.SongPosition())
	}
	p.out.Seek(50 * time.Second)
	p.SetVideo(false)
	if p.ShowsVideo() || p.Position() != 44*time.Second || p.SongPosition() != 44*time.Second || p.VideoLead() != 0 {
		t.Fatalf("song: video %v, at %v", p.ShowsVideo(), p.Position())
	}
}

// Only a video a few seconds longer than its song is taken to open with
// some of them, half.
func TestLeadGuess(t *testing.T) {
	song := &spotify.Track{Duration: 170000}
	for _, c := range []struct{ video, want time.Duration }{
		{172900 * time.Millisecond, 1450 * time.Millisecond},
		{180 * time.Second, 5 * time.Second},
		{170 * time.Second, 0},
		{165 * time.Second, 0},
		{200 * time.Second, 0},
	} {
		if got := leadGuess(song, &spotify.Video{Duration: c.video}); got != c.want {
			t.Errorf("a video of %v: %v ahead, want %v", c.video, got, c.want)
		}
	}
	if got := leadGuess(&spotify.Track{}, &spotify.Video{Duration: 3 * time.Second}); got != 0 {
		t.Errorf("a song of no known length: %v ahead", got)
	}
}

// Turned on for the track about to play, music videos leave the one
// playing as it plays, its video not loaded; the next one's video plays.
func TestVideoNextLeavesTheTrackPlaying(t *testing.T) {
	ch, p, videos := videoPlayer(t, func(http.ResponseWriter, *http.Request) {})
	song := p.out
	p.VideoNext()
	if p.out != song || p.ShowsVideo() || !p.VideoOn() || len(videos()) != 0 {
		t.Fatalf("the song playing: video %v, on %v, videos loaded %q", p.ShowsVideo(), p.VideoOn(), videos())
	}
	p.PlayQueue([]spotify.Track{{ID: "3"}}, 0)
	until(t, ch, p.ShowsVideo)
	if !p.ShowsVideo() || len(videos()) != 1 {
		t.Fatalf("the next track: video %v, videos loaded %q", p.ShowsVideo(), videos())
	}
}

// The music videos' page is let go a while after it last showed one, and made
// again for the next: it stayed until Vinyl quit. Paused in it, a video goes
// on from where it was.
func TestVideoPageIsLetGo(t *testing.T) {
	type wait struct {
		after time.Duration
		over  func()
	}
	old := afterFunc
	var waits []wait
	afterFunc = func(d time.Duration, fn func()) { waits = append(waits, wait{d, fn}) }
	defer func() { afterFunc = old }()
	ch, p, _ := videoPlayer(t, func(http.ResponseWriter, *http.Request) {})
	over := func(after time.Duration) {
		t.Helper()
		if len(waits) == 0 || waits[len(waits)-1].after != after {
			t.Fatalf("waits %v, want the last of %v", waits, after)
		}
		waits[len(waits)-1].over()
		next(t, ch)
	}

	p.SetVideo(true)
	until(t, ch, p.ShowsVideo)
	page := p.Video
	p.SetVideo(false)
	p.SetVideo(true) // back to it before the wait is over
	until(t, ch, p.ShowsVideo)
	for _, w := range waits {
		w.over()
		next(t, ch)
	}
	if p.Video != page || !p.ShowsVideo() {
		t.Fatal("a wait from before took the page of the video playing")
	}

	p.out.Seek(42 * time.Second)
	p.out.Pause()
	p.playing = false
	p.sync()
	over(5 * time.Minute)
	if p.Video != nil || p.ShowsVideo() || p.Position() != 42*time.Second {
		t.Fatalf("paused long: page kept %v, at %v", p.Video != nil, p.Position())
	}
	p.TogglePlay()
	until(t, ch, p.ShowsVideo)
	if p.Position() != 42*time.Second || !p.Playing() {
		t.Fatalf("played on at %v, playing %v", p.Position(), p.Playing())
	}

	p.SetVideo(false)
	over(videoSpare)
	if p.Video != nil || !p.Playing() || p.out == nil {
		t.Fatalf("song on: page kept %v, playing %v", p.Video != nil, p.Playing())
	}
}
