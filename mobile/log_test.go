package mobile

import (
	"bytes"
	"fmt"
	"testing"
)

// A shared log says why a song, a video or a device failed, without what
// signs a request or names the listener's proxy, account or search.
func TestDiagnosticLog(t *testing.T) {
	for line, want := range map[string]string{
		"Cookie: private":           "",
		"spotify: search: private":  "",
		"app: request failed: 42":   "app: request failed: 42",
		"player: refused\n private": "player: refused",
		"connect: receiver registered device_type=smartphone change_volume=true initial_seq_num=3":                 "connect: receiver registered device_type=smartphone change_volume=true initial_seq_num=3",
		"connect: Connect: /track-playback/v1/devices/0123456789abcdef0123456789abcdef01234567 HTTP 400":           "connect: Connect: /track-playback/v1/devices/<token> HTTP 400",
		"connect: access_token=private sp_dc=private":                                                              "connect: access_token <secret> sp_dc <secret>",
		`player: Get "https://api-partner.spotify.com/v1?q=private": proxyconnect tcp: name:private@10.0.0.2:1080`: `player: Get "<api-partner.spotify.com>": proxyconnect tcp: <login>`,
		"player: https://name:private@proxy.example/x":                                                             "player: <address>",
		"player: track 4uLU6hMCjMI75M1A2tKUQC: 403":                                                                "player: track 4uLU6hMCjMI75M1A2tKUQC: 403",
	} {
		if want != "" {
			want += "\n"
		}
		var out bytes.Buffer
		fmt.Fprintln(diagnosticWriter{&out}, line)
		if out.String() != want {
			t.Errorf("%q\n got %q\nwant %q", line, out.String(), want)
		}
	}
}
