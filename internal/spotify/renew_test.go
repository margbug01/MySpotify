package spotify

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Library, Connect and Cast requests used to retry as the next listener.
func TestRetryKeepsItsListener(t *testing.T) {
	oldClient, oldRenew, oldGuest := Client, Renew, RenewGuest
	defer func() { Client, Renew, RenewGuest = oldClient, oldRenew, oldGuest; SignOut() }()
	oldDelay := transferBackoffBase
	defer func() { transferBackoffBase = oldDelay }()
	transferBackoffBase = 0
	id := func(token string) Identity {
		return Identity{Token: token, ClientToken: "c", Expires: time.Now().Add(time.Hour)}
	}
	RenewGuest = func() (Identity, error) { return id("guest"), nil }
	like := func() error { return Like("song", true) }
	transfer := func() error { return NewConnect("me", "Vinyl", nil).Transfer("speaker") }
	cast := func() error {
		_, err := NewCastWakeupClient().fetchDeviceAuthToken(t.Context(), "client", "speaker", true)
		return err
	}
	switchAccount := func() { SignOut(); SetIdentity(id("second")) }
	for _, tc := range []struct {
		name   string
		send   func() error
		status int
		change func()
	}{
		{"like", like, 401, nil},
		{"like signed out", like, 401, func() { SignOut(); Renew = nil }},
		{"like switched", like, 401, switchAccount},
		{"new query hash", like, 412, switchAccount},
		{"connect", transfer, 401, nil},
		{"connect switched", transfer, 401, switchAccount},
		{"transfer conflict switched", transfer, 409, switchAccount},
		{"cast", cast, 401, nil},
		{"cast switched", cast, 401, switchAccount},
	} {
		t.Run(tc.name, func(t *testing.T) {
			SetIdentity(id("first"))
			Renew = func() (Identity, error) {
				if tc.change != nil {
					return id("second"), nil
				}
				return id("renewed"), nil
			}
			var sent []string
			Client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				sent = append(sent, req.Header.Get("Authorization"))
				status := http.StatusOK
				if len(sent) == 1 {
					status = tc.status
					if tc.change != nil {
						tc.change()
					}
					if status == http.StatusPreconditionFailed {
						// Another request has already refreshed the query.
						old := ops["addToLibrary"]
						ops["addToLibrary"] = "updated"
						t.Cleanup(func() { ops["addToLibrary"] = old })
					}
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"data":{},"accessToken":"cast"}`))}, nil
			})}
			err := tc.send()
			want := []string{"Bearer first"}
			if tc.change == nil {
				want = append(want, "Bearer renewed")
			}
			if !slices.Equal(sent, want) || (err != nil) != (tc.change != nil) {
				t.Fatalf("sent as %v, want %v, error %v", sent, want, err)
			}
		})
	}
}

// A late renewal used to overwrite a new login and let the old request proceed.
func TestRenewalAcrossSignIn(t *testing.T) {
	old := Renew
	defer func() { Renew = old; SignOut() }()
	second := Identity{Token: "second", ClientToken: "c", Expires: time.Now().Add(time.Hour)}
	SetIdentity(Identity{Token: "first", ClientToken: "c"})
	Renew = func() (Identity, error) {
		SetIdentity(second)
		return Identity{Token: "late", ClientToken: "c", Expires: second.Expires}, nil
	}
	if id, err := CurrentIdentity(); err == nil || id.Token != "" {
		t.Errorf("waiting request got %q, %v", id.Token, err)
	}
	if got, err := CurrentIdentity(); err != nil || got != second {
		t.Errorf("current identity = %q, %v", got.Token, err)
	}
}

// /api/token answers with the token it gave until that runs out: one
// handed back with less than renewAhead left is used until just before it
// ends, where every request once renewed it again.
func TestARenewalHandedBackIsKept(t *testing.T) {
	oldRenew := Renew
	defer func() { Renew = oldRenew; SignOut() }()
	var renewals atomic.Int32
	ends := time.Now().Add(90 * time.Second)
	Renew = func() (Identity, error) {
		renewals.Add(1)
		return Identity{Token: "same", ClientToken: "c", Expires: ends}, nil
	}
	SetIdentity(Identity{Token: "same", ClientToken: "c", Expires: ends})
	for range 20 {
		id, err := CurrentIdentity()
		if err != nil || id.Token != "same" {
			t.Fatalf("CurrentIdentity = %+v, %v", id, err)
		}
	}
	if n := renewals.Load(); n != 1 {
		t.Fatalf("%d renewals for 20 requests, want the one that handed it back", n)
	}

	// In its last seconds, it is renewed again: by then Spotify gives a new
	// one.
	ends = time.Now().Add(3 * time.Second)
	SetIdentity(Identity{Token: "same", ClientToken: "c", Expires: ends})
	Renew = func() (Identity, error) {
		renewals.Add(1)
		return Identity{Token: "next", ClientToken: "c", Expires: time.Now().Add(time.Hour)}, nil
	}
	if id, err := CurrentIdentity(); err != nil || id.Token != "next" {
		t.Fatalf("CurrentIdentity = %+v, %v; want the next token", id, err)
	}
}
