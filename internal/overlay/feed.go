package overlay

import (
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

const historyLimit = 1500

type line struct {
	eventID                             string
	text                                string
	seq                                 uint64
	body, platform, author, room, stamp string
	received                            time.Time
	// Keep the adapter's validated positions relative to the original body.
	contentStart           int
	protocol, kind, emotes string
	icons                  *chat.NativeIcons
}
type history struct {
	ring       [historyLimit]line
	next, size int
	revision   uint64
	sequence   uint64
}

func (h *history) add(row line) {
	h.revision++
	h.sequence++
	row.seq = h.sequence
	h.ring[h.next] = row
	h.next = (h.next + 1) % len(h.ring)
	h.size = min(len(h.ring), h.size+1)
}

func (h *history) put(row line, update bool) {
	if !update {
		h.add(row)
		return
	}
	for i := range h.size {
		old := &h.ring[(h.next-1-i+len(h.ring))%len(h.ring)]
		if old.platform == row.platform && old.room == row.room && old.eventID == row.eventID && old.received == row.received {
			row.seq = old.seq
			*old = row
			h.revision++
			return
		}
	}
}

func (h *history) copy() []line {
	rows := make([]line, h.size)
	for i := range rows {
		rows[i] = h.ring[(h.next-h.size+len(h.ring)+i)%len(h.ring)]
	}
	return rows
}

var sourceNames = map[string]string{"youtube": "YouTube", "bilibili": "哔哩哔哩", "twitch": "Twitch", "bili-twitch": "哔哩哔哩 + Twitch", "youtube-bilibili": "YouTube + 哔哩哔哩", "youtube-twitch": "YouTube + Twitch", "youtube-bilibili-twitch": "YouTube + 哔哩哔哩 + Twitch"}
var mixedGroups = map[string][]string{
	"bilibili": {"bili-twitch", "youtube-bilibili", "youtube-bilibili-twitch"},
	"twitch":   {"bili-twitch", "youtube-twitch", "youtube-bilibili-twitch"},
	"youtube":  {"youtube-bilibili", "youtube-twitch", "youtube-bilibili-twitch"},
}

func init() {
	for _, site := range rooms.Sites {
		ids = append(ids, site.ID)
		sourceNames[site.ID] = site.Name
		mixedGroups[site.ID] = []string{}
	}
}

type source interface {
	Subscribe() ([]chat.Event, <-chan chat.Event, func())
	MixSession() string
}

func cleanText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
func format(e chat.Event) line {
	t := e.PublishedAt
	if t.IsZero() {
		t = e.ReceivedAt
	}
	var stamp string
	if !t.IsZero() {
		stamp = t.In(time.Local).Format("15:04") + " "
	}
	author, body := cleanText(e.AuthorName), cleanText(e.Text)
	var details []string
	if e.Kind == "charity" {
		details = append(details, "公益捐款")
	}
	if e.Amount != nil && e.Amount.Decimal != "" && e.Amount.Currency != "" {
		details = append(details, cleanText(e.Amount.Decimal+" "+e.Amount.Currency))
	}
	if units := strings.TrimSpace(cleanText(e.SourceUnits)); units != "" {
		details = append(details, units)
	}
	contentStart := 0
	if len(details) > 0 {
		n := len(body)
		body = "[" + strings.Join(details, " · ") + "] " + body
		contentStart = len(body) - n
	}
	row := line{eventID: e.EventID, text: stamp + "[" + sourceNames[e.Platform] + "] " + author + "　" + body,
		body: body, platform: e.Platform, author: author, room: cleanText(e.RoomID), stamp: strings.TrimSpace(stamp), received: e.ReceivedAt,
		contentStart: contentStart, protocol: e.Protocol, kind: e.Kind, icons: e.Icons}
	if e.Platform == "kick" {
		row.emotes = e.Emotes
	}
	return row
}

type feed struct {
	mu         sync.Mutex
	histories  map[string]*history
	generation uint64
	mix        string
	done       chan struct{}
	stopped    chan struct{}
}

func startFeed(b source) *feed {
	f := &feed{done: make(chan struct{}), stopped: make(chan struct{}), histories: map[string]*history{}}
	go f.read(b)
	return f
}
func (f *feed) stop() { close(f.done); <-f.stopped }
func (f *feed) append(e chat.Event) {
	h := f.histories[e.Platform]
	if h == nil || mixedGroups[e.Platform] == nil {
		return
	}
	s := format(e)
	h.put(s, e.Updated)
	for _, id := range mixedGroups[e.Platform] {
		if youtubeGroup(id) && (f.mix == "" || e.Platform == "youtube" && e.MixSession != f.mix) {
			continue
		}
		f.histories[id].put(s, e.Updated)
	}
}
func (f *feed) read(b source) {
	defer close(f.stopped)
	for {
		past, ch, unsubscribe := b.Subscribe()
		f.mu.Lock()
		f.mix = b.MixSession()
		f.generation++
		for _, id := range ids {
			f.histories[id] = &history{}
		}
		for _, e := range past {
			f.append(e)
		}
		f.mu.Unlock()
	readEvents:
		for {
			select {
			case <-f.done:
				unsubscribe()
				return
			case e, ok := <-ch:
				if !ok {
					break readEvents
				}
				f.mu.Lock()
				f.append(e)
				f.mu.Unlock()
			}
		}
		unsubscribe()
	}
}
func (f *feed) snapshot(id, mix string, gen, revision uint64) ([]line, uint64, uint64, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	h := f.histories[id]
	if h == nil || youtubeGroup(id) && (mix == "" || mix != f.mix) || id == "youtube" && mix != f.mix || (gen == f.generation && revision == h.revision) {
		return nil, gen, revision, false
	}
	return h.copy(), f.generation, h.revision, true
}
