package overlay

import (
	"fmt"
	"time"
	"unsafe"
)

// lParam is pointer-valued only for specific messages documented by User32.
// Read its native pointer representation without retaining it after dispatch.
func messageData[T any](lParam uintptr) *T { return *(**T)(unsafe.Pointer(&lParam)) }

func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	entry, ok := handles.Load(hwnd)
	if ok {
		t := entry.(target)
		if t.p == nil {
			switch msg {
			case wmRestoreGroups:
				t.d.restoreGroups()
				return 0
			case wmCommand:
				select {
				case fn := <-t.d.driver.commands:
					fn(t.d)
				default:
				}
				return 0
			case 0x113:
				t.d.update()
				return 0 // WM_TIMER
			case 0x312:
				switch wParam {
				case hotkeyEdit:
					t.d.toggle()
				case hotkeyRaise:
					t.d.ensureOrder(time.Now(), true)
				}
				return 0 // WM_HOTKEY
			}
		} else {
			p := t.p
			switch msg {
			case 0x10:
				t.d.remove(p.id)
				return 0 // WM_CLOSE
			case 0x14:
				return 1 // WM_ERASEBKGND; paint buffers the entire client.
			case 0x0f:
				if t.d.expired(p) {
					return 0
				}
				if p.visual != nil {
					var ps paintStruct
					beginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
					endPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
					if !p.richPaint() {
						t.d.warning = "透明表面更新失败，已关闭悬浮窗"
						t.d.remove(p.id)
					}
				} else {
					p.paint()
				}
				return 0
			case 0x83:
				return 0 // WM_NCCALCSIZE, frameless editable window.
			case 0x84:
				return p.hitTest(lParam)
			case 0x020A:
				if p.opts.Editable {
					steps := int(int16(wParam >> 16))
					p.scroll = max(0, min(max(0, len(p.rows)-1), p.scroll+steps*3/120))
					invalidate.Call(hwnd, 0, 0)
				}
				return 0
			case 0x24: // WM_GETMINMAXINFO
				limits := messageData[minMax](lParam)
				limits.MinTrack = point{X: int32(scale(180, 96, dpi(hwnd))), Y: int32(scale(90, 96, dpi(hwnd)))}
				if p.visual != nil {
					limits.MaxTrack = point{X: 2560, Y: 1600}
				}
				return 0
			case 0x232:
				t.d.remember(p)
				return 0 // WM_EXITSIZEMOVE
			case 0x02e0: // WM_DPICHANGED
				r := messageData[rect](lParam)
				setPos.Call(hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x14)
				invalidate.Call(hwnd, 0, 0)
				return 0
			case 0x007e, 0x031e: // WM_DISPLAYCHANGE, WM_DWMCOMPOSITIONCHANGED
				t.d.restorePresentation(p, msg == 0x007e)
				return 0
			}
		}
	}
	r, _, _ := defProc.Call(hwnd, msg, wParam, lParam)
	return r
}

// Repair ordinary TopMost after display or window order changes. Keep the
// foreground application active and never show an otherwise hidden window.
func (d *desktop) restorePresentation(p *pane, displayChanged bool) {
	if d.expired(p) {
		return
	}
	if !p.opts.AllowCapture && applyCapture(p.hwnd, false) != nil {
		d.warning = errProtection.Error()
		d.remove(p.id)
		return
	}
	flags := uintptr(0x10 | 3) // SWP_NOACTIVATE | SWP_NOMOVE | SWP_NOSIZE
	var r rect
	if displayChanged {
		h, _, _ := monitorFromWindow.Call(p.hwnd, 2) // MONITOR_DEFAULTTONEAREST
		if m, ok := describeMonitor(h); ok {
			if valid, _, _ := windowRect.Call(p.hwnd, uintptr(unsafe.Pointer(&r))); valid != 0 {
				if fit := fitWorkArea(r, m.work); r != fit {
					r = fit
					flags = 0x10
				}
			}
		}
	}
	ok, _, _ := setPos.Call(p.hwnd, ^uintptr(0), uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), flags)
	if !p.opts.AllowCapture && !hasAffinity(p.hwnd, 0x11) {
		d.warning = errProtection.Error()
		d.remove(p.id)
		return
	}
	if ok == 0 {
		d.warning = "未能恢复悬浮窗置顶，请重新打开窗口"
	} else if p.order.blocker != 0 && blockingWindow(p.hwnd) == 0 {
		// A game can raise the same HWND again before the next poll. Record
		// a verified clear now, keeping the cooldown. A successful call
		// alone does not mean Windows moved us above the other window.
		p.order.blocker = 0
	}
	invalidate.Call(p.hwnd, 0, 0)
}

// Use the current physical bounds to avoid rounding at fractional DPI. Even
// one pixel left on the monitor would otherwise count as a visible window.
func fitWorkArea(r, work rect) rect {
	w := min(r.Right-r.Left, work.Right-work.Left)
	h := min(r.Bottom-r.Top, work.Bottom-work.Top)
	if w <= 0 || h <= 0 {
		return r
	}
	x := min(max(r.Left, work.Left), work.Right-w)
	y := min(max(r.Top, work.Top), work.Bottom-h)
	return rect{x, y, x + w, y + h}
}

