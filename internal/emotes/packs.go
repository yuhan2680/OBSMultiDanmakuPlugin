// Package emotes downloads whole opt-in public packs to a bounded memory cache.
// Chat reception and image reads never initiate remote requests.
package emotes

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/acicon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/czicon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/gifticon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/owncast"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/sricon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/yticon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

type Item struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider,omitempty"`
	Platform string `json:"platform,omitempty"`
	Channel  bool   `json:"channel,omitempty"`
	RoomID   string `json:"roomID,omitempty"`
	Gift     bool   `json:"gift,omitempty"`
	// A validated, fixed-origin sticker path. Cleared before caching.
	stickerPath string
}
type Asset struct {
	Data []byte
	MIME string
}
type Result struct {
	Items   []Item `json:"items"`
	Skipped int    `json:"skipped"`
}
type collection struct {
	items   []Item
	images  map[string]Asset
	targets []string
	expires time.Time
}
type Cache struct {
	Session    string
	ctx        context.Context
	stop       context.CancelFunc
	mu         sync.Mutex
	packs      map[string]collection
	revision   uint64
	next       map[string]time.Time
	busy       bool
	client     *http.Client
	siteClient *http.Client
}

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,96}$`)
var unavailable = errors.New("表情服务目前不可用")
var limited = errors.New("请求受限，请稍后再试")
var denied = errors.New("表情服务拒绝访问")

type retryLimit struct{ until time.Time }

func (e *retryLimit) Error() string { return limited.Error() }
func (e *retryLimit) Unwrap() error { return limited }

const maxItems = 192
const maxPackBytes = 8 << 20
const maxImage = 160 << 10

func New() *Cache {
	ctx, stop := context.WithCancel(context.Background())
	return &Cache{
		Session:    rand.Text(),
		ctx:        ctx,
		stop:       stop,
		packs:      map[string]collection{},
		next:       map[string]time.Time{},
		siteClient: owncast.Client(owncast.Transport()),
		client: &http.Client{
			Timeout:       8 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Cache) Close() {
	c.stop()
	c.siteClient.CloseIdleConnections()
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.packs)
	c.revision++
}
func (c *Cache) list() []Item {
	var out = []Item{}
	for _, src := range []string{"bilibili-local", "youtube-local", "twitch-local"} {
		out = append(out, c.packs[src].items...)
	}
	for _, site := range rooms.Sites {
		out = append(out, c.packs[site.ID+"-local"].items...)
	}
	// Local imports come first. Within a provider, a specifically
	// selected set takes precedence over the global dictionary.
	for _, src := range []string{"altstream", "owncast", "kick", "bilibili", "youtube", "acfun", "chzzk", "showroom", "douyu"} {
		out = append(out, c.packs[channelKey(src, src)].items...)
	}
	for _, src := range []string{"twitch", "7tv", "bttv", "ffz"} {
		for _, dest := range []string{"twitch", "kick", "youtube"} {
			out = append(out, c.packs[channelKey(src, dest)].items...)
		}
		p := c.packs[src]
		for _, platform := range p.targets {
			for _, item := range p.items {
				item.Platform = platform
				out = append(out, item)
			}
		}
	}
	return out
}
func (c *Cache) Items() []Item {
	items, _ := c.Snapshot()
	return items
}

func (c *Cache) Snapshot() ([]Item, uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireLocked(time.Now())
	return c.list(), c.revision
}

// Clients poll the revision as part of the regular status response. They
// can drop expired images even when the chat has been idle for hours.
func (c *Cache) Expire(now time.Time) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireLocked(now)
	return c.revision
}

func (c *Cache) expireLocked(now time.Time) {
	for src, pack := range c.packs {
		if !pack.expires.IsZero() && !now.Before(pack.expires) {
			delete(c.packs, src)
			c.revision++
		}
	}
}
func (c *Cache) Image(src, id string) (Asset, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireLocked(time.Now())
	a, ok := c.packs[src].images[id]
	return a, ok
}

// CachedImage reads only the catalog revision the overlay matched. It never
// downloads a missing image or resolves a name in a replacement catalog.
func (c *Cache) CachedImage(item Item, revision uint64) (Asset, bool) {
	key := item.Provider
	if item.Channel {
		key = channelKey(key, item.Platform)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireLocked(time.Now())
	if c.revision != revision {
		return Asset{}, false
	}
	a, ok := c.packs[key].images[item.ID]
	return a, ok
}
func (c *Cache) Clear() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.busy {
		return errors.New("请等待当前表情同步完成")
	}
	clear(c.packs)
	c.revision++
	return nil
}

func validName(name string) bool {
	return name != "" && len(name) <= 96 && utf8.ValidString(name) && strings.IndexFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) < 0
}

// Import associates an operator's image with one exact code on one platform.
func (c *Cache) Import(platform, name string, data []byte) ([]Item, error) {
	_, extra := rooms.Lookup(platform)
	if !extra && !slices.Contains([]string{"youtube", "bilibili", "twitch"}, platform) || !validName(name) || len(data) > 64<<10 {
		return nil, errors.New("本机表情须使用有效代码和 64 KiB 以内的位图")
	}
	asset, ok := raster(data)
	if !ok {
		return nil, errors.New("本机表情须使用有效代码和 64 KiB 以内的位图")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil {
		return nil, errors.New("当前直播方案已更改，请重新打开设置")
	}
	if c.busy {
		return nil, errors.New("请等待当前表情同步完成")
	}
	src := platform + "-local"
	pack := c.packs[src]
	if pack.images == nil {
		pack.images = map[string]Asset{}
	}
	// A code replacement overwrites its prior bytes and entry atomically.
	hash := sha256.Sum256([]byte(name))
	id := hex.EncodeToString(hash[:12])
	item := Item{Provider: src, ID: id, Name: name}
	if _, exists := pack.images[id]; !exists {
		if len(pack.items) >= 64 {
			return nil, errors.New("每个平台最多导入 64 个本机表情")
		}
		pack.items = append(pack.items, item)
	}
	// Preserve the original aggregate budget (three platforms × 64 × 64 KiB).
	total := len(data) - len(pack.images[id].Data)
	for provider, local := range c.packs {
		if strings.HasSuffix(provider, "-local") {
			for _, a := range local.images {
				total += len(a.Data)
			}
		}
	}
	if total > 12<<20 {
		return nil, errors.New("本机表情图片合计最多 12 MiB")
	}
	pack.images[id] = asset
	c.packs[src] = pack
	c.revision++
	c.expireLocked(time.Now())
	return c.list(), nil
}
func (c *Cache) get(ctx context.Context, dest string, limit int) ([]byte, error) {
	return fetch(ctx, c.client, dest, limit)
}
func fetch(ctx context.Context, client *http.Client, dest string, limit int) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dest, nil)
	if err != nil {
		return nil, unavailable
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, unavailable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		wait := res.Header.Get("Retry-After")
		until, _ := http.ParseTime(wait)
		if seconds, err := strconv.ParseUint(wait, 10, 31); err == nil {
			until = time.Now().Add(time.Duration(seconds) * time.Second)
		}
		return nil, &retryLimit{until}
	case http.StatusNotFound:
		return nil, notFound
	case http.StatusForbidden, http.StatusUnauthorized:
		return nil, denied
	default:
		return nil, unavailable
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, int64(limit)+1))
	if err != nil || len(b) > limit {
		return nil, unavailable
	}
	return b, nil
}
func (c *Cache) manifest(ctx context.Context, src string, twitch func(context.Context) ([]Item, error)) ([]Item, error) {
	if src == "twitch" {
		if twitch == nil {
			return nil, unavailable
		}
		return twitch(ctx)
	}
	endpoint := map[string]string{"7tv": "https://7tv.io/v3/emote-sets/global", "bttv": "https://api.betterttv.net/3/cached/emotes/global", "ffz": "https://api.frankerfacez.com/v1/set/global"}[src]
	raw, err := c.get(ctx, endpoint, 4<<20)
	if err != nil {
		return nil, err
	}
	var out []Item
	switch src {
	case "7tv":
		var r struct{ Emotes []Item }
		if json.Unmarshal(raw, &r) != nil {
			return nil, unavailable
		}
		out = r.Emotes
	case "bttv":
		var r []struct {
			ID, Code string
			Modifier bool
		}
		if json.Unmarshal(raw, &r) != nil {
			return nil, unavailable
		}
		for _, e := range r {
			if !e.Modifier {
				out = append(out, Item{ID: e.ID, Name: e.Code})
			}
		}
	case "ffz":
		var r struct {
			Default []int `json:"default_sets"`
			Sets    map[string]struct {
				Emoticons []struct {
					ID     int
					Name   string
					Hidden bool
				}
			}
		}
		if json.Unmarshal(raw, &r) != nil {
			return nil, unavailable
		}
		for _, set := range r.Default {
			for _, e := range r.Sets[strconv.Itoa(set)].Emoticons {
				if !e.Hidden && e.ID > 0 {
					out = append(out, Item{ID: strconv.Itoa(e.ID), Name: e.Name})
				}
			}
		}
	}
	if len(out) == 0 {
		return nil, unavailable
	}
	return out, nil
}
func imageURL(src, id string) string {
	if src == "kick" && kickNumber.MatchString(id) {
		return "https://files.kick.com/emotes/" + id + "/fullsize"
	}
	// No URLs or hosts from returned manifests are used.
	switch src {
	case "7tv":
		return "https://cdn.7tv.app/emote/" + id + "/1x.webp"
	case "bttv":
		return "https://cdn.betterttv.net/emote/" + id + "/1x"
	case "ffz":
		return "https://cdn.frankerfacez.com/emote/" + id + "/1"
	case "twitch":
		return "https://static-cdn.jtvnw.net/emoticons/v2/" + id + "/static/dark/1.0"
	}
	return ""
}
func raster(b []byte) (Asset, bool) {
	m := http.DetectContentType(b)
	var w, h int
	switch m {
	case "image/png", "image/jpeg", "image/gif":
		cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return Asset{}, false
		}
		w, h = cfg.Width, cfg.Height
	case "image/webp":
		// Canvas dimensions are safely available from the RIFF chunk header.
		if len(b) < 30 || int(binary.LittleEndian.Uint32(b[4:8])) != len(b)-8 {
			return Asset{}, false
		}
		switch string(b[12:16]) {
		case "VP8X":
			w = 1 + int(b[24]) + int(b[25])<<8 + int(b[26])<<16
			h = 1 + int(b[27]) + int(b[28])<<8 + int(b[29])<<16
		case "VP8L":
			if b[20] != 0x2f {
				return Asset{}, false
			}
			v := binary.LittleEndian.Uint32(b[21:25])
			w = 1 + int(v&0x3fff)
			h = 1 + int((v>>14)&0x3fff)
		case "VP8 ":
			if !bytes.Equal(b[23:26], []byte{0x9d, 0x01, 0x2a}) {
				return Asset{}, false
			}
			w = int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff)
			h = int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
		}
	}
	if w < 1 || h < 1 || w > 384 || h > 384 {
		return Asset{}, false
	}
	return Asset{Data: b, MIME: m}, true
}

func (c *Cache) Sync(ctx context.Context, src string, twitch func(context.Context) ([]Item, error)) (result Result, err error) {
	return c.SyncFor(ctx, src, "twitch", twitch)
}

func supported(src, platform string) bool {
	switch platform {
	case "twitch":
		return slices.Contains([]string{"7tv", "bttv", "ffz", "twitch"}, src)
	case "youtube":
		return src == "7tv" || src == "bttv"
	case "kick":
		return src == "7tv"
	}
	return false
}

// SyncFor scopes code substitution to explicit destinations without fetching
// the same global manifest more than once. The service never receives a room.
func (c *Cache) SyncFor(ctx context.Context, src, platform string, twitch func(context.Context) ([]Item, error)) (result Result, err error) {
	if !supported(src, platform) {
		return Result{}, errors.New("表情来源无效")
	}
	return c.syncPack(ctx, src, platform, false, func(ctx context.Context) ([]Item, error) {
		return c.manifest(ctx, src, twitch)
	})
}

func (c *Cache) syncPack(ctx context.Context, src, platform string, channel bool, load func(context.Context) ([]Item, error)) (result Result, err error) {
	key := src
	if channel {
		key = channelKey(src, platform)
	}
	c.mu.Lock()
	if c.ctx.Err() != nil {
		c.mu.Unlock()
		return Result{}, context.Canceled
	}
	if c.busy {
		c.mu.Unlock()
		return Result{}, errors.New("请等待当前表情同步完成")
	}
	start := time.Now()
	c.expireLocked(start)
	previous := c.packs[key]
	if len(previous.items) > 0 && !slices.Contains(previous.targets, platform) {
		previous.targets = append(previous.targets, platform)
		c.packs[key] = previous
		c.revision++
		result.Items = c.list()
		c.mu.Unlock()
		return result, nil
	}
	if start.Before(c.next[key]) || start.Before(c.next["server:"+src]) {
		c.mu.Unlock()
		return Result{}, limited
	}
	c.busy = true
	c.next[key] = time.Now().Add(10 * time.Minute)
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.busy = false
		var limit *retryLimit
		if errors.As(err, &limit) {
			if limit.until.After(c.next[key]) {
				c.next[key] = limit.until
			}
			c.next["server:"+src] = c.next[key]
		} else if channel && (errors.Is(err, notFound) || errors.Is(err, noPublicEmotes)) {
			c.next[key] = time.Now().Add(30 * time.Second)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	stop := context.AfterFunc(c.ctx, cancel)
	defer stop()
	items, err := load(ctx)
	if err != nil {
		return Result{}, err
	}
	pack := collection{images: map[string]Asset{}, targets: previous.targets}
	if src == "twitch" {
		pack.expires = start.Add(23 * time.Hour)
	} else if src == "kick" || src == "bilibili" || src == "youtube" || src == "acfun" || src == "chzzk" || src == "showroom" || src == "douyu" {
		pack.expires = start.Add(time.Hour)
	}
	if len(pack.targets) == 0 {
		pack.targets = []string{platform}
	}
	budget := maxPackBytes
	if channel {
		budget = 4 << 20
	}
	bytesUsed := 0
	capacity := maxItems
	// Leave room in the public API budget for simultaneous chat polling.
	if src == "altstream" {
		capacity = 12
	} else if src == "owncast" {
		capacity = 32
	}
	for _, item := range items[:min(capacity, len(items))] {
		if ctx.Err() != nil {
			return Result{}, unavailable
		}
		if !idPattern.MatchString(item.ID) || !validPackLabel(src, item.Name) {
			continue
		}
		if _, ok := pack.images[item.ID]; !ok {
			address := imageURL(src, item.ID)
			client := c.client
			if src == "owncast" {
				// The directory constructs each URL from the confirmed host
				// and a safe relative path. Never use a URL from chat HTML.
				client = c.siteClient
				address = item.stickerPath
			}
			if src == "altstream" && altStickerPath.MatchString(item.stickerPath) {
				address = altOrigin + item.stickerPath
			}
			if src == "acfun" && acicon.Valid(item.stickerPath) {
				address = acicon.Origin + item.stickerPath
			}
			if item.Gift && (src == "acfun" || src == "douyu" || src == "bilibili") {
				address = gifticon.URL(src, item.stickerPath)
			}
			if src == "showroom" && sricon.Valid(item.stickerPath) {
				address = sricon.Origin + item.stickerPath
			}
			if src == "chzzk" {
				address = czicon.URL(item.RoomID, item.Name, item.stickerPath)
			}
			if src == "youtube" {
				address = yticon.URL(item.Name, item.stickerPath)
			}
			if src == "bilibili" && biliIconFile.MatchString(item.stickerPath) {
				address = biliIconOrigin + item.stickerPath
			}
			if address == "" {
				continue
			}
			limit := maxImage
			if item.stickerPath != "" && strings.HasSuffix(item.stickerPath, ".png") {
				limit = maxStickerInput
			}
			b, err := fetch(ctx, client, address, limit)
			if errors.Is(err, limited) || errors.Is(err, denied) {
				return Result{}, err
			}
			if err != nil {
				continue
			}
			a, ok := raster(b)
			if limit == maxStickerInput && (!ok || len(b) > maxImage) {
				a, ok = stickerThumbnail(ctx, b)
			}
			if !ok {
				continue
			}
			if bytesUsed+len(a.Data) > budget {
				break
			}
			bytesUsed += len(a.Data)
			pack.images[item.ID] = a
		}
		item.Provider = src
		item.stickerPath = ""
		item.Channel = channel
		item.Platform = platform
		pack.items = append(pack.items, item)
	}
	if len(pack.items) == 0 {
		return Result{}, unavailable
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil {
		return Result{}, errors.New("当前直播方案已更改，请重新打开设置")
	}
	c.packs[key] = pack
	c.revision++
	c.expireLocked(time.Now())
	return Result{Items: c.list(), Skipped: len(items) - len(pack.items)}, nil
}
