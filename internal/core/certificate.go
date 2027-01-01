package core

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/certpin"
)

// pinScope is what a pin was made for. A pin doesn't follow a profile to
// another server.
func (p Profile) pinScope() string {
	scope := p.Address + " " + p.TLSName
	// Through a tunnel, the same address is another machine from another host.
	if p.SSHHost != "" {
		scope += fmt.Sprintf(" %s:%d", p.SSHHost, p.SSHPort)
	}
	return strings.ToLower(scope)
}

// SameRoute reports that two profiles reach the same server the same way and
// check it the same way, so a certificate read for one belongs to the other.
func SameRoute(a, b Profile) bool {
	a.SSHSecret, b.SSHSecret = "", ""
	return a.Address == b.Address && SameTransport(a, b)
}

// PinnedCertificate is the fingerprint this profile accepts in place of the
// usual checks, or "" where there is none for its present address. A pin
// written by hand names no address and applies to whatever the profile has.
func (p Profile) PinnedCertificate() string {
	if p.DisableTLS || p.Backend == "irkki" || p.TLSPinFor != "" && p.TLSPinFor != p.pinScope() {
		return ""
	}
	return p.TLSPin
}

// Pin trusts one certificate for the profile's present address, and Unpin
// goes back to the usual checks.
func (p *Profile) Pin(f certpin.Fingerprint) { p.TLSPin, p.TLSPinFor = f.String(), p.pinScope() }

// Unpin forgets the pinned certificate.
func (p *Profile) Unpin() { p.TLSPin, p.TLSPinFor = "", "" }

// CanPin reports why the profile's server can't have a pinned certificate.
func (p Profile) CanPin() error {
	switch {
	case p.Backend == "irkki":
		return errors.New("a saved relay can't pin a certificate · use a CA file or an SSH tunnel")
	case p.DisableTLS:
		return errors.New("this connection doesn't use TLS, so there is no certificate")
	}
	return nil
}

// TLSEndpoint is the host:port a profile connects to and the name its
// certificate should carry. An address is host:port for IRC and may be a URL
// for a relay.
func (p Profile) TLSEndpoint() (address, name string, err error) {
	address = strings.TrimSpace(p.Address)
	if strings.Contains(address, "://") {
		u, err := url.Parse(address)
		if err != nil || u.Hostname() == "" {
			return "", "", errors.New("the server address is not a valid URL")
		}
		port := u.Port()
		if port == "" {
			port = "443"
		}
		address = net.JoinHostPort(u.Hostname(), port)
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return "", "", errors.New("the server address is not host:port")
	}
	if p.TLSName != "" {
		host = p.TLSName
	}
	return address, host, nil
}

// InspectCertificate fetches the certificate a profile's server presents. It
// takes the same route as a connection would, does the TLS handshake and
// closes. No password or other data is sent.
func InspectCertificate(ctx context.Context, p Profile) (certpin.Report, error) {
	if err := p.CanPin(); err != nil {
		return certpin.Report{}, err
	}
	address, name, err := p.TLSEndpoint()
	if err != nil {
		return certpin.Report{}, err
	}
	p.Unpin()
	dial, config, err := Transport(p)
	if err != nil {
		return certpin.Report{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	raw, err := dial(ctx, "tcp", address)
	if err != nil {
		return certpin.Report{}, err
	}
	defer raw.Close()
	look := config.Clone()
	look.ServerName = name
	// Nothing is sent over this connection, and the checks are made below so
	// that every problem is reported.
	look.InsecureSkipVerify = true
	secure := tls.Client(raw, look)
	if err := secure.HandshakeContext(ctx); err != nil {
		return certpin.Report{}, err
	}
	return certpin.Inspect(secure.ConnectionState().PeerCertificates, address, name, config.RootCAs, time.Now())
}

// CertificateReport describes the certificate a connection to the profile's
// server was refused over. It reports false for any other failure.
func CertificateReport(p Profile, err error) (certpin.Report, bool) {
	chain := certpin.ChainOf(err)
	if chain == nil || p.CanPin() != nil {
		return certpin.Report{}, false
	}
	address, name, e := p.TLSEndpoint()
	if e != nil {
		return certpin.Report{}, false
	}
	p.Unpin()
	_, config, e := Transport(p)
	if e != nil {
		return certpin.Report{}, false
	}
	report, e := certpin.Inspect(chain, address, name, config.RootCAs, time.Now())
	return report, e == nil
}
