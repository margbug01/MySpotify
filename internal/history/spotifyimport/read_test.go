package spotifyimport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	ordinary = `{"endTime":"2022-04-08 20:39","artistName":"A","trackName":"Song","msPlayed":61346}`
	extended = `{"ts":"2022-04-09T00:02:03Z","ms_played":5000,"master_metadata_track_name":"Song"}`
)

type entry struct {
	name, body string
}

func archive(t testing.TB, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := z.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func input(t testing.TB, data []byte) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	return name
}

// Mixed search fields once blocked valid shards, including identical plays and a zero in the same UTC minute.
func TestReadShards(t *testing.T) {
	zero := strings.Replace(ordinary, "61346", "0", 1)
	data := archive(t,
		entry{"data/Userdata.json", `{"username":"a","email":"secret"}`},
		entry{"data/SearchQueries.json", `[{"ts":"2022-04-09T00:02:03Z","trackName":"Hit","searchQuery":"secret"}]`},
		entry{"metadata.json", `[{"endTime":"2022-04-08 20:39","master_metadata_track_name":"Other"}]`},
		entry{"usage.json", `[{"msPlayed":2,"searchQuery":"secret"}]`},
		entry{"other.json", `null`},
		entry{"Playlist1.json", `{"playlists":[{"items":[` + ordinary + `]}]}`},
		entry{"Author.json", `{"username":"not-me","owner":{"username":"artist","email":"secret"}}`},
		entry{"not-history.txt", `[` + ordinary + `]`},
		entry{"data/renamed.JSON", `[` + zero + `,` + ordinary + `]`},
		entry{"other/2.json", `[` + extended + `,` + extended + `]`},
	)
	var got []Play
	s, err := Read(t.Context(), input(t, data), "a", func(p Play) error {
		got = append(got, p)
		return nil
	})
	if err != nil || s != (Summary{Shards: 2, Songs: 4}) || len(got) != 4 {
		t.Fatalf("summary %+v, %d plays, err %v", s, len(got), err)
	}
	for i, want := range []int64{0, 61346, 5000, 5000} {
		if got[i].MSPlayed != want || *got[i].TrackName.Value != "Song" {
			t.Fatalf("play %d: %+v", i, got[i])
		}
	}
	p := got[1]
	if p.Source != Account || p.Precision != time.Minute || p.TS != time.Date(2022, 4, 8, 20, 39, 0, 0, time.UTC) ||
		*p.ArtistName.Value != "A" || p.TrackURI.Present || p.Skipped.Present {
		t.Fatalf("ordinary: %+v", p)
	}
	p = got[2]
	if p.Source != Extended || p.Precision != time.Second || p.TS != time.Date(2022, 4, 9, 0, 2, 3, 0, time.UTC) {
		t.Fatalf("extended: %+v", p)
	}
}

// An account filename used to swallow a second valid array even after the first shard succeeded.
func TestHistoryNamedUserdata(t *testing.T) {
	data := archive(t, entry{"a.json", `[` + extended + `]`}, entry{"Userdata.json", `[` + ordinary + `]`})
	var durations []int64
	s, err := Read(t.Context(), input(t, data), "a", func(p Play) error {
		durations = append(durations, p.MSPlayed)
		return nil
	})
	if err != nil || s != (Summary{Shards: 2, Songs: 2}) || len(durations) != 2 || durations[0] != 5000 || durations[1] != 61346 {
		t.Fatalf("summary %+v, durations %v, err %v", s, durations, err)
	}
}

// Preserve nulls, false flags, unknown reasons and fractional timestamps without exposing unrelated fields.
func TestExtended(t *testing.T) {
	data := `[{
		"ts":"2022-04-09T00:02:03.120+02:00","ms_played":0,"username":"a",
		"master_metadata_track_name":"曲","master_metadata_album_artist_name":"歌手",
		"master_metadata_album_album_name":"专辑","spotify_track_uri":null,
		"platform":"other","reason_start":"unknown","reason_end":"fwdbtn",
		"shuffle":false,"skipped":false,"offline":true,"incognito_mode":false,
		"ip_addr":"secret address","searchQuery":"secret query","payment":"secret card"
	},{
		"ts":"2022-04-09T00:02:03Z","ms_played":90000,
		"spotify_track_uri":"spotify:track:0VjIjW4GlUZAMYd2vXMi3b","skipped":true,
		"master_metadata_track_name":null,"offline":null
	}]`
	var got []Play
	_, err := Read(t.Context(), input(t, []byte(data)), "a", func(p Play) error {
		got = append(got, p)
		return nil
	})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %d plays, err %v", len(got), err)
	}
	p, q := got[0], got[1]
	if p.Precision != time.Millisecond || p.TS != time.Date(2022, 4, 8, 22, 2, 3, 120000000, time.UTC) ||
		!p.TrackURI.Present || p.TrackURI.Value != nil || *p.TrackName.Value != "曲" ||
		*p.ArtistName.Value != "歌手" || *p.AlbumName.Value != "专辑" || *p.Platform.Value != "other" ||
		*p.ReasonStart.Value != "unknown" || *p.ReasonEnd.Value != "fwdbtn" ||
		*p.Shuffle.Value || *p.Skipped.Value || !*p.Offline.Value || *p.IncognitoMode.Value {
		t.Fatalf("first: %+v", p)
	}
	if *q.TrackURI.Value != "spotify:track:0VjIjW4GlUZAMYd2vXMi3b" || !*q.Skipped.Value ||
		!q.TrackName.Present || q.TrackName.Value != nil || !q.Offline.Present || q.Offline.Value != nil ||
		q.ReasonStart.Present || q.Shuffle.Present {
		t.Fatalf("second: %+v", q)
	}
	b, err := json.Marshal(got)
	if err != nil || bytes.Contains(b, []byte("secret")) {
		t.Fatalf("unsafe output or marshal error: %v", err)
	}
}

