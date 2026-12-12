package czicon

import (
	"strings"
	"testing"
)

func TestExactImageKeys(t *testing.T) {
	room := strings.Repeat("a", 32)
	sub := subscription + room + "/"
	for _, tt := range []struct{ raw, code, file string }{
		{standard + "d_45.gif", "{:wave:}", "d_45.gif"},
		{standard + "cheese01.png", "{:치즈:}", "cheese01.png"},
		{sub + "1/Hi.png?type=f60_60", "{:Hi:}", "1/Hi.png"},
		{sub + "2/Hi.png", "{:Hi:}", "2/Hi.png"},
		{sub + "2/Hi.png", "{:Other:}", ""},
		{sub + "2/Hi.png#private", "{:Hi:}", ""},
		{sub + "2/Hi.png?code=other", "{:Hi:}", ""},
		{sub + "2/Hi.png?type=f60_60?type=f60_60", "{:Hi:}", ""},
		{sub + "../Hi.png", "{:Hi:}", ""},
		{sub + "1/%48i.png", "{:Hi:}", ""},
		{sub + "1/Hi.svg", "{:Hi:}", ""},
		{subscription + strings.Repeat("b", 32) + "/1/Hi.png", "{:Hi:}", ""},
		{standard + "d_45.gif", "Hi", ""},
		{standard + "d_45.gif", "{:a/b:}", ""},
		{standard + "d_45.gif?token=bad", "{:Hi:}", ""},
		{standard + "streamer.png", "{:Hi:}", ""},
		{standard + "../d_45.gif", "{:Hi:}", ""},
		{"http://ssl.pstatic.net/static/nng/glive/icon/d_45.gif", "{:Hi:}", ""},
		{"https://ssl.pstatic.net.example.invalid/static/nng/glive/icon/d_45.gif", "{:Hi:}", ""},
		{"https://example.invalid/" + standard + "d_45.gif", "{:Hi:}", ""},
	} {
		file := File(room, tt.code, tt.raw)
		if file != tt.file {
			t.Errorf("%s %s -> %q, want %q", tt.raw, tt.code, file, tt.file)
		}
		if file != "" && URL(room, tt.code, file) != strings.TrimSuffix(tt.raw, "?type=f60_60") {
			t.Fatal("unexpected round trip", tt.raw)
		}
	}
	if URL(room+"../", "{:Hi:}", "1/Hi.png") != "" || URL(room, "{:Hi:}", "https://example.org/d_45.gif") != "" {
		t.Fatal("wrong request boundary")
	}
}
