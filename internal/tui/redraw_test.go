package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

func TestBackgroundTrafficReusesTranscript(t *testing.T) {
	a, n := workflowFixture(t)
	b := n.state.Buffer("#go")
	for i := range 1000 {
		b.Append(fmt.Sprintf("<alice> line %d", i))
	}
	a.selectBuffer(selection{n, "#go"})
	a.render() // Cache the read flags too.
	cached := a.chatCache
	n.state.Buffer("#background").Append("<bob> another buffer")
	a.render()
	if a.chatCache != cached || !strings.Contains(a.chat.GetText(true), "line 999") {
		t.Fatal("background traffic rebuilt the selected transcript")
	}
	b.Append("<alice> changed")
	a.render()
	if a.chatCache == cached || !strings.Contains(a.chat.GetText(true), "changed") {
		t.Fatal("selected changes were not rendered")
	}
}

func TestEventBurstRetainsMessagesAndSharesOnePendingFrame(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#go")
	a.selectBuffer(selection{n, "#go"})
	runSim(t, a)
	for i := range 200 {
		a.postEvent(func() { n.state.Buffer("#go").Add(core.Entry{Text: fmt.Sprint(i), At: time.Now()}); a.render() })
	}
	a.ui.QueueUpdate(func() {
		if len(n.state.Buffer("#go").Entries) != 200 {
			t.Error("burst dropped messages")
		}
		a.scheduleDraw()
		timer := a.redrawTimer
		for range 20 {
			a.scheduleDraw()
		}
		if timer == nil || timer != a.redrawTimer {
			t.Error("events did not share one pending frame")
		}
	})
	waitSim(t, a, func() bool {
		return strings.Contains(a.chat.GetText(true), "] 199") || strings.Contains(a.chat.GetText(true), " 199")
	})
}

type loadingHost struct {
	scriptHost
	started chan struct{}
}

func (h loadingHost) Notify(string) { close(h.started) }

func TestSlowScriptLoadDoesNotBlockUIOrScriptsList(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"slow.lua": `irkki.notify("started") while true do end`})
	started := make(chan struct{})
	a.scripts.Host = loadingHost{scriptHost{a}, started}
	runSim(t, a)
	go a.scriptWorker(a.scriptIn)
	go a.scriptUIWorker()
	a.ui.QueueUpdateDraw(func() { a.scriptCommand("/script load slow") })
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("script did not start")
	}
	responsive := make(chan struct{})
	go func() { a.ui.QueueUpdateDraw(func() { a.openScripts(); close(responsive) }) }()
	select {
	case <-responsive:
	case <-time.After(300 * time.Millisecond):
		t.Fatal("loading a script blocked the UI")
	}
	waitSim(t, a, func() bool { return !a.scriptBusy })
}

func BenchmarkRenderBackgroundTraffic(b *testing.B) {
	a := newApp()
	defer a.cancel()
	n := &network{state: core.NewState("me"), profile: core.Profile{ID: "bench", Name: "Bench"}}
	a.networks = []*network{n}
	a.selected = selection{n, "#go"}
	a.chat.SetRect(0, 0, 100, 30)
	for range 1000 {
		n.state.Buffer("#go").Append("<alice> a retained message")
	}
	a.render()
	a.render()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		n.state.Buffer("#other").Append("<bob> background traffic")
		a.render()
	}
}
