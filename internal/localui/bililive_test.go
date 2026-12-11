package localui

import (
	"image/png"
	"net/http/httptest"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestGrantQR(t *testing.T) {
	const raw = "https://live.bilibili.com/example?grant=test%2Fid&ttl=1"
	w := httptest.NewRecorder()
	writeGrantQR(w, raw)
	if w.Header().Get("Content-Type") != "image/png" {
		t.Fatal("content type")
	}
	img, err := png.Decode(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	result, err := qrcode.NewQRCodeReader().Decode(bitmap, nil)
	if err != nil || result.GetText() != raw {
		t.Fatal("QR did not round trip", err)
	}
}
