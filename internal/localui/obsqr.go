package localui

import (
	"io"
	"mime"
	"net/http"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/obs"
)

// Decode at most one local screenshot at a time. The caller has already
// verified the loopback request host, browser Origin, session cookie and CSRF.
var scanningQR = make(chan struct{}, 1)

func readObsQR(w http.ResponseWriter, r *http.Request) {
	m, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if m != "image/png" && m != "image/jpeg" {
		fail(w, 415, "请选择 PNG 或 JPEG 图片")
		return
	}
	select {
	case scanningQR <- struct{}{}:
		defer func() { <-scanningQR }()
	default:
		fail(w, 429, "正在读取另一张二维码图片")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, obs.MaxQRBytes))
	if err != nil {
		fail(w, 413, "二维码图片须小于等于 4 MiB")
		return
	}
	port, password, err := obs.ReadPairingImage(raw)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	jsonOut(w, 200, struct {
		Port     int    `json:"port"`
		Password string `json:"password"`
	}{port, password})
}
