package web

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/webbridge"
)

// ValidateSettings reports why Start would refuse these settings.
func ValidateSettings(c core.WebSettings) error {
	_, _, err := endpoint(c)
	return err
}

func endpoint(c core.WebSettings) (address, origin string, err error) {
	ip, err := netip.ParseAddr(c.Listen)
	if err != nil || !ip.IsLoopback() || ip.Zone() != "" || c.Port < 1 || c.Port > 65535 {
		return "", "", errors.New("web requires a loopback IP and port 1–65535")
	}
	address = net.JoinHostPort(ip.Unmap().String(), strconv.Itoa(c.Port))
	if c.TrustProxyIP && c.HTTPSOrigin == "" {
		return "", "", errors.New("trust_proxy_ip requires https_origin")
	}
	if c.HTTPSOrigin == "" {
		return address, "http://" + strings.TrimSuffix(address, ":80"), nil
	}
	u, err := url.Parse(c.HTTPSOrigin)
	if err != nil || u.Hostname() == "" || u.User != nil || c.HTTPSOrigin != "https://"+u.Host {
		return "", "", errors.New("web https_origin must be an HTTPS origin without a path")
	}
	return address, strings.TrimSuffix(strings.ToLower(c.HTTPSOrigin), ":443"), nil
}

type Server struct {
	Origin string
	http   *http.Server
	auth   *auth
	cancel context.CancelFunc
	done   chan struct{}
}

func Start(c core.WebSettings, v Verifier, source webbridge.Session) (*Server, error) {
	if v == (Verifier{}) {
		return nil, errors.New("set a web password first")
	}
	addr, origin, err := endpoint(c)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := newAuth(origin, v)
	a.source = source
	a.sharing = newSharing(core.CurrentSharing())
	a.proxyIP = c.TrustProxyIP
	s := &Server{Origin: origin, auth: a, cancel: cancel, done: make(chan struct{})}
	s.http = &http.Server{
		Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	go func() {
		defer close(s.done)
		defer cancel()
		defer a.close()
		_ = s.http.Serve(listener)
	}()
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.expire()
			}
		}
	}()
	return s, nil
}

func (s *Server) Running() bool {
	if s == nil {
		return false
	}
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// Stop cancels handlers and closes active connections without waiting for
// password checks or any callback on the terminal loop.
func (s *Server) Stop() {
	if s == nil {
		return
	}
	s.cancel()
	s.auth.close()
	_ = s.http.Close()
	<-s.done
}

func (s *Server) Sessions() []string   { return s.auth.ids() }
func (s *Server) Revoke(id string) int { return s.auth.revoke(id) }
