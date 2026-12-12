package extra

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var ksStreamID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Only the anonymous room's initial state is relevant. Never evaluate script,
// follow a playback URL, use a token or select a recommended broadcast.
func ksPage(body []byte, channel string) (string, bool) {
	if len(body) == 0 || len(body) > 2<<20 {
		return "", false
	}
	const prefix = "window.__INITIAL_STATE__"
	z := html.NewTokenizer(bytes.NewReader(body))
	var script bool
	var stream string
	for {
		switch z.Next() {
		case html.ErrorToken:
			return stream, z.Err() == io.EOF && stream != ""
		case html.StartTagToken:
			name, _ := z.TagName()
			script = string(name) == "script"
		case html.EndTagToken:
			script = false
		case html.TextToken:
			if !script {
				continue
			}
			src, found := bytes.CutPrefix(bytes.TrimSpace(z.Text()), []byte(prefix))
			if !found {
				continue
			}
			src, found = bytes.CutPrefix(bytes.TrimSpace(src), []byte("="))
			if !found || stream != "" {
				return "", false
			}
			raw := ksLiteral(bytes.TrimSpace(src))
			stream = ksBroadcast(raw, channel)
			if stream == "" {
				return "", false
			}
		}
	}
}

// The site serializes absent properties as bare undefined. Normalize only
// value tokens outside strings, leaving the rest to the strict JSON parser.
// Stop at the first complete object, before the script's cleanup statement.
func ksLiteral(src []byte) []byte {
	if len(src) < 2 || src[0] != '{' {
		return nil
	}
	data := bytes.Clone(src)
	depth, quoted := 0, false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if quoted {
			if c == '\\' {
				i++
			} else if c == '"' {
				quoted = false
			}
			continue
		}
		switch c {
		case '"':
			quoted = true
		case 'u':
			if bytes.HasPrefix(data[i:], []byte("undefined")) {
				i += copy(data[i:], "null     ") - 1
			}
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				tail := bytes.TrimSpace(data[i+1:])
				if len(tail) != 0 && tail[0] != ';' || bytes.Contains(tail, []byte("__INITIAL_STATE__")) {
					return nil
				}
				return data[:i+1]
			}
		}
	}
	return nil
}

// Treat error, login and visibility information as a veto at every level.
type ksAccess struct {
	ErrorType, Captcha, Challenge, Error             *json.RawMessage
	LoginRequired, NeedLogin, IsPrivate, PrivateLive bool
}

func (a ksAccess) open() bool {
	return a.ErrorType == nil && a.Captcha == nil && a.Challenge == nil && a.Error == nil &&
		!a.LoginRequired && !a.NeedLogin && !a.IsPrivate && !a.PrivateLive
}

type ksLiveItem struct {
	ksAccess
	IsLiving  bool
	AuthToken string
	Status    struct{ ForbiddenState int }
	Author    struct {
		ksAccess
		ID           string
		Privacy      *bool
		BannedStatus struct{ Banned, SocialBanned, Isolate, Defriend *bool }
	}
	LiveStream struct {
		ksAccess
		ID, Type    string
		PrivateLive *bool
	}
}

func ksBroadcast(raw []byte, channel string) string {
	var state struct {
		ksAccess
		User struct {
			Name                         *string
			IsLogin                      bool
			UserInfoQuery, LoginMutation map[string]json.RawMessage
		}
		Liveroom struct {
			ksAccess
			ActiveIndex *int
			Loading     bool
			Token       string
			PlayList    []ksLiveItem
		}
	}
	if !viewerDocument(raw) || json.Unmarshal(raw, &state) != nil || !state.open() ||
		state.User.IsLogin || state.User.Name == nil || *state.User.Name != "" ||
		state.User.UserInfoQuery == nil || len(state.User.UserInfoQuery) > 0 ||
		state.User.LoginMutation == nil || len(state.User.LoginMutation) > 0 {
		return ""
	}
	r := state.Liveroom
	if !r.open() || r.Loading || r.Token != "" || r.ActiveIndex == nil || *r.ActiveIndex != 0 || len(r.PlayList) != 1 {
		return ""
	}
	it := r.PlayList[0]
	a, live := it.Author, it.LiveStream
	if !it.open() || !it.IsLiving || it.AuthToken != "" || it.Status.ForbiddenState != 1 ||
		!a.open() || !strings.EqualFold(a.ID, channel) || !ksStreamID.MatchString(a.ID) ||
		!live.open() || live.Type != "live" || !ksStreamID.MatchString(live.ID) {
		return ""
	}
	b := a.BannedStatus
	for _, flag := range []*bool{a.Privacy, b.Banned, b.SocialBanned, b.Isolate, b.Defriend, live.PrivateLive} {
		if flag == nil || *flag {
			return ""
		}
	}
	return live.ID
}
