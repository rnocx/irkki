package core

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/tunnel"
	"io"
	"net"
	"os"
)

func Transport(p Profile) (func(context.Context, string, string) (net.Conn, error), *tls.Config, error) {
	if p.BindAddress == "" {
		if cfg, err := LoadConfig(); err == nil {
			p.BindAddress = cfg.BindHost
		}
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: p.TLSName}
	if p.CAFile != "" && !p.DisableTLS {
		file, err := os.Open(p.CAFile)
		if err != nil {
			return nil, nil, err
		}
		data, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
		file.Close()
		if err != nil {
			return nil, nil, err
		}
		if len(data) > 1<<20 {
			return nil, nil, errors.New("CA file too large")
		}
		roots, err := x509.SystemCertPool()
		if err != nil {
			roots = x509.NewCertPool()
		}
		if !roots.AppendCertsFromPEM(data) {
			return nil, nil, errors.New("CA file contains no PEM certificates")
		}
		tlsConfig.RootCAs = roots
	}
	if pin := p.PinnedCertificate(); pin != "" {
		want, err := certpin.Parse(pin)
		if err != nil {
			return nil, nil, err
		}
		certpin.Apply(tlsConfig, want)
	}
	if err := ValidateBind(p.BindAddress); err != nil {
		return nil, nil, err
	}
	if p.PublicOnly {
		// The name would be looked up at the far end of a tunnel.
		if p.SSHHost != "" {
			return nil, nil, errors.New("a server added by a relay guest can't be reached through SSH")
		}
		return publicDialer(p.BindAddress), tlsConfig, nil
	}
	if p.SSHHost == "" {
		dial, err := BindDialer(p.BindAddress)
		return dial, tlsConfig, err
	}
	config := tunnel.Config{Server: p.SSHHost, KeyFile: p.SSHKey, KnownHosts: p.SSHKnownHosts, Auth: p.SSHAuth, Secret: p.SSHSecret, Port: p.SSHPort}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		c := config
		// Resolved per dial, so an interface that changed address still works.
		bind, err := BindSSH(p.BindAddress)
		if err != nil {
			return nil, err
		}
		c.BindAddress = bind
		return tunnel.Dial(ctx, c, address)
	}
	return dial, tlsConfig, nil
}
