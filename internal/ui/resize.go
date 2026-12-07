package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"math"
)

const sidebarMinimum float32 = 120
const dividerWidth float32 = 5

func savedPanelWidth(value float64) float32 {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 120 || value > 1200 {
		return 144
	}
	return float32(value)
}

// panelLayout keeps sidebar widths in logical pixels when the window changes
// size. Narrow windows temporarily clamp them without overwriting saved widths.
type panelLayout struct{ view *view }

func (l *panelLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	v := l.view
	size := v.main.MinSize()
	size.Width = max(size.Width, 280)
	if v.bufferPanel.Visible() {
		size.Width += sidebarMinimum + dividerWidth
	}
	if v.nickPanel.Visible() {
		size.Width += sidebarMinimum + dividerWidth
	}
	return size
}
func (l *panelLayout) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	v := l.view
	left, right, gaps := float32(0), float32(0), float32(0)
	if v.bufferPanel.Visible() {
		left = v.bufferWidth
		gaps += dividerWidth
	}
	if v.nickPanel.Visible() {
		right = v.nickWidth
		gaps += dividerWidth
	}
	minimumSides := float32(0)
	if left > 0 {
		minimumSides += sidebarMinimum
	}
	if right > 0 {
		minimumSides += sidebarMinimum
	}
	centerTarget := max(280, v.main.MinSize().Width)
	// At smaller widths preserve a useful transcript before squeezing sidebars.
	centerTarget = max(centerTarget, min(460, max(280, size.Width-minimumSides-gaps)))
	available := max(0, size.Width-centerTarget-gaps)
	if left+right > available && left+right > 0 {
		minLeft, minRight := float32(0), float32(0)
		if left > 0 {
			minLeft = sidebarMinimum
		}
		if right > 0 {
			minRight = sidebarMinimum
		}
		minimum := minLeft + minRight
		if available < minimum {
			factor := available / minimum
			left = minLeft * factor
			right = minRight * factor
		} else {
			extra := available - minimum
			lExtra, rExtra := max(0, left-minLeft), max(0, right-minRight)
			total := lExtra + rExtra
			left, right = minLeft, minRight
			if total > 0 {
				left += extra * lExtra / total
				right += extra * rExtra / total
			}
		}
	}

	x := float32(0)
	if v.bufferPanel.Visible() {
		v.bufferPanel.Move(fyne.NewPos(0, 0))
		v.bufferPanel.Resize(fyne.NewSize(left, size.Height))
		x = left
		v.bufferDivider.Move(fyne.NewPos(x, 0))
		v.bufferDivider.Resize(fyne.NewSize(dividerWidth, size.Height))
		x += dividerWidth
	}
	center := max(0, size.Width-x-right)
	if v.nickPanel.Visible() {
		center = max(0, center-dividerWidth)
	}
	v.main.Move(fyne.NewPos(x, 0))
	v.main.Resize(fyne.NewSize(center, size.Height))
	x += center
	if v.nickPanel.Visible() {
		v.nickDivider.Move(fyne.NewPos(x, 0))
		v.nickDivider.Resize(fyne.NewSize(dividerWidth, size.Height))
		x += dividerWidth
		v.nickPanel.Move(fyne.NewPos(x, 0))
		v.nickPanel.Resize(fyne.NewSize(right, size.Height))
	}
}

type panelDivider struct {
	widget.BaseWidget
	view                     *view
	right, hovered, dragging bool
}

func newPanelDivider(v *view, right bool) *panelDivider {
	d := &panelDivider{view: v, right: right}
	d.ExtendBaseWidget(d)
	return d
}
func (d *panelDivider) Cursor() desktop.Cursor         { return desktop.HResizeCursor }
func (d *panelDivider) MouseIn(*desktop.MouseEvent)    { d.hovered = true; d.Refresh() }
func (d *panelDivider) MouseMoved(*desktop.MouseEvent) {}
func (d *panelDivider) MouseOut()                      { d.hovered = false; d.Refresh() }
func (d *panelDivider) Dragged(e *fyne.DragEvent) {
	d.dragging = true
	v := d.view
	if d.right {
		v.nickWidth = max(sidebarMinimum, min(1200, v.nickPanel.Size().Width-e.Dragged.DX))
	} else {
		v.bufferWidth = max(sidebarMinimum, min(1200, v.bufferPanel.Size().Width+e.Dragged.DX))
	}
	v.frame.Refresh()
	d.Refresh()
}
func (d *panelDivider) DragEnd() {
	d.dragging = false
	v := d.view
	if d.right {
		v.nickWidth = max(sidebarMinimum, v.nickPanel.Size().Width)
		v.app.Preferences().SetFloat("nickWidth", float64(v.nickWidth))
	} else {
		v.bufferWidth = max(sidebarMinimum, v.bufferPanel.Size().Width)
		v.app.Preferences().SetFloat("bufferWidth", float64(v.bufferWidth))
	}
	if v.workspace != nil {
		for _, n := range v.workspace.networks {
			if d.right {
				n.view.nickWidth = v.nickWidth
			} else {
				n.view.bufferWidth = v.bufferWidth
			}
		}
	}
	d.Refresh()
}
func (d *panelDivider) CreateRenderer() fyne.WidgetRenderer {
	r := &dividerRenderer{divider: d, line: canvas.NewRectangle(theme.ColorForWidget(theme.ColorNameSeparator, d))}
	return r
}

type dividerRenderer struct {
	divider *panelDivider
	line    *canvas.Rectangle
}

func (r *dividerRenderer) Layout(size fyne.Size) {
	r.line.Move(fyne.NewPos((size.Width-1)/2, 0))
	r.line.Resize(fyne.NewSize(1, size.Height))
}
func (r *dividerRenderer) MinSize() fyne.Size { return fyne.NewSize(dividerWidth, 8) }
func (r *dividerRenderer) Refresh() {
	name := theme.ColorNameSeparator
	if r.divider.hovered || r.divider.dragging {
		name = theme.ColorNamePrimary
	}
	r.line.FillColor = theme.ColorForWidget(name, r.divider)
	r.line.Refresh()
}
func (r *dividerRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.line} }
func (r *dividerRenderer) Destroy()                     {}
