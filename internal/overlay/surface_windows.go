package overlay

import (
	"math"
	"strconv"
	"time"
	"unicode/utf16"
	"unsafe"
)

type bitmapInfo struct {
	Size                   uint32
	Width, Height          int32
	Planes, Bits           uint16
	Compression, ImageSize uint32
	XRes, YRes             int32
	Used, Important        uint32
}
type surface struct {
	w, h                 int
	dc, bitmap, previous uintptr
	pixels               []uint32
	images               []placement
}

func newSurface(w, h int) *surface {
	if w <= 0 || h <= 0 || int64(w)*int64(h) > 8<<20 {
		return nil
	}
	dc, _, _ := createDC.Call(0)
	if dc == 0 {
		return nil
	}
	info := bitmapInfo{Width: int32(w), Height: -int32(h), Planes: 1, Bits: 32}
	info.Size = uint32(unsafe.Sizeof(info))
	var bits unsafe.Pointer
	bmp, _, _ := createDIB.Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		deleteDC.Call(dc)
		return nil
	}
	previous, _, _ := selectObject.Call(dc, bmp)
	return &surface{w: w, h: h, dc: dc, bitmap: bmp, previous: previous, pixels: unsafe.Slice((*uint32)(bits), w*h)}
}
func (s *surface) close() {
	if s == nil {
		return
	}
	selectObject.Call(s.dc, s.previous)
	deleteObject.Call(s.bitmap)
	deleteDC.Call(s.dc)
}

type blendFunction struct{ Op, Flags, Alpha, Format byte }

