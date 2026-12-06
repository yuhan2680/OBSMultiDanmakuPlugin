package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"golang.org/x/oauth2"
)

func TestPublicPKCEAndRotation(t *testing.T) {
	var challenge, saved string
	var refreshes atomic.Int32
	cb := make(chan chat.Callback, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		r.ParseForm()
		if r.Form.Get("client_secret") != "" {
			t.Error("public client sent a secret")
		}
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			h := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if r.Form.Get("code") != "accepted" || base64.RawURLEncoding.EncodeToString(h[:]) != challenge {
				t.Error("invalid state or PKCE verification")
			}
			fmt.Fprint(w, `{"access_token":"first","refresh_token":"old","expires_in":3600,"token_type":"Bearer"}`)
		case "refresh_token":
			if r.Form.Get("refresh_token") != "old" {
				t.Error("wrong refresh token")
			}
			refreshes.Add(1)
			fmt.Fprint(w, `{"access_token":"second","refresh_token":"rotated","expires_in":3600,"token_type":"Bearer"}`)
		default:
			t.Error("unexpected grant")
		}
	}))
	defer server.Close()
	settings := chat.Config{Secret: func(string) string { return saved }, Save: func(_, v string) error { saved = v; return nil }}
	conf := oauth2.Config{ClientID: "app", RedirectURL: "http://127.0.0.1/cb", Scopes: []string{"read"}, Endpoint: oauth2.Endpoint{AuthURL: server.URL + "/authorize", TokenURL: server.URL + "/token", AuthStyle: oauth2.AuthStyleInParams}}
	err := Authorize(t.Context(), settings, conf, func(link string) error {
		u, _ := url.Parse(link)
		q := u.Query()
		challenge = q.Get("code_challenge")
		if challenge == "" || q.Get("state") == "" || q.Get("code_challenge_method") != "S256" {
			t.Fatal("missing PKCE/state")
		}
		cb <- chat.Callback{Code: "unexpected", State: "wrong"}
		cb <- chat.Callback{Code: "accepted", State: q.Get("state")}
		return nil
	}, cb)
	if err != nil {
		t.Fatal(err)
	}
	source := Source{Ctx: context.Background(), Config: conf, Settings: settings}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			tok, err := source.Refresh("first")
			if err != nil || tok.AccessToken != "second" || tok.RefreshToken != "rotated" {
				t.Error("rotated credentials unavailable")
			}
		})
	}
	wg.Wait()
	if refreshes.Load() != 1 {
		t.Fatal("duplicate refreshes", refreshes.Load())
	}
}
