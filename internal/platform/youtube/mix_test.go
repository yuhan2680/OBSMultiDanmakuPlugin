package youtube

import (
	"errors"
	"fmt"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type mixRoundTrip http.HandlerFunc

func (fn mixRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	fn(w, r)
	return w.Result(), nil
}

func TestPrivateMixRefreshesClientAndRequiresExactOfficialChannel(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	for _, test := range []struct {
		name                  string
		public, foreign, deny bool
	}{{"current", false, false, false}, {"public", true, false, false}, {"other channel", false, true, false}, {"revoked credential", false, false, true}} {
		t.Run(test.name, func(t *testing.T) {
			candidate := chat.MixCandidate{Connection: "fixture", Client: "fixture.apps.googleusercontent.com", Channel: "UC" + strings.Repeat("a", 22), Video: "aaaaaaaaaaa"}
			saved := `{"access_token":"cached","refresh_token":"active","token_type":"Bearer"}`
			c := chat.Config{ClientID: candidate.Client, PublicAPIKey: test.public, Secret: func(k string) string {
				if k == "token" {
					return saved
				}
				return "local-secret"
			}, Save: func(k, v string) error { saved = v; return nil }}
			refreshed, lookups := 0, 0
			http.DefaultTransport = mixRoundTrip(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Host == "oauth2.googleapis.com" && r.URL.Path == "/token" {
					refreshed++
					if err := r.ParseForm(); err != nil {
						t.Fatal(err)
					}
					client := r.Form.Get("client_id")
					if client == "" {
						client, _, _ = r.BasicAuth()
					}
					if client != candidate.Client || r.Form.Get("refresh_token") != "active" {
						t.Fatal("wrong OAuth credential")
					}
					if test.deny {
						w.WriteHeader(400)
						fmt.Fprint(w, `{"error":"invalid_grant"}`)
						return
					}
					fmt.Fprint(w, `{"access_token":"fresh","refresh_token":"rotated","token_type":"Bearer","expires_in":3600}`)
					return
				}
				if r.Header.Get("Authorization") != "Bearer fresh" || refreshed == 0 {
					t.Fatal("ownership queried with unverified access token")
				}
				lookups++
				switch {
				case strings.HasSuffix(r.URL.Path, "/channels"):
					if r.URL.Query().Get("mine") != "true" {
						t.Fatal("not an owned-channel check")
					}
					fmt.Fprintf(w, `{"items":[{"id":%q}]}`, candidate.Channel)
				case strings.HasSuffix(r.URL.Path, "/videos"):
					if r.URL.Query().Get("id") != candidate.Video {
						t.Fatal("wrong video")
					}
					owner := candidate.Channel
					if test.foreign {
						owner = "other"
					}
					fmt.Fprintf(w, `{"items":[{"id":%q,"snippet":{"channelId":%q},"liveStreamingDetails":{"activeLiveChatId":"live-chat"}}]}`, candidate.Video, owner)
				default:
					t.Fatalf("unexpected endpoint %s", r.URL.Path)
				}
			})
			err := VerifyPrivateSource(t.Context(), c, candidate)
			switch {
			case test.public:
				if !errors.Is(err, chat.ErrMixSource) || refreshed+lookups != 0 {
					t.Fatal("public-key verification contacted provider", err)
				}
			case test.deny:
				if err == nil || lookups != 0 {
					t.Fatal("denied client checked chat", err)
				}
			case test.foreign:
				if err == nil || lookups != 2 {
					t.Fatal("other owner accepted", err)
				}
			default:
				if err != nil || refreshed != 1 || lookups != 2 {
					t.Fatal("failed verification", err, refreshed, lookups)
				}
			}
		})
	}
}
