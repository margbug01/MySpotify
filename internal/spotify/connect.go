package spotify

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"vinyl/internal/l10n"
)

type ConnectEvent struct {
	Kind string
	Data json.RawMessage
	Err  error
}

// SubStateMedia is what a playing track puts into track-playback's sub_state
// beside its position: its numeric format, bitrate, quality label and media
// type ("" for "AUDIO").
type SubStateMedia struct {
	Format       int
	Bitrate      int
	AudioQuality string
	MediaType    string
}

type Connect struct {
	ID            string
	Name          string
	DeviceType    string
	FixedVolume   atomic.Bool
	heard         [2]atomic.Int64  // when each link last heard from the dealer, by the wall clock, 0 while down
	poke          [2]chan struct{} // asks each link for a ping now (Revive)
	linkMu        sync.Mutex
	link          context.Context
	interrupt     context.CancelFunc
	ctx           context.Context
	cancel        context.CancelFunc
	emit          func(ConnectEvent)
	mu            sync.Mutex
	wg            sync.WaitGroup
	seq           int64
	host          string
	initialVolume atomic.Int32 // volume + 1, zero means unspecified
	mediaInfo     SubStateMedia
	lastPos       int64
	told          reported // what Spotify last took from Report
}

// SetMediaInfo sets the track format, bitrate and quality sub_state reports.
func (c *Connect) SetMediaInfo(info SubStateMedia) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mediaInfo = info
}

// subStateLocked builds the sub_state object of _generateStatePayload; c.mu
// is held by the caller.
func (c *Connect) subStateLocked(position, duration int64, speed float64) map[string]any {
	mediaType := c.mediaInfo.MediaType
	if mediaType == "" {
		mediaType = "AUDIO"
	}
	sub := map[string]any{
		"playback_speed": speed,
		"position":       position,
		"duration":       duration,
		"media_type":     mediaType,
	}
	if c.mediaInfo.Bitrate > 0 {
		sub["bitrate"] = c.mediaInfo.Bitrate
	}
	if c.mediaInfo.AudioQuality != "" {
		sub["audio_quality"] = c.mediaInfo.AudioQuality
	}
	if c.mediaInfo.Format > 0 {
		sub["format"] = c.mediaInfo.Format
	}
	return sub
}

func (c *Connect) SetInitialVolume(v int) {
	c.initialVolume.Store(int32(min(max(v, 0), 65535)) + 1)
}

func NewConnect(id, name string, emit func(ConnectEvent)) *Connect {
	ctx, cancel := context.WithCancel(context.Background())
	link, interrupt := context.WithCancel(ctx)
	return &Connect{ID: id, Name: name, DeviceType: "computer", poke: [2]chan struct{}{make(chan struct{}, 1), make(chan struct{}, 1)}, link: link, interrupt: interrupt, ctx: ctx, cancel: cancel, emit: emit, host: "spclient.wg.spotify.com"}
}

func (c *Connect) Start() {
	c.wg.Add(2)
	go func() { defer c.wg.Done(); c.loop(false) }()
	go func() { defer c.wg.Done(); c.loop(true) }()
}

func (c *Connect) Close() { c.cancel(); c.wg.Wait() }

func (c *Connect) notify(kind string, data json.RawMessage, err error) {
	if c.ctx.Err() == nil && c.emit != nil {
		c.emit(ConnectEvent{kind, data, err})
	}
}

func (c *Connect) request(ctx context.Context, method, path, connection string, body any) (json.RawMessage, error) {
	return c.requestOnce(ctx, method, path, connection, body, true)
}

