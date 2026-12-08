package ui

import (
	"fmt"
	"image/color"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"github.com/rnocx/irkki/internal/otr"
)

// Padlocks are drawn, not typed. Fyne's bundled fonts have no lock glyph, and
// an emoji would change size and colour from system to system. Each state
// differs in shape as well as colour: a solid lock, an outlined one, and an
// open one.
var padlockCache sync.Map // "state/hex" -> *fyne.StaticResource

func padlockSVG(lock otr.Lock, hex string) []byte {
	const head = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">`
	shackle := `<path d="M7.5 10.5V7.5a4.5 4.5 0 0 1 9 0v3" fill="none" stroke="%s" stroke-width="2.6" stroke-linecap="round"/>`
	body := `<rect x="4" y="10.5" width="16" height="12" rx="2.5" fill="%s"/>`
	switch lock {
	case otr.LockUnverified:
		body = `<rect x="5.3" y="11.8" width="13.4" height="9.4" rx="2" fill="none" stroke="%s" stroke-width="2.6"/>`
	case otr.LockPlain:
		shackle = `<path d="M7.5 10.5V7.5a4.5 4.5 0 0 1 8.4-2.2" fill="none" stroke="%s" stroke-width="2.6" stroke-linecap="round"/>`
	}
	return []byte(head + fmt.Sprintf(body, hex) + fmt.Sprintf(shackle, hex) + `</svg>`)
}

// padlockColor is the theme's green, amber or red, kept readable on the background.
func padlockColor(lock otr.Lock) color.Color {
	switch lock {
	case otr.LockVerified:
		return readable(activePalette.ANSI[2])
	case otr.LockUnverified:
		return readable(activePalette.ANSI[3])
	default:
		return readable(activePalette.ANSI[1])
	}
}

func padlockResource(lock otr.Lock) fyne.Resource {
	c := color.NRGBAModel.Convert(padlockColor(lock)).(color.NRGBA)
	hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	key := string(lock) + "/" + hex
	if r, ok := padlockCache.Load(key); ok {
		return r.(fyne.Resource)
	}
	r := fyne.NewStaticResource("padlock-"+string(lock)+".svg", padlockSVG(lock, hex))
	padlockCache.Store(key, r)
	return r
}

// padlockIcon is the small lock shown beside a nick.
func padlockIcon(lock otr.Lock) fyne.CanvasObject {
	img := canvas.NewImageFromResource(padlockResource(lock))
	img.FillMode = canvas.ImageFillContain
	size := float32(13)
	img.SetMinSize(fyne.NewSize(size, size))
	return img
}

// padlockWords says what a lock means, for the conversation header and copy.
func padlockWords(lock otr.Lock) string {
	switch lock {
	case otr.LockVerified:
		return "encrypted, verified"
	case otr.LockUnverified:
		return "encrypted, not verified"
	case otr.LockPlain:
		return "not encrypted"
	}
	return ""
}
