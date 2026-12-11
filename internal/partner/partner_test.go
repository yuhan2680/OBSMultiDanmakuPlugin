package partner

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPrivateOriginAndRedirect(t *testing.T) {
	for _, address := range []string{"http://localhost", "https://user@host", "https://host#x", "https://host:0", "https://host:77777", "https://host/x", "https://host?q=test", "https://host?", "https://host/%2f", "https:///"} {
		if _, err := Origin(address); err == nil {
			t.Error("unsafe origin", address)
		}
	}
	if !ValidKey(Key()) || ValidKey("x") || ValidKey(Key()+"\n") {
		t.Fatal("pairing validation")
	}
	var hit atomic.Bool
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/begin" {
			hit.Store(true)
			return
		}
		http.Redirect(w, r, "/other", 307)
	}))
	defer s.Close()
	if u, err := Origin(s.URL + "/"); err != nil || u != s.URL {
		t.Error("origin normalization")
	}
	if err := Post(t.Context(), HTTP(s.Client().Transport, time.Second), s.URL+"/begin", Key(), struct{}{}, new(string)); !errors.Is(err, ErrUnavailable) || hit.Load() {
		t.Fatal("followed redirect")
	}
	if Decode(strings.NewReader("{} {}"), new(any)) == nil || Decode(strings.NewReader("{}"+strings.Repeat(" ", 129<<10)), new(any)) == nil {
		t.Fatal("unbounded result")
	}
}
