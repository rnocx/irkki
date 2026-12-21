package ui

import (
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"github.com/rnocx/irkki/internal/irc"
)

func TestDesktopDiagnosticsGraph(t *testing.T) {
	v := featureView(t)
	graph := pingGraph([]irc.PingSample{{RTT: time.Millisecond}, {RTT: 2 * time.Millisecond}, {Missed: true}, {RTT: time.Second}}).(*fyne.Container)
	graph.Resize(fyne.NewSize(400, 60))
	if !graph.Objects[2].Visible() || graph.Objects[4].Visible() || graph.Objects[6].Visible() {
		t.Fatal("graph connected a missing sample")
	}
	v.jumpBuffer("#go")
	v.networkStatus()
	if v.nickPanel.Visible() || !v.memberButton.Visible() || v.w.Canvas().Overlays().Top() == nil {
		t.Fatal("diagnostics disturbed channel header")
	}
}
