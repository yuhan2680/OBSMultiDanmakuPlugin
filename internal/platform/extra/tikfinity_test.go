package extra

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestTikFinityMessages(t *testing.T) {
	s := tikStream{channel: "example"}
	for _, tt := range []struct{ json, kind, text, units string }{
		{`{"event":"chat","data":{"comment":"Hi","msgId":"922337203685477580712","nickname":"Viewer","uniqueId":"other","isModerator":true}}`, "text", "Hi", ""},
		{`{"event":"chat","data":{"common":{"roomId":"9007199254740993","msgId":123,"createTime":"1700000000000"},"user":{"nickname":"Viewer"},"comment":"你好"}}`, "text", "你好", ""},
		{`{"event":"gift","data":{"nickname":"Viewer","giftName":"Flower","giftType":1,"repeatEnd":false,"repeatCount":3}}`, "", "", ""},
		{`{"event":"gift","data":{"nickname":"Viewer","giftName":"Flower","giftType":1,"repeatEnd":true,"repeatCount":5,"diamondCount":9007199254740993,"groupId":"1234"}}`, "gift", "Flower", "× 5 · 9007199254740993 diamonds/件"},
		{`{"event":"gift","data":{"user":{"displayId":"Viewer"},"gift":{"type":1,"name":"Rose","diamondCount":3},"repeatEnd":1,"repeatCount":2,"groupId":18}}`, "gift", "Rose", "× 2 · 3 diamonds/件"},
		{`{"event":"gift","data":{"nickname":"Viewer","giftName":"Dog","giftType":2,"repeatEnd":0,"repeatCount":1}}`, "gift", "Dog", "× 1"},
		{`{"event":"gift","data":{"nickname":"Viewer","giftName":"Dog","repeatCount":-2}}`, "", "", ""},
		{`{"event":"subscribe","data":{"user":{"nickname":"Viewer"}}}`, "subscription", "订阅了主播", ""},
		{`{"event":"follow","data":{"nickname":"Viewer"}}`, "follow", "关注了主播", ""},
		{`{"event":"share","data":{"nickname":"Viewer"}}`, "share", "分享了直播间", ""},
		{`{"event":"like","data":{"nickname":"Viewer","likeCount":"5"}}`, "like", "点赞", "× 5"},
		{`{"event":"like","data":{"nickname":"Viewer","likeCount":0}}`, "", "", ""},
		{`{"event":"emote","data":{"nickname":"Viewer","emotes":[{"emoteId":"icon_1"},{"emoteId":"https://invalid"}]}}`, "text", "[emote:icon_1]", ""},
		{`{"event":"roomUser","data":{"nickname":"Viewer"}}`, "", "", ""},
		{`{"event":"notices","data":{"comment":"secret","nickname":"Viewer"}}`, "", "", ""},
		{`{"event":"chat","data":false}`, "", "", ""},
	} {
		e, err := s.parse([]byte(tt.json))
		if err != nil || e.Kind != tt.kind || e.Text != tt.text || e.SourceUnits != tt.units || (e.Kind != "" && (e.RoomID != "example" || e.AuthorName != "Viewer" || e.AuthorID != "" || e.Amount != nil)) {
			t.Errorf("invalid mapping: %s %+v %v", tt.json, e, err)
		}
		if tt.text == "Hi" && (e.EventID != "tf/chat/922337203685477580712" || e.Badges != "Moderator") {
			t.Error("lost exact message id or badges")
		}
		if tt.text == "你好" && e.PublishedAt.Unix() != 1700000000 {
			t.Error("timestamp")
		}
	}
	if s.roomID != "9007199254740993" {
		t.Fatal("lost room precision")
	}
	for _, bad := range []string{`{"event":"chat","data":{"comment":"wrong","roomId":"9007199254740992"}}`, `{"event":"roomInfo","data":{"owner":{"uniqueId":"other"}}}`} {
		if _, err := s.parse([]byte(bad)); !errors.Is(err, errTikRoom) {
			t.Fatal("account mismatch")
		}
	}
}
func TestTikFinitySession(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.RequestURI() != "/" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("exposed channel, session or secret")
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		for _, v := range []string{`{"event":"connected","data":{"roomId":"101","owner":{"uniqueId":"Example"}}}`, `{"event":"chat","data":{"nickname":"Anon","comment":"1","roomId":"101"}}`, `{"event":"chat","data":{"nickname":"Anon","comment":"2","roomId":"102"}}`} {
			if ws.Write(t.Context(), websocket.MessageText, []byte(v)) != nil {
				return
			}
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var states []string
	var seen []chat.Event
	err := tikFinitySession(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/", "example", func(e chat.Event) { seen = append(seen, e) }, func(s, d string) { states = append(states, s) })
	if !errors.Is(err, chat.ErrAction) || len(seen) != 1 || seen[0].Text != "1" || strings.Join(states, ",") != "CONNECTING,CONNECTED" {
		t.Fatal(err, seen, states)
	}
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, srv.URL, 307) }))
	defer redirect.Close()
	err = tikFinitySession(ctx, "ws"+strings.TrimPrefix(redirect.URL, "http")+"/", "example", nil, nil)
	if !errors.Is(err, chat.ErrAction) || calls.Load() != 1 {
		t.Fatal("redirect or unwanted retry", err)
	}
}
