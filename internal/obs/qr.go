package obs

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

const MaxQRBytes = 4 << 20

// ReadPairingImage decodes a PNG/JPEG in memory and validates the result just
// like manually pasted OBS connection info, before using any credentials.
func ReadPairingImage(data []byte) (int, string, error) {
	invalid := errors.New("请使用清晰的 OBS 连接二维码 PNG 或 JPEG 图片")
	if len(data) > MaxQRBytes {
		return 0, "", invalid
	}
	info, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || info.Width <= 0 || info.Height <= 0 || info.Width > 8192 || info.Height > 8192 || info.Height > (8<<20)/info.Width {
		return 0, "", invalid
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, "", invalid
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return 0, "", invalid
	}
	result, err := qrcode.NewQRCodeReader().Decode(bitmap, nil)
	if err != nil {
		return 0, "", invalid
	}
	return ParsePairing(result.GetText())
}
