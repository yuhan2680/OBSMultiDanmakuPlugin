package overlay

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
)

func fixturePNG(t *testing.T, tint color.RGBA, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, tint)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestThumbnailDecoders(t *testing.T) {
	raw := fixturePNG(t, color.RGBA{R: 127, A: 127}, 8, 4)
	var gifData, jpg bytes.Buffer
	img, _ := png.Decode(bytes.NewReader(raw))
	if err := gif.Encode(&gifData, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpg, img, nil); err != nil {
		t.Fatal(err)
	}
	// An 8x4 single-color lossless WebP generated locally for this test.
	webp, _ := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvB8AAAAfQ7eaWqv+BiOh/AAA=")
	for mime, data := range map[string][]byte{"image/png": raw, "image/gif": gifData.Bytes(), "image/jpeg": jpg.Bytes(), "image/webp": webp} {
		b := thumbnail(emotes.Asset{Data: data, MIME: mime})
		if b == nil || b.Bounds() != image.Rect(0, 0, 64, 32) {
			t.Fatal("could not read", mime)
		}
		if thumbnail(emotes.Asset{Data: data[:len(data)/2], MIME: mime}) != nil {
			t.Fatal("accepted truncated", mime)
		}
	}
	if thumbnail(emotes.Asset{Data: raw, MIME: "image/jpeg"}) != nil ||
		thumbnail(emotes.Asset{Data: fixturePNG(t, color.RGBA{}, 385, 1), MIME: "image/png"}) != nil {
		t.Fatal("accepted mismatched or oversized image")
	}
}

func TestCompositePremultipliedAndClipped(t *testing.T) {
	imageData := image.NewRGBA(image.Rect(0, 0, 1, 1))
	imageData.SetRGBA(0, 0, color.RGBA{R: 128, A: 128})
	s := surface{w: 5, h: 5, pixels: make([]uint32, 25)}
	for i := range s.pixels {
		s.pixels[i] = 0xff0000ff
	}
	s.images = []placement{{src: imageData, x: -2, y: 0, left: 1, right: 4, bottom: 3, side: 6}}
	s.compositeImages()
	for i, v := range s.pixels {
		want := uint32(0xff0000ff)
		if i%5 >= 1 && i%5 <= 2 && i/5 >= 1 && i/5 < 3 {
			want = 0xff80007f
		}
		if v != want {
			t.Fatalf("pixel %d = %#x; want %#x", i, v, want)
		}
	}
	if len(s.images) != 0 {
		t.Fatal("image retained past paint")
	}
	clear(s.pixels)
	s.images = []placement{{src: imageData, left: 0, right: 5, bottom: 5, side: 5, fade: 0.5}}
	s.compositeImages()
	if got := s.pixels[12]; got != 0x40400000 {
		t.Fatalf("wrong alpha on transparent background: %#x", got)
	}
}

func TestAnimatedWebPPreview(t *testing.T) {
	// Two locally encoded 8x4 frames. Only the first, yellow-green one is drawn.
	raw, _ := base64.StdEncoding.DecodeString("UklGRogAAABXRUJQVlA4WAoAAAACAAAABwAAAwAAQU5JTQYAAAD/////AABBTk1GKgAAAAAAAAAAAAcAAAMAAOgDAAJWUDhMEQAAAC8HwAAAB9Dt5paq/4GI6H8AAEFOTUYqAAAAAAAAAAAABwAAAwAA6AMAAFZQOEwRAAAALwfAAAAHUMAudrr/gYjofwAA")
	read := func(b []byte) *image.RGBA { return thumbnail(emotes.Asset{Data: b, MIME: "image/webp"}) }
	pic := read(raw)
	if pic == nil || pic.Bounds() != image.Rect(0, 0, 64, 32) {
		t.Fatal("missing animated WebP preview")
	}
	if c := pic.RGBAAt(0, 0); c.G <= c.B || c.A != 255 {
		t.Fatal("wrong first frame", c)
	}
	for i := 0; i < 94; i++ {
		if read(raw[:i]) != nil {
			t.Fatalf("accepted truncated frame at %d", i)
		}
	}
	for _, i := range []int{48, 52, 58, 61, 68, 74} {
		b := bytes.Clone(raw)
		b[i] = 0xff
		if read(b) != nil {
			t.Fatal("accepted malformed frame at", i)
		}
	}
}

