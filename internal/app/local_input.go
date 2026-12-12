package app

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

// LocalPair is returned only on an authenticated, explicit setup request.
// It is not part of Status, Form, diagnostics or any saved profile.
type LocalPair struct {
	URL  string `json:"url"`
	Body string `json:"body"`
}

func (a *App) LocalPair(profile, id, room, mode string) (LocalPair, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profile); err != nil {
		return LocalPair{}, err
	}
	cfg := a.store.Settings()
	if localReceiver(id, mode) && cfg.Extra[id] == room && cfg.ExtraMode(id) == mode {
		a.mu.Lock()
		defer a.mu.Unlock()
		if j := a.jobs[id]; j != nil && j.local.Body != "" {
			return j.local, nil
		}
	}
	return LocalPair{}, errors.New("请先连接对应的本机接收方式")
}

type localBatch struct {
	Version  int            `json:"version"`
	Platform string         `json:"platform"`
	Room     string         `json:"room"`
	Session  string         `json:"session"`
	Events   []BrowserEntry `json:"events,omitempty"`
}

type localInput struct {
	host, mode string
	key        localBatch
	queue      chan []chat.Event
	owncast    owncastDelivery
}

// N Air substitutes percent-encoded URL arguments. Body placeholders only
// escape quotes, so the POST body is static (including the secret). Never put
// session material into the URL, which may be part of upstream diagnostics.
// https://github.com/n-air-app/n-air-app/wiki/http_relation
const nairQuery = "?id={id}&type={type}&owner={isOwner}&premium={isPremium}&anonymous={isAnonymous}&name={name}&text={comment}"

func localReceiver(id, mode string) bool {
	return mode == "local" || id == "niconico" && mode == "nair" || id == "owncast" && mode == "official"
}

func localSource(id string) sourceRun {
	return func(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
		if _, err := rooms.Extra(id, c.Room); err != nil || c.LocalSetup == nil || !localReceiver(id, c.Mode) {
			return fmt.Errorf("本机接收设置无效：%w", chat.ErrAction)
		}
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return fmt.Errorf("无法开启本机接收端口：%w", chat.ErrAction)
		}
		receiver := &localInput{host: ln.Addr().String(), mode: c.Mode, key: localBatch{Version: 1, Platform: id, Room: c.Room, Session: config.Random()}, queue: make(chan []chat.Event, 32)}
		// This server deliberately has no console, credentials, outbound requests
		// or other handlers. Closing the chat tears down its listener and session.
		srv := &http.Server{Handler: receiver, ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 4 * time.Second, WriteTimeout: 4 * time.Second, IdleTimeout: 8 * time.Second, MaxHeaderBytes: 24 << 10, ErrorLog: log.New(io.Discard, "", 0)}
		done := make(chan struct{})
		go func() { defer close(done); _ = srv.Serve(ln) }()
		defer func() {
			_ = srv.Close()
			_ = ln.Close()
			<-done
			c.LocalSetup("", "")
		}()
		target := "http://" + receiver.host + "/events"
		if c.Mode == "nair" {
			target += nairQuery
		}
		body, _ := json.Marshal(receiver.key)
		if c.Mode == "official" {
			// Owncast creates the JSON body. Pair using its per-webhook
			// signing secret, never part of the endpoint or request logs.
			body = []byte(receiver.key.Session)
		}
		c.LocalSetup(target, string(body))
		const waiting = "等待本场已配对的本机应用发送消息"
		report("CONNECTING", waiting)
		lifetime := time.NewTimer(12 * time.Hour)
		defer lifetime.Stop()
		quiet := time.NewTimer(2 * time.Minute)
		defer quiet.Stop()
		connected := false
		for {
			select {
			case <-done:
				return fmt.Errorf("本机接收服务已退出：%w", chat.ErrAction)
			case <-ctx.Done():
				return ctx.Err()
			case <-lifetime.C:
				return fmt.Errorf("本场配对已到期，请重新连接：%w", chat.ErrAction)
			case <-quiet.C:
				if connected {
					report("CONNECTING", waiting)
					connected = false
				}
			case batch := <-receiver.queue:
				quiet.Reset(2 * time.Minute)
				if !connected {
					report("CONNECTED", "已收到本机应用的消息")
					connected = true
				}
				for _, event := range batch {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					emit(event)
				}
			}
		}
	}
}

