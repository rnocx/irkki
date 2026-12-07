package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"strings"
	"unicode"
)

// Application chrome uses the desktop font. The transcript keeps its separately
// selected monospaced font and tightly spaced rows.
func iconButton(icon fyne.Resource, fn func()) *widget.Button {
	b := widget.NewButtonWithIcon("", icon, fn)
	b.Importance = widget.LowImportance
	return b
}
func horizontalInset(o fyne.CanvasObject, x, y float32) fyne.CanvasObject {
	return container.New(&edgeLayout{x: x, y: y}, o)
}

type edgeLayout struct{ x, y float32 }

func (l *edgeLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) == 0 {
		return fyne.NewSize(2*l.x, 2*l.y)
	}
	return objects[0].MinSize().Add(fyne.NewSize(2*l.x, 2*l.y))
}
func (l *edgeLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Move(fyne.NewPos(l.x, l.y))
		o.Resize(fyne.NewSize(max(0, size.Width-2*l.x), max(0, size.Height-2*l.y)))
	}
}

type transcriptLayout struct{}

func (*transcriptLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	size := fyne.NewSize(0, 0)
	visible := 0
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		s := o.MinSize()
		size.Width = max(size.Width, s.Width)
		size.Height += s.Height
		visible++
	}
	size.Height += float32(max(0, visible-1))
	return size
}
func (*transcriptLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	y := float32(0)
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		height := o.MinSize().Height
		o.Move(fyne.NewPos(0, y))
		o.Resize(fyne.NewSize(size.Width, height))
		y += height + 1
	}
}

type ircRowLayout struct {
	timestamp  fyne.CanvasObject
	nick, body fyne.CanvasObject
	extra      int // characters the nick column grows by for a prefix, suffix or mode
}

// stampWidth is one number per font size. Measure it once, not per row.
var stampWidth struct{ size, width float32 }

func (l *ircRowLayout) columns() (float32, float32) {
	stamp := float32(0)
	if l.timestamp != nil {
		if stampWidth.size != activeFontSize {
			stampWidth.size = activeFontSize
			stampWidth.width = fyne.MeasureText("00:00:00", activeFontSize, fyne.TextStyle{Monospace: true}).Width + 12
		}
		stamp = stampWidth.width
	}
	return stamp, activeFontSize*(7.5+float32(l.extra)) + 12
}
func (l *ircRowLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	stamp, nick := l.columns()
	height := max(activeFontSize+5, l.body.MinSize().Height)
	return fyne.NewSize(stamp+nick+48, height)
}
func (l *ircRowLayout) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	stamp, nick := l.columns()
	// Narrow windows reduce the nick gutter before taking room from message text.
	nick = min(nick, max(48, size.Width-stamp-180))
	if l.timestamp != nil {
		l.timestamp.Move(fyne.NewPos(0, 1))
		l.timestamp.Resize(fyne.NewSize(max(0, stamp-12), activeFontSize+5))
	}
	l.nick.Move(fyne.NewPos(stamp, 0))
	l.nick.Resize(fyne.NewSize(max(0, nick-12), activeFontSize+5))
	l.body.Move(fyne.NewPos(stamp+nick, 0))
	l.body.Resize(fyne.NewSize(max(24, size.Width-stamp-nick), size.Height))
}

func desktopButtonText(label string) string {
	label = strings.TrimSpace(label)
	if strings.HasPrefix(label, "[") && strings.HasSuffix(label, "]") {
		label = strings.TrimSuffix(strings.TrimPrefix(label, "["), "]")
	}
	if label != "" {
		runes := []rune(label)
		runes[0] = unicode.ToUpper(runes[0])
		label = string(runes)
	}
	return label
}
func (v *view) roundedPanel(content fyne.CanvasObject, radius float32) fyne.CanvasObject {
	rect := canvas.NewRectangle(panel)
	rect.CornerRadius = radius
	v.surfaces = append(v.surfaces, rect)
	return container.NewStack(rect, content)
}

type rule struct{ widget.BaseWidget }

func newRule() *rule { r := &rule{}; r.ExtendBaseWidget(r); return r }
func (r *rule) CreateRenderer() fyne.WidgetRenderer {
	return &ruleRenderer{owner: r, line: canvas.NewRectangle(theme.ColorForWidget(theme.ColorNameSeparator, r))}
}

type ruleRenderer struct {
	owner *rule
	line  *canvas.Rectangle
}

func (r *ruleRenderer) Layout(size fyne.Size) {
	r.line.Move(fyne.NewPos(0, max(0, (size.Height-1)/2)))
	r.line.Resize(fyne.NewSize(size.Width, 1))
}
func (r *ruleRenderer) MinSize() fyne.Size           { return fyne.NewSize(1, 1) }
func (r *ruleRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.line} }
func (r *ruleRenderer) Refresh() {
	r.line.FillColor = theme.ColorForWidget(theme.ColorNameSeparator, r.owner)
	r.line.Refresh()
}
func (r *ruleRenderer) Destroy() {}
