package overlay

import (
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"
	"unsafe"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
	"golang.org/x/sys/windows"
)

const (
	wmCommand       = 0x8000 + 41
	wmRestoreGroups = 0x8000 + 42
	wsPopup         = 0x80000000
	wsThickFrame    = 0x00040000
	wsExTopmost     = 0x8
	wsExTransparent = 0x20
	wsExToolWindow  = 0x80
	wsExLayered     = 0x80000
	wsExNoActivate  = 0x08000000
)

var errDesktop = errors.New("无法连接本机 Windows 桌面")
var errProtection = errors.New("Windows 未确认「排除采集」，悬浮窗保持关闭。请检查系统版本、桌面合成及当前录屏方式")

type winDriver struct {
	mu          sync.Mutex
	ready, done chan struct{}
	commands    chan func(*desktop)
	host        uintptr
	closed      bool
}

type pane struct {
	id                   string
	mix                  string
	hwnd                 uintptr
	opts                 Options
	visual               *Style
	rows                 []line
	generation, revision uint64
	scroll               int
	start                time.Time
	flights              []flight
	trackFree            []time.Time
	flightSeq            uint64
	lastFrame            time.Time
	surface              *surface
	painting             bool
	order                orderState
	art                  *artwork
}
type desktop struct {
	driver        *winDriver
	buffer        source
	feed          *feed
	currentEmotes emoteSource
	art           *artwork
	windows       map[string]*pane
	layout        map[string]geometry
	layoutPath    string
	layoutValid   bool
	warning       string
	hotkey        bool
	raiseHotkey   bool
	lastOrder     time.Time
	restore       map[string]Options
	// Hidden native smoke tests exercise the same window procedure and handles.
	show bool
}
type target struct {
	d *desktop
	p *pane
}

var handles sync.Map

