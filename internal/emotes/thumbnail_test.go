package emotes

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestThumbnailBoundsAndAlpha(t *testing.T) {
	encode := func(img image.Image) []byte {
		t.Helper()
		var raw bytes.Buffer
		if err := png.Encode(&raw, img); err != nil {
			t.Fatal(err)
		}
		return raw.Bytes()
	}
	// Equal red and fully transparent blue stripes should be translucent
	// red after reduction, with no opaque border or blue fringe.
	img := image.NewNRGBA(image.Rect(0, 0, 512, 256))
	for y := 0; y < 256; y++ {
		for x := 0; x < 512; x += 2 {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
			img.SetNRGBA(x+1, y, color.NRGBA{B: 255})
		}
	}
	raw := encode(img)
	a, ok := stickerThumbnail(t.Context(), raw)
	if !ok || len(a.Data) > maxImage || a.MIME != "image/png" {
		t.Fatal("no bounded icon")
	}
	small, err := png.Decode(bytes.NewReader(a.Data))
	if err != nil || small.Bounds() != image.Rect(0, 0, 128, 64) {
		t.Fatal("wrong icon size")
	}
	col := color.NRGBAModel.Convert(small.At(64, 32)).(color.NRGBA)
	if col.R < 253 || col.B > 0 || col.A < 127 || col.A > 128 {
		t.Fatal("incorrect alpha handling", col)
	}
	for _, bad := range [][]byte{
		raw[:len(raw)-16], make([]byte, maxStickerInput+1),
		encode(image.NewGray(image.Rect(0, 0, 2049, 1))),
		encode(image.NewGray(image.Rect(0, 0, 2048, 1600))),
		[]byte("<svg></svg>"),
	} {
		if _, ok := stickerThumbnail(t.Context(), bad); ok {
			t.Fatal("accepted invalid or excessive input")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, ok := stickerThumbnail(ctx, raw); ok {
		t.Fatal("ignored cancellation")
	}
}
