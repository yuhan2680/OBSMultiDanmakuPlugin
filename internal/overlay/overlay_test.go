package overlay

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestMonitorPlacement(t *testing.T) {
	d := display{Monitor: Monitor{1, "left"}, work: rect{-2560, 48, 0, 1440}, dpi: 144}
	g := geometry{"left", 80, 120, 400, 300}
	r := g.place(d, 0)
	if want := (rect{-2440, 228, -1840, 678}); r != want || position(r, d) != g {
		t.Fatalf("DPI placement %v, want %v", r, want)
	}
	large := geometry{X: -999, Y: 99999, Width: 9999, Height: 9999}
	if got := large.place(d, 0); got != d.work {
		t.Fatal("offscreen geometry not clamped", got)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "overlay-geometry.json")
	if err := saveLayout(path, map[string]geometry{"twitch": g}); err != nil {
		t.Fatal(err)
	}
	saved, err := loadLayout(path)
	if err != nil || saved["twitch"] != g {
		t.Fatal(saved, err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadLayout(path); err == nil {
		t.Fatal("bad layout accepted")
	}
}
func TestSourceHistoryAndClear(t *testing.T) {
	b := chat.NewBuffer()
	add := func(id, text string) { b.Publish(chat.Event{Platform: id, AuthorName: "A", Text: text}) }
	add("youtube", "private YT")
	add("twitch", "first")
	add("bilibili", "second")
	f := startFeed(b)
	defer f.stop()
	read := func(id string, n int) []line {
		t.Helper()
		until := time.Now().Add(time.Second)
		for time.Now().Before(until) {
			rows, _, _, ok := f.snapshot(id, "", 0, 0)
			if ok && len(rows) == n {
				return rows
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("waiting for %d %s rows", n, id)
		return nil
	}
	rows := read("bili-twitch", 2)
	if rows[0].text[len(rows[0].text)-5:] != "first" || rows[1].text[len(rows[1].text)-6:] != "second" {
		t.Fatal("mixed source order", rows)
	}
	b.Clear("bilibili")
	read("bili-twitch", 1)
	read("youtube", 1)
	for range historyLimit + 30 {
		add("twitch", "bounded")
	}
	read("twitch", historyLimit)
}

func TestApprovedYouTubeGroupHistory(t *testing.T) {
	f := feed{mix: "reviewed-session", generation: 1, histories: map[string]*history{}}
	for _, id := range ids {
		f.histories[id] = &history{}
	}
	f.append(chat.Event{Platform: "youtube", Text: "unapproved"})
	f.append(chat.Event{Platform: "youtube", Text: "old", MixSession: "old-session"})
	f.append(chat.Event{Platform: "twitch", Text: "first"})
	f.append(chat.Event{Platform: "youtube", Text: "approved", MixSession: f.mix})
	f.append(chat.Event{Platform: "bilibili", Text: "last"})
	rows, _, _, ok := f.snapshot("youtube-bilibili-twitch", f.mix, 0, 0)
	if !ok || len(rows) != 3 || rows[0].body != "first" || rows[1].body != "approved" || rows[2].body != "last" {
		t.Fatal("grant-bound timeline", rows)
	}
	if _, _, _, ok := f.snapshot("youtube-bilibili-twitch", "different", 0, 0); ok {
		t.Fatal("prior grant timeline was exposed")
	}
}
func TestSafeOptions(t *testing.T) {
	o := Options{Open: true}
	if err := o.validate(); err != nil || o.AllowCapture || o.Editable || o.Theme != "dark" {
		t.Fatal(o, err)
	}
	o.Opacity = 101
	if o.validate() == nil {
		t.Fatal("invalid opacity")
	}
}
