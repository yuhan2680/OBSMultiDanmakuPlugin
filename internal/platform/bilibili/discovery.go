package bilibili

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type navigation struct {
	LoggedIn bool  `json:"isLogin"`
	ID       int64 `json:"mid"`
	Images   struct {
		Image string `json:"img_url"`
		Sub   string `json:"sub_url"`
	} `json:"wbi_img"`
}

// Only extract the two current key identifiers. Never navigate to the URLs
// returned in this metadata, and never persist them alongside login secrets.
func imageID(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	file := path.Base(u.Path)
	id := strings.TrimSuffix(file, path.Ext(file))
	if len(id) != 32 {
		return ""
	}
	if _, err = hex.DecodeString(id); err != nil {
		return ""
	}
	return id
}

// WBI request signature for the approved room discovery request only.
// The server supplies the signing material in the same navigation result
// used for account validation. MD5 is mandated by this wire protocol.
func (n navigation) discovery(room int64, now time.Time) (string, error) {
	raw := imageID(n.Images.Image) + imageID(n.Images.Sub)
	if len(raw) != 64 || room <= 0 {
		return "", fmt.Errorf("平台未提供房间节点查询所需的签名信息，请核对接入许可：%w", chat.ErrAction)
	}
	order := [...]int{46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49, 33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13}
	var key strings.Builder
	for _, pos := range order {
		key.WriteByte(raw[pos])
	}
	query := url.Values{"id": {strconv.FormatInt(room, 10)}, "type": {"0"}, "wts": {strconv.FormatInt(now.Unix(), 10)}}.Encode()
	sum := md5.Sum([]byte(query + key.String()))
	return "/xlive/web-room/v1/index/getDanmuInfo?" + query + "&w_rid=" + hex.EncodeToString(sum[:]), nil
}
