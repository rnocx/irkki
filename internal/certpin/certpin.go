// Package certpin lets one named certificate be trusted in place of the usual
// checks, and describes a certificate so that a person can decide whether to.
//
// A pin is the SHA-256 of the server's own certificate, the value
// "openssl x509 -fingerprint -sha256" prints.
package certpin

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Fingerprint identifies one certificate.
type Fingerprint [sha256.Size]byte

// Of is the fingerprint of a certificate.
func Of(c *x509.Certificate) Fingerprint { return sha256.Sum256(c.Raw) }

// String is the fingerprint as openssl writes it.
func (f Fingerprint) String() string {
	parts := make([]string, len(f))
	for i, b := range f {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

// Parse reads a fingerprint in hex, with or without colons or spaces.
func Parse(s string) (Fingerprint, error) {
	var f Fingerprint
	b, err := hex.DecodeString(strings.NewReplacer(":", "", " ", "").Replace(strings.TrimSpace(s)))
	if err != nil || len(b) != len(f) {
		return f, errors.New("a certificate pin is a SHA-256 fingerprint of 64 hex digits")
	}
	copy(f[:], b)
	return f, nil
}

// MismatchError reports a server whose certificate isn't the pinned one.
type MismatchError struct {
	Want, Got Fingerprint
	Chain     []*x509.Certificate
}

func (e *MismatchError) Error() string {
	return "the server's certificate is not the pinned one · pinned " + e.Want.String() + " · received " + e.Got.String()
}

// Apply makes a configuration accept the pinned certificate and no other. Its
// dates, its issuer and the names on it are ignored. The handshake still shows
// that the server holds the certificate's key.
func Apply(c *tls.Config, want Fingerprint) {
	c.InsecureSkipVerify = true
	// This runs on resumed sessions too, unlike VerifyPeerCertificate.
	c.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 {
			return errors.New("the server sent no certificate")
		}
		if got := Of(state.PeerCertificates[0]); got != want {
			return &MismatchError{Want: want, Got: got, Chain: state.PeerCertificates}
		}
		return nil
	}
}

// Harden turns verification back on for a configuration that doesn't do its
// own, whatever its caller asked for.
func Harden(c *tls.Config) {
	if c.VerifyConnection == nil {
		c.InsecureSkipVerify = false
	}
}

// ChainOf returns the certificates of a handshake that failed over them, or
// nil for any other failure.
func ChainOf(err error) []*x509.Certificate {
	var mismatch *MismatchError
	if errors.As(err, &mismatch) {
		return mismatch.Chain
	}
	var verify *tls.CertificateVerificationError
	if errors.As(err, &verify) {
		return verify.UnverifiedCertificates
	}
	return nil
}

// Report is what a person is shown about a certificate.
type Report struct {
	Server              string // host:port it came from
	Subject, Issuer     string
	Names               []string
	NotBefore, NotAfter time.Time
	SHA256              Fingerprint
	// Problems holds everything wrong with it. None means it passes the usual
	// checks. Codes names the same faults without quoting anything.
	Problems, Codes []string
}

// The faults a certificate can have.
const (
	Expired     = "expired"
	NotYetValid = "not-yet-valid"
	WrongName   = "wrong-name"
	SelfSigned  = "self-signed"
	Untrusted   = "untrusted"
)

// Describe puts a fault into words. name is what the certificate should be
// issued for. An unknown code is still a fault.
func Describe(code, name string) string {
	switch code {
	case Expired:
		return "expired"
	case NotYetValid:
		return "not valid yet"
	case WrongName:
		if name == "" {
			return "not issued for this server's name"
		}
		return "not issued for " + name
	case SelfSigned:
		return "self-signed"
	case Untrusted:
		return "not signed by a trusted authority"
	}
	return "failed a check this version doesn't know"
}

func (r *Report) fault(code, name string) {
	r.Codes = append(r.Codes, code)
	r.Problems = append(r.Problems, Describe(code, name))
}

// Valid reports a certificate that needs no pin.
func (r Report) Valid() bool { return len(r.Problems) == 0 }

// Inspect describes the first certificate of a chain. Its texts come from the
// server and have to be cleaned before they are shown.
func Inspect(chain []*x509.Certificate, server, name string, roots *x509.CertPool, now time.Time) (Report, error) {
	if len(chain) == 0 {
		return Report{}, errors.New("the server sent no certificate")
	}
	leaf := chain[0]
	r := Report{Server: server, Subject: nameOf(leaf.Subject.CommonName, leaf.Subject.Organization), Issuer: nameOf(leaf.Issuer.CommonName, leaf.Issuer.Organization),
		Names: append([]string{}, leaf.DNSNames...), NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter, SHA256: Of(leaf)}
	for _, ip := range leaf.IPAddresses {
		r.Names = append(r.Names, ip.String())
	}
	if now.After(leaf.NotAfter) {
		r.fault(Expired, name)
	}
	if now.Before(leaf.NotBefore) {
		r.fault(NotYetValid, name)
	}
	if leaf.VerifyHostname(name) != nil {
		r.fault(WrongName, name)
	}
	// Trust is checked at a time the certificate covers, so that its dates
	// don't hide what else is wrong.
	at := now
	if now.After(leaf.NotAfter) {
		at = leaf.NotAfter.Add(-time.Second)
	} else if now.Before(leaf.NotBefore) {
		at = leaf.NotBefore.Add(time.Second)
	}
	intermediates := x509.NewCertPool()
	for _, c := range chain[1:] {
		intermediates.AddCert(c)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, Intermediates: intermediates, CurrentTime: at}); err != nil {
		if bytes.Equal(leaf.RawIssuer, leaf.RawSubject) {
			r.fault(SelfSigned, name)
		} else {
			r.fault(Untrusted, name)
		}
	}
	return r, nil
}

func nameOf(common string, org []string) string {
	if common != "" {
		return common
	}
	return strings.Join(org, ", ")
}
