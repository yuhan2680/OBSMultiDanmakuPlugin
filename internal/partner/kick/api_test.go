package kick

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
)

type upstream struct {
	t                      *testing.T
	key                    *rsa.PrivateKey
	mu                     sync.Mutex
	rejectChat, failDelete bool
	rewards                bool
	removed                []string
	keyRequests            int
}

func (a *upstream) RoundTrip(r *http.Request) (*http.Response, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	w := httptest.NewRecorder()
	endpoint := r.URL.Scheme + "://" + r.URL.Host + r.URL.Path
	if endpoint == tokenEndpoint || endpoint == base+"public-key" {
		if r.Header.Get("Authorization") != "" {
			a.t.Error("unexpected bearer")
		}
	} else if r.Header.Get("Authorization") != "Bearer token" {
		a.t.Error("missing access token")
	}
	switch r.Method + " " + endpoint {
	case "GET " + base + "public-key":
		a.keyRequests++
		data, err := x509.MarshalPKIXPublicKey(&a.key.PublicKey)
		if err != nil {
			return nil, err
		}
		pub := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: data})
		partner.JSON(w, 200, map[string]any{"data": map[string]string{"public_key": string(pub)}})
	case "POST " + tokenEndpoint:
		if r.PostFormValue("grant_type") != "client_credentials" || r.PostFormValue("client_id") != "test" || r.PostFormValue("client_secret") != "fixture" {
			a.t.Error("unexpected token request")
		}
		w.WriteString(`{"access_token":"token","token_type":"bearer","expires_in":3600}`)
	case "GET " + base + "channels":
		if r.URL.Query().Get("slug") != "room" {
			a.t.Error("wrong slug")
		}
		w.WriteString(`{"data":[{"broadcaster_user_id":42,"slug":"room"}]}`)
	case "GET " + base + subscriptions:
		if r.URL.Query().Get("broadcaster_user_id") != "42" {
			a.t.Error("wrong broadcaster id")
		}
		w.WriteString(`{"data":[{"id":"existing","broadcaster_user_id":42,"method":"webhook","version":1,"event":"channel.followed"},{"id":"foreign","broadcaster_user_id":12,"method":"webhook","version":1,"event":"chat.message.sent"}]}`)
	case "POST " + base + subscriptions:
		var v struct {
			User   int64 `json:"broadcaster_user_id"`
			Events []sub
			Method string
		}
		want := len(types) - 1
		if a.rewards {
			want++
		}
		if json.NewDecoder(r.Body).Decode(&v) != nil || v.User != 42 || v.Method != "webhook" || len(v.Events) != want || slices.Contains(v.Events, sub{rewardEvent, 1}) != a.rewards {
			a.t.Error("wrong subscription request")
		}
		var result []any
		for _, e := range v.Events {
			if e.Name == "channel.followed" || e.Version != 1 {
				a.t.Error("duplicate subscription")
			}
			item := map[string]any{"name": e.Name, "version": 1, "subscription_id": "owned-" + e.Name}
			if e.Name == "chat.message.sent" && a.rejectChat {
				item["error"] = "rejected"
				delete(item, "subscription_id")
			}
			result = append(result, item)
		}
		partner.JSON(w, 200, map[string]any{"data": result})
	case "DELETE " + base + subscriptions:
		for _, id := range r.URL.Query()["id"] {
			if !strings.HasPrefix(id, "owned-") || id == "owned-channel.followed" {
				a.t.Error("attempt to remove pre-existing subscription")
			}
		}
		if a.failDelete {
			a.failDelete = false
			w.WriteHeader(503)
			break
		}
		a.removed = append(a.removed, r.URL.Query()["id"]...)
		w.WriteHeader(204)
	default:
		a.t.Error("unknown request")
		w.WriteHeader(404)
	}
	return w.Result(), nil
}