func newDriver(events *chat.Buffer, dir string, current emoteSource) driver {
	return startDesktop(events, dir, true, current)
}
func newWindows(events source, dir string, show bool) *winDriver {
	return startDesktop(events, dir, show, nil)
}
func startDesktop(events source, dir string, show bool, current emoteSource) *winDriver {
	w := &winDriver{ready: make(chan struct{}), done: make(chan struct{}), commands: make(chan func(*desktop), 1)}
	go w.loop(events, dir, show, current)
	return w
}
func (w *winDriver) loop(events source, dir string, show bool, current emoteSource) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(w.done)
	if threadDPI.Find() == nil {
		old, _, _ := threadDPI.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
		if old != 0 {
			defer threadDPI.Call(old)
		}
	}
	if !initializeClass() {
		close(w.ready)
		return
	}
	module, _, _ := getModuleHandle.Call(0)
	h, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(className)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, module, 0) // HWND_MESSAGE
	if h == 0 {
		close(w.ready)
		return
	}
	path := filepath.Join(dir, "overlay-geometry.json")
	layout, err := loadLayout(path)
	d := &desktop{driver: w, buffer: events, windows: map[string]*pane{}, layout: layout, layoutPath: path, layoutValid: err == nil, show: show}
	d.currentEmotes = current
	if err != nil {
		d.warning = err.Error()
	}
	w.host = h
	handles.Store(h, target{d: d})
	close(w.ready)
	defer func() { d.stop(); handles.Delete(h); destroyWindow.Call(h) }()
	var msg winMessage
	for {
		ret, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			return
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
func (w *winDriver) dispatchLocked(fn func(*desktop)) error {
	<-w.ready
	if w.closed || w.host == 0 {
		return errDesktop
	}
	select {
	case <-w.done:
		return errDesktop
	default:
	}
	result := make(chan struct{})
	w.commands <- func(d *desktop) { fn(d); close(result) }
	if ok, _, _ := postMessage.Call(w.host, wmCommand, 0, 0); ok == 0 {
		<-w.commands
		return errDesktop
	}
	select {
	case <-result:
		return nil
	case <-w.done:
		return errDesktop
	}
}
func (w *winDriver) status() Status {
	w.mu.Lock()
	defer w.mu.Unlock()
	s := Status{Supported: true, Windows: map[string]WindowState{}, Monitors: []Monitor{}}
	err := w.dispatchLocked(func(d *desktop) {
		s.YouTubeMix = d.buffer.MixSession() != ""
		ds := monitors()
		for _, m := range ds {
			s.Monitors = append(s.Monitors, m.Monitor)
		}
		for id, p := range d.windows {
			if d.expired(p) {
				continue
			}
			o := p.opts
			if o.Style != nil {
				style := *o.Style
				o.Style = &style
			}
			h, _, _ := monitorFromWindow.Call(p.hwnd, 2)
			if m, ok := describeMonitor(h); ok {
				for _, v := range ds {
					if v.Name == m.Name {
						o.Monitor = v.ID
					}
				}
			}
			s.Windows[id] = WindowState{Options: o, HotkeyAvailable: d.hotkey, RaiseAvailable: d.raiseHotkey}
		}
		s.Error = d.warning
	})
	if err != nil {
		s.Error = err.Error()
	}
	return s
}
func (w *winDriver) set(id string, o Options) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	var result error
	if err := w.dispatchLocked(func(d *desktop) { result = d.apply(id, o) }); err != nil {
		return err
	}
	return result
}
func (w *winDriver) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	_ = w.dispatchLocked(func(d *desktop) { postQuit.Call(0) })
	w.closed = true
	<-w.done
}
func (w *winDriver) group(mode string, o Options) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	var result error
	err := w.dispatchLocked(func(d *desktop) {
		open, close := []string{"bilibili", "twitch"}, []string{"bili-twitch"}
		if mode == "merged" {
			open, close = close, open
		}
		if youtubeGroup(mode) {
			open = []string{mode}
			if mode == "youtube-twitch" {
				open = append(open, "bilibili")
			} else if mode == "youtube-bilibili" {
				open = append(open, "twitch")
			}
			close = nil
			for id := range d.windows {
				// Independent rooms do not participate in account groups.
				if _, independent := rooms.Lookup(id); !independent && !slices.Contains(open, id) {
					close = append(close, id)
				}
			}
		} else {
			for id := range d.windows {
				if youtubeGroup(id) {
					close = append(close, id)
					if !slices.Contains(open, "youtube") {
						open = append(open, "youtube")
					}
				}
			}
		}
		var created []string
		for _, id := range open {
			if d.windows[id] == nil {
				created = append(created, id)
			}
			if result = d.apply(id, o); result != nil {
				for _, added := range created {
					d.remove(added)
				}
				return
			}
		}
		for _, id := range close {
			d.remove(id)
		}
	})
	if err != nil {
		return err
	}
	return result
}
func (d *desktop) stop() {
	for id := range d.windows {
		d.remove(id)
	}
}
func (d *desktop) remove(id string) {
	p := d.windows[id]
	if p == nil {
		return
	}
	showWindow.Call(p.hwnd, 0)
	d.remember(p)
	delete(d.windows, id)
	handles.Delete(p.hwnd)
	destroyWindow.Call(p.hwnd)
	p.surface.close()
	if d.art != nil && !d.hasPrivatePane() {
		d.art.close()
		d.art = nil
	}
	if len(d.windows) == 0 {
		if d.hotkey {
			unregisterHotkey.Call(d.driver.host, hotkeyEdit)
			d.hotkey = false
		}
		if d.raiseHotkey {
			unregisterHotkey.Call(d.driver.host, hotkeyRaise)
			d.raiseHotkey = false
		}
		killTimer.Call(d.driver.host, 1)
		if d.feed != nil {
			d.feed.stop()
			d.feed = nil
		}
	}
}
func (d *desktop) remember(p *pane) {
	if !d.layoutValid {
		return
	}
	h, _, _ := monitorFromWindow.Call(p.hwnd, 2)
	m, ok := describeMonitor(h)
	if !ok {
		return
	}
	var r rect
	if valid, _, _ := windowRect.Call(p.hwnd, uintptr(unsafe.Pointer(&r))); valid == 0 {
		return
	}
	g := position(r, m)
	if d.layout[p.id] == g {
		return
	}
	d.layout[p.id] = g
	if err := saveLayout(d.layoutPath, d.layout); err != nil {
		d.warning = "无法保存悬浮窗位置，请检查当前用户的设置目录"
	}
}
func styles(o Options) (uintptr, uintptr) {
	flags := uintptr(wsExTopmost | wsExToolWindow | wsExLayered)
	style := uintptr(wsPopup)
	if o.Editable {
		style |= wsThickFrame
	} else {
		flags |= wsExNoActivate | wsExTransparent
	}
	return flags, style
}
func (d *desktop) apply(id string, o Options) error {
	if !o.Open {
		d.remove(id)
		return nil
	}
	displays := monitors()
	if len(displays) == 0 || o.Monitor > len(displays) {
		return errors.New("指定的显示器不可用，请刷新列表")
	}
	p := d.windows[id]
	var mix string
	if youtubeGroup(id) {
		mix = d.buffer.MixSession()
		if p != nil && p.mix != mix {
			d.remove(id)
			p = nil
		}
		if mix == "" || o.AllowCapture {
			return errors.New("此分组仅支持已获授权的当前 YouTube 频道，且必须启用排除采集")
		}
	}
	if o.AllowCapture && !o.ConfirmCapture && (p == nil || !p.opts.AllowCapture) {
		return errors.New("允许采集前，请确认直播或录屏可能展示私有聊天")
	}
	o.ConfirmCapture = false
	visual := o.Style
	if visual == nil && !o.AllowCapture {
		visual = privateStyle(o, id)
	}
	if p != nil && ((p.visual == nil) != (visual == nil) || (p.art != nil && o.AllowCapture)) {
		// User32 requires a fresh layered surface when switching rendering APIs.
		// Never expose a frame containing private pictures during a transition.
		d.remove(id)
		p = nil
	}
	g := d.layout[id]
	monitor := displays[0]
	if o.Monitor > 0 {
		monitor = displays[o.Monitor-1]
	} else {
		for _, m := range displays {
			if m.Name == g.Device {
				monitor = m
				break
			}
		}
	}
	r := g.place(monitor, slices.Index(ids, id))
	flags, style := styles(o)
	fresh := p == nil
	if fresh {
		module, _, _ := getModuleHandle.Call(0)
		h, _, _ := createWindow.Call(flags, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(wide(sourceNames[id]+" · 私有聊天"))), style, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0, 0, module, 0)
		if h == 0 {
			return errDesktop
		}
		p = &pane{id: id, hwnd: h, mix: mix}
		d.windows[id] = p
		handles.Store(h, target{d, p})
	}
	if !o.AllowCapture && windows.RtlGetVersion().BuildNumber < 19041 {
		d.remove(id)
		return errProtection
	}
	// Apply before showing a new window. On any failure close the window, even
	// when transitioning from an explicitly allowed-capture configuration.
	if err := applyCapture(p.hwnd, o.AllowCapture); err != nil {
		d.remove(id)
		return err
	}
	if !fresh {
		setStyle.Call(p.hwnd, ^uintptr(19), flags) // GWL_EXSTYLE
		setStyle.Call(p.hwnd, ^uintptr(15), style) // GWL_STYLE
	}
	if visual == nil {
		if ok, _, _ := setAlpha.Call(p.hwnd, 0, uintptr(o.Opacity*255/100), 2); ok == 0 {
			d.remove(id)
			return errors.New("无法设置悬浮窗透明度")
		}
	} else if p.visual == nil || *p.visual != *visual {
		p.generation = 0 // Re-read the buffer when the history limit changes.
		p.start = time.Now()
		p.flights = nil
		p.trackFree = nil
		p.flightSeq = 0
	}
	posFlags := uintptr(0x10 | 0x20) // SWP_NOACTIVATE | SWP_FRAMECHANGED
	if fresh || o.Monitor == 0 {
		posFlags |= 3
	} else {
		h, _, _ := monitorFromWindow.Call(p.hwnd, 2)
		if m, ok := describeMonitor(h); ok && m.Name == monitor.Name {
			posFlags |= 3
		}
	}
	p.opts = o
	p.visual = visual
	if ok, _, _ := setPos.Call(p.hwnd, ^uintptr(0), uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), posFlags); ok == 0 {
		d.remove(id)
		return errDesktop
	}
	if visual != nil && !p.richPaint() {
		d.remove(id)
		return errors.New("Windows 未能建立透明绘图表面，请缩小窗口或选择原生基础主题")
	}
	// Surface creation and frame-style changes can alter compositor state.
	if !o.AllowCapture && !hasAffinity(p.hwnd, 0x11) {
		d.remove(id)
		return errProtection
	}
	if d.feed == nil {
		d.feed = startFeed(d.buffer)
		if id, _, _ := setTimer.Call(d.driver.host, 1, 40, 0); id == 0 {
			d.remove(p.id)
			return errDesktop
		}
		if d.show {
			ok, _, _ := registerHotkey.Call(d.driver.host, hotkeyEdit, 0x4000|2|1, 0x77) // Ctrl+Alt+F8
			d.hotkey = ok != 0
			ok, _, _ = registerHotkey.Call(d.driver.host, hotkeyRaise, 0x4000|2|1, 0x78) // Ctrl+Alt+F9
			d.raiseHotkey = ok != 0
		}
	}
	if d.expired(p) {
		return errors.New("YouTube 私有分组授权已结束")
	}
	if d.show {
		showWindow.Call(p.hwnd, 8)
	} // SW_SHOWNA
	invalidate.Call(p.hwnd, 0, 0)
	return nil
}
func applyCapture(hwnd uintptr, allow bool) error {
	affinity := uintptr(0x11)
	if allow {
		affinity = 0
	}
	ok, _, _ := setAffinity.Call(hwnd, affinity)
	if ok == 0 {
		return errProtection
	}
	if !hasAffinity(hwnd, affinity) {
		return errProtection
	}
	return nil
}
func hasAffinity(hwnd, requested uintptr) bool {
	var actual uint32
	ok, _, _ := getAffinity.Call(hwnd, uintptr(unsafe.Pointer(&actual)))
	return ok != 0 && uintptr(actual) == requested
}
func (d *desktop) expired(p *pane) bool {
	if p.mix != "" && p.mix != d.buffer.MixSession() {
		if d.restore == nil {
			d.restore = map[string]Options{}
		}
		o := p.opts
		o.Editable = false
		o.AllowCapture = false
		o.ConfirmCapture = false
		o.Monitor = 0
		for _, id := range []string{"youtube", "bilibili", "twitch"} {
			if slices.Contains(mixedGroups[id], p.id) {
				d.restore[id] = o
			}
		}
		d.remove(p.id)
		postMessage.Call(d.driver.host, wmRestoreGroups, 0, 0)
		return true
	}
	return false
}
func (d *desktop) restoreGroups() {
	pending := d.restore
	d.restore = nil
	for id, o := range pending {
		if p := d.windows[id]; p != nil && !p.opts.AllowCapture {
			continue
		}
		if err := d.apply(id, o); err != nil {
			d.warning = err.Error()
		}
	}
}
func (d *desktop) update() {
	d.ensureOrder(time.Now(), false)
	if d.feed == nil {
		return
	}
	d.updateArtwork()
	for _, p := range d.windows {
		if d.expired(p) {
			continue
		}
		rows, gen, rev, changed := d.feed.snapshot(p.id, d.buffer.MixSession(), p.generation, p.revision)
		if !changed {
			if s := p.opts.Style; s != nil && len(p.rows) > 0 {
				age := time.Since(p.rows[len(p.rows)-1].received)
				expiry := s.Stay > 0 && age < time.Duration(s.Stay+1)*time.Second
				flying := s.Mode == "fly" && len(p.flights) > 0
				if flying || expiry && time.Since(p.lastFrame) > 150*time.Millisecond || s.Animate && age < 250*time.Millisecond {
					invalidate.Call(p.hwnd, 0, 0)
				}
			}
			continue
		}
		if gen != p.generation {
			p.scroll = 0
			p.flights = nil
			p.trackFree = nil
			p.flightSeq = 0
		} else if p.scroll > 0 && len(rows) != 0 && len(p.rows) != 0 {
			// A streak update changes revision without inserting a line.
			inserted := rows[len(rows)-1].seq - p.rows[len(p.rows)-1].seq
			p.scroll = min(len(rows)-1, p.scroll+int(min(uint64(historyLimit), inserted)))
		}
		limit := 320
		if p.opts.Style != nil {
			limit = p.opts.Style.Limit
		}
		if len(rows) > limit {
			rows = rows[len(rows)-limit:]
		}
		p.scroll = min(p.scroll, max(0, len(rows)-1))
		p.rows, p.generation, p.revision = rows, gen, rev
		invalidate.Call(p.hwnd, 0, 0)
	}
}
func (d *desktop) toggle() {
	edit := false
	for _, p := range d.windows {
		if !p.opts.Editable {
			edit = true
		}
	}
	for id, p := range d.windows {
		o := p.opts
		o.Editable = edit
		o.Monitor = 0
		if err := d.apply(id, o); err != nil {
			d.warning = err.Error()
		}
	}
}
