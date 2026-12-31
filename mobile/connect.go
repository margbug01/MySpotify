package mobile

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"vinyl/internal/connect"
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// All fields belong to the player loop, including the installation settings.
var phone struct {
	host                     Host
	name, kind, installation string
	adjustable               bool
	volume, local            float64
	current                  *connect.State
	controller               connect.Controller
}

func installationID() string {
	path := filepath.Join(dir, "connect-id")
	if b, err := os.ReadFile(path); err == nil && len(b) == 32 {
		return string(b)
	}
	var id [16]byte
	rand.Read(id[:])
	value := hex.EncodeToString(id[:])
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		log.Printf("connect: save installation ID: %v", err)
	}
	return value
}

// ConfigureConnect describes the hardware before sign-in. Zero steps means
// that system volume cannot be changed from another device.
func ConfigureConnect(name string, tablet bool, volumeSteps int64) {
	loop.do(func() {
		phone.name, phone.kind, phone.adjustable = name, "smartphone", volumeSteps > 0
		if tablet {
			phone.kind = "tablet"
		}
		phone.installation = installationID()
		phone.controller = connect.Controller{Current: &phone.current, Player: pl, Volume: &phone.volume, LocalVolume: &phone.local,
			Post: func(fn func()) { loop.post(func() { fn(); phone.host.Changed(state()) }) },
			Notify: func(message string) {
				if s := phone.current; s != nil {
					s.Err = message
					// The command queue may be full while the caller holds the device lock.
					loop.post(func() {
						if phone.current == s {
							phone.host.Changed(state())
						}
					})
				}
			},
			RestoreVolume: func() { phone.volume = phone.local; phone.current.VolLocal = time.Time{} },
			SetVolume:     func(v float64) { phone.local = v; phone.host.SetDeviceVolume(v) },
		}
		syncConnect()
	})
}

func syncConnect() {
	if phone.installation == "" {
		return
	}
	user := signedIn()
	if user == "" {
		phone.controller.Stop()
	} else {
		phone.controller.Start(user, phone.installation, phone.name, phone.kind, phone.adjustable)
	}
	phone.host.Changed(state())
}

func remote() bool     { return phone.current.IsRemoteActive() || pl.IsRemote() }
func connecting() bool { s := phone.current; return s != nil && (!s.Observer || !s.Receiver) }
func deviceName(d spotify.ConnectDevice) string {
	if d.Name != "" {
		return d.Name
	}
	return l10n.T("Spotify 设备")
}

func activeDevice() string {
	if s := phone.current; s != nil && s.IsRemoteActive() {
		return deviceName(s.Cluster.Devices[s.Cluster.Active])
	}
	return ""
}

// WakeConnect reopens the links a suspension killed, as the app comes back.
// Live ones stay: opening them anew has Spotify forget what plays here.
func WakeConnect() {
	loop.do(func() {
		if s := phone.current; s != nil && s.Client.Stale() {
			s.Client.Revive(func() {
				loop.post(func() {
					if phone.current == s {
						reconnect()
					}
				})
			})
		}
	})
}

// RetryConnect opens both links anew, as the listener asks for.
func RetryConnect() { loop.do(reconnect) }

// reconnect keeps the last playback target until a fresh cluster arrives.
func reconnect() {
	if s := phone.current; s != nil {
		s.Observer, s.Receiver, s.Ref, s.Err = false, false, nil, ""
		s.Client.Reconnect()
		phone.host.Changed(state())
	}
}

// PauseLocal handles interruptions, which must never control another device.
func PauseLocal() {
	loop.do(func() {
		if !remote() && pl.Playing() {
			if phone.current == nil {
				pl.SetPlaying(false)
				return
			}
			phone.controller.Here(func() { pl.SetPlaying(false) })
		}
	})
}

type device struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	Local      bool    `json:"local"`
	Active     bool    `json:"active"`
	Volume     float64 `json:"volume"`
	Adjustable bool    `json:"adjustable"`
}

func adjustable(d spotify.ConnectDevice) bool {
	c := d.Capabilities
	if c.DisableVolume {
		return false
	}
	if c.ChangeVolume != nil {
		return *c.ChangeVolume
	}
	return c.VolumeSteps > 0
}

// Devices returns the local receiver first, followed by visible players.
func Devices() (result string) {
	loop.do(func() {
		list := struct {
			Devices    []device `json:"devices"`
			Connecting bool     `json:"connecting"`
			Error      string   `json:"error"`
		}{Devices: []device{}, Connecting: connecting()}
		if s := phone.current; s != nil {
			list.Error = s.Err
			active := s.Cluster.Active
			list.Devices = append(list.Devices, device{ID: s.Client.ID, Name: s.Client.Name, Type: phone.kind, Local: true, Active: active == "" || active == s.Client.ID, Volume: phone.local})
			for id, d := range s.Cluster.Devices {
				if !connect.Playable(id, s.Client.ID, d) {
					continue
				}
				v := float64(d.Volume) / 65535
				if id == active {
					v = phone.volume
				}
				list.Devices = append(list.Devices, device{ID: id, Name: deviceName(d), Type: d.Type, Active: id == active, Volume: v, Adjustable: adjustable(d)})
			}
			slices.SortFunc(list.Devices[1:], func(a, b device) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
		}
		b, _ := json.Marshal(list)
		result = string(b)
	})
	return
}

// Transfer asks Spotify to hand playback to the selected receiver.
func Transfer(id string) {
	loop.do(func() {
		s := phone.current
		if s == nil || connecting() || id == s.Cluster.Active {
			return
		}
		if d, ok := s.Cluster.Devices[id]; id != s.Client.ID && (!ok || !connect.Playable(id, s.Client.ID, d)) {
			return
		}
		controller := phone.controller
		controller.Job(func() error { return controller.Transfer(s, id) })
	})
}

func RemoteVolume(v float64) {
	loop.do(func() {
		if s := phone.current; s != nil && s.IsRemoteActive() && adjustable(s.Cluster.Devices[s.Cluster.Active]) && !connecting() {
			phone.volume = min(max(v, 0), 1)
			phone.controller.Control("volume", phone.volume)
		}
	})
}

// DisableDeviceVolume withdraws Android volume control if policy changes while running.
func DisableDeviceVolume() {
	loop.do(func() {
		phone.adjustable = false
		if s := phone.current; s != nil {
			s.Client.FixedVolume.Store(true)
			reconnect()
		}
	})
}

// DeviceVolume follows Android's media stream without applying gain twice.
func DeviceVolume(v float64) {
	loop.do(func() {
		phone.local = min(max(v, 0), 1)
		if s := phone.current; s != nil {
			s.Client.SetInitialVolume(int(phone.local * 65535))
		}
		if remote() {
			return
		}
		phone.volume = phone.local
		if s := phone.current; s != nil && phone.adjustable && !connecting() {
			phone.controller.SystemVolume(phone.local)
		}
	})
}