// Private, non-song and unidentified rows have separate counts and never reach the consumer.
func TestExclusions(t *testing.T) {
	data := archive(t,
		entry{"Streaming_History_Audio_1.json", `[
			{"ts":"2022-04-09T00:02:03Z","ms_played":1,"master_metadata_track_name":"private","incognito_mode":true},
			{"ts":"2022-04-09T00:02:03Z","ms_played":2,"spotify_episode_uri":"spotify:episode:x","episode_name":"Talk"},
			{"ts":"2022-04-09T00:02:03Z","ms_played":3,"video_uri":"spotify:video:x","master_metadata_track_name":"Film"},
			{"ts":"2022-04-09T00:02:03Z","ms_played":4,"audiobook_chapter_title":"Chapter"},
			{"ts":"2022-04-09T00:02:03Z","ms_played":5,"spotify_track_uri":null,"master_metadata_track_name":null},
			{"ts":"2022-04-09T00:02:03Z","ms_played":6,"episode_name":null,"spotify_episode_uri":null,"master_metadata_track_name":"Song"}
		]`},
		entry{"Streaming_History_Video_0.json", `[` + extended + `]`},
		entry{"other.json", `[{"endTime":"2022-04-08 20:39","episodeName":"Ep","podcastName":"Pod","msPlayed":7}]`},
		entry{"renamed.json", `[
			{"endTime":"2022-04-08 20:39","trackName":"private","incognitoMode":true,"msPlayed":8},
			{"ts":"2022-04-09T00:02:03Z","ms_played":9,"master_metadata_track_name":"Film","media_type":"video"}
		]`},
	)
	want := Summary{Shards: 4, Private: 2, Podcasts: 2, Videos: 3, Audiobooks: 1, Unknown: 1, Songs: 1}
	var plays []int64
	s, err := Read(t.Context(), input(t, data), "a", func(p Play) error {
		plays = append(plays, p.MSPlayed)
		return nil
	})
	if err != nil || s != want || len(plays) != 1 || plays[0] != 6 {
		t.Fatalf("got %+v, plays %v, err %v", s, plays, err)
	}
}

// Renamed account profiles used to evade the check that discards all earlier provisional plays on failure.
func TestLateFailure(t *testing.T) {
	first := entry{"first.json", `[` + ordinary + `]`}
	for _, tc := range []struct {
		last entry
		want error
	}{
		{entry{"folder/Userdata.json", `{"username":"secret"}`}, ErrAccount},
		{entry{"Userdata (1).json", `{"username":"secret","email":"secret@example.org"}`}, ErrAccount},
		{entry{"renamed.json", `{"email":"secret@example.org","username":"secret"}`}, ErrAccount},
		{entry{"renamed.json", `{"username":"secret","username":"a","email":"secret@example.org"}`}, ErrInvalid},
		{entry{"Userdata.json", `[{"username":"secret"}]`}, ErrAccount},
		{entry{"renamed.json", `[{"username":"secret","email":"secret@example.org"}]`}, ErrAccount},
		{entry{"renamed.json", `[{"ts":"2022-04-09T00:02:03Z","ms_played":1,"username":"secret"}]`}, ErrAccount},
		{entry{"last.json", `[` + ordinary + `,`}, ErrInvalid},
		{entry{"StreamingHistory0.json", `[{}]`}, ErrInvalid},
		{entry{"last.json", `[` + extended + `,{"ts":"2022-04-09T00:02:03Z","trackName":"broken"}]`}, ErrInvalid},
	} {
		count := 0
		s, err := Read(t.Context(), input(t, archive(t, first, tc.last)), "a", func(Play) error {
			count++
			return nil
		})
		if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "secret") || s != (Summary{}) || count == 0 {
			t.Errorf("%s: summary %+v, count %d, err %v", tc.last.name, s, count, err)
		}
	}
}