func TestNativeMessageMatching(t *testing.T) {
	for _, protocol := range []struct{ platform, mode string }{
		{"youtube", "web"}, {"acfun", "web"}, {"chzzk", "web"}, {"chzzk", "official"}, {"twitch", "irc"}, {"twitch", "official"},
	} {
		first, second := &picture{item: emotes.Item{Provider: protocol.platform, ID: "a", Name: "Same", RoomID: "r"}}, &picture{item: emotes.Item{Provider: protocol.platform, ID: "b", Name: "Same", RoomID: "r"}}
		pack := platformPictures{names: map[string][]*picture{"Same": {first, second}}, positions: map[string]*picture{"a": first, "b": second}}
		l := format(chat.Event{Platform: protocol.platform, Protocol: protocol.mode, RoomID: "r", Kind: "text", SourceUnits: "10", Text: "🎵中SameSame Same",
			Icons: &chat.NativeIcons{{ID: "b", Offset: 3, Length: 4}, {ID: "a", Offset: 7, Length: 4}}})
		got := pack.matches(l)
		if len(got) != 2 || got[0].begin != len("🎵中") || got[0].picture != second || got[1].picture != first {
			t.Fatal(protocol, got)
		}
		l.protocol = "browser"
		if len(pack.matches(l)) != 0 {
			t.Fatal("crossed protocol", protocol)
		}
		l.protocol = protocol.mode
		l.room = "other"
		if l.platform != "twitch" && len(pack.matches(l)) != 0 {
			t.Fatal("crossed room", protocol)
		}
		l.room = "r"
		l.body = "https://e/Same"
		l.contentStart = 0
		l.icons = &chat.NativeIcons{{ID: "a", Offset: 10, Length: 4}}
		if len(pack.matches(l)) != 0 {
			t.Fatal("replaced URL", protocol)
		}
	}
	for _, tc := range []struct{ provider, code, text string }{
		{"kick", "[emote:123:Ok]", "到[emote:123:Ok]啦"},
		{"bilibili", "[笑]", "你[笑]好"},
		{"showroom", "My star", "My star"},
		{"douyu", "送出 赞", "送出 赞"},
		{"acfun", "送出 Gift Box", "送出 Gift Box"},
		{"owncast", ":Wow:", "你好:Wow:！"},
		{"altstream", ":Wow:", "你好:Wow:！"},
		{"7tv", "Wave", "hello Wave WaveX"},
		{"bttv", "Wave", "Wave WaveX"},
		{"ffz", "Wave", "WaveX Wave"},
	} {
		art := &picture{item: emotes.Item{Provider: tc.provider, RoomID: "r", Name: tc.code, ID: "123"}}
		art.item.Gift = tc.provider == "showroom" || tc.provider == "douyu" || tc.provider == "acfun"
		pack := platformPictures{names: map[string][]*picture{tc.code: {art}}, positions: map[string]*picture{"123": art}}
		l := line{platform: tc.provider, room: "r", protocol: "web", kind: "gift", body: tc.text, emotes: "Ok(123)", icons: &chat.NativeIcons{{ID: "123"}}}
		got := pack.matches(l)
		if len(got) != 1 || got[0].picture != art {
			t.Fatal(tc.provider, got)
		}
		if art.item.Gift && got[0].end != 0 {
			t.Fatal("gift name hidden")
		}
		if art.item.Gift || tc.provider == "bilibili" || tc.provider == "kick" {
			l.room = "other"
			if len(pack.matches(l)) != 0 {
				t.Fatal("crossed room", tc.provider)
			}
		}
	}
}

func TestBiliGiftMatches(t *testing.T) {
	const name = "盲盒 · 星 星"
	art := &picture{item: emotes.Item{Provider: "bilibili", RoomID: "42", Name: name, ID: "gift", Gift: true}}
	pack := platformPictures{positions: map[string]*picture{"gift": art}}
	const prefix = "60 gold · "
	l := line{platform: "bilibili", room: "42", kind: "gift", contentStart: len(prefix), icons: &chat.NativeIcons{{ID: "gift"}}}
	for _, protocol := range []string{"web", "official"} {
		l.protocol = protocol
		for _, text := range []string{name, name + " ×7"} {
			l.body = prefix + text
			m := pack.matches(l)
			if len(m) != 1 || m[0].picture != art || m[0].begin != 0 || m[0].end != 0 {
				t.Fatal("missing gift or hidden label", protocol, text)
			}
		}
		for _, bad := range []string{" ×0", " ×01", " ×9223372036854775808", " ×7!", " ×-3", "消息"} {
			l.body = prefix + name + bad
			if len(pack.matches(l)) != 0 {
				t.Fatal("incorrect gift caption accepted", bad)
			}
		}
	}
	l.body = prefix + name
	for _, change := range []func(*line){
		func(v *line) { v.protocol = "local" }, func(v *line) { v.kind = "text" }, func(v *line) { v.room = "43" }, func(v *line) { v.icons = &chat.NativeIcons{{ID: "gift", Offset: 1}} },
	} {
		other := l
		change(&other)
		if len(pack.matches(other)) != 0 {
			t.Fatal("gift crossed room, message or protocol")
		}
	}
}

