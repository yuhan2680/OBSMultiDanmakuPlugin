package localui

import (
	"image/png"
	"net/http"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
)

// Only the session-bound PNG reaches the browser. Neither the mobile grant
// URL nor the stream key is sent through status/SSE or a third-party QR API.
func (s *Server) biliQR(w http.ResponseWriter, r *http.Request) {
	raw := s.app.BiliGrant(r.URL.Query().Get("revision"))
	if raw == "" {
		http.NotFound(w, r)
		return
	}
	writeGrantQR(w, raw)
}

func writeGrantQR(w http.ResponseWriter, raw string) {
	code, err := qrcode.NewQRCodeWriter().Encode(raw, gozxing.BarcodeFormat_QR_CODE, 360, 360, nil)
	if err != nil {
		fail(w, 400, "开播授权二维码生成失败")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_ = png.Encode(w, code)
}

func (s *Server) biliCommand(w http.ResponseWriter, r *http.Request) {
	var in app.BiliCommand
	if body(w, r, &in, false) {
		reply(w, s.app.BiliLive(r.Header.Get("X-Profile-ID"), in))
	}
}