func (p *pane) hitTest(lp uintptr) uintptr {
	if !p.opts.Editable {
		return ^uintptr(0)
	} // HTTRANSPARENT
	var r rect
	pt := point{X: int32(int16(lp)), Y: int32(int16(lp >> 16))}
	screenToClient.Call(p.hwnd, uintptr(unsafe.Pointer(&pt)))
	clientRect.Call(p.hwnd, uintptr(unsafe.Pointer(&r)))
	border := int32(scale(7, 96, dpi(p.hwnd)))
	left, right := pt.X < border, pt.X >= r.Right-border
	top, bottom := pt.Y < border, pt.Y >= r.Bottom-border
	switch {
	case top && left:
		return 13
	case top && right:
		return 14
	case bottom && left:
		return 16
	case bottom && right:
		return 17
	case left:
		return 10
	case right:
		return 11
	case top:
		return 12
	case bottom:
		return 15
	case pt.Y < int32(scale(38, 96, dpi(p.hwnd))):
		return 2 // HTCAPTION
	default:
		return 1
	}
}

type palette struct{ background, text, accent uintptr }

func rgb(r, g, b uintptr) uintptr { return r | g<<8 | b<<16 }

// Draw private content only to a per-pixel composited surface. Some legacy
// window-capture backends can read ordinary GDI window DCs despite affinity.
func privateStyle(o Options, id string) *Style {
	p := colors(o.Theme, id)
	hex := func(v uintptr) string { return fmt.Sprintf("#%02x%02x%02x", v&255, v>>8&255, v>>16&255) }
	return &Style{Font: "Microsoft YaHei UI", Size: o.FontSize, Weight: 400, Line: 1.2, Gap: 3, Text: hex(p.text), Author: hex(p.accent), Time: hex(p.text), Background: hex(p.background), Youtube: hex(colors(o.Theme, "youtube").accent), Bilibili: hex(colors(o.Theme, "bilibili").accent), Twitch: hex(colors(o.Theme, "twitch").accent), Opacity: o.Opacity, BackgroundAlpha: 100, ShowHeader: true, ShowTime: true, Limit: 320, Mode: "list", Align: "left"}
}
func colors(theme, id string) palette {
	if theme == "contrast" {
		return palette{0, rgb(255, 255, 255), rgb(255, 220, 92)}
	}
	if theme == "light" {
		return palette{rgb(247, 248, 243), rgb(22, 34, 43), rgb(17, 79, 84)}
	}
	accent := map[string]uintptr{"youtube": rgb(255, 162, 150), "bilibili": rgb(255, 176, 211), "twitch": rgb(204, 178, 255)}
	value, ok := accent[id]
	if !ok {
		value = rgb(160, 225, 214)
	}
	return palette{rgb(22, 28, 36), rgb(242, 245, 247), value}
}
func draw(dc uintptr, s string, box *rect, flags uintptr) int32 {
	text := wide(s)
	if text == nil {
		return 0
	}
	h, _, _ := drawText.Call(dc, uintptr(unsafe.Pointer(text)), ^uintptr(0), uintptr(unsafe.Pointer(box)), flags|0x800) // DT_NOPREFIX
	return int32(h)
}
func (p *pane) paint() {
	var ps paintStruct
	screen, _, _ := beginPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
	if screen == 0 {
		return
	}
	defer endPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
	var area rect
	clientRect.Call(p.hwnd, uintptr(unsafe.Pointer(&area)))
	if area.Right <= 0 || area.Bottom <= 0 {
		return
	}
	dc, _, _ := createDC.Call(screen)
	if dc == 0 {
		return
	}
	defer deleteDC.Call(dc)
	bmp, _, _ := createBitmap.Call(screen, uintptr(area.Right), uintptr(area.Bottom))
	if bmp == 0 {
		return
	}
	defer deleteObject.Call(bmp)
	prevBmp, _, _ := selectObject.Call(dc, bmp)
	defer selectObject.Call(dc, prevBmp)
	c := colors(p.opts.Theme, p.id)
	brush, _, _ := createBrush.Call(c.background)
	fillRect.Call(dc, uintptr(unsafe.Pointer(&area)), brush)
	deleteObject.Call(brush)
	d := dpi(p.hwnd)
	fh := -scale(p.opts.FontSize, 96, d)
	font, _, _ := createFont.Call(uintptr(fh), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Microsoft YaHei UI"))))
	if font != 0 {
		defer deleteObject.Call(font)
		prev, _, _ := selectObject.Call(dc, font)
		defer selectObject.Call(dc, prev)
	}
	setBkMode.Call(dc, 1)
	pad := int32(scale(9, 96, d))
	area.Left += pad
	area.Top += pad
	area.Right -= pad
	area.Bottom -= pad
	header := area
	header.Bottom = header.Top + int32(max(-fh+8, scale(26, 96, d)))
	title := sourceNames[p.id]
	if p.opts.Editable {
		title += "　·　拖动标题 ｜ 滚轮翻阅"
	}
	setTextColor.Call(dc, c.accent)
	const single = 0x20 | 0x8000 // DT_SINGLELINE | DT_END_ELLIPSIS
	draw(dc, title, &header, single)
	top := header.Bottom + pad/2
	y := area.Bottom
	setTextColor.Call(dc, c.text)
	if len(p.rows) == 0 {
		box := rect{area.Left, top, area.Right, area.Bottom}
		draw(dc, "等待本次会话消息", &box, single)
	}
	for i := len(p.rows) - 1 - p.scroll; i >= 0 && y > top; i-- {
		const wrap = 0x10 // DT_WORDBREAK
		box := rect{area.Left, 0, area.Right, 0}
		h := draw(dc, p.rows[i].text, &box, wrap|0x400)
		if h <= 0 {
			continue
		}
		box = rect{area.Left, max(top, y-h), area.Right, y}
		draw(dc, p.rows[i].text, &box, wrap)
		y -= h + pad/2
	}
	bitBlt.Call(screen, 0, 0, uintptr(area.Right+pad), uintptr(area.Bottom+pad), dc, 0, 0, 0x00CC0020)
}
