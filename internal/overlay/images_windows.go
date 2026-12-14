package overlay

import (
	"image"
	"unicode/utf16"
)

type textRow struct {
	parts []span
	width int
}

// Wrap at the current font's measured glyph boundaries. A ready image is
// one indivisible line-height square. While decoding, the entire original
// code remains ordinary text and may wrap like any other word.
func (p *pane) bodyRows(dc uintptr, l line, color uint32, available, limit, lh int) []textRow {
	parts := p.messageParts(l, color)
	if len(parts) == 0 {
		parts = []span{{text: l.body, color: color}}
	}
	var rows []textRow
	var row textRow
	next := func() {
		rows = append(rows, row)
		row = textRow{}
	}
	for _, part := range parts {
		if len(rows) >= limit {
			break
		}
		if part.art != nil && part.art.preview != nil && lh <= available {
			if row.width+lh > available {
				next()
				if len(rows) >= limit {
					break
				}
			}
			row.parts = append(row.parts, part)
			row.width += lh
			continue
		}
		u := utf16.Encode([]rune(part.text))
		for len(u) > 0 && len(rows) < limit {
			n := fitText(dc, u, available-row.width, len(row.parts) == 0)
			if n == 0 {
				if len(row.parts) == 0 {
					return rows
				}
				next()
				continue
			}
			s := string(utf16.Decode(u[:n]))
			row.parts = append(row.parts, span{text: s, color: color})
			row.width += width(dc, s)
			u = u[n:]
			if len(u) > 0 {
				next()
			}
		}
	}
	if len(row.parts) > 0 && len(rows) < limit {
		next()
	}
	return rows
}

type placement struct {
	src                             *image.RGBA
	x, y, left, right, bottom, side int
	fade                            float64
}

// Both the thumbnail and a layered-window DIB use premultiplied alpha.
// Composite after converting the GDI background. Otherwise pixels with the
// same RGB as the background would turn transparent or acquire dark edges.
func (s *surface) compositeImages() {
	for _, v := range s.images {
		b := v.src.Bounds()
		size := max(1, v.side-2)
		side := max(b.Dx(), b.Dy())
		w, h := max(1, b.Dx()*size/side), max(1, b.Dy()*size/side)
		left, top := v.x+(v.side-w)/2, v.y+(v.side-h)/2
		fromX, toX := max(0, v.left, left), min(s.w, v.right, left+w)
		fromY, toY := max(0, top), min(s.h, v.bottom, top+h)
		opacity := uint32(255*(1-min(1, max(0, v.fade))) + 0.5)
		for y := fromY; y < toY; y++ {
			sy := b.Min.Y + (y-top)*b.Dy()/h
			for x := fromX; x < toX; x++ {
				sx := b.Min.X + (x-left)*b.Dx()/w
				c := v.src.RGBAAt(sx, sy)
				alpha := uint32(c.A) * opacity / 255
				if alpha == 0 {
					continue
				}
				i := y*s.w + x
				dst := s.pixels[i]
				over := func(src uint8, shift uint) uint32 {
					return ((uint32(src)*opacity + (dst>>shift&255)*(255-alpha)) / 255) << shift
				}
				s.pixels[i] = over(c.A, 24) | over(c.R, 16) | over(c.G, 8) | over(c.B, 0)
			}
		}
	}
	clear(s.images)
	s.images = s.images[:0]
}
