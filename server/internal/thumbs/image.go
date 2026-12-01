// Package thumbs turns Drive previews into our grid/preview thumbnails, a blurhash
// placeholder and a perceptual hash (used later for near-duplicate detection).
package thumbs

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif" // register decoders
	"image/jpeg"
	_ "image/png"
	"io"

	"github.com/buckket/go-blurhash"
	"github.com/corona10/goimagehash"
	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"
)

const (
	GridSize    = 720  // fits within 720×720: sharp on 2× screens for ~300px tall rows
	PreviewSize = 1600 // fullscreen viewer before loading the original
)

// Result is everything we derive from one image.
type Result struct {
	Grid, Preview []byte
	Width, Height int // dimensions of the source image (for aspect ratio)
	BlurHash      string
	PHash         int64
}

// Process decodes an image and produces thumbnails and hashes. Drive previews are
// already rotated correctly, so no EXIF orientation handling is needed here.
func Process(r io.Reader) (*Result, error) {
	img, _, err := image.Decode(r)
	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return nil, fmt.Errorf("empty image")
	}
	res := &Result{Width: b.Dx(), Height: b.Dy()}

	preview := fit(img, PreviewSize)
	if res.Preview, err = encode(preview, 85); err != nil {
		return nil, err
	}
	grid := fit(preview, GridSize)
	if res.Grid, err = encode(grid, 80); err != nil {
		return nil, err
	}

	small := imaging.Fit(grid, 64, 64, imaging.Box)
	if res.BlurHash, err = blurhash.Encode(4, 3, small); err != nil {
		return nil, fmt.Errorf("blurhash: %w", err)
	}
	ph, err := goimagehash.PerceptionHash(grid)
	if err != nil {
		return nil, fmt.Errorf("phash: %w", err)
	}
	res.PHash = int64(ph.GetHash())
	return res, nil
}

// fit only ever shrinks.
func fit(img image.Image, max int) image.Image {
	b := img.Bounds()
	if b.Dx() <= max && b.Dy() <= max {
		return img
	}
	return imaging.Fit(img, max, max, imaging.Lanczos)
}

func encode(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("encode jpeg: %w", err)
	}
	return buf.Bytes(), nil
}
