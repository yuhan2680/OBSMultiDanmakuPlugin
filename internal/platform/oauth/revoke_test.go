package oauth

import (
	"errors"
	"fmt"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestRevokeNeedsProviderAndLocalConfirmation(t *testing.T) {
	const grant = `{"access_token":"access-value","refresh_token":"refresh-value"}`
	tests := []struct {
		name, raw, reply                     string
		status                               int
		google, refuseSave, cleared, success bool
	}{
		{"missing credential", "", "", 0, true, false, false, false},
		{"bad credential", "not-json", "", 0, true, false, false, false},
		{"google", grant, "", 200, true, false, true, true},
		{"twitch", grant, "", 200, false, false, true, true},
		{"invalid Google", grant, `{"error":"invalid_token"}`, 400, true, false, true, false},
		{"invalid Twitch", grant, `{"message":"Invalid token"}`, 400, false, false, true, false},
		{"unknown client", grant, `{"message":"Invalid client"}`, 400, false, false, false, false},
		{"remote error", grant, `{"error":"echo access-value"}`, 503, true, false, false, false},
		{"storage failure", grant, "", 200, true, true, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := make(chan struct{}, 2)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls <- struct{}{}
				if r.Method != "POST" || r.URL.RawQuery != "" || r.ParseForm() != nil {
					t.Error("unexpected method or URL")
				}
				want, client := "access-value", "client"
				if tt.google {
					want, client = "refresh-value", ""
				}
				if r.PostForm.Get("token") != want || r.PostForm.Get("client_id") != client {
					t.Error("wrong request")
				}
				if tt.status == 0 {
					w.WriteHeader(500)
					return
				}
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.reply)
			}))
			defer server.Close()
			saved := false
			c := chat.Config{ClientID: "client", TokenMutex: &sync.Mutex{}, Secret: func(string) string { return tt.raw }, Save: func(key, value string) error {
				if tt.refuseSave {
					return errors.New("private storage detail")
				}
				if key != "token" || value != "" {
					t.Fatal("unexpected mutation")
				}
				saved = true
				return nil
			}}
			err := Revoke(t.Context(), c, server.URL, tt.google)
			if (err == nil) != tt.success || saved != tt.cleared || len(calls) != min(1, tt.status) {
				t.Fatalf("err=%v save=%t calls=%d", err, saved, len(calls))
			}
			if err != nil && (!errors.Is(err, chat.ErrAction) || strings.Contains(err.Error(), "access-value") || strings.Contains(err.Error(), "private storage detail")) {
				t.Fatal("unsafe detail")
			}
		})
	}
}
