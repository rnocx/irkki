package core

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/irc"
)

// selfSigned makes a certificate for 127.0.0.1 that ends at the given time.
func selfSigned(t *testing.T, notAfter time.Time) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{Organization: []string{"Ergo"}},
		NotBefore: notAfter.Add(-365 * 24 * time.Hour), NotAfter: notAfter, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// listen serves the certificate and reports what each client sent.
func listen(t *testing.T, cert tls.Certificate) (string, <-chan string) {
	t.Helper()
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	got := make(chan string, 16)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				c.SetDeadline(time.Now().Add(2 * time.Second))
				buf := make([]byte, 4096)
				n, _ := c.Read(buf)
				got <- string(buf[:n])
			}()
		}
	}()
	return l.Addr().String(), got
}

func connect(t *testing.T, p Profile) error {
	t.Helper()
	dial, config, err := Transport(p)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := irc.Connect(ctx, irc.Config{Address: p.Address, Nick: "me", User: "me", RealName: "me",
		ServerPassword: "hunter2", TLSConfig: config, DialContext: dial})
	if err == nil {
		client.Close()
	}
	return err
}

func sent(got <-chan string) string {
	select {
	case text := <-got:
		return text
	case <-time.After(3 * time.Second):
		return ""
	}
}

func TestPinnedCertificate(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	cert := selfSigned(t, time.Now().Add(-time.Hour))
	address, got := listen(t, cert)
	p := Profile{ID: "one", Name: "one", Address: address, Nick: "me"}

	err := connect(t, p)
	if err == nil || strings.Contains(sent(got), "hunter2") {
		t.Fatal("an expired certificate was accepted", err)
	}
	report, ok := CertificateReport(p, err)
	if !ok || report.Valid() || !slices.Contains(report.Problems, "expired") || !slices.Contains(report.Problems, "self-signed") {
		t.Fatal(ok, report.Problems)
	}
	seen, err := InspectCertificate(context.Background(), p)
	if err != nil || seen.SHA256 != report.SHA256 {
		t.Fatal(seen.SHA256, err)
	}
	if text := sent(got); strings.Contains(text, "hunter2") || strings.Contains(text, "NICK") {
		t.Error("inspecting sent", text)
	}

	p.Pin(seen.SHA256)
	// The server hangs up after the first read, which each system words its own
	// way. Only a refusal over the certificate is a failure.
	if err := connect(t, p); err != nil {
		if _, refused := CertificateReport(p, err); refused {
			t.Fatal("pinned", err)
		}
	}
	if text := sent(got); !strings.Contains(text, "hunter2") && !strings.Contains(text, "CAP") {
		t.Error("nothing sent", text)
	}

	// Another certificate at the same address is refused before anything is sent.
	other, gotOther := listen(t, selfSigned(t, time.Now().Add(time.Hour)))
	moved := p
	moved.Address, moved.TLSPinFor = other, ""
	err = connect(t, moved)
	var mismatch *certpin.MismatchError
	if !errors.As(err, &mismatch) || mismatch.Want != seen.SHA256 {
		t.Fatal(err)
	}
	if text := sent(gotOther); text != "" {
		t.Error("sent to the wrong certificate", text)
	}
}

// A pin belongs to the address it was made for. One written by hand in
// config.toml names none and applies as it stands.
func TestPinScopeAndHandWrittenPin(t *testing.T) {
	p := Profile{Address: "irc.example.org:6697"}
	p.Pin(certpin.Fingerprint{1})
	if p.PinnedCertificate() == "" {
		t.Fatal("not pinned")
	}
	moved := p
	moved.Address = "irc.example.net:6697"
	if moved.PinnedCertificate() != "" {
		t.Error("the pin followed the address")
	}
	renamed := p
	renamed.TLSName = "other.example.org"
	if renamed.PinnedCertificate() != "" {
		t.Error("the pin followed the TLS name")
	}
	var c Config
	text := "[[profiles]]\nname = \"one\"\naddress = \"irc.example.org:6697\"\ntls_pin = \"" + strings.Repeat("ab:", 31) + "AB\"\n"
	if _, err := toml.Decode(text, &c); err != nil || len(c.Profiles) != 1 {
		t.Fatal(err, c.Profiles)
	}
	if _, err := certpin.Parse(c.Profiles[0].PinnedCertificate()); err != nil {
		t.Error(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	c.Profiles[0].TLSPin = "nonsense"
	if _, _, err := Transport(c.Profiles[0]); err == nil {
		t.Error("a malformed pin was ignored")
	}
	if CredentialKey(p, false) != CredentialKey(Profile{Address: p.Address}, false) {
		t.Error("a pin changed the saved password's key")
	}
}