// The URI prefix alone used to turn unnamed, unidentifiable rows into songs.
func TestUnidentifiedTrack(t *testing.T) {
	const valid = "0VjIjW4GlUZAMYd2vXMi3b"
	var rows []string
	for _, id := range []string{" ", "short", "0VjIjW4GlUZAMYd2vXMi3!", "ZZZZZZZZZZZZZZZZZZZZZZ", valid} {
		rows = append(rows, `{"ts":"2022-04-09T00:02:03Z","ms_played":2,"spotify_track_uri":"spotify:track:`+id+`","master_metadata_track_name":""}`)
	}
	rows = append(rows, extended, `{"ts":"2022-04-09T00:02:03Z","ms_played":2,"spotify_track_uri":"spotify:track:bad","master_metadata_track_name":"Named"}`)
	var got []Play
	s, err := Read(t.Context(), input(t, []byte("["+strings.Join(rows, ",")+"]")), "a", func(p Play) error {
		got = append(got, p)
		return nil
	})
	if err != nil || s.Unknown != 4 || s.Songs != 3 || len(got) != 3 ||
		got[0].TrackID() != valid || *got[1].TrackName.Value != "Song" || got[1].TrackID() != "" ||
		got[2].TrackID() != "" || *got[2].TrackName.Value != "Named" {
		t.Fatalf("summary %+v, %d plays, err %v", s, len(got), err)
	}
}

// Go's permissive fallback used to move plays across dates for invalid zone hours or minutes.
func TestInvalidOffset(t *testing.T) {
	for _, zone := range []string{"+24:00", "+00:60", "-24:00", "-00:60"} {
		body := "[" + strings.Replace(extended, "03Z", "03"+zone, 1) + "]"
		_, err := Read(t.Context(), input(t, []byte(body)), "a", func(Play) error {
			t.Errorf("emitted a play with offset %s", zone)
			return nil
		})
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("offset %s: %v", zone, err)
		}
	}
}

// Reject malformed history instead of turning missing time or duration into a real zero.
func TestInvalidHistory(t *testing.T) {
	for _, data := range []string{
		`[{"ts":"2024-01-01T00:00:00Z","master_metadata_track_name":"Song"}]`,
		`[{"ts":"2024-01-01T00:00:00Z","ms_played":null}]`,
		`[{"ts":"2024-01-01T00:00:00Z","ms_played":-1}]`,
		`[{"ts":"2024-01-01T00:00:00Z","ms_played":0.5}]`,
		`[{"ts":"secret","ms_played":1}]`,
		`[{"ts":"2024-01-01T00:00:00+25:00","ms_played":1}]`,
		`[{"ts":"2024-01-01T00:00:00.1234567891Z","ms_played":1}]`,
		`[{"endTime":"2024-01-01","msPlayed":5}]`,
		`[{"endTime":"2024-01-01 00:00","msPlayed":0,"incognito_mode":"secret"}]`,
		`[{"endTime":"2024-01-01 00:00","msPlayed":0,"incognito_mode":true,"incognito_mode":false}]`,
		`[` + ordinary + `,null]`, `[` + extended + `] []`, `[` + extended, `PKbroken`,
	} {
		s, err := Read(t.Context(), input(t, []byte(data)), "a", nil)
		if err == nil || s != (Summary{}) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: summary %+v, err %v", data, s, err)
		}
	}
}

// An unrelated account download cannot be mistaken for an empty successful import.
func TestNoHistory(t *testing.T) {
	data := archive(t, entry{"Search.json", `[{"searchQuery":"song"}]`}, entry{"Library.json", `{"tracks":[]}`})
	if _, err := Read(t.Context(), input(t, data), "a", nil); !errors.Is(err, ErrNoHistory) {
		t.Fatalf("got %v", err)
	}
}

// Cancellation and consumer failures stop the stream before another row, including cancellation on the last one.
func TestStop(t *testing.T) {
	for _, body := range []string{`[` + ordinary + `,` + ordinary + `]`, `[` + ordinary + `]`} {
		name := input(t, []byte(body))
		for _, failure := range []error{context.Canceled, errors.New("disk full")} {
			ctx, cancel := context.WithCancel(t.Context())
			count := 0
			_, err := Read(ctx, name, "a", func(Play) error {
				count++
				if failure == context.Canceled {
					cancel()
					return nil
				}
				return failure
			})
			cancel()
			if !errors.Is(err, failure) || count != 1 {
				t.Errorf("got %d calls and %v, want 1 and %v", count, err, failure)
			}
		}
	}
}

