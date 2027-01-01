//go:build cgo && !ci && !noweb

package gioui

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
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/webbridge"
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

// certApp has one saved server whose certificate has expired.
func certApp(t *testing.T) (*App, *network) {
	t.Helper()
	a, _, _ := relayApp(t)
	serve(t, a, "/server add cert "+expiredServer(t)+" -nick=me", "Saved cert")
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.selectBuffer(nil, consoleView)
	for _, n := range a.savedServers() {
		if n.edited().Name == "cert" {
			return a, n
		}
	}
	t.Fatal("not saved")
	return nil, nil
}

func pinOf(t *testing.T) string {
	t.Helper()
	p, ok := savedByName(t, "cert")
	if !ok {
		t.Fatal("not saved")
	}
	return p.PinnedCertificate()
}

func TestServerCertPinAndUnpin(t *testing.T) {
	a, _ := certApp(t)
	serve(t, a, "/server cert cert", "")
	until(t, a, "the dialog", func() bool { return a.dlg != nil })
	a.mgr.Lock()
	// Cancel is the default, so Enter can't trust anything.
	for _, act := range a.dlg.actions {
		if act.primary && act.label != "Cancel" {
			t.Error("default is", act.label)
		}
	}
	a.dlg.actions[0].run()
	a.mgr.Unlock()
	until(t, a, "the pin", func() bool { return strings.Contains(consoleText(a), "Pinned the certificate of cert") })
	if pinOf(t) == "" {
		t.Fatal("not saved")
	}
	serve(t, a, "/server unpin cert", "Pin removed")
	if p, _ := savedByName(t, "cert"); p.TLSPin != "" {
		t.Error("still pinned")
	}
}

// A result that arrives while something is being typed asks nothing.
func TestServerCertDoesNotCatchTyping(t *testing.T) {
	a, _ := certApp(t)
	release := make(chan struct{})
	real := inspectCertificate
	t.Cleanup(func() { inspectCertificate = real })
	inspectCertificate = func(ctx context.Context, p core.Profile) (certpin.Report, error) {
		<-release
		return real(ctx, p)
	}
	a.mgr.Lock()
	a.submit("/server cert cert")
	a.input.SetText("yes, see you")
	a.mgr.Unlock()
	close(release)
	until(t, a, "the advice", func() bool { return strings.Contains(consoleText(a), "run /server cert cert again") })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.dlg != nil {
		t.Error("asked over typed text")
	}
}

// Only a connect someone asked for brings the dialog up.
func TestFailedConnectAsksOnce(t *testing.T) {
	a, n := certApp(t)
	a.mgr.Lock()
	a.connectSaved(n)
	a.mgr.Unlock()
	until(t, a, "the dialog", func() bool { return a.dlg != nil })
	a.mgr.Lock()
	a.closeDialog()
	// As a retry does.
	n.Network.Reconnect()
	a.mgr.Unlock()
	refused := func() int {
		return strings.Count(strings.Join(n.State.Buffer("Server").Lines, "\n"), "Certificate refused")
	}
	until(t, a, "the retry to fail", func() bool { return refused() >= 2 })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.dlg != nil {
		t.Error("asked again for a retry")
	}
}

// A connect made because Irkki started asks nothing.
func TestStartupConnectDoesNotAsk(t *testing.T) {
	a, n := certApp(t)
	a.mgr.Lock()
	n.Profile.ConnectOnStart = true
	n.saved = nil
	a.startupConnections()
	a.mgr.Unlock()
	until(t, a, "the refusal", func() bool {
		return strings.Contains(strings.Join(n.State.Buffer("Server").Lines, "\n"), "Certificate refused")
	})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.dlg != nil {
		t.Error("asked at startup")
	}
}

func (h relayTestHost) HostCertificate(_ context.Context, id string) (webbridge.Certificate, error) {
	return webbridge.Certificate{Report: certpin.Report{Server: "irc.example.org:6697", Subject: "Ergo", SHA256: certpin.Fingerprint{7},
		Codes: []string{certpin.Expired}, Problems: []string{"expired"}}}, nil
}

