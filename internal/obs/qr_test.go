package obs

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestPairingImages(t *testing.T) {
	image, err := qrcode.NewQRCodeWriter().Encode("obsws://127.0.0.1:4459/fixture%2Fpassword", gozxing.BarcodeFormat_QR_CODE, 200, 200, nil)
	if err != nil {
		t.Fatal(err)
	}
	var pngBytes, jpegBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegBytes, image, nil); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{pngBytes.Bytes(), jpegBytes.Bytes()} {
		port, password, err := ReadPairingImage(data)
		if err != nil || port != 4459 || password != "fixture/password" {
			t.Fatal("offline pairing image decoding", err)
		}
	}
	// Valid PNG header with extreme claimed dimensions must be rejected before allocating pixels.
	huge := bytes.Clone(pngBytes.Bytes())
	binary.BigEndian.PutUint32(huge[16:20], 0xffffff)
	binary.BigEndian.PutUint32(huge[29:33], crc32.ChecksumIEEE(huge[12:29]))
	foreign, err := qrcode.NewQRCodeWriter().Encode("obsws://192.0.2.7:4459/private", gozxing.BarcodeFormat_QR_CODE, 160, 160, nil)
	if err != nil {
		t.Fatal(err)
	}
	var forbidden bytes.Buffer
	if err := png.Encode(&forbidden, foreign); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{huge, forbidden.Bytes(), []byte("fixture"), nil} {
		if _, password, err := ReadPairingImage(bad); err == nil || password != "" {
			t.Fatal("invalid QR accepted")
		}
	}
}
