package tui

import (
	"github.com/rnocx/irkki/internal/script"
	"testing"
)

type otrProbe struct {
	required bool
	calls    int
}

func (p *otrProbe) OTRRequire(string)                                   { p.required = true }
func (p *otrProbe) OTRControl(string, string, string) ([]string, error) { p.calls++; return nil, nil }
func TestOTRStartBlocksBeforeOutputWorker(t *testing.T) {
	a := &app{scriptOut: make(chan func(), 1), scriptUI: make(chan func(), 4)}
	p := &otrProbe{}
	a.scriptCtx.Store(&script.Context{Networks: []script.NetContext{{Name: "test", OTR: p}}})
	scriptHost{a}.OTR("test", "alice", "start", "")
	if !p.required || p.calls != 0 || len(a.scriptOut) != 1 {
		t.Fatal("start did not block before asynchronous control")
	}
	(<-a.scriptOut)()
	if p.calls != 1 {
		t.Fatal("control did not reach core")
	}
}