func (h relayTestHost) HostPin(_ context.Context, id string, _ any, f certpin.Fingerprint) (string, error) {
	h.changes <- "pin " + id + " " + f.String()[:5]
	return "", nil
}

func (h relayTestHost) HostUnpin(_ context.Context, id string) (string, error) {
	h.changes <- "unpin " + id
	return "", nil
}

// A guest pins on the host only after choosing to, and nothing changes here.
func TestHostServerCertificate(t *testing.T) {
	a, h, root, _ := hostWindowApp(t)
	before, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.input.SetText("")
	a.submit("/server cert one")
	a.mgr.Unlock()
	until(t, a, "the dialog", func() bool { return a.dlg != nil })
	select {
	case got := <-h.changes:
		t.Fatal("sent before being trusted", got)
	default:
	}
	a.mgr.Lock()
	text := strings.Join(root.State.Buffer("Irkki").Lines, "\n")
	if !strings.Contains(text, "irc.example.org:6697") || !strings.Contains(text, "expired") || a.dlg.actions[1].label != "Cancel" || !a.dlg.actions[1].primary {
		t.Error(text)
	}
	a.dlg.actions[0].run()
	a.mgr.Unlock()
	select {
	case got := <-h.changes:
		if !strings.HasPrefix(got, "pin ") || !strings.HasSuffix(got, "07:00") {
			t.Fatal(got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("not asked")
	}
	until(t, a, "the answer", func() bool {
		return strings.Contains(strings.Join(root.State.Buffer("Irkki").Lines, "\n"), "Pinned on")
	})
	if after, err := os.ReadFile(configPath(t)); err != nil || string(after) != string(before) {
		t.Error("the configuration here changed", err)
	}
}

func init() { certSettle = 0 }

// gate relays to a server once opened, so that an attempt can be held while
// something else happens.
func gate(t *testing.T, to string, open chan struct{}) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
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
	return l.Addr().String()
}

// The certificate of the address that was dialled is never pinned for the one
// the server was edited to meanwhile.
func TestEditWhileConnectingDoesNotAsk(t *testing.T) {
	a, n := certApp(t)
	open := make(chan struct{})
	old := gate(t, n.edited().Address, open)
	serve(t, a, "/server edit cert -address="+old, "Saved cert")
	until(t, a, "the gate", func() bool { return n.edited().Address == old && !a.serverSaving })
	a.mgr.Lock()
	a.connectSaved(n)
	a.submit("/server edit cert -address=127.0.0.1:1")
	a.mgr.Unlock()
	until(t, a, "the edit", func() bool { p, _ := savedByName(t, "cert"); return p.Address == "127.0.0.1:1" && !a.serverSaving })
	close(open)
	until(t, a, "the refusal", func() bool {
		return strings.Contains(strings.Join(n.State.Buffer("Server").Lines, "\n"), "Certificate refused")
	})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.dlg != nil {
		t.Error("asked about the old address's certificate", a.dlg.title)
	}
}

func TestPinLeavesTheFormUsable(t *testing.T) {
	a, n := certApp(t)
	a.mgr.Lock()
	a.loadForm(n.edited())
	a.connect.loaded, a.connect.open = n.ID, true
	n.Ready = true // keep it from connecting
	print := certpin.Fingerprint{1}
	a.setPin(n.edited(), &print)
	a.mgr.Unlock()
	until(t, a, "the pin", func() bool { return n.edited().TLSPin != "" })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.connect.form.nick.SetText("newnick")
	a.flushForm(false, nil)
	if a.connect.form.nick.Text() != "newnick" || a.connect.saveErr != "" {
		t.Error("the edit was thrown away", a.connect.saveErr)
	}
}

func TestNoQuestionOverSettings(t *testing.T) {
	a, n := certApp(t)
	a.mgr.Lock()
	a.connectSaved(n)
	a.settings.open = true
	a.mgr.Unlock()
	until(t, a, "the refusal", func() bool {
		return strings.Contains(strings.Join(n.State.Buffer("Server").Lines, "\n"), "Certificate refused")
	})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.dlg != nil {
		t.Error("asked over Settings")
	}
}
