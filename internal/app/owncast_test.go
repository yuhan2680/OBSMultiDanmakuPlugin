package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const owncastSample = `{"type":"CHAT","eventData":{"id":"sample-1","visible":true,"timestamp":"2026-12-10T01:02:03.000Z","serverURL":"https://stream.example.org","user":{"id":"testuser","displayName":"用户","previousNames":["private"]},"body":"<p>hello &amp; <strong>world</strong> <img alt=\":hi:\" src=\"https://image.invalid/test.png\"></p>","rawBody":"private"}}`

func owncastSignature(key, body string, now int64) string {
	ts := strconv.FormatInt(now, 10)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(ts + "." + body))
	return "t=" + ts + ".s=" + hex.EncodeToString(mac.Sum(nil))
}

func TestOwncastSignatureReplayAndBackpressure(t *testing.T) {
	const now = 1800000000
	key := localBatch{Session: "fixture", Room: "stream.example.org"}
	sign := func(b string, n int64) string { return owncastSignature(key.Session, b, n) }
	sig := sign(owncastSample, now)
	q := make(chan []chat.Event, 1)
	var d owncastDelivery
	send := func(b string, sig ...string) int { return d.deliver(key, sig, []byte(b), q, now) }
	for _, headers := range [][]string{nil, {""}, {sig, sig}, {sig + ".s=aa"}, {sig + ", " + sig}, {sig + "a"}, {sign(owncastSample, now+301)}, {sign(owncastSample, now-301)}, {owncastSignature("wrong", owncastSample, now)}} {
		if send(owncastSample, headers...) != 403 {
			t.Fatal("signature not rejected")
		}
	}
	if send(owncastSample+" ", sig) != 403 {
		t.Fatal("body modified")
	}
	for _, invalid := range []string{strings.Replace(owncastSample, "stream.example.org", "other.example.org", 1),
		strings.Replace(owncastSample, `"visible":true`, `"visible":false,"Visible":true`, 1), owncastSample + "{}"} {
		if send(invalid, sign(invalid, now)) != 400 {
			t.Fatal("invalid event accepted")
		}
	}
	q <- nil
	if send(owncastSample, sig) != 429 {
		t.Fatal("full queue")
	}
	<-q
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Go(func() {
			if send(owncastSample, sig) != 204 {
				t.Error("duplicate should be acknowledged")
			}
		})
	}
	wg.Wait()
	if len(q) != 1 {
		t.Fatal("no event")
	}
	event := (<-q)[0]
	data, _ := json.Marshal(event)
	if event.Text != "hello & world :hi:" || event.Emotes != ":hi:" || event.AuthorName != "用户" || event.AuthorID != "" || strings.Contains(string(data), "private") || strings.Contains(string(data), "image.invalid") {
		t.Fatal(string(data))
	}
	if send(owncastSample, sign(owncastSample, now+1)) != 204 || len(q) != 0 {
		t.Fatal("duplicate delivery")
	}
}

func TestOwncastLocalPair(t *testing.T) {
	a := newLocalFixture(t)
	const site = "owncast"
	const room = "stream.example.org"
	pair := openLocalPair(t, a, site, room, "official")
	cache := a.EmoteCache()
	if !a.OwncastRoomMatches(cache, room) || a.OwncastRoomMatches(cache, "other.example.org") {
		t.Fatal("unconfirmed domain for custom emoji")
	}
	if len(pair.Body) < 32 || strings.Contains(pair.URL, pair.Body) {
		t.Fatal("pairing key")
	}
	for _, mode := range []string{"web", "nair", "local"} {
		if _, err := a.LocalPair("default", site, room, mode); err == nil {
			t.Fatal("pair exposed to other mode")
		}
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 3 * time.Second}
	post := func(p LocalPair, path, secret, body string, status int) {
		t.Helper()
		req, _ := http.NewRequestWithContext(t.Context(), "POST", p.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Owncast-Signature", owncastSignature(secret, body, time.Now().Unix()))
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal("missing listener")
		}
		resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatal("wrong delivery outcome", resp.StatusCode)
		}
	}
	postLocal(t, pair.URL, owncastSample, "", 403)
	post(pair, "?q=test", pair.Body, owncastSample, 400)
	post(pair, "", pair.Body, owncastSample, 204)
	e := localHistory(t, a, site, 1)
	if len(e) != 1 || e[0].Kind != "text" || e[0].Protocol != "official" || e[0].RoomID != room {
		t.Fatal(e)
	}
	post(pair, "", pair.Body, `{"type":"VISIBILITY-UPDATE","eventData":{"ids":["sample-1","future-2"],"visible":false,"serverURL":"https://stream.example.org/"}}`, 204)
	post(pair, "", pair.Body, strings.Replace(owncastSample, "sample-1", "future-2", 1), 204)
	post(pair, "", pair.Body, strings.Replace(owncastSample, "sample-1", "marker", 1), 204)
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
		e = a.Events.Snapshot(site)
		if len(e) > 0 && e[len(e)-1].EventID == "marker" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(e) != 1 || e[0].EventID != "marker" {
		t.Fatal("hidden messages reappeared", e)
	}
	if err := a.ExtraAction("default", site, room, "disconnect"); err != nil {
		t.Fatal(err)
	}
	closedLocalPort(t, pair.URL)
	next := openLocalPair(t, a, site, room, "official")
	if next.Body == pair.Body {
		t.Fatal("session reused")
	}
	post(next, "", pair.Body, owncastSample, 403)
	if err := a.ExtraAction("default", site, room, "remove"); err != nil || a.OwncastRoomMatches(cache, room) {
		t.Fatal("emotes still bound after removal", err)
	}
}

func TestOwncastGenericInputRejectsSignature(t *testing.T) {
	in := localInput{host: "127.0.0.1:1234", mode: "local", key: localBatch{Platform: "owncast", Session: "fixture", Room: "stream.example.org"}}
	r := httptest.NewRequest("POST", "/events", strings.NewReader(owncastSample))
	r.Host = in.host
	r.RemoteAddr = "127.0.0.1:1235"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Owncast-Signature", owncastSignature("fixture", owncastSample, time.Now().Unix()))
	w := httptest.NewRecorder()
	in.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
}
