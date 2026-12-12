package interactive

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
)

type fixture struct {
	t       *testing.T
	host    *httptest.Server
	session string
	cfg     Config
}

func setup(t *testing.T, c Config) fixture {
	t.Helper()
	c.PairKey = partner.Key()
	c.Secret = "example"
	if _, err := NewServer(c); err == nil {
		t.Fatal("missing approval")
	}
	c.Approved = true
	s, err := NewServer(c)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.Register(mux)
	host := httptest.NewTLSServer(partner.Private(mux))
	t.Cleanup(func() { host.Close(); s.Cleanup(true) })
	var client struct {
		Session string
		Waiting bool
	}
	if err = partner.Post(t.Context(), host.Client(), host.URL+"/"+c.Platform+"/connect", c.PairKey, map[string]string{"room": c.WebRoom}, &client); err != nil || !client.Waiting || !partner.ValidKey(client.Session) {
		t.Fatal("passive connection", err)
	}
	return fixture{t, host, client.Session, c}
}
func (f fixture) send(b []byte, h map[string]string, status int) {
	f.t.Helper()
	req, err := http.NewRequestWithContext(f.t.Context(), "POST", f.host.URL+"/"+f.cfg.Platform+"/events", bytes.NewReader(b))
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	for k, v := range h {
		req.Header.Add(k, v)
	}
	res, err := f.host.Client().Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != status {
		f.t.Fatalf("wanted %d, got %d", status, res.StatusCode)
	}
	if status == 200 && f.cfg.Platform == "kuaishou" {
		var result struct{ Result int }
		if partner.Decode(res.Body, &result) != nil || result.Result != 1 {
			f.t.Fatal("receipt result")
		}
	}
}
func (f fixture) read() []chat.Event {
	f.t.Helper()
	var page struct{ Events []chat.Event }
	if err := partner.Post(f.t.Context(), f.host.Client(), f.host.URL+"/"+f.cfg.Platform+"/poll", f.session, struct{}{}, &page); err != nil {
		f.t.Fatal(err)
	}
	for _, e := range page.Events {
		if e.Platform != f.cfg.Platform || e.RoomID != f.cfg.WebRoom || e.AuthorID != "" || f.cfg.Platform != "huya" && e.PublishedAt.IsZero() {
			f.t.Fatal("wrong room or non-minimal event", e)
		}
	}
	b, _ := json.Marshal(page)
	for _, sentinel := range []string{"app-identity", "host-secret", "audience-id", "private-avatar", "load-test", "binding-code", "test-gift", "another-room"} {
		if bytes.Contains(b, []byte(sentinel)) {
			f.t.Fatal("exposed private or test data")
		}
	}
	return page.Events
}

func TestSignatureVectors(t *testing.T) {
	// Independently generated reference digests of synthetic UTF-8 input.
	if douyinSignature("live_comment", "sample123", "999", "1760000000123", []byte(`[{"msg_id":"one","content":"你好"}]`), "example") != "TTbjxAobTkphEXVaRGw0/g==" {
		t.Fatal("douyin")
	}
	if kwaiSignature([]byte(`{"message_id":"fixture"}`), "example") != "9fe23a57ca6d0f3ab4086ac6c0184562" {
		t.Fatal("kuaishou")
	}
}