func (in *localInput) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || peer != "127.0.0.1" || r.Host != in.host || r.URL.EscapedPath() != "/events" || r.URL.IsAbs() || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
		w.WriteHeader(403)
		return
	}
	if origins := r.Header.Values("Origin"); len(origins) > 0 {
		// N Air is a desktop app. An opaque Electron origin alone is never
		// authorization. Every POST must also contain the single-room key.
		if len(origins) != 1 || in.mode != "nair" || origins[0] != "null" {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", "null")
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") == "POST" {
			w.Header().Set("Access-Control-Allow-Methods", "POST")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.WriteHeader(204)
			return
		}
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	ct, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || ct != "application/json" {
		w.WriteHeader(415)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		w.WriteHeader(413)
		return
	}
	if in.mode == "official" {
		if r.URL.RawQuery != "" || r.URL.ForceQuery || in.key.Platform != "owncast" {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(in.owncast.deliver(in.key, r.Header.Values("Owncast-Signature"), data, in.queue, time.Now().Unix()))
		return
	}
	var b localBatch
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if !utf8.Valid(data) || dec.Decode(&b) != nil || dec.Decode(&struct{}{}) != io.EOF {
		w.WriteHeader(400)
		return
	}
	if subtle.ConstantTimeCompare([]byte(b.Session), []byte(in.key.Session)) != 1 || b.Version != 1 || b.Platform != in.key.Platform || b.Room != in.key.Room {
		w.WriteHeader(403)
		return
	}
	if in.mode == "nair" {
		e, ok := nairEntry(r.URL.RawQuery)
		if !ok || b.Events != nil {
			w.WriteHeader(400)
			return
		}
		if e.Kind == "" {
			w.WriteHeader(204)
			return
		}
		b.Events = []BrowserEntry{e}
	} else if r.URL.RawQuery != "" || r.URL.ForceQuery || len(b.Events) < 1 || len(b.Events) > 24 {
		w.WriteHeader(400)
		return
	}
	events := make([]chat.Event, 0, len(b.Events))
	for _, v := range b.Events {
		event, err := v.externalEvent(in.mode, b.Platform, b.Room, b.Session)
		if err != nil || event.Kind == "" {
			w.WriteHeader(400)
			return
		}
		events = append(events, event)
	}
	select {
	case in.queue <- events:
		w.WriteHeader(204)
	default:
		w.WriteHeader(429)
	}
}

func nairEntry(raw string) (BrowserEntry, bool) {
	values, err := url.ParseQuery(raw)
	if err != nil || len(values) != 7 {
		return BrowserEntry{}, false
	}
	for _, k := range []string{"id", "type", "owner", "premium", "anonymous", "name", "text"} {
		if len(values[k]) != 1 || !utf8.ValidString(values.Get(k)) {
			return BrowserEntry{}, false
		}
	}
	for _, k := range []string{"owner", "premium", "anonymous"} {
		if s := values.Get(k); s != "" && s != "true" && s != "false" {
			return BrowserEntry{}, false
		}
	}
	event := BrowserEntry{EventID: values.Get("id"), Text: values.Get("text"), Author: values.Get("name")}
	switch values.Get("type") {
	case "normal", "operator":
		event.Kind = "text"
	case "gift":
		event.Kind = "gift"
	case "nicoad":
		event.Kind = "promotion"
	case "emotion":
		event.Kind = "text"
		if utf8.RuneCountInString(event.Text) <= 128 {
			event.Emotes = event.Text
		}
	default:
		// Internal, hidden and application-only notifications are not comments.
		return BrowserEntry{}, true
	}
	if values.Get("anonymous") != "false" {
		event.Author = "匿名"
	}
	var badges []string
	if values.Get("type") == "operator" || values.Get("owner") == "true" {
		badges = append(badges, "配信者")
	}
	if values.Get("premium") == "true" {
		badges = append(badges, "Premium")
	}
	event.Badges = strings.Join(badges, " · ")
	return event, true
}
