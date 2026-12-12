package youtube

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

func TestDesktopCallbackReleasedOnCancelAndDenial(t *testing.T) {
	for _, test := range []string{"cancel", "denial"} {
		t.Run(test, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			port := 0
			c := chat.Config{ClientID: "fixture", Secret: func(string) string { return "" }, OAuthLoopback: func(n int) {
				if port != 0 {
					t.Fatal("unexpected additional listener")
				}
				port = n
			}}
			err := Authorize(ctx, c, "", func(link string) error {
				u, _ := url.Parse(link)
				target := "http://127.0.0.1:" + strconv.Itoa(port)
				if u.Query().Get("redirect_uri") != target || port <= 0 {
					t.Fatal("callback evidence did not match redirect")
				}
				if test == "cancel" {
					cancel()
					return nil
				}
				client := &http.Client{Timeout: time.Second, Transport: &http.Transport{}}
				defer client.CloseIdleConnections()
				resp, err := client.Get(target + "/?error=access_denied&state=" + url.QueryEscape(u.Query().Get("state")))
				if err != nil {
					return err
				}
				resp.Body.Close()
				if resp.StatusCode != 200 {
					t.Fatal("denial not consumed")
				}
				return nil
			}, nil)
			if err == nil || port == 0 {
				t.Fatal("invalid completion")
			}
			l, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
			if err != nil {
				t.Fatal("callback still in use")
			}
			l.Close()
		})
	}
}

func TestDesktopCallbackConsumesStateAndClosesListener(t *testing.T) {
	var redirect, challenge, token string
	old := oauth.HTTP
	oauth.HTTP = &http.Client{Transport: mixRoundTrip(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "oauth2.googleapis.com" || r.URL.Path != "/token" {
			t.Error("unexpected OAuth request")
			http.NotFound(w, r)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if challenge != base64.RawURLEncoding.EncodeToString(sum[:]) || r.Form.Get("code") != "fixture" || r.Form.Get("redirect_uri") != redirect {
			t.Error("incorrect PKCE verifier, code or callback")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"synthetic","refresh_token":"synthetic-refresh","token_type":"Bearer","expires_in":3600}`)
	})}
	defer func() { oauth.HTTP = old }()
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	c := chat.Config{ClientID: "fixture", Secret: func(string) string { return "" }, Save: func(_ string, value string) error { token = value; return nil }}
	err := Authorize(ctx, c, "", func(link string) error {
		u, _ := url.Parse(link)
		q := u.Query()
		redirect, challenge = q.Get("redirect_uri"), q.Get("code_challenge")
		local, _ := url.Parse(redirect)
		if local.Hostname() != "127.0.0.1" || local.Port() == "" || q.Get("code_challenge_method") != "S256" || q.Get("state") == "" {
			return fmt.Errorf("incorrect Google desktop authorization URL")
		}
		for _, attempt := range []struct {
			state  string
			status int
		}{{"wrong", 400}, {q.Get("state"), 200}, {q.Get("state"), 400}} {
			values := url.Values{"state": {attempt.state}, "code": {"fixture"}}
			resp, err := client.Get(redirect + "/?" + values.Encode())
			if err != nil {
				return err
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode != attempt.status || resp.Header.Get("Cache-Control") != "no-store" {
				return fmt.Errorf("unexpected ephemeral callback response %d", resp.StatusCode)
			}
		}
		return nil
	}, nil)
	if err != nil || !strings.Contains(token, "synthetic-refresh") {
		t.Fatal("local consent did not persist", err)
	}
	if resp, err := client.Get(redirect); err == nil {
		resp.Body.Close()
		t.Fatal("callback listener remained open after exchange")
	}
}