// Reading through the end must catch a checksum failure even when the altered JSON still parses.
func TestChecksum(t *testing.T) {
	data := archive(t, entry{"data.json", `[` + ordinary + `]`})
	data[bytes.Index(data, []byte("Song"))] = 'L'
	if _, err := Read(t.Context(), input(t, data), "a", nil); err == nil {
		t.Fatal("accepted corrupt shard")
	}
}

// Unsafe names are rejected before streaming even if they name unrelated entries.
func TestUnsafePath(t *testing.T) {
	for _, name := range []string{"../bad", "ok/../bad", "/bad", `..\bad`, "C:/bad", "x:y", "a//b"} {
		data := archive(t, entry{"first.json", `[` + ordinary + `]`}, entry{name, ""})
		_, err := Read(t.Context(), input(t, data), "a", func(Play) error {
			t.Fatal("started before checking paths")
			return nil
		})
		if !errors.Is(err, zip.ErrInsecurePath) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// Limit a single inflated row and the sum of all shards before trusting their advertised contents.
func TestLimits(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create("data.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(`[{"trackName":"` + strings.Repeat("x", maxRow) + `","endTime":"2022-04-08 20:39","msPlayed":0}]`)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(t.Context(), input(t, buf.Bytes()), "a", nil); !errors.Is(err, ErrLimit) {
		t.Fatalf("oversized row: %v", err)
	}

	buf.Reset()
	z = zip.NewWriter(&buf)
	for i := 0; i <= maxTotal/maxShard; i++ {
		if _, err := z.CreateRaw(&zip.FileHeader{Name: "shard.json", UncompressedSize64: maxShard}); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(t.Context(), input(t, buf.Bytes()), "a", nil); !errors.Is(err, ErrLimit) {
		t.Fatalf("oversized archive: %v", err)
	}
}

// Per-token limits used to leave the decoder's duplicate key sets unbounded in account objects.
func TestObjectBudgets(t *testing.T) {
	first := entry{"history.json", "[" + ordinary + "]"}
	var wide strings.Builder
	wide.WriteString(`{"k0":0`)
	for i := 1; i <= maxKeys; i++ {
		fmt.Fprintf(&wide, `,"k%d":0`, i)
	}
	wide.WriteString("}")
	long := strings.Repeat("k", maxKeyBytes/2+1)
	deep := strings.Repeat(`{"k":`, 65) + "0" + strings.Repeat("}", 65)
	for _, body := range []string{wide.String(), `{"` + long + `":{"` + long + `":0}}`, deep} {
		data := archive(t, first, entry{"other.json", body})
		s, err := Read(t.Context(), input(t, data), "a", nil)
		if !errors.Is(err, ErrLimit) || s != (Summary{}) {
			t.Errorf("oversized object: summary %+v, err %v", s, err)
		}
	}

	// The keys of closed objects must no longer count against the budget.
	items := strings.Repeat(`{"username":"author","email":"artist@example.org"},`, 25000)
	data := archive(t, first, entry{"library.json", `{"items":[` + items + `{}]}`})
	if s, err := Read(t.Context(), input(t, data), "a", nil); err != nil || s.Songs != 1 {
		t.Fatalf("large playlist: summary %+v, err %v", s, err)
	}
}

// Stream a synthetic ten-shard export without retaining the plays in the consumer.
func BenchmarkRead(b *testing.B) {
	const rows = 14986
	const song = `{"ts":"2022-04-09T00:02:03Z","ms_played":61346,"platform":"desktop",
		"spotify_track_uri":"spotify:track:0VjIjW4GlUZAMYd2vXMi3b","master_metadata_track_name":"Song",
		"master_metadata_album_artist_name":"Artist","master_metadata_album_album_name":"Album",
		"episode_name":null,"episode_show_name":null,"spotify_episode_uri":null,"reason_start":"unknown",
		"reason_end":"trackdone","shuffle":false,"skipped":false,"offline":false,"incognito_mode":false}`
	body := []byte("[" + strings.Repeat(song+",", rows-1) + song + "]")
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for i := range 10 {
		w, err := z.Create(fmt.Sprintf("part-%d.json", i))
		if err != nil {
			b.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			b.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		b.Fatal(err)
	}
	name := input(b, buf.Bytes())
	b.SetBytes(int64(len(body)) * 10)
	for b.Loop() {
		s, err := Read(b.Context(), name, "a", func(Play) error { return nil })
		if err != nil || s.Songs != 10*rows || s.Shards != 10 {
			b.Fatalf("summary %+v, err %v", s, err)
		}
	}
}
