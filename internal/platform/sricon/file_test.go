package sricon

import "testing"

func TestShowroomCatalogueArt(t *testing.T) {
	for _, tt := range []struct{ source, file string }{
		{Origin + "123_s.png?v=23", "123_s.png"}, {Origin + "123_m.png", "123_m.png"},
		{Origin + "123_m.png?v=23&tracking=1", ""}, {Origin + "0123_s.png", ""}, {Origin + "123_s.png?token=secret", ""},
		{Origin + "321_s.png", ""}, {Origin + "123_s.png#tracking", ""}, {Origin + "123_s.png?v=23?secret", ""},
		{Origin + "../123_s.png", ""}, {Origin + "123_s.svg", ""}, {"https://example.org/123_s.png", ""},
	} {
		if got := File(123, tt.source); got != tt.file {
			t.Errorf("bad artwork %q -> %q", tt.source, got)
		}
	}
	if !ValidLabel("Twinkle star") || !ValidLabel("星 ⭐") || ValidLabel("a\nb") || ValidLabel(" ") || ValidLabel(" gift") || ValidLabel("x\x00") {
		t.Fatal("label validation")
	}
}
