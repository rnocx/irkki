package wallpaper

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalWallpaperColorsAndDeterministicSampling(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			c := color.NRGBA{20, 80, 140, 255}
			if x > 75 {
				c = color.NRGBA{180, 40, 90, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	path := filepath.Join(t.TempDir(), "wallpaper")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	png.Encode(f, img)
	f.Close()
	colors, err := Load(path)
	if err != nil || len(colors) != 2 || colors[0] != (color.NRGBA{20, 80, 140, 255}) {
		t.Fatalf("%v %v", colors, err)
	}
	again := Sample(img)
	if again[0] != colors[0] {
		t.Fatal("palette changed between runs")
	}
}
func TestTransparentWallpaperHasNoDominantColor(t *testing.T) {
	if len(Sample(image.NewNRGBA(image.Rect(0, 0, 10, 10)))) != 0 {
		t.Fatal("transparent pixels contributed colors")
	}
}
