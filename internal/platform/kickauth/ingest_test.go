package kickauth

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestKickSingleUseGrant(t *testing.T) {
	const callback = "http://localhost:17864/oauth/kick"
	const server = "rtmps://test.global-contribute.live-video.net:443/app"
	client := oauth.HTTP
	t.Cleanup(func() { oauth.HTTP = client })
	for _, variant := range []string{"ok", "deny", "invalid code", "wrong scope", "wrong token type", "API unavailable", "redirect", "no key", "no access", "many", "wrong channel", "foreign", "non-tls", "wrong port", "query", "oversize"} {
		t.Run(variant, func(t *testing.T) {
			var challenge string
			replies := make(chan chat.Callback, 2)
			open := func(link string) error {
				u, err := url.Parse(link)
				if err != nil || u.Scheme != "https" || u.Host != "id.kick.com" || u.Path != "/oauth/authorize" || strings.Contains(link, "private-") {
					t.Fatal("authorization address")
				}
				q := u.Query()
				challenge = q.Get("code_challenge")
				if len(challenge) != 43 || q.Get("code_challenge_method") != "S256" || q.Get("redirect_uri") != callback ||
					q.Get("scope") != "channel:read streamkey:read" || q.Get("client_id") != "application" || len(q.Get("state")) < 32 || q.Get("response_type") != "code" {
					t.Fatal("authorization query")
				}
				replies <- chat.Callback{State: "wrong", Code: "stale"}
				code := "private-code"
				if variant == "deny" {
					code = ""
				}
				replies <- chat.Callback{State: q.Get("state"), Code: code}
				return nil
			}
			count := 0
			oauth.HTTP = &http.Client{CheckRedirect: client.CheckRedirect, Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				count++
				h := http.Header{"Content-Type": {"application/json"}}
				status := 200
				var body string
				switch r.URL.String() {
				case "https://id.kick.com/oauth/token":
					if r.Method != "POST" || r.Header.Get("Authorization") != "" || r.ParseForm() != nil {
						t.Fatal("token exchange")
					}
					f := r.PostForm
					hash := sha256.Sum256([]byte(f.Get("code_verifier")))
					if base64.RawURLEncoding.EncodeToString(hash[:]) != challenge || f.Get("code") != "private-code" || f.Get("client_id") != "application" || f.Get("client_secret") != "private-secret" ||
						f.Get("grant_type") != "authorization_code" || f.Get("redirect_uri") != callback {
						t.Fatal("PKCE or authorization code")
					}
					body = `{"access_token":"private-token","refresh_token":"private-refresh","expires_in":3600,"scope":"channel:read streamkey:read","token_type":"Bearer"}`
					switch variant {
					case "invalid code":
						status = 400
						body = `{"error":"private-code"}`
					case "wrong scope":
						body = strings.Replace(body, " streamkey:read", "", 1)
					case "wrong token type":
						body = strings.Replace(body, "Bearer", "MAC", 1)
					}
				case "https://api.kick.com/public/v1/channels":
					if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer private-token" {
						t.Fatal("not querying own channel")
					}
					channel := fmt.Sprintf(`{"broadcaster_user_id":1,"slug":"Streamer","stream":{"url":%q,"key":"private-key"}}`, server)
					switch variant {
					case "API unavailable":
						status = 403
					case "redirect":
						status = 307
						h.Set("Location", "https://example.org/")
					case "no key":
						channel = strings.Replace(channel, "private-key", "", 1)
					case "no access":
						channel = ""
					case "many":
						channel += "," + channel
					case "wrong channel":
						channel = strings.Replace(channel, "Streamer", "other", 1)
					case "foreign":
						channel = strings.Replace(channel, ".net:", ".net.invalid:", 1)
					case "non-tls":
						channel = strings.Replace(channel, "rtmps:", "rtmp:", 1)
					case "wrong port":
						channel = strings.Replace(channel, ":443/", ":8080/", 1)
					case "query":
						channel = strings.Replace(channel, "/app", "/app?key=private", 1)
					case "oversize":
						channel += strings.Repeat(" ", 512<<10)
					}
					body = `{"data":[` + channel + `]}`
				default:
					t.Fatal("unexpected redirect or parameters")
				}
				return &http.Response{StatusCode: status, Header: h, Request: r, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			address, key, err := ReadIngest(t.Context(), "streamer", "application", "private-secret", callback, open, replies)
			if variant == "ok" {
				if err != nil || address != server || key != "private-key" || count != 2 {
					t.Fatal("valid creator failed", err)
				}
			} else if err == nil || address != "" || key != "" || strings.Contains(err.Error(), "private") || (variant == "deny" && count != 0) {
				t.Fatal("unexpected key or provider detail")
			}
		})
	}
}
