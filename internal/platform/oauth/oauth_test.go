package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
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

func TestRenewalObserverReportsProviderAndStorageFailures(t *testing.T) {
	for _, scenario := range []string{"reused", "denied", "store failure", "saved", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			count, succeeded := 0, false
			var mu sync.Mutex
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if scenario == "denied" {
					w.WriteHeader(http.StatusUnauthorized)
					fmt.Fprint(w, `{"error":"invalid_grant"}`)
					return
				}
				fmt.Fprint(w, `{"access_token":"fixture-next","token_type":"Bearer","expires_in":1800}`)
			}))
			defer srv.Close()
			if scenario == "cancelled" {
				cancel()
			}
			c := chat.Config{TokenMutex: &mu,
				Secret: func(string) string {
					return `{"access_token":"fixture-valid","refresh_token":"fixture-refresh","token_type":"Bearer"}`
				},
				Save: func(_, value string) error {
					if scenario == "store failure" {
						return errors.New("unsaved")
					}
					return nil
				},
				OAuthRenewal: func(ok, rotated bool) {
					if rotated || !mu.TryLock() {
						t.Fatal("reported rotation or still locked")
					}
					mu.Unlock()
					count++
					succeeded = ok
				},
			}
			src := Source{Ctx: ctx, Settings: c, Config: oauth2.Config{ClientID: "fixture-app", Endpoint: oauth2.Endpoint{TokenURL: srv.URL, AuthStyle: oauth2.AuthStyleInParams}}}
			rejected := "fixture-valid"
			if scenario == "reused" {
				rejected = "previous"
			}
			_, err := src.Refresh(rejected)
			wantEvent := scenario != "reused" && scenario != "cancelled"
			wantSuccess := scenario == "saved"
			if (err == nil) != (wantSuccess || scenario == "reused") || count > 1 || (count == 1) != wantEvent || succeeded != wantSuccess {
				t.Fatalf("result: %v reported %d success %v", err, count, succeeded)
			}
		})
	}
}

func TestPublicPKCEAndRotation(t *testing.T) {
	var challenge, saved string
	var refreshes atomic.Int32
	var reports atomic.Int32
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
	settings.OAuthRenewal = func(ok, rotated bool) {
		if !ok || !rotated {
			t.Error("missing rotation")
		}
		reports.Add(1)
	}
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
	if refreshes.Load() != 1 || reports.Load() != 1 {
		t.Fatal("duplicate refreshes", refreshes.Load())
	}
}
