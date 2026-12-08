package script

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type encryptionHost struct {
	*fakeHost
	emu   sync.Mutex
	calls []string
}

func (h *encryptionHost) OTR(network, name, operation, fingerprint string) {
	h.emu.Lock()
	defer h.emu.Unlock()
	h.calls = append(h.calls, network+"/"+name+" "+operation+" "+fingerprint)
}
func encryptionSetup(t *testing.T, body string) (*Manager, *encryptionHost) {
	t.Helper()
	m, _, _ := withHost(t, map[string]string{"otr.lua": body})
	h := &encryptionHost{fakeHost: newHost()}
	h.ctx.Networks[0].Buffers = append(h.ctx.Networks[0].Buffers, "alice")
	h.ctx.Selected.Name = "alice"
	m.Host = h
	return m, h
}
func TestOTRPermissionAndTargetValidation(t *testing.T) {
	for _, perms := range []string{"", `"control"`} {
		m, h := encryptionSetup(t, header(perms, "")+`irkki.otr("alice","off")`)
		if perms != "" {
			approve(t, m, "otr")
		}
		if err := m.Load("otr"); err == nil || !strings.Contains(err.Error(), "encryption") {
			t.Fatalf("permission bypass: %v", err)
		}
		if len(h.calls) > 0 {
			t.Fatal("unapproved encryption control reached host")
		}
	}
	for _, call := range []string{`irkki.otr("#go","start")`, `irkki.otr("missing","start")`, `irkki.otr("alice","verify","abcd")`, `irkki.otr("alice","unknown")`, `irkki.otr("alice","off","extra")`} {
		m, h := encryptionSetup(t, header(`"encryption"`, "")+call)
		approve(t, m, "otr")
		if err := m.Load("otr"); err == nil {
			t.Fatalf("invalid control accepted: %s", call)
		}
		if len(h.calls) > 0 {
			t.Fatal("invalid control reached host")
		}
	}
}
func TestOfficialOTRScriptCommands(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(officialScripts(t), "otr.lua"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ args, want string }{
		{"", "status "}, {"trust", "trust "}, {"start", "start "}, {"stop", "stop "}, {"off", "off "},
		{"verify AAAAAAAA BBBBBBBB CCCCCCCC DDDDDDDD EEEEEEEE", "verify AAAAAAAABBBBBBBBCCCCCCCCDDDDDDDDEEEEEEEE"},
		{"verify " + strings.Repeat("a", 112), "verify " + strings.Repeat("a", 112)},
	} {
		t.Run(tc.args, func(t *testing.T) {
			m, h := encryptionSetup(t, string(b))
			approve(t, m, "otr")
			loadAll(t, m, "otr")
			if err := m.RunCommand("/otr", tc.args, CommandContext{Network: "libera", Buffer: "alice"}); err != nil {
				t.Fatal(err)
			}
			if len(h.calls) != 1 || h.calls[0] != "libera/alice "+tc.want {
				t.Fatalf("wrong control: %q", h.calls)
			}
			if len(h.sends) > 0 {
				t.Fatal("OTR script sent chat directly")
			}
		})
	}
	for _, args := range []string{"verify abcd", "start extra", "trust extra", "wrong"} {
		m, h := encryptionSetup(t, string(b))
		approve(t, m, "otr")
		loadAll(t, m, "otr")
		_ = m.RunCommand("/otr", args, CommandContext{Network: "libera", Buffer: "alice"})
		if len(h.calls) > 0 || len(h.prints) == 0 {
			t.Fatalf("bad usage was not rejected: %s", args)
		}
	}
}
