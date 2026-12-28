//go:build integration

package tui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/bouncertest"

	"github.com/rnocx/irkki/internal/irc"
)

func TestLiveBouncer(t *testing.T) {
	for _, kind := range []string{"soju", "znc"} {
		t.Run(kind, func(t *testing.T) {
			port := bouncertest.Peer(t)
			var err error
			p, password := bouncertest.Start(t, kind, port)
			a, do, wait := runZNC(t)
			do(func() {
				a.connect(p, password, "")
			})
			var parent, child *network
			wait("account", func() bool {
				parent = findNetwork(a, "local")
				return parent != nil && parent.status == "connected" && parent.irc != nil
			})
			if kind == "soju" {
				do(func() {
					err = parent.irc.AddBouncerNetwork(irc.BouncerNetwork{Name: "net0", Host: "127.0.0.1", Port: port, Nickname: "tester"})
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			wait("bound network", func() bool {
				for _, n := range a.networks {
					if n.profile.ParentID == "local" && n.profile.Name == "Local / net0" && n.status == "connected" && n.irc != nil {
						child = n
						return true
					}
				}
				return false
			})
			do(func() { a.selectBuffer(selection{child, "Server"}); a.send("/join #go") })
			wait("channel message", func() bool { return strings.Contains(lineTexts(child, "#go"), "hello from upstream") })
			do(func() {
				for _, b := range parent.state.Buffers {
					if b.Name == "#go" {
						t.Error("account duplicated the channel")
					}
				}
				a.send("/networks")
				if !a.pages.HasPage("dialog") {
					t.Error("missing network list")
				}
				a.dismiss()
			})
		})
	}
}
