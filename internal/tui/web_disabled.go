//go:build noweb

package tui

import (
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

// Keep the terminal event loop independent of the browser packages.
type webControl struct{ storeFailed bool }
type webView struct{ typing bool }

func (a *app) webCommand([]string) {
	a.report("Web access is disabled in this build. Rebuild without -tags noweb to enable it.")
}

func (*app) stopWeb()                                                 {}
func (*app) publishWebView()                                          {}
func (*webView) hasLookups() bool                                     { return false }
func (*webView) whoisIRC(*network, irc.Message)                       {}
func (*webView) whoisInjected(*network, string, string, irc.UserInfo) {}
func (*webView) whoisRelay(*network, string, relay.Line)              {}
func (*webView) queryArrived(*network, relay.Buffer)                  {}

type relayControl struct{}

func (*app) stopRelay() {}
func (a *app) relayCommand([]string) {
	a.report("Relay hosting is disabled in this build. Rebuild without -tags noweb.")
}

func (*app) autostartRelay() {}

func relayArgsValid([]string) bool { return false }
func (*app) windowShared() bool    { return false }

func relayPages() []settingsPage       { return nil }
func relaySections() []settingsSection { return nil }
