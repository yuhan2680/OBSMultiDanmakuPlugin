package interactive

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
)

func TestHuya(t *testing.T) {
	cfg := Config{Platform: "huya", AppID: "app-identity", ExtUUID: "ext", HostID: "host-secret", RoomID: "239001", WebRoom: "channel"}
	f := setup(t, cfg)
	now := time.Now()
	token := func(meta string, change map[string]any, key string) map[string]string {
		p := map[string]any{"appId": cfg.AppID, "extUuid": cfg.ExtUUID, "creator": "SYS", "role": "P", "profileId": cfg.HostID, "userId": cfg.HostID, "roomId": cfg.RoomID, "iat": now.Unix() - 10, "exp": now.Unix() + 300}
		for k, v := range change {
			p[k] = v
		}
		payload, _ := json.Marshal(p)
		enc := base64.RawURLEncoding.EncodeToString
		raw := enc([]byte(meta)) + "." + enc(payload)
		h := hmac.New(sha256.New, []byte(key))
		h.Write([]byte(raw))
		return map[string]string{"Authorization": raw + "." + enc(h.Sum(nil))}
	}
	const good = `{"alg":"HS256","typ":"JWT"}`
	h := token(good, nil, f.cfg.Secret)
	b := []byte(fmt.Sprintf(`{"sentAt":%d,"seq":1,"rows":[{"sendNick":"示例","content":"看到啦","badgeName":"主播团","fansLevel":3,"nobleLevel":2},{"content":"看到啦"}]}`, now.UnixMilli()))
	for k, v := range map[string]any{"userId": "audience-id", "profileId": "other", "roomId": "another-room", "creator": "DEV", "role": "U", "appId": "other", "extUuid": "other", "iat": now.Unix() + 120, "exp": now.Unix() - 1} {
		f.send(b, token(good, map[string]any{k: v}, f.cfg.Secret), 401)
	}
	f.send(b, nil, 401)
	f.send(b, token(good, nil, "other"), 401)
	f.send(b, token(`{"alg":"none","typ":"JWT"}`, nil, f.cfg.Secret), 401)
	f.send(b, token(`{"alg":"HS256","typ":"JWT","crit":["b64"]}`, nil, f.cfg.Secret), 401)
	f.send(b, map[string]string{"Authorization": f.session}, 401)
	f.send(bytes.Repeat([]byte("x"), 5121), h, 413)
	for _, bad := range [][]byte{
		bytes.ReplaceAll(b, []byte("sendNick"), []byte("unionId")),
		bytes.ReplaceAll(b, []byte("看到啦"), []byte(" ")),
		bytes.ReplaceAll(b, []byte(`"seq":1`), []byte(`"seq":0`)),
		bytes.ReplaceAll(b, []byte(fmt.Sprint(now.UnixMilli())), []byte("1")),
		append(bytes.Clone(b), []byte("{}")...),
	} {
		f.send(bad, h, 400)
	}
	f.send(b, h, 200)
	f.send(b, h, 200)
	rows := f.read()
	if len(rows) != 2 || rows[0].Kind != "text" || rows[0].AuthorName != "示例" || !strings.Contains(rows[0].Badges, "Lv.3") || !strings.Contains(rows[0].Badges, "主播团") || rows[0].EventID == rows[1].EventID || !rows[0].PublishedAt.IsZero() {
		t.Fatal("wrong Huya events", rows)
	}
	if err := partner.Post(t.Context(), f.host.Client(), f.host.URL+"/huya/disconnect", f.session, struct{}{}, &struct{}{}); err != nil {
		t.Fatal(err)
	}
	f.send(b, h, 409)
}
