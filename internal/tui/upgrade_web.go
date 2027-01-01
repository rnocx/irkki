//go:build !noweb

package tui

// hosting reports what this computer is serving.
func (a *app) hosting() (relay, web bool) {
	return a.native.server.Running() || a.native.starting, a.browser.server.Running() || a.browser.starting
}

func (a *app) hostingBusy() bool { return a.native.saving || a.browser.saving }

// resumeHosting starts again what was being served. Guests sign in once more.
func (a *app) resumeHosting(relay, web bool) {
	if relay {
		a.relayCommand([]string{"start"})
	}
	if web {
		a.webCommand([]string{"start"})
	}
}