func (c *Connect) requestOnce(ctx context.Context, method, path, connection string, body any, renew bool) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	id, err := CurrentIdentity()
	if err != nil {
		return nil, errors.New(l10n.T("Connect: 请重新登录"))
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, "https://"+c.host+path, bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New(l10n.T("Connect: 请求地址无效"))
	}
	req.Header.Set("Authorization", "Bearer "+id.Token)
	req.Header.Set("client-token", id.ClientToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", BrowserUserAgent())
	req.Header.Set("Origin", "https://open.spotify.com")
	req.Header.Set("Referer", "https://open.spotify.com/")
	req.Header.Set("app-platform", "WebPlayer")
	if connection != "" {
		req.Header.Set("X-Spotify-Connection-Id", connection)
	}
	res, err := Client.Do(req)
	if err != nil {
		return nil, errors.New(l10n.T("Connect: 网络请求失败"))
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusUnauthorized && renew {
		if _, err := RenewedIdentity(); err != nil {
			return nil, errors.New(l10n.T("Connect: 身份刷新失败，请重新登录"))
		}
		return c.requestOnce(ctx, method, path, connection, body, false)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		turned := &ConnectError{Path: path, Status: res.StatusCode}
		var why struct {
			Type    string `json:"error_type"`
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &why) == nil {
			turned.Type, turned.Message = why.Type, why.Message
		}
		return nil, turned
	}
	return data, nil
}

// Reconnect interrupts both dealer reads and backoff timers without stopping playback.
func (c *Connect) Reconnect() {
	c.linkMu.Lock()
	defer c.linkMu.Unlock()
	c.interrupt()
	c.link, c.interrupt = context.WithCancel(c.ctx)
}

// Stale reports whether a link is down, or silent for longer than the dealer
// takes to answer a ping. It goes by the wall clock, as the other one stands
// still while a phone sleeps.
func (c *Connect) Stale() bool {
	for i := range c.heard {
		if time.Now().UnixNano()-c.heard[i].Load() > int64(35*time.Second) {
			return true
		}
	}
	return false
}

// reviveWait is how long a link silent through a suspension has to answer.
var reviveWait = 3 * time.Second

// Revive pings links that have been silent and calls dead if one does not
// answer. A link can outlive a suspension with what came meanwhile unread,
// such as playback handed to this device: cut at once, that was lost.
func (c *Connect) Revive(dead func()) {
	asked := time.Now().UnixNano()
	for i := range c.heard {
		if c.heard[i].Load() == 0 {
			dead()
			return
		}
		select {
		case c.poke[i] <- struct{}{}:
		default:
		}
	}
	time.AfterFunc(reviveWait, func() {
		for i := range c.heard {
			if c.ctx.Err() == nil && c.heard[i].Load() < asked {
				dead()
				return
			}
		}
	})
}

func (c *Connect) loop(receiver bool) {
	delay := time.Second
	for c.ctx.Err() == nil {
		c.linkMu.Lock()
		link := c.link
		c.linkMu.Unlock()
		err := c.session(link, receiver)
		if link.Err() != nil {
			delay = time.Second
			continue
		}
		kind := "observer_offline"
		if receiver {
			kind = "receiver_offline"
		}
		c.notify(kind, nil, err)
		timer := time.NewTimer(delay)
		select {
		case <-link.Done():
			timer.Stop()
			delay = time.Second
			continue
		case <-timer.C:
		}
		delay = min(delay*2, 30*time.Second)
	}
}

func (c *Connect) session(link context.Context, receiver bool) error {
	id, err := CurrentIdentity()
	if err != nil {
		return errors.New(l10n.T("Connect: 登录身份不可用"))
	}
	ctx, cancel := context.WithCancel(link)
	defer cancel()
	address := "wss://dealer.spotify.com/?access_token=" + url.QueryEscape(id.Token)
	conn, _, err := websocket.Dial(ctx, address, &websocket.DialOptions{HTTPClient: Client, HTTPHeader: http.Header{"User-Agent": {BrowserUserAgent()}}})
	if err != nil {
		return errors.New(l10n.T("Connect: Dealer 连接失败"))
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4 << 20)
	heard, poke := &c.heard[0], c.poke[0]
	if receiver {
		heard, poke = &c.heard[1], c.poke[1]
	}
	go func() {
		timer := time.NewTicker(25 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			case <-poke:
			}
			writeCtx, stop := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Write(writeCtx, websocket.MessageText, []byte(`{"type":"ping"}`))
			stop()
			if err != nil {
				cancel()
				return
			}
		}
	}()
	defer heard.Store(0)
	registered := false
	connection := ""
	defer func() {
		if !registered || link.Err() != nil && c.ctx.Err() == nil {
			return
		}
		cleanup, stop := context.WithTimeout(context.Background(), 3*time.Second)
		if c.ctx.Err() == nil {
			defer context.AfterFunc(link, stop)()
		}
		defer stop()
		if receiver {
			_, _ = c.request(cleanup, http.MethodDelete, "/track-playback/v1/devices/"+c.ID, "", map[string]any{"debug_source": "deregister"})
		} else {
			_, _ = c.request(cleanup, http.MethodDelete, "/connect-state/v1/devices/"+c.ID+"-observer", connection, nil)
		}
	}()
	for {
		readCtx, stop := context.WithTimeout(ctx, 60*time.Second)
		_, raw, err := conn.Read(readCtx)
		stop()
		if err != nil {
			return errors.New(l10n.T("Connect: Dealer 已断开"))
		}
		heard.Store(time.Now().UnixNano())
		var msg struct {
			Type     string            `json:"type"`
			URI      string            `json:"uri"`
			Headers  map[string]string `json:"headers"`
			Payloads []json.RawMessage `json:"payloads"`
		}
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		if msg.Type != "message" {
			continue
		}
		nextConnection := ""
		for key, value := range msg.Headers {
			if strings.EqualFold(key, "Spotify-Connection-Id") {
				nextConnection = value
			}
		}
		if strings.HasPrefix(msg.URI, "hm://pusher/v1/connections/") && nextConnection != "" {
			connection = nextConnection
			if receiver {
				err = c.registerReceiver(ctx, connection)
			} else {
				body := map[string]any{"member_type": "CONNECT_STATE", "device": map[string]any{"device_info": map[string]any{"capabilities": map[string]any{"can_be_player": false, "hidden": true, "needs_full_player_state": true}}}}
				var data json.RawMessage
				data, err = c.request(ctx, http.MethodPut, "/connect-state/v1/devices/"+c.ID+"-observer", connection, body)
				if err == nil {
					c.notify("cluster", data, nil)
				}
			}
			if err != nil {
				return err
			}
			registered = true
			kind := "observer_ready"
			if receiver {
				kind = "receiver_ready"
			}
			c.notify(kind, nil, nil)
			continue
		}
		for _, payload := range msg.Payloads {
			data, err := decodeConnectPayload(payload)
			if err != nil {
				continue
			}
			switch msg.URI {
			case "hm://connect-state/v1/cluster":
				if !receiver {
					c.notify("cluster", data, nil)
				}
			case "hm://track-playback/v1/command":
				if receiver {
					c.notify("command", data, nil)
				}
			}
		}
	}
}