func (s *surface) present(h uintptr, opacity int) bool {
	size := point{X: int32(s.w), Y: int32(s.h)}
	source := point{}
	blend := blendFunction{Alpha: byte(opacity * 255 / 100), Format: 1}
	ok, _, _ := updateLayered.Call(h, 0, 0, uintptr(unsafe.Pointer(&size)), s.dc, uintptr(unsafe.Pointer(&source)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	return ok != 0
}
func hex(s string) uint32  { v, _ := strconv.ParseUint(s[1:], 16, 24); return uint32(v) }
func ref(v uint32) uintptr { return uintptr(v&0xff00 | (v>>16)&0xff | (v&0xff)<<16) }
func premul(v uint32, a uint32) uint32 {
	return a<<24 | ((v>>16&255)*a/255)<<16 | ((v>>8&255)*a/255)<<8 | (v&255)*a/255
}
func mix(a, b uint32, t float64) uint32 {
	var out uint32
	for _, n := range []uint{0, 8, 16} {
		x, y := float64(a>>n&255), float64(b>>n&255)
		out |= uint32(x+(y-x)*t) << n
	}
	return out
}
func (s *surface) alpha(style *Style, bg uint32, dpi int) {
	background := premul(bg, uint32(style.BackgroundAlpha*255/100))
	borderColor := uint32(0xff000000) | hex(style.Text)
	margin := 0
	if style.Shadow {
		margin = scale(5, 96, dpi)
	}
	radius := min(scale(style.Radius, 96, dpi), max(0, min(s.w, s.h)/2-margin-1))
	bw := max(1, scale(1, 96, dpi))
	for y := 0; y < s.h; y++ {
		// The interior only needs alpha conversion. Keep distance and border
		// calculations out of the large hot span in an animated frame.
		pad := margin + bw
		if y < margin+radius || y >= s.h-margin-radius {
			pad += radius
		}
		if y < margin+bw || y >= s.h-margin-bw {
			pad = s.w
		}
		for x := 0; x < s.w; x++ {
			i := y*s.w + x
			if x >= pad && x < s.w-pad {
				if s.pixels[i]&0xffffff == bg {
					s.pixels[i] = background
				} else {
					s.pixels[i] |= 0xff000000
				}
				continue
			}
			dx := min(x, s.w-1-x) - margin
			dy := min(y, s.h-1-y) - margin
			edge := min(dx, dy)
			if radius > 0 && dx < radius && dy < radius {
				edge = radius - int(math.Ceil(math.Hypot(float64(radius-dx), float64(radius-dy))))
			}
			switch {
			case edge < 0:
				if margin > 0 && edge >= -margin {
					s.pixels[i] = uint32(60*(margin+edge)/margin) << 24
				} else {
					s.pixels[i] = 0
				}
			case edge < bw && (style.Border == "solid" || style.Border == "dashed" && (x+y)/(bw*6)%2 == 0):
				s.pixels[i] = borderColor
			case s.pixels[i]&0xffffff == bg:
				s.pixels[i] = background
			default:
				s.pixels[i] |= 0xff000000
			}
		}
	}
}

type span struct {
	text  string
	color uint32
	art   *picture
}

func parts(l line, s *Style) []span {
	color := s.Author
	switch l.platform {
	case "youtube":
		color = s.Youtube
	case "bilibili":
		color = s.Bilibili
	case "twitch":
		color = s.Twitch
	}
	label := "[" + sourceNames[l.platform] + "] "
	v := []span{{text: label, color: hex(color)}}
	if s.ShowTime && l.stamp != "" {
		v = append(v, span{text: l.stamp + " ", color: hex(s.Time)})
	}
	if s.ShowRoom && !s.Compact && l.room != "" {
		v = append(v, span{text: l.room + " ", color: hex(s.Time)})
	}
	if l.author != "" {
		v = append(v, span{text: l.author + " ", color: hex(s.Author)})
	}
	return v
}
func width(dc uintptr, s string) int {
	r := rect{}
	draw(dc, s, &r, 0x400|0x20)
	return int(r.Right - r.Left)
}
func styledText(dc uintptr, s string, box rect, color, bg uint32, style *Style) {
	if s == "" || box.Right <= box.Left {
		return
	}
	if style.TextShadow || style.Outline {
		setTextColor.Call(dc, ref(mix(bg, 0, 0.85)))
		offset := func(x, y int32) {
			r := rect{box.Left + x, box.Top + y, box.Right + x, box.Bottom + y}
			draw(dc, s, &r, 0x20)
		}
		if style.TextShadow {
			offset(2, 2)
		}
		if style.Outline {
			offset(-1, 0)
			offset(1, 0)
			offset(0, -1)
			offset(0, 1)
		}
	}
	setTextColor.Call(dc, ref(color))
	draw(dc, s, &box, 0x20|0x8000)
}
func aligned(left, right, w int, mode string) int {
	switch mode {
	case "right":
		return max(left, right-w)
	case "center":
		return max(left, (right+left-w)/2)
	default:
		return left
	}
}
func (p *pane) drawSpans(dc uintptr, spans []span, x, y, left, right, bottom, lineHeight int, bg uint32, fade float64, s *Style) {
	for _, part := range spans {
		if x >= right {
			break
		}
		if part.art != nil && part.art.preview != nil && !p.opts.AllowCapture && p.art != nil {
			if x+lineHeight > left {
				p.surface.images = append(p.surface.images, placement{part.art.preview, x, y, left, right, bottom, lineHeight, fade})
			}
			x += lineHeight
			continue
		}
		w := width(dc, part.text)
		styledText(dc, part.text, rect{int32(x), int32(y), int32(min(right, x+w+1)), int32(min(bottom, y+lineHeight))}, mix(part.color, bg, fade), bg, s)
		x += w
	}
}
func fitText(dc uintptr, u []uint16, available int, empty bool) int {
	if len(u) == 0 || available <= 0 {
		return 0
	}
	var fit int32
	var dimensions point
	r, _, _ := textExtent.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), uintptr(available), uintptr(unsafe.Pointer(&fit)), 0, uintptr(unsafe.Pointer(&dimensions)))
	if r == 0 || fit == 0 && !empty {
		return 0
	}
	n := min(max(int(fit), 1), len(u))
	if n < len(u) && u[n-1] >= 0xd800 && u[n-1] <= 0xdbff {
		if n == 1 {
			if !empty {
				return 0
			}
			n++
		} else {
			n--
		}
	}
	if n < len(u) {
		for k := n - 1; k > n/2; k-- {
			if u[k] == ' ' {
				n = k + 1
				break
			}
		}
	}
	return n
}

