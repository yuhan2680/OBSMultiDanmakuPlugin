package yticon

import (
	"strings"
	"testing"
)

func TestYouTubeImageAddress(t *testing.T) {
	token := strings.Repeat("a", 72)
	name := token + "=w24-h24-c-k-nd"
	for _, code := range []string{":_猫:", ":pink-heart:", ":+1:", ":_pekoおーっ:"} {
		if v := File(code, origin+name); v != name || URL(code, v) != origin+name {
			t.Fatal(code, v)
		}
	}
	for _, addr := range []string{"http://yt3.ggpht.com/" + name, "https://yt3.ggpht.com.invalid/" + name, "https://yt3.ggpht.com@invalid/" + name,
		origin + "../" + name, origin + "/" + name, origin + name + "?query", origin + name + "#", origin + "%2f" + name, origin + "avatar/photo.jpg",
		origin + token + "=w24-h32-c-k-nd", origin + token + "=s1024-c", origin + token + "=s24-c/../x", origin + token + "=s24-c\n", origin + "x=s24-c"} {
		if File(":hi:", addr) != "" {
			t.Fatal("accepted", addr)
		}
	}
	for _, code := range []string{"", ":", "::", "name", ":a b:", ":https://x:", ":hi\n:", ":a::b:", ":a\u202eb:"} {
		if URL(code, name) != "" {
			t.Fatal(code)
		}
	}
}
