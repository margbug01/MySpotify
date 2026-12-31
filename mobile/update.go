package mobile

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"

	"vinyl/internal/spotify"
)

const releases = "https://github.com/margbug01/MySpotify/releases/"

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,2})\.(0|[1-9][0-9]{0,2})$`)
var invalidUpdate = errors.New("invalid")

// AndroidUpdate is the release shown in About. Only its own APK can be fetched.
type AndroidUpdate struct {
	Version     string `json:"version"`
	VersionCode int64  `json:"versionCode"`
	Notes       string `json:"notes"`
	URL         string `json:"url"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	MinSDK      int    `json:"minSdk"`
}

func versionCode(version string) int64 {
	var major, minor, patch int64
	fmt.Sscanf(version, "%d.%d.%d", &major, &minor, &patch)
	return major*1_000_000 + minor*1_000 + patch
}

func parseUpdate(data []byte, current int64, sdk int) (*AndroidUpdate, error) {
	var u AndroidUpdate
	if json.Unmarshal(data, &u) != nil || !versionPattern.MatchString(u.Version) {
		return nil, invalidUpdate
	}
	digest, err := hex.DecodeString(u.SHA256)
	if err != nil || len(digest) != sha256.Size || u.Size <= 0 || u.Size > 1<<31 || u.MinSDK <= 0 {
		return nil, invalidUpdate
	}
	if u.VersionCode != versionCode(u.Version) || u.URL != u.apkURL() {
		return nil, invalidUpdate
	}
	if u.VersionCode <= current || u.MinSDK > sdk {
		return nil, nil
	}
	return &u, nil
}

func (u *AndroidUpdate) apkURL() string {
	return releases + "download/v" + u.Version + "/MySpotify-" + u.Version + "-android-arm64.apk"
}

func updateRequest(ctx context.Context, url string) (*http.Response, error) {
	// Share the proxy transport, without cookies or the 30s limit on large files.
	client := http.Client{Transport: spotify.Client.Transport, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		// GitHub serves release assets from a signed CDN URL.
		asset := r.URL.Host == "release-assets.githubusercontent.com" || strings.HasPrefix(r.URL.String(), releases+"download/")
		if !asset || len(via) > 4 || r.URL.Scheme != "https" || r.URL.User != nil {
			return invalidUpdate
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return client.Do(req)
}

func CheckAndroidUpdate(current int64, sdk int) (*AndroidUpdate, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := updateRequest(ctx, releases+"latest/download/update-android-arm64.json")
	if err != nil {
		return nil, errors.New("network")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("network")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, errors.New("network")
	}
	return parseUpdate(data, current, sdk)
}

// CheckIOSUpdate only offers a release page, never a download or installation.
func CheckIOSUpdate(current string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := updateRequest(ctx, "https://api.github.com/repos/margbug01/MySpotify/releases/latest")
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ""
	}
	var release struct {
		Tag               string `json:"tag_name"`
		Body              string
		Draft, Prerelease bool
		Assets            []struct{ Name string }
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&release) != nil || release.Draft || release.Prerelease {
		return ""
	}
	version := strings.TrimPrefix(release.Tag, "v")
	if !versionPattern.MatchString(version) || !versionPattern.MatchString(current) || versionCode(version) <= versionCode(current) {
		return ""
	}
	for _, asset := range release.Assets {
		if strings.HasPrefix(asset.Name, "MySpotify-"+version+"-ios") && strings.HasSuffix(asset.Name, ".ipa") && !strings.ContainsAny(asset.Name, "/\\") {
			result, _ := json.Marshal(map[string]string{"version": version, "notes": release.Body, "url": releases + "tag/" + release.Tag})
			return string(result)
		}
	}
	return ""
}

type UpdateProgress interface{ Progress(percent int) }

// Each retry has its own cancellation handle, including while waiting for headers.
type APKDownload struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func NewAPKDownload() *APKDownload {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	return &APKDownload{ctx, cancel}
}

func (d *APKDownload) Cancel() { d.cancel() }

func (d *APKDownload) Fetch(u *AndroidUpdate, path string, p UpdateProgress) string {
	defer d.cancel()
	res, err := updateRequest(d.ctx, u.apkURL())
	if err != nil {
		return "network"
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "network"
	}
	err = u.save(res.Body, path, p)
	switch {
	case err == nil:
		return ""
	case errors.Is(err, syscall.ENOSPC):
		return "space"
	case errors.Is(err, invalidUpdate):
		return "invalid"
	default:
		return "network"
	}
}

func (u *AndroidUpdate) save(body io.Reader, path string, p UpdateProgress) (err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(path)
		}
	}()
	h := sha256.New()
	out := io.MultiWriter(f, h)
	buf := make([]byte, 64<<10)
	var done, percent int64
	for {
		n, readErr := body.Read(buf)
		done += int64(n)
		if done > u.Size {
			return invalidUpdate
		}
		if _, err := out.Write(buf[:n]); err != nil {
			return err
		}
		if next := done * 100 / u.Size; next > percent {
			percent = next
			p.Progress(int(next))
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if done != u.Size || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), u.SHA256) {
		return invalidUpdate
	}
	return nil
}