func wrapped(dc uintptr, text string, available, maxLines int) []string {
	u := utf16.Encode([]rune(text))
	result := make([]string, 0, 2)
	for len(u) > 0 && len(result) < maxLines {
		n := fitText(dc, u, available, true)
		if n == 0 {
			break
		}
		result = append(result, string(utf16.Decode(u[:n])))
		u = u[n:]
	}
	return result
}
func (p *pane) richPaint() bool {
	if p.painting {
		return true
	}
	p.painting = true
	defer func() { p.painting = false }()
	var area rect
	if ok, _, _ := clientRect.Call(p.hwnd, uintptr(unsafe.Pointer(&area))); ok == 0 {
		return false
	}
	w, h := int(area.Right), int(area.Bottom)
	if w <= 0 || h <= 0 {
		return true
	}
	if p.surface == nil || p.surface.w != w || p.surface.h != h {
		p.surface.close()
		p.surface = newSurface(w, h)
		if p.surface == nil {
			return false
		}
	}
	buf := p.surface
	dc := buf.dc
	s := p.visual
	d := dpi(p.hwnd)
	bg := hex(s.Background)
	brush, _, _ := createBrush.Call(ref(bg))
	fillRect.Call(dc, uintptr(unsafe.Pointer(&area)), brush)
	deleteObject.Call(brush)
	name := s.Font
	if name == "系统默认" {
		name = "Microsoft YaHei UI"
	}
	fh := scale(s.Size, 96, d)
	font, _, _ := createFont.Call(uintptr(-fh), 0, 0, 0, uintptr(s.Weight), 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(wide(name))))
	if font == 0 {
		return false
	}
	prev, _, _ := selectObject.Call(dc, font)
	defer func() { selectObject.Call(dc, prev); deleteObject.Call(font) }()
	setBkMode.Call(dc, 1)
	pad := scale(10, 96, d)
	if s.Compact {
		pad = scale(5, 96, d)
	}
	if s.Shadow {
		pad += scale(5, 96, d)
	}
	lh := max(fh+2, int(float64(fh)*s.Line))
	top := pad
	if (s.ShowHeader && !s.Compact) || p.opts.Editable {
		title := sourceNames[p.id]
		if p.opts.Editable {
			title += "　·　编辑"
		}
		styledText(dc, title, rect{int32(pad), int32(top), int32(w - pad), int32(top + lh)}, hex(s.Author), bg, s)
		top += lh + 2
	}
	if youtubeGroup(p.id) {
		notice := "哔哩哔哩和 Twitch 内容来自独立平台，由本机展示"
		if p.id == "youtube-bilibili" {
			notice = "哔哩哔哩内容来自独立平台，由本机展示"
		} else if p.id == "youtube-twitch" {
			notice = "Twitch 内容来自独立平台，由本机展示"
		}
		for _, part := range wrapped(dc, notice, max(1, w-pad*2), 4) {
			styledText(dc, part, rect{int32(pad), int32(top), int32(w - pad), int32(top + lh)}, hex(s.Text), bg, s)
			top += lh
		}
	}
	now := time.Now()
	p.lastFrame = now
	if s.Mode == "fly" && !(p.opts.Editable && p.scroll > 0) {
		p.drawFlights(dc, now, pad, top, w-pad, h-pad, lh, d, bg, s)
	} else {
		p.drawList(dc, now, pad, top, w-pad, h-pad, lh, d, bg, s)
	}
	// Complete all pending GDI writes before reading DIB memory for compositing.
	flushGDI.Call()
	buf.alpha(s, bg, d)
	buf.compositeImages()
	return buf.present(p.hwnd, s.Opacity)
}
func (p *pane) drawList(dc uintptr, now time.Time, left, top, right, bottom, lh, d int, bg uint32, s *Style) {
	y := bottom
	gap := scale(s.Gap, 96, d)
	for i := len(p.rows) - 1 - p.scroll; i >= max(0, len(p.rows)-s.Limit) && y > top; i-- {
		l := p.rows[i]
		age := now.Sub(l.received)
		fade := 0.0
		if s.Stay > 0 && p.scroll == 0 {
			rest := time.Duration(s.Stay)*time.Second - age
			if rest <= 0 {
				continue
			}
			fade = max(0, 1-float64(rest)/float64(600*time.Millisecond))
		}
		rows := p.bodyRows(dc, l, hex(s.Text), max(1, right-left), max(1, (bottom-top)/lh), lh)
		if len(rows) == 0 {
			continue
		}
		parts := parts(l, s)
		y -= (len(rows) + 1) * lh
		start := y
		if s.Animate && age < 200*time.Millisecond {
			start += max(0, scale(5, 96, d)-int(age.Milliseconds()/40))
		}
		size := 0
		for _, v := range parts {
			size += width(dc, v.text)
		}
		if start >= top {
			p.drawSpans(dc, parts, aligned(left, right, size, s.Align), start, left, right, bottom, lh, bg, fade, s)
		}
		for _, body := range rows {
			start += lh
			if start < top {
				continue
			}
			if start >= bottom {
				break
			}
			x := aligned(left, right, body.width, s.Align)
			p.drawSpans(dc, body.parts, x, start, left, right, bottom, lh, bg, fade, s)
		}
		y -= gap
	}
}

