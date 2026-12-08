package features

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/HugoSmits86/nativewebp"
)

func TestWebPToPNGRoundTrip(t *testing.T) {
	// Build a small 2-color WebP sticker-like image.
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			if x < 4 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 255, A: 128})
			}
		}
	}
	var webpBuf bytes.Buffer
	if err := nativewebp.Encode(&webpBuf, src, nil); err != nil {
		t.Fatalf("encode webp fixture: %v", err)
	}

	out, err := WebPToPNG(webpBuf.Bytes())
	if err != nil {
		t.Fatalf("WebPToPNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("output must be valid PNG: %v", err)
	}
	if img.Bounds().Dx() != 8 || img.Bounds().Dy() != 8 {
		t.Fatalf("dimensions must be preserved, got %v", img.Bounds())
	}
	r, g, b, a := img.At(1, 1).RGBA()
	if r>>8 != 255 || g>>8 != 0 || b>>8 != 0 || a>>8 != 255 {
		t.Fatalf("red pixel lost in conversion: %v %v %v %v", r>>8, g>>8, b>>8, a>>8)
	}
}

func TestWebPToPNGRejectsGarbage(t *testing.T) {
	if _, err := WebPToPNG([]byte("not a webp at all")); err == nil {
		t.Fatal("garbage input must return an error")
	}
}
