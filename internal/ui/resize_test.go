package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"math"
	"testing"
)

func TestSidebarsResizeCollapseAndRestore(t *testing.T) {
	v := featureView(t)
	serverLine(t, v, ":alex JOIN #go")
	v.memberButton.OnTapped()
	left, right := v.bufferPanel.Size().Width, v.nickPanel.Size().Width
	v.bufferDivider.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: 70}})
	v.bufferDivider.DragEnd()
	if v.bufferPanel.Size().Width <= left || v.nickPanel.Size().Width != right {
		t.Fatal("buffer resizing changed the wrong panel")
	}
	v.nickDivider.Dragged(&fyne.DragEvent{Dragged: fyne.Delta{DX: -60}})
	v.nickDivider.DragEnd()
	if v.nickPanel.Size().Width <= right {
		t.Fatal("nicklist did not widen")
	}
	left, right = v.bufferPanel.Size().Width, v.nickPanel.Size().Width
	if v.app.Preferences().Float("bufferWidth") != float64(left) || v.app.Preferences().Float("nickWidth") != float64(right) {
		t.Fatal("widths were not saved")
	}
	v.showNetworks.Action()
	v.showMembers.Action()
	if v.bufferDivider.Visible() || v.nickDivider.Visible() {
		t.Fatal("collapsed dividers still visible")
	}
	v.showNetworks.Action()
	v.showMembers.Action()
	if v.bufferPanel.Size().Width != left || v.nickPanel.Size().Width != right {
		t.Fatal("collapse forgot widths")
	}
	center := v.main.Size().Width
	v.w.Resize(fyne.NewSize(1320, 740))
	if v.bufferPanel.Size().Width != left || v.nickPanel.Size().Width != right || v.main.Size().Width <= center {
		t.Fatal("window resizing did not preserve sidebar widths")
	}
}
func TestDividerReceivesPointerDrag(t *testing.T) {
	v := featureView(t)
	serverLine(t, v, ":alex JOIN #go")
	before := v.bufferPanel.Size().Width
	position := v.app.Driver().AbsolutePositionForObject(v.bufferDivider).Add(fyne.NewPos(2, 100))
	test.Drag(v.w.Canvas(), position, 40, 0)
	if v.bufferPanel.Size().Width <= before {
		t.Fatal("divider could not be dragged through canvas")
	}
}
func TestSavedWidthsAndNarrowWindowConstraints(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Preferences().SetFloat("bufferWidth", 220)
	a.Preferences().SetFloat("nickWidth", 190)
	v := newView(a)
	defer v.w.Close()
	v.w.Show()
	serverLine(t, v, ":alex JOIN #go")
	// The member panel is visible for channel buffers even while disconnected.
	v.ensureBuffer("#go", true)
	if v.bufferWidth != 220 || v.nickWidth != 190 {
		t.Fatal("saved widths not restored")
	}
	v.bufferWidth = 900
	v.nickWidth = 144
	v.frame.Resize(fyne.NewSize(650, 500))
	v.frame.Refresh()
	if v.bufferPanel.Size().Width < sidebarMinimum || v.nickPanel.Size().Width < sidebarMinimum || v.main.Size().Width < 280 {
		t.Fatal("narrow layout crushed a panel")
	}
	if v.bufferWidth != 900 {
		t.Fatal("temporary clamp overwrote preferred width")
	}
	for _, n := range []float64{math.NaN(), math.Inf(1), -1, 1e9} {
		if savedPanelWidth(n) != 144 {
			t.Fatal("invalid saved width accepted")
		}
	}
}
