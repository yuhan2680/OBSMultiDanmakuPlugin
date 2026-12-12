package emotes

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
)

// An Altstream channel may publish full-size artwork instead of 1x icons.
// Only the manually requested channel pack accepts a larger PNG input.
// The original is never served, attached to an event or kept in the cache.
const maxStickerInput = 2 << 20

func stickerThumbnail(ctx context.Context, raw []byte) (Asset, bool) {
	if ctx.Err() != nil || len(raw) > maxStickerInput {
		return Asset{}, false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 || cfg.Width*cfg.Height > 3<<20 {
		return Asset{}, false
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return Asset{}, false
	}
	src, ok := img.(image.RGBA64Image)
	if !ok {
		return Asset{}, false
	}
	w, h := cfg.Width, cfg.Height
	side := max(128, w, h)
	width, height := max(1, (w*128+side/2)/side), max(1, (h*128+side/2)/side)
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	// Average premultiplied channels. Fully transparent pixels must not
	// contribute their hidden colour to the edge of a partially opaque icon.
	for y := 0; y < height; y++ {
		if ctx.Err() != nil {
			return Asset{}, false
		}
		top, bottom := y*h/height, (y+1)*h/height
		for x := 0; x < width; x++ {
			left, right := x*w/width, (x+1)*w/width
			var red, green, blue, alpha uint64
			for iy := top; iy < bottom; iy++ {
				for ix := left; ix < right; ix++ {
					p := src.RGBA64At(ix, iy)
					red += uint64(p.R)
					green += uint64(p.G)
					blue += uint64(p.B)
					alpha += uint64(p.A)
				}
			}
			divisor := uint64((right-left)*(bottom-top)) * 257
			average := func(sum uint64) uint8 { return uint8((sum + divisor/2) / divisor) }
			dst.SetRGBA(x, y, color.RGBA{R: average(red), G: average(green), B: average(blue), A: average(alpha)})
		}
	}
	var out bytes.Buffer
	if png.Encode(&out, dst) != nil || out.Len() > maxImage || ctx.Err() != nil {
		return Asset{}, false
	}
	return Asset{Data: out.Bytes(), MIME: "image/png"}, true
}