func TestDouyin(t *testing.T) {
	f := setup(t, Config{Platform: "douyin", WebRoom: "123456", RoomID: "9223372036854775807"})
	stamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	headers := func(kind, room, ts, body string) map[string]string {
		return map[string]string{"x-roomid": room, "x-msg-type": kind, "x-timestamp": ts, "x-nonce-str": "abc", "x-signature": douyinSignature(kind, "abc", room, ts, []byte(body), f.cfg.Secret)}
	}
	msg := `[{"msg_id":"a","nickname":"小鸥","content":"加入","sec_openid":"audience-id","timestamp":1700000000,"avatar_url":"private-avatar"}]`
	signed := headers("live_comment", f.cfg.RoomID, stamp, msg)
	f.send([]byte(msg), headers("live_comment", "123456", stamp, msg), 401)
	f.send([]byte(msg), headers("live_comment", f.cfg.RoomID, "1700000000000", msg), 401)
	f.send([]byte(msg+" "), signed, 401)
	signed["X-Roomid"] = f.cfg.RoomID
	f.send([]byte(msg), signed, 401)
	send := func(kind, body string) { f.send([]byte(body), headers(kind, f.cfg.RoomID, stamp, body), 200) }
	send("live_comment", msg)
	send("live_comment", msg)
	send("live_gift", `[{"msg_id":"b","test":true,"nickname":"test-gift","gift_num":1},{"msg_id":"c","gift_num":2,"gift_value":9007199254740995,"timestamp":1700000000123}]`)
	send("live_like", `[{"msg_id":"d","like_num":9}]`)
	send("live_fansclub", `[{"msg_id":"e","fansclub_level":2,"fansclub_reason_type":1},{"msg_id":"f","fansclub_level":1,"fansclub_reason_type":2}]`)
	e := f.read()
	if len(e) != 5 || e[0].Text != "加入" || e[0].AuthorName != "小鸥" || e[0].PublishedAt.Unix() != 1700000000 || e[1].Amount == nil || e[1].Amount.Decimal != "9007199254740995" || e[1].Amount.Currency != "分" || e[1].PublishedAt.UnixMilli() != 1700000000123 || e[2].SourceUnits != "× 9" || e[3].Badges != "粉丝团 Lv.2" || e[4].Text != "加入粉丝团" {
		t.Fatal(e)
	}
}

func TestKuaishou(t *testing.T) {
	f := setup(t, Config{Platform: "kuaishou", WebRoom: "game-demo", RoomID: "binding-code", AppID: "app-identity", HostID: "host-secret"})
	envelope := func(kind, id, body string) string {
		return `{"event":"LIVE_INTERACTION_DATA","timestamp":` + strconv.FormatInt(time.Now().UnixMilli(), 10) + `,"message_id":"varies","app_id":"app-identity","data":{"room_code":"binding-code","author_open_id":"host-secret","push_type":"` + kind + `","unique_message_id":"` + id + `","payload":` + body + `}}`
	}
	post := func(body string, status int) {
		f.send([]byte(body), map[string]string{"kwaisign": kwaiSignature([]byte(body), f.cfg.Secret)}, status)
	}
	msg := envelope("liveComment", "first", `[{"content":"ok","userInfo":{"userName":"小林","userId":"audience-id","headUrl":"private-avatar"}},{"content":"2"}]`)
	f.send([]byte(msg), nil, 401)
	f.send([]byte(msg), map[string]string{"kwaisign": kwaiSignature([]byte(msg+" "), f.cfg.Secret)}, 401)
	for _, id := range []string{"app-identity", "host-secret", "binding-code"} {
		post(strings.Replace(msg, id, "another-room", 1), 403)
	}
	post(strings.Replace(msg, "LIVE_INTERACTION_DATA", "LIVE_INTERACTION_DATA_TEST", 1), 200)
	post(envelope("liveComment", "stress_ABC", `[{"content":"load-test"}]`), 200)
	post(envelope("liveComment", "ok", `[{"content":"load-test","userInfo":{"userId":"stress_9"}}]`), 200)
	post(msg, 200)
	post(strings.Replace(msg, "varies", "retry", 1), 200)
	post(envelope("giftSend", "g", `[{"giftName":"星星","giftCount":10,"giftTotalPrice":200}]`), 200)
	post(envelope("liveLike", "l", `[{"count":3},{"superFansGroupType":2,"openType":1}]`), 200)
	for _, kind := range []string{"follow", "share", "fansGroupJoin"} {
		post(envelope(kind, kind, `[{}]`), 200)
	}
	post(envelope("noble", "n", `[{"nobleType":20,"tradeType":4}]`), 200)
	e := f.read()
	if len(e) != 9 || e[0].AuthorName != "小林" || e[1].Text != "2" || e[2].Amount == nil || e[2].Amount.Currency != "快币" || e[2].Amount.Decimal != "200" || e[2].SourceUnits != "× 10" || e[3].Kind != "like" || e[4].Badges != "钻粉团" || e[5].Kind != "follow" || e[6].Kind != "share" || e[7].Kind != "membership" || e[8].Badges != "伯爵" {
		t.Fatal(e)
	}
}
