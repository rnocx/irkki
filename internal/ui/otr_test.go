package ui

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
	s := &workspace{}
	s.scripting.out = make(chan func(), 1)
	p := &otrProbe{}
	s.scripting.ctx.Store(&script.Context{Networks: []script.NetContext{{Name: "test", OTR: p}}})
	scriptHost{s}.OTR("test", "alice", "start", "")
	if !p.required || p.calls != 0 || len(s.scripting.out) != 1 {
		t.Fatal("start did not block before asynchronous control")
	}
}
