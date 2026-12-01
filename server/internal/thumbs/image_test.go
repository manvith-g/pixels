package thumbs

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func gradient(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 120, 255})
		}
	}
	return img
}

func dims(t *testing.T, b []byte) (int, int) {
	t.Helper()
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width, cfg.Height
}

func TestProcessLandscape(t *testing.T) {
	var buf bytes.Buffer
	_ = png.Encode(&buf, gradient(2400, 1600))
	r, err := Process(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if r.Width != 2400 || r.Height != 1600 {
		t.Errorf("source dims = %dx%d", r.Width, r.Height)
	}
	if w, h := dims(t, r.Preview); w != 1600 || h < 1066 || h > 1067 {
		t.Errorf("preview = %dx%d, want 1600x1067", w, h)
	}
	if w, h := dims(t, r.Grid); w != 720 || h < 479 || h > 480 {
		t.Errorf("grid = %dx%d, want 720x480", w, h)
	}
	if r.BlurHash == "" {
		t.Error("missing blurhash")
	}
}

func TestProcessSmallImageNotUpscaled(t *testing.T) {
	var buf bytes.Buffer
	_ = png.Encode(&buf, gradient(300, 500))
	r, err := Process(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := dims(t, r.Grid); w != 300 || h != 500 {
		t.Errorf("grid = %dx%d, want 300x500 (no upscaling)", w, h)
	}
}

func TestSimilarImagesHaveClosePHash(t *testing.T) {
	enc := func(img image.Image) *bytes.Buffer {
		var b bytes.Buffer
		_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: 90})
		return &b
	}
	a, _ := Process(enc(pattern(1200, 800, 0)))
	b, _ := Process(enc(pattern(1000, 667, 0))) // same picture, different size
	c, _ := Process(enc(pattern(1200, 800, 1))) // different picture
	if d := hamming(uint64(a.PHash), uint64(b.PHash)); d > 6 {
		t.Errorf("same picture: hamming distance %d, want <= 6", d)
	}
	if d := hamming(uint64(a.PHash), uint64(c.PHash)); d < 12 {
		t.Errorf("different pictures: hamming distance %d, want >= 12", d)
	}
}

func TestInvalidImage(t *testing.T) {
	if _, err := Process(bytes.NewReader([]byte("not an image"))); err == nil {
		t.Fatal("expected error")
	}
}

func hamming(a, b uint64) int {
	n := 0
	for x := a ^ b; x != 0; x &= x - 1 {
		n++
	}
	return n
}

// pattern draws blocky shapes (resolution independent) so perceptual hashes are meaningful.
func pattern(w, h, variant int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			v := uint8(40)
			if variant == 0 {
				if (fx > 0.1 && fx < 0.45 && fy > 0.2 && fy < 0.7) || (fx-0.7)*(fx-0.7)+(fy-0.5)*(fy-0.5) < 0.04 {
					v = 220
				}
			} else {
				if fy > 0.55 || (fx > 0.6 && fy < 0.3) {
					v = 220
				}
			}
			img.Set(x, y, color.RGBA{v, v, v, 255})
		}
	}
	return img
}
