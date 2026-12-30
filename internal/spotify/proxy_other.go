//go:build (!windows && !darwin) || ios

package spotify

import "net/http"

var systemProxy = http.ProxyFromEnvironment
