package tui

import "github.com/rnocx/irkki/internal/script"

func (h scriptHost) OTR(network, name, operation, fingerprint string) {
	a := h.a
	session := script.OTRTarget(h.Context(), network)
	if session == nil {
		a.scriptReport("otr", "OTR runs on connected direct IRC and Injected profiles; on WeeChat use its own /otr (development branch only)")
		return
	}
	if operation == "start" {
		session.OTRRequire(name)
	}
	job := func() {
		notices, err := session.OTRControl(name, operation, fingerprint)
		if err != nil {
			notices = append(notices, err.Error())
		}
		a.scriptPost(func() {
			if sel, ok := a.scriptTarget(network, name); ok {
				for _, line := range notices {
					sel.n.state.Buffer(sel.name).Append("[OTR] " + clean(line))
				}
				a.render()
			}
		})
	}
	select {
	case a.scriptOut <- job:
	default:
		a.scriptReport("otr", "too many queued operations; OTR start remains blocked until retried or explicitly turned off")
	}
}
