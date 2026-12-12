package rooms

import "testing"

func TestOwncastDedicatedURL(t *testing.T) {
	for _, v := range []string{"https://stream.example.org/embed/chat/readonly", "分享 HTTPS://Stream.Example.ORG/embed/chat/readonly/"} {
		r, err := Resolve(t.Context(), v)
		if err != nil || r.Platform != "owncast" || r.Room != "stream.example.org" || r.URL != "https://stream.example.org/embed/chat/readonly" {
			t.Fatal(r, err)
		}
	}
	for _, v := range []string{"https://stream.example.org/", "https://localhost/embed/chat/readonly", "https://127.0.0.1/embed/chat/readonly", "https://[::1]/embed/chat/readonly",
		"https://room.local/embed/chat/readonly", "https://stream.example.org/embed/chat/readonly?token=x", "https://foo-.org/embed/chat/readonly",
		"https://stream.example.org:8443/embed/chat/readonly", "https://stream.example.org/embed/chat/readonly#x", "https://live.example.org/embed/chat%2freadonly", "https://user@stream.example.org/embed/chat/readonly"} {
		if _, err := Resolve(t.Context(), v); err == nil {
			t.Errorf("accepted %s", v)
		}
	}
}
