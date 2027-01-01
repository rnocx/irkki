package remote

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/relayapi"
)

// HostReport is a relay host's account of a certificate. The faults are put
// into words here, so nothing the host didn't have to send is shown.
func HostReport(c relayapi.HostCertificate) (certpin.Report, error) {
	r := certpin.Report{Server: c.Server, Subject: c.Subject, Issuer: c.Issuer, Names: c.Names,
		NotBefore: c.NotBefore, NotAfter: c.NotAfter, Codes: c.Problems}
	for _, code := range c.Problems {
		r.Problems = append(r.Problems, certpin.Describe(code, ""))
	}
	var err error
	r.SHA256, err = certpin.Parse(c.SHA256)
	return r, err
}

// CertVerb reports a /server verb about a certificate.
func CertVerb(verb string) bool { return verb == "cert" || verb == "unpin" }

// CertWarning is shown before a certificate is trusted.
const CertWarning = "Irkki can't tell whether this is the real server. Compare the fingerprint with its operator. Your password goes to whoever holds this certificate."

// CertLines describes a certificate. pinned is the fingerprint the server's
// profile trusts now, if any. The certificate's own texts come from the server,
// so clean is applied to every line.
func CertLines(r certpin.Report, pinned string, clean func(string) string) []string {
	const day = "2 Jan 2006"
	// What this computer worked out comes first, so nothing the certificate
	// chose can sit above the real fingerprint and pass for it.
	lines := []string{"Certificate of " + r.Server + " · no password was sent",
		"  SHA-256    " + r.SHA256.String()}
	problems := "none · it passes the usual checks"
	if !r.Valid() {
		problems = strings.Join(r.Problems, " · ")
	}
	lines = append(lines, "  Problems   "+problems)
	if pinned != "" {
		state := "a different certificate"
		if PinMatches(pinned, r) {
			state = "this certificate"
		}
		lines = append(lines, "  Pinned     "+state)
	}
	var names []string
	for _, name := range r.Names[:min(len(r.Names), 8)] {
		names = append(names, certText(name))
	}
	if more := len(r.Names) - len(names); more > 0 {
		names = append(names, fmt.Sprintf("and %d more", more))
	}
	lines = append(lines,
		"  Issued to  "+certText(r.Subject),
		"  Issued by  "+certText(r.Issuer),
		"  Names      "+strings.Join(names, ", "),
		fmt.Sprintf("  Valid      %s to %s", r.NotBefore.Format(day), r.NotAfter.Format(day)))
	for i := range lines {
		lines[i] = clean(lines[i])
	}
	return lines
}

// certText makes one of the certificate's own texts safe to show. Control and
// direction characters, runs of spaces and great length could all make part of
// it read as something else.
func certText(text string) string {
	text = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) && !unicode.IsSpace(c) || unicode.Is(unicode.Cf, c) {
			return -1
		}
		return c
	}, text)
	out := []rune(strings.Join(strings.Fields(text), " "))
	if len(out) > 100 {
		return string(out[:100]) + "…"
	}
	return string(out)
}

// PinMatches reports whether a pin is for the certificate in the report.
func PinMatches(pinned string, r certpin.Report) bool {
	f, err := certpin.Parse(pinned)
	return err == nil && f == r.SHA256
}
