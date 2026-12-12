package emotes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/jsoncheck"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/owncast"
)

// The server may group images in folders. Reject redirects, query strings,
// escaped components, SVG and all URLs outside its own public emoji route.
var owncastEmojiPath = regexp.MustCompile(`^/img/emoji/(?:[A-Za-z0-9_+-]{1,80}/){0,4}([A-Za-z0-9_+-]{1,54})\.(?:png|gif|webp|jpg|jpeg)$`)

func (c *Cache) owncastDirectory(ctx context.Context, room string) ([]Item, error) {
	base := "https://" + room
	if !owncast.Public(ctx, c.siteClient, base) {
		return nil, denied
	}
	raw, err := fetch(ctx, c.siteClient, base+"/api/emoji", 512<<10)
	if err != nil {
		return nil, err
	}
	var entries []struct{ Name, URL string }
	if !jsoncheck.Valid(raw) || json.Unmarshal(raw, &entries) != nil {
		return nil, unavailable
	}
	seen := map[string]bool{}
	var items []Item
	for _, e := range entries {
		match := owncastEmojiPath.FindStringSubmatch(e.URL)
		if match == nil || match[1] != e.Name || seen[e.Name] {
			continue
		}
		seen[e.Name] = true
		url := base + e.URL
		digest := sha256.Sum256([]byte(url))
		items = append(items, Item{Name: ":" + e.Name + ":", ID: hex.EncodeToString(digest[:16]), stickerPath: url})
	}
	if len(items) == 0 {
		return nil, noPublicEmotes
	}
	return items, nil
}
