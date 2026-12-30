package spotify

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	uaMacOSRe   = regexp.MustCompile(`Mac OS X (\d+(?:[._]\d+)*)`)
	uaWinRe     = regexp.MustCompile(`Windows (NT|XP)( \d+(\.\d+)?)?`)
	uaEdgeRe    = regexp.MustCompile(`Edg/([0-9.]+)`)
	uaOperaRe   = regexp.MustCompile(`OPR/([0-9.]+)`)
	uaChromeRe  = regexp.MustCompile(`Chrome/([0-9.]+)`)
	uaVersionRe = regexp.MustCompile(`Version/([0-9.]+)`)
	uaFirefoxRe = regexp.MustCompile(`Firefox/([0-9.]+)`)
)

// platformIdentifierForUA builds device_info.platform_identifier as the web
// player's lz.F7 does from a User-Agent and platform type "desktop":
// `web_player <os> <osVer>;<browser> <ver>;desktop`, lowercased.
func platformIdentifierForUA(ua string) string {
	osName, osVer := "unknown", ""
	switch {
	case strings.Contains(ua, "Mac OS X") || strings.Contains(ua, "Macintosh"):
		osName = "osx" // lz.F7 maps UAParser's "macOS" to "osx"
		if m := uaMacOSRe.FindStringSubmatch(ua); m != nil {
			osVer = strings.ReplaceAll(m[1], "_", ".")
		}
	case strings.Contains(ua, "Windows"):
		osName = "windows"
		if m := uaWinRe.FindStringSubmatch(ua); m != nil {
			raw := strings.TrimPrefix(m[0], "Windows ") // e.g. "NT 10.0"
			switch raw {
			case "NT 10.0":
				osVer = "10"
			case "NT 6.3":
				osVer = "8.1"
			case "NT 6.2":
				osVer = "8"
			case "NT 6.1":
				osVer = "7"
			case "NT 6.0":
				osVer = "Vista"
			case "NT 5.2":
				osVer = "2003"
			case "XP", "NT 5.1":
				osVer = "XP"
			case "NT 5.0":
				osVer = "2000"
			default:
				osVer = raw
			}
		}
	case strings.Contains(ua, "Linux"):
		osName = "linux"
	}
	if osVer == "" {
		osVer = "unknown"
	}

	browser, browserVer := "unknown", ""
	for _, b := range []struct {
		re   *regexp.Regexp
		name string
	}{
		{uaEdgeRe, "edge"},
		{uaOperaRe, "opera"},
		{uaChromeRe, "chrome"},
		{uaVersionRe, "safari"},
		{uaFirefoxRe, "firefox"},
	} {
		if m := b.re.FindStringSubmatch(ua); m != nil {
			if b.name == "safari" && !strings.Contains(ua, "Safari/") {
				continue
			}
			browser, browserVer = b.name, m[1]
			break
		}
	}
	return strings.ToLower(fmt.Sprintf("web_player %s %s;%s %s;desktop", osName, osVer, browser, browserVer))
}

// manifestFormatsForOS is device capabilities.manifest_formats as Harmony's
// descriptor builds it for the platform's key system.
func manifestFormatsForOS(goos string) []string {
	if goos == "darwin" {
		// FairPlay: cbcs first, then the mp4 renditions Harmony appends.
		return []string{"file_ids_mp4_cbcs", "file_ids_mp4", "file_ids_mp4_dual"}
	}
	return []string{"file_ids_mp4", "file_ids_mp4_dual"}
}