func setup(t *testing.T, rejectChat, failDelete bool) (*Server, *upstream, *httptest.Server) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	api := &upstream{t: t, key: key, rejectChat: rejectChat, failDelete: failDelete}
	s, err := NewServer(Config{Room: "room", ClientID: "test", Secret: "fixture", PairKey: partner.Key()}, api)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.Register(mux)
	server := httptest.NewTLSServer(partner.Private(mux))
	t.Cleanup(server.Close)
	return s, api, server
}

func TestSignedEvents(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "with-rewards"}[enabled], func(t *testing.T) {
			checkSignedEvents(t, enabled)
		})
	}
}

func checkSignedEvents(t *testing.T, rewards bool) {
	s, api, server := setup(t, false, true)
	s.cfg.Rewards, api.rewards = rewards, rewards
	var client struct{ Session string }
	url := server.URL + "/kick/"
	post := func(endpoint, token string, body, out any) error {
		return partner.Post(t.Context(), server.Client(), url+endpoint, token, body, out)
	}
	if err := post("connect", s.cfg.PairKey, map[string]string{"room": "room"}, &client); err != nil {
		t.Fatal(err)
	}
	send := func(id, sub, kind, body string, age time.Duration, tamper bool, expect int) {
		t.Helper()
		stamp := time.Now().Add(age).UTC().Format(time.RFC3339Nano)
		digest := sha256.Sum256([]byte(id + "." + stamp + "." + body))
		sig, err := rsa.SignPKCS1v15(rand.Reader, api.key, crypto.SHA256, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		if tamper {
			body += " "
		}
		req, err := http.NewRequestWithContext(t.Context(), "POST", url+"events", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range map[string]string{"Message-Id": id, "Subscription-Id": sub, "Signature": base64.StdEncoding.EncodeToString(sig), "Message-Timestamp": stamp, "Version": "1", "Type": kind} {
			req.Header.Set("Kick-Event-"+k, v)
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != expect || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("callback %s: %d", id, res.StatusCode)
		}
	}
	const prefix = `{"broadcaster":{"user_id":42,"channel_slug":"room"},`
	const sender = `"sender":{"user_id":99,"username":"test","identity":{"badges":[{"type":"subscriber","count":3}]}},`
	const msg = prefix + sender + `"message_id":"msg-5","replies_to":{"message_id":"reply-2","content":"PRIVATE_COPY","sender":{"username":"PRIVATE_NAME"}},"content":"hello [emote:1:Hi] [emote:1:Hi]"}`
	const kind = "chat.message.sent"
	const subID = "owned-" + kind
	send("tamper", subID, kind, msg, 0, true, 401)
	send("stale", subID, kind, msg, -6*time.Minute, false, 400)
	send("future", subID, kind, msg, 6*time.Minute, false, 400)
	send("foreign", "foreign", kind, msg, 0, false, 204)
	send("wrong", "existing", kind, msg, 0, false, 204)
	send("slug", subID, kind, strings.Replace(msg, "room", "unrelated", 1), 0, false, 204)
	send("user", subID, kind, strings.Replace(msg, "42", "94", 1), 0, false, 204)
	send("one", subID, kind, msg, 0, false, 204)
	send("one", subID, kind, msg, 0, false, 204)
	send("two", "existing", "channel.followed", prefix+`"follower":{"user_id":5,"username":"test"}}`, 0, false, 204)
	for _, name := range []string{"channel.subscription.new", "channel.subscription.renewal"} {
		send(name, "owned-"+name, name, prefix+`"subscriber":{"user_id":5,"username":"test"},"duration":2}`, 0, false, 204)
	}
	send("anon", "owned-channel.subscription.gifts", "channel.subscription.gifts", prefix+`"gifter":{"is_anonymous":true,"user_id":123,"username":"hidden"},"giftees":[{},{}]}`, 0, false, 204)
	send("gift", "owned-kicks.gifted", "kicks.gifted", prefix+sender+`"gift":{"name":"Star","message":"go","amount":600}}`, 0, false, 204)
	const reward = prefix + `"id":"REDEMPTION_CODE","user_input":"PRIVATE_REQUEST","status":"accepted","redeemed_at":"2025-12-02T22:54:19.323Z","reward":{"id":"REWARD_CODE","title":"选颜色","cost":1000,"description":"PRIVATE_DESC"},"redeemer":{"username":"guest","user_id":6}}`
	for _, status := range []string{"pending", "rejected", "future", "accepted", "accepted"} {
		send("rk-"+status, "owned-"+rewardEvent, rewardEvent, strings.Replace(reward, "accepted", status, 1), 0, false, 204)
	}
	send("rk-duplicate", "owned-"+rewardEvent, rewardEvent, reward, 0, false, 204)
	send("rk-anon", "owned-"+rewardEvent, rewardEvent, strings.Replace(strings.Replace(reward, "REDEMPTION_CODE", "OTHER_CODE", 1), `"username":"guest"`, `"is_anonymous":true,"username":"PRIVATE_NAME"`, 1), 0, false, 204)
	send("rk-invalid", "owned-"+rewardEvent, rewardEvent, strings.Replace(strings.Replace(reward, "REDEMPTION_CODE", "MISSING_CODE", 1), `"cost":1000`, `"cost":-1`, 1), 0, false, 204)
	var reply struct {
		Events []chat.Event
		Cursor int
	}
	if err := post("poll", client.Session, map[string]int{"cursor": 0}, &reply); err != nil {
		t.Fatal(err)
	}
	e := reply.Events
	want, owned := 6, len(types)-1
	if rewards {
		want += 2
		owned++
	}
	if len(e) != want || reply.Cursor != want || e[0].RelatedID != "reply-2" || !strings.HasPrefix(e[0].Text, "↩ hello ") || e[0].EventID != "msg-5" || e[0].Emotes != "Hi(1)" || e[0].Badges != "subscriber 3" || e[1].Kind != "follow" || e[2].SourceUnits != "2 个月" || e[3].Kind != "subscription" || e[4].AuthorName != "" || e[4].AuthorID != "" || e[4].SourceUnits != "× 2" || e[5].Amount == nil || e[5].Amount.Decimal != "600" || e[5].Amount.Currency != "KICKs" {
		t.Fatalf("unexpected feed %#v", e)
	}
	raw, _ := json.Marshal(reply)
	if strings.Contains(string(raw), "PRIVATE_") || strings.Contains(string(raw), "_CODE") {
		t.Fatal("redemption details or parent chat leaked")
	}
	if rewards {
		if e[6].Kind != "reward" || e[6].Text != "选颜色" || e[6].SourceUnits != "1000 频道积分" || e[6].Amount != nil || e[6].AuthorName != "guest" || e[6].PublishedAt.UnixMilli() != 1764716059323 || e[6].EventID == e[7].EventID || e[7].AuthorID != "" || e[7].AuthorName != "" {
			t.Fatal("wrong reward or anonymous identity", e[6:])
		}
	}
	if err := post("disconnect", client.Session, struct{}{}, &struct{}{}); !errors.Is(err, partner.ErrUnavailable) {
		t.Fatal("failed removal not reported", err)
	}
	if err := s.Cleanup(false); err != nil {
		t.Fatal("cleanup retry", err)
	}
	send("after", subID, kind, msg, 0, false, 204)
	if err := post("poll", client.Session, map[string]int{"cursor": 0}, &reply); !errors.Is(err, partner.ErrExpired) {
		t.Fatal("revoked client accepted")
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.removed) != owned || api.keyRequests != 1 {
		t.Fatal("cleanup or key caching", api.removed, api.keyRequests)
	}
}
func TestPartialSubscriptions(t *testing.T) {
	s, api, server := setup(t, true, false)
	if err := partner.Post(context.Background(), server.Client(), server.URL+"/kick/connect", s.cfg.PairKey, map[string]string{"room": "room"}, &struct{}{}); !errors.Is(err, partner.ErrRejected) {
		t.Fatal("accepted subscription without chat")
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.removed) != len(types)-2 || slices.Contains(api.removed, "owned-chat.message.sent") {
		t.Fatal("partial subscription cleanup", api.removed)
	}
}
