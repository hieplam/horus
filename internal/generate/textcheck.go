// The reader of the text of an image (ADR 0063): the service cuts each
// region out of an image, gives the crops to a reader, and compares the text
// that the reader read with the text of the region (regions.go). The reader
// is an agent program of the machine: the service declares the interface,
// and cmd/horus gives it the adapter internal/textread.
package generate

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// Reader reads the text of image files.
type Reader interface {
	// Name names the reader, for the field reader of text_check.
	Name() string
	// Read gives the text of each PNG file, in the order of files: each
	// character as it is drawn, and "" for a file with no text.
	Read(ctx context.Context, files []string) ([]string, error)
}

// WithReader gives the service a reader, and returns the service. Without a
// reader, an edit with regions has no text_check.
func (s *Service) WithReader(r Reader) *Service {
	s.reader = r
	return s
}

// minCropHeight is the least height of a crop that the reader gets: a
// smaller crop is made larger first, because a reader reads small text badly
// (source: the measurement of 2026-12-22 made each crop 120 pixels high or
// more).
const minCropHeight = 120

// readRegions cuts the box of each region out of the image data, and gives
// the text that the reader reads in each crop. The boxes are in pixels of an
// image of fromWidth x fromHeight.
func (s *Service) readRegions(ctx context.Context, data []byte, regions []Region, fromWidth, fromHeight int) ([]string, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("horus cannot cut the regions out of this image: %w", err)
	}
	dir, err := os.MkdirTemp("", "horus-regions-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	b := img.Bounds()
	files := make([]string, 0, len(regions))
	for i, r := range regions {
		box := CropBox(r.Box, fromWidth, fromHeight, b.Dx(), b.Dy())
		crop := enlarge(img, image.Rect(b.Min.X+box[0], b.Min.Y+box[1], b.Min.X+box[2], b.Min.Y+box[3]), minCropHeight)
		var buf bytes.Buffer
		if err := png.Encode(&buf, crop); err != nil {
			return nil, err
		}
		p := filepath.Join(dir, fmt.Sprintf("region-%02d.png", i+1))
		if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
			return nil, err
		}
		files = append(files, p)
	}
	texts, err := s.reader.Read(ctx, files)
	if err != nil {
		return nil, err
	}
	if len(texts) != len(files) {
		return nil, fmt.Errorf("the reader %s gave %d texts for %d regions", s.reader.Name(), len(texts), len(files))
	}
	return texts, nil
}

// enlarge gives the part r of img as a new image, at least minHeight pixels
// high: a smaller part is made larger by a whole factor, with each new pixel
// between its 4 neighbours (bilinear).
func enlarge(img image.Image, r image.Rectangle, minHeight int) image.Image {
	r = r.Intersect(img.Bounds())
	w, h := r.Dx(), r.Dy()
	if w <= 0 || h <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	f := 1
	if h < minHeight {
		f = (minHeight + h - 1) / h
	}
	out := image.NewRGBA(image.Rect(0, 0, w*f, h*f))
	at := func(x, y int) (float64, float64, float64) {
		c := color.RGBAModel.Convert(img.At(r.Min.X+min(max(x, 0), w-1), r.Min.Y+min(max(y, 0), h-1))).(color.RGBA)
		return float64(c.R), float64(c.G), float64(c.B)
	}
	for y := 0; y < h*f; y++ {
		sy := (float64(y)+0.5)/float64(f) - 0.5
		y0 := int(math.Floor(sy))
		fy := sy - float64(y0)
		for x := 0; x < w*f; x++ {
			sx := (float64(x)+0.5)/float64(f) - 0.5
			x0 := int(math.Floor(sx))
			fx := sx - float64(x0)
			var c [3]float64
			for _, n := range [4]struct {
				x, y int
				wgt  float64
			}{{x0, y0, (1 - fx) * (1 - fy)}, {x0 + 1, y0, fx * (1 - fy)}, {x0, y0 + 1, (1 - fx) * fy}, {x0 + 1, y0 + 1, fx * fy}} {
				r, g, b := at(n.x, n.y)
				c[0], c[1], c[2] = c[0]+r*n.wgt, c[1]+g*n.wgt, c[2]+b*n.wgt
			}
			out.SetRGBA(x, y, color.RGBA{uint8(c[0] + 0.5), uint8(c[1] + 0.5), uint8(c[2] + 0.5), 255})
		}
	}
	return out
}
