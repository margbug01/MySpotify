package spotify

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A request made while Spotify's servers fail comes back as their failure,
// which the player waits out; one refused does not.
func TestServerErrorIsSpotifys(t *testing.T) {
	status := http.StatusGatewayTimeout
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
	defer srv.Close()
	ask := func() error {
		_, err := do(func() (*http.Request, error) { return http.NewRequest(http.MethodGet, srv.URL, nil) })
		return err
	}
	SetIdentity(Identity{Token: "t", Expires: time.Now().Add(time.Hour)})
	defer SetIdentity(Identity{})
	var down *ServerError
	if err := ask(); !errors.As(err, &down) {
		t.Fatalf("504: %v, want a ServerError", err)
	}
	status = http.StatusForbidden
	if err := ask(); err == nil || errors.As(err, &down) {
		t.Fatalf("403: %v, want an error not of the servers", err)
	}
}
