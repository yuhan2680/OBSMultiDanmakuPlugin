package overlay

import (
	"bytes"
	"encoding/binary"
	"image"
	"io"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/riff"
	"golang.org/x/image/webp"
)

// One reader per active catalog, shared across all private panes. GDI calls
// and mutations of the lookup tables stay on the desktop thread. Only the
// small subset of pictures referenced by displayed messages is decoded.
const (
	previewSide  = 64
	previewLimit = 512 // at most 8 MiB of decoded RGBA pixels
)

type picture struct {
	item      emotes.Item
	requested bool
	preview   *image.RGBA
}

type platformPictures struct {
	names     map[string][]*picture
	positions map[string]*picture
}

type previewResult struct {
	picture *picture
	preview *image.RGBA
}

type artwork struct {
	cache         *emotes.Cache
	revision      uint64
	platforms     map[string]*platformPictures
	queue         chan *picture
	results       chan previewResult
	stop, stopped chan struct{}
	requested     int
}

func newArtwork(cache *emotes.Cache) *artwork {
	items, revision := cache.Snapshot()
	a := &artwork{cache: cache, revision: revision, platforms: make(map[string]*platformPictures)}
	for _, item := range items {
		id := item.Platform
		if src, local := strings.CutSuffix(item.Provider, "-local"); local {
			id = src
		}
		platform := a.platforms[id]
		if platform == nil {
			platform = &platformPictures{names: make(map[string][]*picture), positions: make(map[string]*picture)}
			a.platforms[id] = platform
		}
		p := &picture{item: item}
		if !item.Gift {
			platform.names[item.Name] = append(platform.names[item.Name], p)
		}
		switch item.Provider {
		case "twitch", "acfun", "chzzk", "youtube", "showroom", "douyu", "bilibili":
			if platform.positions[item.ID] == nil {
				platform.positions[item.ID] = p
			}
		}
	}
	return a
}

func (a *artwork) request(p *picture) {
	if p.requested || a.requested >= previewLimit {
		return
	}
	if a.queue == nil {
		a.queue = make(chan *picture, 64)
		a.results = make(chan previewResult, 8)
		a.stop, a.stopped = make(chan struct{}), make(chan struct{})
		go a.read()
	}
	select {
	case a.queue <- p:
		p.requested = true
		a.requested++
	default: // use the code for now, retry on the next paint
	}
}

func (a *artwork) read() {
	defer close(a.stopped)
	for {
		select {
		case <-a.stop:
			return
		case p := <-a.queue:
			result := previewResult{picture: p}
			if asset, ok := a.cache.CachedImage(p.item, a.revision); ok {
				result.preview = thumbnail(asset)
			}
			select {
			case <-a.stop:
				return
			case a.results <- result:
			}
		}
	}
}

func (a *artwork) close() {
	if a.stop != nil {
		close(a.stop)
		<-a.stopped
	}
}

func (a *artwork) receive() bool {
	changed := false
	for range cap(a.results) {
		select {
		case result := <-a.results:
			result.picture.preview = result.preview
			changed = true
		default:
			return changed
		}
	}
	return changed
}

func thumbnail(asset emotes.Asset) *image.RGBA {
	if len(asset.Data) == 0 || len(asset.Data) > 256<<10 {
		return nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(asset.Data))
	if err != nil || "image/"+format != asset.MIME || cfg.Width < 1 || cfg.Width > 384 || cfg.Height < 1 || cfg.Height > 384 {
		return nil
	}
	var src image.Image
	if format == "webp" && len(asset.Data) >= 30 && string(asset.Data[12:16]) == "VP8X" && asset.Data[20]&2 != 0 {
		src = firstWebPFrame(asset.Data, cfg)
	} else {
		src, _, err = image.Decode(bytes.NewReader(asset.Data))
	}
	if err != nil || src == nil {
		return nil
	}
	b := src.Bounds()
	if b.Empty() || b.Dx() > cfg.Width || b.Dy() > cfg.Height {
		return nil
	}
	side := max(b.Dx(), b.Dy())
	w, h := max(1, b.Dx()*previewSide/side), max(1, b.Dy()*previewSide/side)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	return dst
}

// x/image/webp decodes still images. For an animated 7TV sticker use the
// first ANMF's encoded pixels only, without allocating later frames. See
// https://developers.google.com/speed/webp/docs/riff_container#anmf
func firstWebPFrame(raw []byte, canvas image.Config) image.Image {
	_, chunks, err := riff.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	for {
		id, n, chunk, err := chunks.Next()
		if err != nil || n > uint32(len(raw)) {
			return nil
		}
		if string(id[:]) != "ANMF" {
			continue
		}
		if n < 24 {
			return nil
		}
		var header [16]byte
		if _, err = io.ReadFull(chunk, header[:]); err != nil {
			return nil
		}
		u24 := func(i int) int { return int(header[i]) | int(header[i+1])<<8 | int(header[i+2])<<16 }
		x, y, w, h := 2*u24(0), 2*u24(3), 1+u24(6), 1+u24(9)
		if x+w > canvas.Width || y+h > canvas.Height {
			return nil
		}
		// Give the still-image decoder the frame dimensions, rather than
		// the possibly larger canvas. It verifies the embedded bitstream.
		data := make([]byte, 30+int(n)-len(header))
		copy(data, raw[:30])
		binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
		copy(data[24:30], header[6:12])
		if _, err = io.ReadFull(chunk, data[30:]); err != nil {
			return nil
		}
		data[20] = 0
		switch string(data[30:34]) {
		case "ALPH":
			data[20] = 0x10
		case "VP8L", "VP8 ":
		default:
			return nil
		}
		src, err := webp.Decode(bytes.NewReader(data))
		if err != nil || src.Bounds().Size() != image.Pt(w, h) {
			return nil
		}
		if w == canvas.Width && h == canvas.Height {
			return src
		}
		dst := image.NewRGBA(image.Rect(0, 0, canvas.Width, canvas.Height))
		xdraw.Draw(dst, image.Rect(x, y, x+w, y+h), src, src.Bounds().Min, xdraw.Src)
		return dst
	}
}

func (d *desktop) hasPrivatePane() bool {
	for _, p := range d.windows {
		if !p.opts.AllowCapture {
			return true
		}
	}
	return false
}

func (d *desktop) updateArtwork() {
	if d.currentEmotes == nil || !d.hasPrivatePane() {
		return
	}
	cache := d.currentEmotes()
	if d.art != nil && (d.art.cache != cache || d.art.revision != cache.Expire(time.Now())) {
		d.art.close()
		d.art = nil
	}
	if cache != nil && d.art == nil {
		d.art = newArtwork(cache)
	}
	redraw := d.art != nil && d.art.receive()
	visible := d.art
	if visible != nil && len(visible.platforms) == 0 {
		visible = nil
	}
	for _, p := range d.windows {
		if p.opts.AllowCapture {
			continue
		}
		if p.art != visible {
			p.art = visible
			// A pack refresh must not discard messages already crossing the
			// screen. Drop only the old artwork; the original code remains.
			for _, f := range p.flights {
				for i := range f.parts {
					f.parts[i].art = nil
				}
			}
			invalidate.Call(p.hwnd, 0, 0)
		} else if redraw {
			invalidate.Call(p.hwnd, 0, 0)
		}
	}
}