type flight struct {
	parts  []span
	w, row int
	start  time.Time
}

func (p *pane) drawFlights(dc uintptr, now time.Time, left, top, right, bottom, lh, d int, bg uint32, s *Style) {
	rows := max(1, min(s.Rows, (bottom-top)*s.Area/100/lh))
	if len(p.trackFree) != rows {
		p.trackFree = make([]time.Time, rows)
		p.flights = nil
	}
	speed := float64(scale(s.Speed, 96, d))
	for _, ev := range p.rows {
		if ev.seq <= p.flightSeq || ev.received.Before(p.start.Add(-time.Second)) {
			continue
		}
		p.flightSeq = ev.seq
		if s.Stay > 0 && now.Sub(ev.received) > time.Duration(s.Stay)*time.Second {
			continue
		}
		slot := 0
		for i := 1; i < rows; i++ {
			if p.trackFree[i].Before(p.trackFree[slot]) {
				slot = i
			}
		}
		start := now
		if p.trackFree[slot].After(start) {
			start = p.trackFree[slot]
		}
		if start.Sub(now) > 2*time.Second || len(p.flights) >= s.Limit {
			continue
		}
		v := parts(ev, s)
		if body := p.messageParts(ev, hex(s.Text)); len(body) > 0 {
			v = append(v, body...)
		} else {
			v = append(v, span{text: ev.body, color: hex(s.Text)})
		}
		w := 0
		for _, part := range v {
			space := width(dc, part.text)
			if part.art != nil {
				// A pack can expire mid-flight. Keep the lane clear for the
				// original text even when the thumbnail was already decoded.
				space = max(lh, space)
			}
			w += space
		}
		p.flights = append(p.flights, flight{v, w, slot, start})
		p.trackFree[slot] = start.Add(time.Duration(float64(w+lh) / speed * float64(time.Second)))
	}
	active := p.flights[:0]
	for _, f := range p.flights {
		dist := now.Sub(f.start).Seconds() * speed
		x := right - int(dist)
		if x+f.w <= left {
			continue
		}
		active = append(active, f)
		if dist >= 0 {
			p.drawSpans(dc, f.parts, x, top+f.row*lh, left, right, bottom, lh, bg, 0, s)
		}
	}
	clear(p.flights[len(active):])
	p.flights = active
}
