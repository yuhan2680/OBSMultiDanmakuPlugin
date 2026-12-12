package extra

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/net/html"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

// The viewer socket is a separate, permission-gated source. It cannot
// access API v2 credentials, paywalls, archives or the stream player.
const twitOrigin = "https://twitcasting.tv"

// The HTML tokenizer follows browser rules and discards duplicate
// attributes. A second access or identity flag makes a proof ambiguous,
// so check the original markup of the few tags used as evidence too.
var twitAttr = regexp.MustCompile(`\s(data-[a-z0-9_-]+|class|id|content|name)\b`)

func twitUnambiguous(tag string) bool {
	names := twitAttr.FindAllStringSubmatch(strings.ToLower(tag), 129)
	if len(names) > 128 {
		return false
	}
	seen := map[string]bool{}
	for _, m := range names {
		if seen[m[1]] {
			return false
		}
		seen[m[1]] = true
	}
	return true
}

var (
	errTwitWeb  = fmt.Errorf("无法核对 TwitCasting 的公开直播、频道或访问权限：%w", chat.ErrAction)
	errTwitStop = fmt.Errorf("TwitCasting 直连已中断或场次改变，请重新核对许可：%w", chat.ErrAction)
	twitNode    = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.twitcasting\.tv$`)
)

type twitBroadcast struct {
	channel, movie string
	started        int64
}

func twitPage(body []byte, room string) (twitBroadcast, bool) {
	var b twitBroadcast
	b.channel = room
	if len(body) == 0 || len(body) > 2<<20 {
		return b, false
	}
	// Match the header, live timer, comment container and anonymous page
	// independently. Recommended videos elsewhere on the page are irrelevant.
	var on, guest, creator, header, timer, comments bool
	t := html.NewTokenizer(bytes.NewReader(body))
	for {
		switch t.Next() {
		case html.ErrorToken:
			return b, t.Err() == io.EOF && on && guest && creator && header && timer && comments
		case html.StartTagToken, html.SelfClosingTagToken:
			raw := string(t.Raw())
			tok := t.Token()
			if tok.Data != "meta" && tok.Data != "body" && tok.Data != "nav" && tok.Data != "div" && tok.Data != "span" {
				continue
			}
			attrs := make(map[string]string, len(tok.Attr))
			for _, a := range tok.Attr {
				attrs[a.Key] = a.Val
			}
			switch {
			case tok.Data == "body":
				if on || attrs["data-is-onlive"] != "true" {
					return b, false
				}
				on = true
			case tok.Data == "nav" && attrs["data-is-login"] != "":
				if guest || attrs["data-is-login"] != "false" {
					return b, false
				}
				guest = true
			case tok.Data == "meta" && attrs["name"] == "twitter:creator":
				if creator || !strings.EqualFold(attrs["content"], room) {
					return b, false
				}
				creator = true
			case tok.Data == "div" && slices.Contains(strings.Fields(attrs["class"]), "tw-user-header"):
				if header || !strings.EqualFold(attrs["data-user-id"], room) {
					return b, false
				}
				header = true
			case tok.Data == "span" && attrs["id"] == "updatetimer":
				n, err := strconv.ParseInt(attrs["data-started-at"], 10, 64)
				if timer || err != nil || n <= 0 || attrs["data-live-type"] != "live" {
					return b, false
				}
				b.started = n
				timer = true
			case tok.Data == "div" && attrs["id"] == "comment-list-app":
				pass, hasPass := attrs["data-passcode"]
				viewer, hasViewer := attrs["data-audience-id"]
				if comments || !hasPass || pass != "" || !hasViewer || viewer != "" || !strings.EqualFold(attrs["data-broadcaster-id"], room) ||
					!tcID.MatchString(attrs["data-movie-id"]) {
					return b, false
				}
				b.movie = attrs["data-movie-id"]
				comments = true
			default:
				continue
			}
			if !twitUnambiguous(raw) {
				return b, false
			}
			if v, set := attrs["data-can-play"]; set && v != "true" {
				return b, false
			}
			for _, k := range []string{"data-is-locked", "data-locked", "data-is-protected", "data-is-private", "data-is-group", "data-is-paid", "data-is-premier", "data-members-only", "data-is-members-only", "data-is-membership-only", "data-is-restricted", "data-is-secret"} {
				if v, set := attrs[k]; set && v != "false" && v != "0" {
					return b, false
				}
			}
		}
	}
}

// Only a single server-issued node under twitcasting.tv with exactly this
// broadcast is accepted. Do not log or persist the short-lived URL or
// include it in returned errors. Preserve the original query encoding.
func twitSocket(raw, movie string) (string, bool) {
	if !tcID.MatchString(movie) || len(raw) > 4096 || strings.ContainsAny(raw, "#\r\n\t ") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "wss" || u.User != nil || !twitNode.MatchString(u.Host) ||
		u.RawPath != "" || u.Path != "/event.pubsub/v1/streams/"+movie+"/events" {
		return "", false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", false
	}
	for _, key := range []string{"token", "n"} {
		v := q.Get(key)
		if len(q[key]) != 1 || v == "" || len(v) > 1024 || strings.Trim(v, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.:-_+=/") != "" {
			return "", false
		}
	}
	if len(q) == 2 {
		return raw + "&gift=1", true
	}
	if len(q) == 3 && len(q["gift"]) == 1 && q.Get("gift") == "1" {
		return raw, true
	}
	return "", false
}

type twitReader struct {
	http             *http.Client
	recheck, timeout time.Duration
}

func (r twitReader) request(ctx context.Context, method, path, form string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, twitOrigin+path, strings.NewReader(form))
	if err != nil {
		return nil, errTwitWeb
	}
	if form != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := r.http.Do(req)
	if err != nil {
		return nil, errTwitWeb
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > limit {
		return nil, errTwitWeb
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(body)) > limit {
		return nil, errTwitWeb
	}
	return body, nil
}

func (r twitReader) inspect(ctx context.Context, room string) (twitBroadcast, error) {
	body, err := r.request(ctx, http.MethodGet, "/"+room, "", 2<<20)
	if err != nil {
		return twitBroadcast{}, errTwitWeb
	}
	b, ok := twitPage(body, room)
	if !ok {
		return twitBroadcast{}, errTwitWeb
	}
	return b, nil
}

func TwitCastingWeb(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	return (twitReader{client, 2 * time.Minute, 35 * time.Second}).run(ctx, c, emit, report)
}

func (r twitReader) run(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if _, err := rooms.Extra("twitcasting", c.Room); err != nil || c.Mode != "web" || !c.DirectReadApproved {
		return errTwitWeb
	}
	b, err := r.inspect(ctx, c.Room)
	if err != nil {
		return err
	}
	raw, err := r.request(ctx, http.MethodPost, "/eventpubsuburl.php", "movie_id="+b.movie, 8192)
	var response struct{ URL string }
	if err != nil || !viewerDocument(raw) || json.Unmarshal(raw, &response) != nil {
		return errTwitWeb
	}
	endpoint, ok := twitSocket(response.URL, b.movie)
	if !ok {
		return errTwitWeb
	}
	ws, err := dialWithClient(ctx, r.http, endpoint, twitOrigin)
	if err != nil {
		return errTwitWeb
	}
	defer ws.CloseNow()
	ws.SetReadLimit(512 << 10)
	report("CONNECTED", "TwitCasting 本场只读直连，断开后需重新确认")
	check := time.Now().Add(r.recheck)
	for {
		// The service sends an empty array when idle. No client writes.
		wait, cancel := context.WithTimeout(ctx, r.timeout)
		kind, data, err := ws.Read(wait)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || (kind != websocket.MessageText && kind != websocket.MessageBinary) {
			return errTwitStop
		}
		if !time.Now().Before(check) {
			active, err := r.inspect(ctx, c.Room)
			if err != nil || active != b {
				return errTwitStop
			}
			check = time.Now().Add(r.recheck)
		}
		if !b.handle(data, emit) {
			return errTwitStop
		}
	}
}
