package spotify

import (
	"context"
	"errors"
	"log"
	"strings"
)

// mediaFormat is the files the web player asks for in Safari: AAC
// encrypted with cbcs, which FairPlay, the one key system WebKit has,
// decrypts.
const mediaFormat = "file_ids_mp4_cbcs"

// mediaFallbacks is empty here: the other renditions the web player offers
// (file_ids_mp4, file_ids_mp4_dual) are cenc, which FairPlay does not
// decrypt. A track with no cbcs file plays as a still picture from them,
// where without one it is a track that cannot be played, skipped with a
// word to say so. It is a var for tests.
var mediaFallbacks []string

// adaptManifest names FairPlay as the key system, as the web player writes
// the manifest it plays in Safari: the service writes the key line of cbcs
// files for Widevine all the same. The asset in the skd:// URI is the
// file's ID in hex, which WebKit asks the licence for.
func adaptManifest(m, fileID string) string {
	lines := strings.Split(m, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "#EXT-X-KEY:") {
			continue
		}
		end := ""
		if strings.HasSuffix(line, "\r") {
			end = "\r"
		}
		lines[i] = `#EXT-X-KEY:METHOD=SAMPLE-AES,URI="skd://` + strings.ToLower(fileID) + `",KEYFORMATVERSIONS="1",KEYFORMAT="com.apple.streamingkeydelivery"` + end
	}
	return strings.Join(lines, "\n")
}

// resolveTrackManifest gets the audio manifest for a FairPlay cbcs file the
// way the web player in Safari does: CDN URL from storage-resolve and byte
// ranges from the seektable, built into an HLS manifest locally. Only when
// either step fails does it fall back to spclient's sneaktables m3u8.
func resolveTrackManifest(ctx context.Context, fileID string, format int) (string, error) {
	urls, srErr := fetchStorageResolve(ctx, fileID, format)
	if srErr == nil && len(urls) > 0 {
		raw, stErr := fetchSeektable(ctx, fileID)
		if stErr == nil {
			m, mErr := buildSeektableM3U8(urls[0], fileID, raw)
			if mErr == nil {
				return m, nil
			}
			stErr = mErr
		}
		log.Printf("spotify: seektable HLS for %s fell back to sneaktables: %v", fileID, stErr)
	} else {
		if srErr == nil {
			srErr = errors.New("empty cdnurl")
		}
		log.Printf("spotify: storage-resolve for %s fell back to sneaktables: %v", fileID, srErr)
	}
	b, err := fetchHLSManifest(ctx, fileID)
	return string(b), err
}
