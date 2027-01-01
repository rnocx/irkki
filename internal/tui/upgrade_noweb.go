//go:build noweb

package tui

func (*app) hosting() (relay, web bool) { return false, false }
func (*app) hostingBusy() bool          { return false }
func (*app) resumeHosting(bool, bool)   {}
