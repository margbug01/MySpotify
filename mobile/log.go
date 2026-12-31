package mobile

import (
	"bytes"
	"io"
	"log"
	"os"
	"regexp"
	"strings"
)

// Only known diagnostic events cross into the phone log. Free-form errors
// can echo signed URLs, proxy credentials or the listener's search terms.
var diagnostic = regexp.MustCompile(`^(?:\d{4}/\d\d/\d\d \d\d:\d\d:\d\d )?(?:` + strings.Join([]string{
	`app: started`,
	`app: signed in`,
	`app: (?:request failed|sign-in page|listening backup exclusion): -?\d+`,
	`app: network (?:Offline|Unreachable|Limited|Other)`,
	`app: playback: track=(?:true|false) playing=(?:true|false) loading=(?:true|false) at=\d+s background=(?:true|false) failed=(?:true|false)`,
	`app: background: (?:entered, playing=(?:true|false)|left|out of time|holding on for the song, \d+s left)`,
	`app: audio: (?:headphones gone|media services were reset|interruption (?:began|ended), playing=(?:true|false) resume=(?:true|false))`,
	`app: audio: (?:cannot deactivate|no playback category|session not active): -?\d+`,
	`connect: (?:observer ready|transferred here paused=(?:true|false))`,
	`connect: cluster generation=\d+ active=(?:true|false) remote=(?:true|false) playing=(?:true|false)`,
	`player: AVPlayer audio backend`,
	`player: (?:avplayer )?track \d+:? licence granted`,
	`player: track \d+ ended seq=\d+ at=[0-9.hms]+ duration=[0-9.hms]+ \((?:media ended|tail stalled)?\)`,
	`player: network failed the track, again \(\d+\)`,
	`player: (?:offline,|throttled,) again in [0-9.hms]+`,
	`player: licence: 401, renewing the identity`,
	`spotify: [a-zA-Z0-9]+: partial response \(\d+ errors\)`,
}, "|") + `)$`)

type diagnosticWriter struct{ out io.Writer }

func (w diagnosticWriter) Write(p []byte) (int, error) {
	if !diagnostic.Match(bytes.TrimSuffix(p, []byte("\n"))) {
		return len(p), nil
	}
	return w.out.Write(p)
}

// LogTo retains earlier sessions up to a megabyte. Replace legacy logs
// without the header before the first export, as they were unfiltered.
func LogTo(path string) error {
	const header = "MySpotify diagnostics v1\n"
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	var prefix [len(header)]byte
	_, err = f.ReadAt(prefix[:], 0)
	if fi, statErr := f.Stat(); err != nil || statErr != nil || string(prefix[:]) != header || fi.Size() > 1<<20 {
		if err = f.Truncate(0); err == nil {
			_, err = f.WriteString(header)
		}
		if err != nil {
			f.Close()
			return err
		}
	}
	log.SetOutput(diagnosticWriter{io.MultiWriter(log.Writer(), f)})
	Log("app: started")
	return nil
}

// Log records a diagnostic event from the app.
func Log(line string) { log.Print(line) }
