package mobile

import (
	"bytes"
	"io"
	"log"
	"net/url"
	"os"
	"regexp"
	"strings"
)

// What the phone log keeps: what the player and Spotify Connect say went on,
// and the app's own events. A listener shares it, so it goes without what is
// theirs alone: see scrub. Other lines can hold anything and stay out.
var diagnostic = regexp.MustCompile(`^(?:\d{4}/\d\d/\d\d \d\d:\d\d:\d\d )?(?:(?:app|player|connect|listening|restore|renew): |spotify: [a-zA-Z0-9]+: partial response \(\d+ errors\)$)`)

var (
	address = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s"']+`)
	login   = regexp.MustCompile(`\S+@\S+`)
	secret  = regexp.MustCompile(`(?i)\b(sp_[a-z]+|[a-z_-]*token|authorization|bearer|cookies?|password)\b["']?[ =:]+["']?[^\s"',}]+`)
	long    = regexp.MustCompile(`[a-zA-Z0-9_=+-]{32,}`)
)

// services are the hosts whose names say which request failed. Any other may
// be the listener's proxy.
var services = []string{"spotify.com", "spotifycdn.com", "scdn.co", "spotifycdn.net", "music.163.com", "lrclib.net", "github.com"}

// scrub takes out of a line what signs a request or names the listener's
// proxy, account or search: addresses but for a known service's host, logins,
// and tokens. A song's ID, 22 characters, stays.
func scrub(line string) string {
	line = address.ReplaceAllStringFunc(line, func(raw string) string {
		if u, err := url.Parse(raw); err == nil {
			for _, s := range services {
				if u.Hostname() == s || strings.HasSuffix(u.Hostname(), "."+s) {
					return "<" + u.Hostname() + ">"
				}
			}
		}
		return "<address>"
	})
	line = login.ReplaceAllString(line, "<login>")
	line = secret.ReplaceAllString(line, "$1 <secret>")
	return long.ReplaceAllString(line, "<token>")
}

type diagnosticWriter struct{ out io.Writer }

func (w diagnosticWriter) Write(p []byte) (int, error) {
	// What follows the first line is a server's answer, or a stack.
	line, _, _ := bytes.Cut(p, []byte("\n"))
	if !diagnostic.Match(line) {
		return len(p), nil
	}
	if _, err := io.WriteString(w.out, scrub(string(line))+"\n"); err != nil {
		return 0, err
	}
	return len(p), nil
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
