package ui

import (
	"fyne.io/fyne/v2"
	"github.com/rnocx/irkki/internal/script"
	"github.com/rnocx/irkki/internal/scripthost"
)

func (h scriptHost) OTR(network, name, operation, fingerprint string) {
	s := h.s
	session := script.OTRTarget(h.Context(), network)
	if session == nil {
		s.scriptReport("otr", "OTR runs on connected direct IRC and Injected profiles; on WeeChat use its own /otr (development branch only)")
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
		fyne.Do(func() {
			if v, target, ok := s.scriptTarget(network, name); ok {
				for _, line := range notices {
					v.append(target, "[OTR] "+scripthost.Clean(line))
				}
			}
		})
	}
	select {
	case s.scripting.out <- job:
	default:
		s.scriptReport("otr", "too many queued operations; OTR start remains blocked until retried or explicitly turned off")
	}
}
