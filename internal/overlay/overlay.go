// Package overlay displays the operator's in-memory chat on the Windows desktop.
package overlay

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
)

var ids = []string{"youtube", "bilibili", "twitch", "bili-twitch", "youtube-bilibili", "youtube-twitch", "youtube-bilibili-twitch"}

func youtubeGroup(id string) bool {
	return strings.HasPrefix(id, "youtube-") && slices.Contains(ids, id)
}

type Options struct {
	Open           bool   `json:"open"`
	Editable       bool   `json:"editable"`
	AllowCapture   bool   `json:"allowCapture"`
	ConfirmCapture bool   `json:"confirmCapture,omitempty"`
	Monitor        int    `json:"monitor"`
	Theme          string `json:"theme"`
	Opacity        int    `json:"opacity"`
	FontSize       int    `json:"fontSize"`
	Style          *Style `json:"style,omitempty"`
}

func (o *Options) validate() error {
	if o.Theme == "" {
		o.Theme = "dark"
	}
	if o.Opacity == 0 {
		o.Opacity = 86
	}
	if o.FontSize == 0 {
		o.FontSize = 16
	}
	if !slices.Contains([]string{"dark", "light", "contrast"}, o.Theme) || o.Opacity < 20 || o.Opacity > 100 || o.FontSize < 10 || o.FontSize > 40 || o.Monitor < 0 {
		return errors.New("悬浮窗主题、透明度、字号或显示器设置无效")
	}
	if o.Style != nil {
		return o.Style.validate()
	}
	return nil
}

type WindowState struct {
	Options
	HotkeyAvailable bool `json:"hotkeyAvailable"`
	RaiseAvailable  bool `json:"raiseAvailable"`
}

type Monitor struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Status struct {
	Supported  bool                   `json:"supported"`
	YouTubeMix bool                   `json:"youtubeMix"`
	Windows    map[string]WindowState `json:"windows"`
	Monitors   []Monitor              `json:"monitors"`
	Error      string                 `json:"error,omitempty"`
}

type driver interface {
	status() Status
	set(string, Options) error
	group(string, Options) error
	close()
}
type Manager struct{ backend driver }

func New(events *chat.Buffer, settingsDir string) *Manager {
	return NewWithEmotes(events, settingsDir, nil)
}

type emoteSource func() *emotes.Cache

func NewWithEmotes(events *chat.Buffer, settingsDir string, current emoteSource) *Manager {
	return &Manager{newDriver(events, settingsDir, current)}
}
func (m *Manager) Status() Status { return m.backend.status() }
func (m *Manager) Set(id string, o Options) error {
	if !slices.Contains(ids, id) {
		return errors.New("未知的悬浮窗来源")
	}
	if err := o.validate(); err != nil {
		return err
	}
	if o.Style != nil {
		style := *o.Style
		o.Style = &style
	}
	return m.backend.set(id, o)
}
func (m *Manager) Close() { m.backend.close() }

// Group replaces Bilibili/Twitch windows together, leaving YouTube independent.
// Every resulting window requests capture exclusion, including previously
// capture-enabled windows. Capture consent is never inherited across groups.
func (m *Manager) Group(mode string, style *Style) error {
	if mode != "merged" && mode != "split" && !youtubeGroup(mode) {
		return errors.New("悬浮窗分组模式无效")
	}
	o := Options{Open: true, Style: style}
	if err := o.validate(); err != nil {
		return err
	}
	if style != nil {
		s := *style
		o.Style = &s
	}
	return m.backend.group(mode, o)
}

// Geometry is stored in 96-DPI logical units relative to a monitor's work
// area. This survives changes of desktop origin and display scale.
type geometry struct {
	Device              string
	X, Y, Width, Height int
}
type rect struct{ Left, Top, Right, Bottom int32 }
type display struct {
	Monitor
	work    rect
	dpi     int
	primary bool
}

func scale(n, from, to int) int { return int(int64(n) * int64(to) / int64(from)) }

func (g geometry) place(d display, index int) rect {
	if g.Width <= 0 || g.Height <= 0 {
		g = geometry{X: 32 + 22*index, Y: 52 + 22*index, Width: 380, Height: 260}
	}
	dpi := max(d.dpi, 1)
	aw, ah := int(d.work.Right-d.work.Left), int(d.work.Bottom-d.work.Top)
	w := min(aw, max(scale(180, 96, dpi), scale(g.Width, 96, dpi)))
	h := min(ah, max(scale(90, 96, dpi), scale(g.Height, 96, dpi)))
	x := d.work.Left + int32(min(max(0, scale(g.X, 96, dpi)), aw-w))
	y := d.work.Top + int32(min(max(0, scale(g.Y, 96, dpi)), ah-h))
	return rect{x, y, x + int32(w), y + int32(h)}
}
func position(r rect, d display) geometry {
	return geometry{d.Name, scale(int(r.Left-d.work.Left), d.dpi, 96), scale(int(r.Top-d.work.Top), d.dpi, 96), scale(int(r.Right-r.Left), d.dpi, 96), scale(int(r.Bottom-r.Top), d.dpi, 96)}
}

func loadLayout(path string) (map[string]geometry, error) {
	layout := map[string]geometry{}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return layout, nil
	}
	if err != nil || info.Size() > 32768 {
		return layout, errors.New("无法读取悬浮窗位置文件")
	}
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &layout) != nil || layout == nil {
		return map[string]geometry{}, errors.New("悬浮窗位置文件已损坏")
	}
	for id, g := range layout {
		if !slices.Contains(ids, id) || len(g.Device) > 128 || g.Width < 1 || g.Width > 65536 || g.Height < 1 || g.Height > 65536 || g.X < -100000 || g.X > 100000 || g.Y < -100000 || g.Y > 100000 {
			return map[string]geometry{}, errors.New("悬浮窗位置数据无效")
		}
	}
	return layout, nil
}
func saveLayout(path string, layout map[string]geometry) error {
	data, err := json.Marshal(layout)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".overlay-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