func decodeConnectPayload(raw json.RawMessage) (json.RawMessage, error) {
	var encoded string
	if json.Unmarshal(raw, &encoded) != nil {
		return raw, nil
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	if len(data) > 2 && data[0] == 0x1f && data[1] == 0x8b {
		reader, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer reader.Close()
		data, err = io.ReadAll(io.LimitReader(reader, (4<<20)+1))
		if err != nil {
			return nil, err
		}
	}
	if len(data) > 4<<20 || !json.Valid(data) {
		return nil, errors.New("invalid Connect payload")
	}
	return data, nil
}

func (c *Connect) registerReceiver(ctx context.Context, connection string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	vol := 52428
	if initial := c.initialVolume.Load(); initial != 0 {
		vol = int(initial) - 1
	}
	adjustable := !c.FixedVolume.Load()
	body := map[string]any{
		"device": map[string]any{"brand": "spotify", "device_id": c.ID, "device_type": c.DeviceType, "model": "web_player", "name": c.Name, "metadata": map[string]any{}, "is_group": false, "platform_identifier": platformIdentifierForUA(BrowserUserAgent()),
			"capabilities": map[string]any{"change_volume": adjustable, "enable_play_token": true, "supports_file_media_type": true, "play_token_lost_behavior": "pause", "disable_connect": false, "audio_podcasts": true, "video_playback": false, "manifest_formats": manifestFormatsForOS(runtime.GOOS)}},
		"outro_endcontent_snooping": false, "connection_id": connection, "client_version": CurrentHarmonySDKID(), "volume": vol,
	}
	raw, err := c.request(ctx, http.MethodPost, "/track-playback/v1/devices", "", body)
	if err != nil {
		log.Printf("connect: register receiver device_type=%s change_volume=%t: %v", c.DeviceType, adjustable, err)
		var turned *ConnectError
		if c.DeviceType != "computer" && errors.As(err, &turned) && (turned.Status == http.StatusBadRequest || turned.Status == http.StatusForbidden || turned.Status == http.StatusUnprocessableEntity) {
			// The web player this registers as may only be a computer: the
			// next try, once the link is back, says so.
			c.DeviceType = "computer"
		}
		return err
	}
	var result struct {
		Seq int64 `json:"initial_seq_num"`
	}
	if err = json.Unmarshal(raw, &result); err != nil {
		return err
	}
	c.seq = result.Seq
	log.Printf("connect: receiver registered device_type=%s change_volume=%t initial_seq_num=%d", c.DeviceType, adjustable, result.Seq)
	return nil
}

var (
	transferMaxRetries  = 5
	transferBackoffBase = 250 * time.Millisecond
	transferBackoffMax  = 2 * time.Second
)

func (c *Connect) Transfer(target string) error {
	path := "/connect-state/v1/connect/transfer/from/" + c.ID + "-observer/to/" + url.PathEscape(target)
	body := map[string]any{"transfer_options": map[string]string{"restore_paused": "restore"}}
	delay := max(transferBackoffBase, 0)
	for attempt := 0; ; attempt++ {
		if err := c.ctx.Err(); err != nil {
			return err
		}
		_, err := c.request(c.ctx, http.MethodPost, path, "", body)
		if err == nil {
			return nil
		}
		var ce *ConnectError
		if !errors.As(err, &ce) || ce.Status != http.StatusConflict || attempt >= transferMaxRetries {
			return err
		}
		wait := delay
		if transferBackoffMax > 0 {
			wait = min(wait, transferBackoffMax)
		}
		timer := time.NewTimer(wait)
		select {
		case <-c.ctx.Done():
			timer.Stop()
			return c.ctx.Err()
		case <-timer.C:
		}
		delay = wait * 2
		if transferBackoffMax > 0 {
			delay = min(delay, transferBackoffMax)
		}
	}
}

func (c *Connect) Command(target, endpoint string, extra map[string]any) error {
	command := map[string]any{"endpoint": endpoint}
	for key, value := range extra {
		command[key] = value
	}
	_, err := c.request(c.ctx, http.MethodPost, "/connect-state/v1/player/command/from/"+c.ID+"-observer/to/"+url.PathEscape(target), "", map[string]any{"command": command})
	var turned *ConnectError
	if errors.As(err, &turned) {
		turned.Endpoint = endpoint
	}
	return err
}

// ConnectError is Spotify turning a Connect request down: the command, if it
// was one, and what Spotify said of why.
type ConnectError struct {
	Endpoint, Path string
	Status         int
	Type, Message  string // the error_type and message of its answer
}

func (e *ConnectError) Error() string {
	s := fmt.Sprintf("Connect: %s HTTP %d", e.Path, e.Status)
	if e.Endpoint != "" {
		s = fmt.Sprintf("Connect: %s %s HTTP %d", e.Endpoint, e.Path, e.Status)
	}
	if why := strings.TrimSpace(e.Type + " " + e.Message); why != "" {
		s += ": " + why
	}
	return s
}

// reported is a state Spotify was told of, and whether it played.
type reported struct {
	state   string
	playing bool
}

// Report tells Spotify where this device plays: at position of duration
// ms, moving at speed (0 paused, else how fast it plays), which the other
// devices showing it move their progress by.
func (c *Connect) Report(ref any, position, duration int64, speed float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	// debug_source must be one of Harmony's enum members; "vinyl" was rejected
	// with INVALID_PARAMETER (HTTP 400). As the web player has it, a song that
	// begins is started_playing and one that goes on after a pause resume:
	// progress is only for what Spotify knows to play already.
	now := reported{playing: speed != 0}
	if r, ok := ref.(map[string]any); ok {
		now.state, _ = r["state_id"].(string)
	}
	source := "progress"
	switch {
	case !now.playing:
		source = "pause"
	case now.state != c.told.state || c.told == reported{}:
		source = "started_playing"
	case !c.told.playing:
		source = "resume"
	}
	body := map[string]any{
		"seq_num":           c.seq,
		"state_ref":         ref,
		"sub_state":         c.subStateLocked(position, duration, speed),
		"previous_position": c.lastPos,
		"debug_source":      source,
	}
	c.lastPos = position
	asked := time.Now()
	raw, err := c.request(c.ctx, http.MethodPut, "/track-playback/v1/devices/"+c.ID+"/state", "", body)
	if err == nil {
		if now != c.told {
			log.Printf("connect: told Spotify %s at=%ds, answered in %dms", source, position/1000, time.Since(asked).Milliseconds())
		}
		c.told = now
		if len(raw) > 0 {
			c.notify("report", raw, nil)
		}
	}
	return err
}

func (c *Connect) Reject(machine ConnectMachine, ref *ConnectRef, current any, position, duration int64, speed float64) error {
	if ref == nil || ref.Index < 0 || ref.Index >= len(machine.States) {
		return errors.New(l10n.T("Connect: 无效冲突状态"))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	// Like the web player's _rejectState (_generateStatePayload with no
	// debug_source), state_conflict omits debug_source altogether.
	body := map[string]any{"seq_nums": []int64{c.seq}, "state_ref": current, "sub_state": c.subStateLocked(position, duration, speed), "rejected_state_refs": []any{map[string]any{"state_machine_id": machine.ID, "state_id": machine.States[ref.Index].ID, "paused": ref.Paused}}}
	raw, err := c.request(c.ctx, http.MethodPost, "/track-playback/v1/devices/"+c.ID+"/state_conflict", "", body)
	if err != nil {
		return err
	}
	var response struct {
		Commands []json.RawMessage `json:"commands"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &response) == nil {
		for _, command := range response.Commands {
			c.notify("command", command, nil)
		}
	}
	return nil
}

func (c *Connect) Volume(target string, volume float64) error {
	_, err := c.request(c.ctx, http.MethodPut, "/connect-state/v1/connect/volume/from/"+c.ID+"-observer/to/"+url.PathEscape(target), "", map[string]any{"volume": int(min(max(volume, 0), 1) * 65535)})
	return err
}
