// Package huya implements a read-only web session for a single, expressly
// authorized public broadcast. It does not handle credentials or playback.
package huya

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"golang.org/x/net/html"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const (
	pageLimit = 2 << 20
	root      = "https://www.huya.com"
	endpoint  = "wss://wsapi.huya.com/"
)

var (
	errPermission = fmt.Errorf("虎牙直连仅限已获平台书面许可的本场公开直播，请核对后确认：%w", chat.ErrAction)
	errPage       = fmt.Errorf("无法核对虎牙本场公开直播，请检查房间、开播状态和访问权限：%w", chat.ErrAction)
	errSession    = fmt.Errorf("虎牙连接已结束或场次有变化，请重新核对直播间和许可：%w", chat.ErrAction)
	assignment    = regexp.MustCompile(`(?:^|;)\s*var\s+(TT_ROOM_DATA|TT_PROFILE_INFO)\s*=\s*`)
)

func inspect(ctx context.Context, client *http.Client, room string) (broadcast, error) {
	timeout, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(timeout, http.MethodGet, root+"/"+room, nil)
	if err != nil {
		return broadcast{}, errPage
	}
	res, err := client.Do(req)
	if err != nil {
		return broadcast{}, errPage
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > pageLimit {
		return broadcast{}, errPage
	}
	page, err := io.ReadAll(io.LimitReader(res.Body, pageLimit+1))
	if err != nil || len(page) > pageLimit {
		return broadcast{}, errPage
	}
	return metadata(page, room)
}

type record map[string]json.RawMessage

// Only examine JSON declarations inside scripts. Never execute page code,
// visit media URLs or accept a server address from the page.
func declarations(page []byte) (record, record) {
	t := html.NewTokenizer(bytes.NewReader(page))
	values := map[string]record{}
	for {
		switch t.Next() {
		case html.ErrorToken:
			if t.Err() != io.EOF {
				return nil, nil
			}
			return values["TT_ROOM_DATA"], values["TT_PROFILE_INFO"]
		case html.StartTagToken:
			tag, _ := t.TagName()
			if !bytes.Equal(tag, []byte("script")) || t.Next() != html.TextToken {
				continue
			}
			script := t.Text()
			for _, m := range assignment.FindAllSubmatchIndex(script, 3) {
				key := string(script[m[2]:m[3]])
				if _, duplicate := values[key]; duplicate {
					return nil, nil
				}
				raw := script[m[1]:]
				obj, ok := readRecord(raw)
				if !ok {
					return nil, nil
				}
				values[key] = obj
			}
		}
	}
}

func readRecord(data []byte) (record, bool) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, false
	}
	obj := make(record)
	for decoder.More() {
		k, err := decoder.Token()
		name, ok := k.(string)
		if err != nil || !ok || len(obj) >= 512 || obj[name] != nil {
			return nil, false
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil, false
		}
		obj[name] = value
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, false
	}
	tail := bytes.TrimSpace(data[decoder.InputOffset():])
	return obj, len(tail) > 0 && tail[0] == ';'
}

func (r record) number(key string) int64 {
	var n json.Number
	if json.Unmarshal(r[key], &n) != nil {
		return 0
	}
	v, err := n.Int64()
	if err != nil || v < 1 {
		return 0
	}
	return v
}

func (r record) off(keys ...string) bool {
	for _, k := range keys {
		switch string(r[k]) {
		case "false", "0", `"0"`:
		default:
			return false
		}
	}
	return true
}

func metadata(page []byte, room string) (broadcast, error) {
	state, profile := declarations(page)
	if string(state["state"]) != `"ON"` || string(state["isOn"]) != "true" ||
		!state.off("isOff", "isReplay", "isPayRoom", "isSecret", "roomPayPassword", "isRedirectHuya") {
		return broadcast{}, errPage
	}
	for _, flag := range []string{"isPrivate", "isPassword", "isLock", "isBan", "isPay"} {
		if state[flag] != nil && !state.off(flag) {
			return broadcast{}, errPage
		}
	}
	b := broadcast{room: room, canonical: state.number("profileRoom"), presenter: profile.number("lp"), liveID: state.number("liveId")}
	if b.canonical == 0 || b.canonical != profile.number("profileRoom") || b.presenter == 0 || b.liveID == 0 {
		return broadcast{}, errPage
	}
	if room != strconv.FormatInt(b.canonical, 10) {
		var alias, host string
		if json.Unmarshal(state["privateHost"], &alias) != nil || json.Unmarshal(profile["host"], &host) != nil ||
			room == "" || alias != room || host != room {
			return broadcast{}, errPage
		}
	}
	return b, nil
}
