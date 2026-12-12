package interactive

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// hyExt.request supplies a platform JWT in the Authorization header. It
// authenticates the mini-app's broadcaster, not the text of individual
// messages. Never grant desktop access on the strength of this token.
// https://dev.huya.com/docs/miniapp/dev/sdk/hy-ext-request/
// https://dev.huya.com/docs/miniapp/dev/scenario/request/
func (s *Server) broadcaster(r *http.Request, now time.Time) bool {
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 || len(auth[0]) > 8192 || strings.ContainsAny(auth[0], " \t\r\n") {
		return false
	}
	token := strings.Split(auth[0], ".")
	if len(token) != 3 {
		return false
	}
	codec := base64.RawURLEncoding.Strict()
	sig, err := codec.DecodeString(token[2])
	if err != nil || len(sig) != sha256.Size {
		return false
	}
	mac := hmac.New(sha256.New, []byte(s.cfg.Secret))
	io.WriteString(mac, token[0]+"."+token[1])
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return false
	}
	var head struct {
		Alg, Typ string
		Crit     json.RawMessage
	}
	var claims struct {
		Iat, Exp                                                 int64
		AppID, ExtUUID, Creator, Role, ProfileID, RoomID, UserID string
	}
	decode := func(raw string, dst any) bool {
		data, err := codec.DecodeString(raw)
		return err == nil && json.Unmarshal(data, dst) == nil
	}
	if !decode(token[0], &head) || head.Alg != "HS256" || head.Typ != "JWT" || head.Crit != nil || !decode(token[1], &claims) {
		return false
	}
	return claims.Iat > 0 && claims.Iat <= now.Unix()+30 && claims.Exp > now.Unix() && claims.Exp > claims.Iat &&
		claims.Creator == "SYS" && claims.Role == "P" && claims.AppID == s.cfg.AppID && claims.ExtUUID == s.cfg.ExtUUID &&
		claims.ProfileID == s.cfg.HostID && claims.RoomID == s.cfg.RoomID && claims.UserID == s.cfg.HostID
}

type huyaBatch struct {
	SentAt int64  `json:"sentAt"`
	Seq    uint64 `json:"seq"`
	Rows   []struct {
		Nick    string `json:"sendNick"`
		Content string `json:"content"`
		Badge   string `json:"badgeName"`
		Fans    int    `json:"fansLevel"`
		Noble   int    `json:"nobleLevel"`
	} `json:"rows"`
}

func (s *Server) huya(r *http.Request, body []byte, now time.Time) ([]chat.Event, int) {
	if !s.broadcaster(r, now) {
		return nil, http.StatusUnauthorized
	}
	var b huyaBatch
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&b) != nil || dec.Decode(&struct{}{}) != io.EOF || len(b.Rows) < 1 || len(b.Rows) > 32 || b.Seq == 0 ||
		b.Seq > 9007199254740991 || b.SentAt < now.Add(-time.Minute).UnixMilli() || b.SentAt > now.Add(time.Minute).UnixMilli() {
		return nil, http.StatusBadRequest
	}
	out := make([]chat.Event, 0, len(b.Rows))
	for i, item := range b.Rows {
		if !valid(item.Content, 3072) || strings.TrimSpace(item.Content) == "" || len(item.Nick) > 192 || len(item.Badge) > 96 ||
			item.Nick != "" && !valid(item.Nick, 192) || item.Badge != "" && !valid(item.Badge, 96) ||
			item.Fans < 0 || item.Fans > 9999 || item.Noble < 0 || item.Noble > 9999 {
			return nil, http.StatusBadRequest
		}
		badges := make([]string, 0, 3)
		if item.Badge != "" {
			badges = append(badges, item.Badge)
		}
		if item.Fans > 0 {
			badges = append(badges, fmt.Sprintf("粉丝 Lv.%d", item.Fans))
		}
		if item.Noble > 0 {
			badges = append(badges, fmt.Sprintf("贵族 Lv.%d", item.Noble))
		}
		// No upstream message identifier or publication time is exposed by the SDK.
		out = append(out, chat.Event{EventID: fmt.Sprintf("hy/%d/%d/%d", b.SentAt, b.Seq, i),
			Kind: "text", AuthorName: item.Nick, Text: item.Content, Badges: strings.Join(badges, " · ")})
	}
	if !s.feed.Active() {
		return nil, http.StatusConflict
	}
	return out, http.StatusOK
}
