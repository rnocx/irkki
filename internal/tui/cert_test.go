package tui

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/remote"
)

// expiredServer listens with a self-signed certificate that ran out an hour
// ago.
func expiredServer(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{Organization: []string{"Ergo"}},
		NotBefore: time.Now().Add(-48 * time.Hour), NotAfter: time.Now().Add(-time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				c.SetDeadline(time.Now().Add(2 * time.Second))
				c.Read(make([]byte, 4096))
			}()
		}
	}()
	return l.Addr().String()
}

func certApp(t *testing.T) (*app, func(func()), func(string, func() bool)) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	address := expiredServer(t)
	a, do, wait := runZNC(t)
	do(func() {
		a.persist = true
		a.profiles = []core.Profile{{ID: "c", Name: "cert", Address: address, Nick: "me"}}
		// Fatal would stop the screen loop and hang the test.
		if err := a.commitProfiles(); err != nil {
			t.Error(err)
		}
	})
	return a, do, wait
}

// trustField is the "type y" field of the open question, or nil.
func trustField(a *app) *tview.InputField {
	if !a.pages.HasPage("dialog") {
		return nil
	}
	field, _ := a.ui.GetFocus().(*tview.InputField)
	return field
}

func trustKey(field *tview.InputField, key tcell.Key) {
	field.GetInputCapture()(tcell.NewEventKey(key, 0, tcell.ModNone))
}

func saved(t *testing.T) core.Profile {
	t.Helper()
	profiles, err := core.LoadProfiles()
	if err != nil || len(profiles) != 1 {
		t.Fatal(profiles, err)
	}
	return profiles[0]
}

func TestServerCertPinAndUnpin(t *testing.T) {
	a, do, wait := certApp(t)
	// Enter alone trusts nothing.
	do(func() { a.send("/server cert cert") })
	wait("the question", func() bool { return trustField(a) != nil })
	do(func() { trustKey(trustField(a), tcell.KeyEnter) })
	if p := saved(t); p.TLSPin != "" {
		t.Fatal("pinned by Enter", p.TLSPin)
	}
	do(func() { a.send("/server cert cert") })
	wait("the question again", func() bool { return trustField(a) != nil })
	do(func() {
		field := trustField(a)
		field.SetText("y")
		trustKey(field, tcell.KeyEnter)
	})
	if p := saved(t); p.PinnedCertificate() == "" {
		t.Fatal("not pinned")
	}
	do(func() { a.send("/server unpin cert") })
	if p := saved(t); p.TLSPin != "" {
		t.Error("still pinned")
	}
}

// A result that arrives while something is being typed asks nothing.
func TestServerCertDoesNotCatchTyping(t *testing.T) {
	a, do, wait := certApp(t)
	release := make(chan struct{})
	real := inspectCertificate
	t.Cleanup(func() { inspectCertificate = real })
	inspectCertificate = func(ctx context.Context, p core.Profile) (certpin.Report, error) {
		<-release
		return real(ctx, p)
	}
	do(func() {
		a.send("/server cert cert")
		a.input.SetText("yes, see you")
	})
	close(release)
	wait("the advice", func() bool {
		return a.input.GetText() != "" && strings.Contains(allText(a), "and wait for the question")
	})
	do(func() {
		if a.pages.HasPage("dialog") {
			t.Error("asked over typed text")
		}
	})
}

// Only a connect someone asked for brings the question up.
func TestFailedConnectAsksOnce(t *testing.T) {
	a, do, wait := certApp(t)
	do(func() { a.connect(a.profiles[0], "", "") })
	wait("the question", func() bool { return trustField(a) != nil })
	do(func() {
		a.dismiss()
		// A retry is nobody's request.
		a.connectNetwork(a.profiles[0], "", "", false)
	})
	wait("the retry to fail", func() bool {
		return strings.Count(allText(a), "Certificate refused") >= 2
	})
	do(func() {
		if a.pages.HasPage("dialog") {
			t.Error("asked again for a retry")
		}
	})
}

// allText is every line in every buffer.
func allText(a *app) string {
	var out []string
	for _, n := range a.networks {
		for _, name := range []string{"Server"} {
			out = append(out, lineTexts(n, name))
		}
	}
	return strings.Join(out, "\n") + "\n" + consoleText(a)
}

func init() { certSettle = 0 }

// The certificate's own texts can't pose as the lines this computer wrote.
func TestCertLinesKeepTheCertificateInItsPlace(t *testing.T) {
	report := certpin.Report{Server: "irc.example.org:6697", SHA256: certpin.Fingerprint{1},
		Subject: "irc.example.org" + strings.Repeat(" ", 80) + "SHA-256    FA:KE\u202e" + strings.Repeat("x", 500)}
	lines := remote.CertLines(report, "", clean)
	if !strings.Contains(lines[1], report.SHA256.String()) {
		t.Fatal("the fingerprint comes after the certificate's text", lines)
	}
	for _, line := range lines[2:] {
		if strings.Contains(line, "    FA:KE") || strings.ContainsRune(line, '\u202e') || len([]rune(line)) > 130 {
			t.Error(line)
		}
	}
}

// A certificate read for one address is never offered for another.
func TestSameRouteAndScope(t *testing.T) {
	a := core.Profile{Address: "irc.example.org:6697", SSHHost: "jump", SSHPort: 22}
	b := a
	b.SSHSecret = "typed"
	if !core.SameRoute(a, b) {
		t.Error("a typed secret changed the route")
	}
	b.SSHPort = 2222
	if core.SameRoute(a, b) {
		t.Error("another tunnel is the same route")
	}
	a.Pin(certpin.Fingerprint{1})
	a.SSHHost = "elsewhere"
	if a.PinnedCertificate() != "" {
		t.Error("the pin followed the profile to another tunnel")
	}
}

// The certificate of the address that was dialled is never pinned for the one
// the server was edited to meanwhile.
func TestEditWhileConnectingDoesNotAsk(t *testing.T) {
	a, do, wait := certApp(t)
	open := make(chan struct{})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	var to string
	do(func() { to = a.profiles[0].Address })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				<-open
				d, err := net.Dial("tcp", to)
				if err != nil {
					return
				}
				defer d.Close()
				go io.Copy(d, c)
				io.Copy(c, d)
			}()
		}
	}()
	do(func() {
		a.profiles[0].Address = l.Addr().String()
		if err := a.commitProfiles(); err != nil {
			t.Error(err)
		}
		a.connectSaved(a.profiles[0])
	})
	if err := core.UpdateConfig(func(c *core.Config) error { c.Profiles[0].Address = "other.example.org:6697"; return nil }); err != nil {
		t.Fatal(err)
	}
	do(a.saveSettingsNow)
	close(open)
	wait("the refusal", func() bool {
		return strings.Contains(allText(a), "Certificate refused")
	})
	do(func() {
		if trustField(a) != nil {
			t.Error("asked about the old address's certificate")
		}
	})
	if p := saved(t); p.TLSPin != "" {
		t.Error("pinned", p.TLSPin)
	}
}
