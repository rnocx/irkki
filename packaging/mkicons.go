//go:build ignore

// mkicons renders irkki.svg to the PNG sizes the packaging needs, plus the
// Windows .ico and macOS .icns files. The Windows executable resource is made
// from the .ico by go generate ./cmd/irkki.
//
//	go run packaging/mkicons.go
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/draw"
)

func main() {
	icon, err := oksvg.ReadIcon("packaging/irkki.svg", oksvg.StrictErrorMode)
	if err != nil {
		die(err)
	}
	if err := os.MkdirAll("packaging/icons", 0o755); err != nil {
		die(err)
	}
	// The rasterizer doesn't scale stroke widths, so draw once at full size and
	// shrink that.
	const full = 512
	master := image.NewRGBA(image.Rect(0, 0, full, full))
	icon.SetTarget(0, 0, full, full)
	icon.Draw(rasterx.NewDasher(full, full, rasterx.NewScannerGV(full, full, master, master.Bounds())), 1)
	pngs := map[int][]byte{}
	for _, size := range []int{16, 32, 48, 64, 128, 256, 512} {
		img := image.NewRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(img, img.Bounds(), master, master.Bounds(), draw.Src, nil)
		name := fmt.Sprintf("packaging/icons/irkki-%d.png", size)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			die(err)
		}
		pngs[size] = buf.Bytes()
		write(name, pngs[size])
	}
	write("packaging/irkki.ico", ico(pngs, 16, 32, 48, 64, 128, 256))
	write("packaging/irkki.icns", icns(pngs))
}

func die(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func write(name string, data []byte) {
	if err := os.WriteFile(name, data, 0o644); err != nil {
		die(err)
	}
}

// ico packs PNG images into a Windows icon. A size of 256 is stored as 0.
func ico(pngs map[int][]byte, sizes ...int) []byte {
	var out bytes.Buffer
	binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for _, size := range sizes {
		dim := byte(size)
		if size >= 256 {
			dim = 0
		}
		out.Write([]byte{dim, dim, 0, 0})
		binary.Write(&out, binary.LittleEndian, [2]uint16{1, 32})
		binary.Write(&out, binary.LittleEndian, [2]uint32{uint32(len(pngs[size])), uint32(offset)})
		offset += len(pngs[size])
	}
	for _, size := range sizes {
		out.Write(pngs[size])
	}
	return out.Bytes()
}

// icns packs PNG images into a macOS icon: 128, 256 and 512 pixel entries.
func icns(pngs map[int][]byte) []byte {
	var body bytes.Buffer
	for _, e := range []struct {
		kind string
		size int
	}{{"ic07", 128}, {"ic08", 256}, {"ic09", 512}} {
		body.WriteString(e.kind)
		binary.Write(&body, binary.BigEndian, uint32(8+len(pngs[e.size])))
		body.Write(pngs[e.size])
	}
	var out bytes.Buffer
	out.WriteString("icns")
	binary.Write(&out, binary.BigEndian, uint32(8+body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}
