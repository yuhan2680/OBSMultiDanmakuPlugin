package emotes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/jsoncheck"
)

const altOrigin = "https://altstream.online"

var (
	altStickerPath = regexp.MustCompile(`^/(?:api/media/)?stickers/[A-Za-z0-9_-]{1,150}\.(?:gif|png|webp|jpg|jpeg)$`)
	altCode        = regexp.MustCompile(`^[A-Za-z0-9_+-]{1,54}$`)
)

func (c *Cache) altstreamDirectory(ctx context.Context, room string) ([]Item, error) {
	address := altOrigin + "/api/v1/channels/" + room
	profile, err := c.get(ctx, address, 256<<10)
	if err != nil {
		return nil, err
	}
	var info struct {
		Data struct {
			Username                 string
			IsAdult, AllStreamsAdult *bool
			IsPrivate, Private       bool
			Stream                   *struct {
				IsAdult            *bool
				IsPrivate, Private bool
			}
		}
	}
	if !jsoncheck.Valid(profile) || json.Unmarshal(profile, &info) != nil {
		return nil, unavailable
	}
	p := info.Data
	if p.Username != room || p.IsAdult == nil || *p.IsAdult || p.AllStreamsAdult == nil || *p.AllStreamsAdult || p.Private || p.IsPrivate || p.Stream != nil && (p.Stream.IsAdult == nil || *p.Stream.IsAdult || p.Stream.Private || p.Stream.IsPrivate) {
		return nil, denied
	}
	body, err := c.get(ctx, address+"/emotes", 1<<20)
	if err != nil {
		return nil, err
	}
	var list struct {
		Data struct {
			Channel string
			Emotes  []struct{ Name, URL string }
		}
	}
	if !jsoncheck.Valid(body) || json.Unmarshal(body, &list) != nil || list.Data.Channel != room {
		return nil, unavailable
	}
	out := []Item{}
	seen := map[string]bool{}
	for _, e := range list.Data.Emotes {
		path := strings.TrimPrefix(e.URL, altOrigin)
		if !altStickerPath.MatchString(path) || !altCode.MatchString(e.Name) || seen[e.Name] {
			continue
		}
		seen[e.Name] = true
		digest := sha256.Sum256([]byte(path))
		out = append(out, Item{ID: hex.EncodeToString(digest[:16]), Name: ":" + e.Name + ":", stickerPath: path})
	}
	if len(out) == 0 {
		return nil, noPublicEmotes
	}
	return out, nil
}