func TestPrivatePaneEmoteLifecycle(t *testing.T) {
	var current atomic.Pointer[emotes.Cache]
	install := func(tint color.RGBA) *emotes.Cache {
		t.Helper()
		c := emotes.New()
		t.Cleanup(c.Close)
		if _, err := c.Import("twitch", "[OK]", fixturePNG(t, tint, 4, 4)); err != nil {
			t.Fatal(err)
		}
		current.Store(c)
		return c
	}
	red := install(color.RGBA{R: 255, B: 103, A: 255})
	b := chat.NewBuffer()
	d := startDesktop(b, t.TempDir(), false, current.Load)
	manager := &Manager{d}
	defer manager.Close()
	if s := manager.Status(); s.Error != "" || len(s.Monitors) == 0 {
		t.Skip("Windows desktop unavailable")
	}
	opt := Options{Open: true}
	if err := manager.Set("twitch", opt); errors.Is(err, errProtection) {
		t.Skip("capture exclusion unavailable")
	} else if err != nil {
		t.Fatal(err)
	}
	b.Publish(chat.Event{Platform: "twitch", Protocol: "official", RoomID: "one", Kind: "text", EventID: "message", Text: "🌟来[OK]啦", SourceUnits: "2 Bits"})
	check := func(want uint32, capture bool) {
		t.Helper()
		for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); {
			passed := false
			d.mu.Lock()
			err := d.dispatchLocked(func(desktop *desktop) {
				desktop.update()
				p := desktop.windows["twitch"]
				if p == nil || len(p.rows) != 1 || p.visual == nil || !p.richPaint() {
					return
				}
				if hasAffinity(p.hwnd, 0x11) == capture || (capture && p.art != nil) {
					t.Error("incorrect capture state")
					return
				}
				if showing, _, _ := visibleWindow.Call(p.hwnd); showing != 0 {
					t.Error("fixture must stay hidden")
				}
				found, other := 0, 0
				for _, v := range p.surface.pixels {
					if v == want {
						found++
					} else if v == 0xffff0067 || v == 0xff00ff69 {
						other++
					}
				}
				passed = other == 0 && (want == 0 || found >= 25)
				if passed && want != 0 {
					l := p.rows[0]
					var rebuilt strings.Builder
					count := 0
					for _, row := range p.bodyRows(p.surface.dc, l, 0xffffff, 27, 20, 20) {
						for _, part := range row.parts {
							rebuilt.WriteString(part.text)
							if part.art != nil {
								count++
							}
						}
					}
					if count != 1 || rebuilt.String() != l.body || !strings.HasPrefix(l.body, "[2 Bits] ") {
						t.Errorf("wrapped body %q with %d images", rebuilt.String(), count)
					}
				}
			})
			d.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			if passed {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("did not reach target pixel %#x, capture=%t", want, capture)
	}
	check(0xffff0067, false)
	green := install(color.RGBA{G: 255, B: 105, A: 255})
	red.Close()
	check(0xff00ff69, false)
	if err := green.Clear(); err != nil {
		t.Fatal(err)
	}
	check(0, false)
	install(color.RGBA{R: 255, B: 103, A: 255})
	check(0xffff0067, false)
	opt.Style = privateStyle(Options{Theme: "dark", FontSize: 16, Opacity: 86}, "twitch")
	opt.Style.Border, opt.Style.Speed, opt.Style.Rows, opt.Style.Area = "none", 120, 3, 90
	opt.Style.Mode = "fly"
	if err := manager.Set("twitch", opt); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	err := d.dispatchLocked(func(desktop *desktop) {
		p := desktop.windows["twitch"]
		p.start = time.Time{}
		if !p.richPaint() || len(p.flights) != 1 {
			t.Error("flight not scheduled")
			return
		}
		f := &p.flights[0]
		speed := scale(p.visual.Speed, 96, dpi(p.hwnd))
		f.start = time.Now().Add(-time.Second * time.Duration(f.w+10) / time.Duration(speed))
		if !p.richPaint() {
			t.Error("could not present flight")
			return
		}
		n := 0
		for _, v := range p.surface.pixels {
			if v == 0xffff0067 {
				n++
			}
		}
		if n < 25 {
			t.Errorf("image absent in flight: %d matching pixels", n)
		}
		if err := current.Load().Clear(); err != nil {
			t.Error(err)
			return
		}
		desktop.updateArtwork()
		if len(p.flights) != 1 || p.art != nil {
			t.Error("clearing a pack discarded a message or retained its artwork")
			return
		}
		var fallback strings.Builder
		for _, part := range p.flights[0].parts {
			if part.art != nil {
				t.Error("flight kept expired pixels")
			}
			fallback.WriteString(part.text)
		}
		if !strings.HasSuffix(fallback.String(), "🌟来[OK]啦") {
			t.Error("missing flight fallback")
		}
	})
	d.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	install(color.RGBA{R: 255, B: 103, A: 255})
	opt.Style.Mode = "list"
	if err := manager.Set("twitch", opt); err != nil {
		t.Fatal(err)
	}
	check(0xffff0067, false)
	opt.AllowCapture, opt.ConfirmCapture = true, true
	if err := manager.Set("twitch", opt); err != nil {
		t.Fatal(err)
	}
	check(0, true)
}
