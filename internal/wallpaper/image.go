// Package wallpaper extracts a small deterministic color sample from local images.
package wallpaper

import (
	"errors"
	"fmt"
	_ "golang.org/x/image/webp"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"sort"
)

var ErrSizeLimit = errors.New("wallpaper exceeds safe image limits")

func Colors(path string) ([]color.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 100<<20 {
		return nil, fmt.Errorf("%w: choose a regular image up to 100 MiB", ErrSizeLimit)
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 80_000_000/cfg.Height {
		return nil, fmt.Errorf("%w: dimensions are too large", ErrSizeLimit)
	}
	if _, err = f.Seek(0, 0); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return Sample(img), nil
}
func Sample(img image.Image) []color.NRGBA {
	type bucket struct{ r, g, b, n int }
	buckets := map[int]*bucket{}
	bounds := img.Bounds()
	sx, sy := max(1, bounds.Dx()/96), max(1, bounds.Dy()/96)
	for y := bounds.Min.Y; y < bounds.Max.Y; y += sy {
		for x := bounds.Min.X; x < bounds.Max.X; x += sx {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A < 128 {
				continue
			}
			key := int(c.R>>4)<<8 | int(c.G>>4)<<4 | int(c.B>>4)
			b := buckets[key]
			if b == nil {
				b = &bucket{}
				buckets[key] = b
			}
			b.r += int(c.R)
			b.g += int(c.G)
			b.b += int(c.B)
			b.n++
		}
	}
	type scored struct {
		c          color.NRGBA
		count, key int
	}
	values := []scored{}
	for key, b := range buckets {
		values = append(values, scored{color.NRGBA{uint8(b.r / b.n), uint8(b.g / b.n), uint8(b.b / b.n), 255}, b.n, key})
	}
	sort.Slice(values, func(i, j int) bool {
		if values[i].count != values[j].count {
			return values[i].count > values[j].count
		}
		return values[i].key < values[j].key
	})
	if len(values) > 16 {
		values = values[:16]
	}
	out := []color.NRGBA{}
	for _, v := range values {
		out = append(out, v.c)
	}
	return out
}
