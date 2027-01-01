package session

import (
	"strings"

	"github.com/rnocx/irkki/internal/core"
)

// AskCertificate marks a connection attempt made by someone at this computer,
// so that a certificate it is refused over may be asked about. It lasts until
// the attempt fails, and retries are not asked about.
func (n *Network) AskCertificate() { n.askCert = true }

// certificateRefused follows a lost connection. Caller holds the lock.
func (n *Network) certificateRefused(err error) {
	asked := n.askCert
	n.askCert = false
	report, ok := core.CertificateReport(n.Profile, err)
	if !ok {
		return
	}
	name := n.Profile.Name
	if n.Parent != nil {
		name = n.Parent.Profile.Name
	}
	n.Notice("Server", "Certificate refused: "+strings.Join(report.Problems, " · ")+" · /server cert "+name+" shows it")
	if n.m.OnCertificate != nil {
		n.m.OnCertificate(n, report, asked)
	}
}
