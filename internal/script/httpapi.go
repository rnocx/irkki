package script

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const (
	httpTimeout   = 10 * time.Second
	maxResponse   = 1 << 20
	maxRequest    = 256 << 10
	maxInflight   = 4
	maxRedirects  = 5
	maxReqHeaders = 16
)

var httpMethods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"}

// blockedPrefixes are address ranges a script may never reach through a public
// name, beyond what netip's own predicates cover.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("64:ff9b::/96"), // NAT64 can embed any IPv4 address
}

// blockedIP reports addresses that are not on the public internet.
func blockedIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// localName reports hosts that name the user's own machine or network: the
// approval prompt flags them, and approving one allows private addresses for
// that host and no other.
func localName(host string) bool {
	host = strings.ToLower(host)
	if ip, err := netip.ParseAddr(host); err == nil {
		return blockedIP(ip)
	}
	if host == "localhost" {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".lan", ".internal", ".home.arpa"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

// IsLocalHost is used by the approval prompt to flag hosts on the local network.
func IsLocalHost(host string) bool { return localName(host) }

func (s *Script) approvedHost(host string) bool {
	return s.approved && s.Header.Has(PermNet) && slices.Contains(s.Header.Hosts, strings.ToLower(host))
}

func okPort(p string) bool { return p == "" || p == "80" || p == "443" }

// dial resolves host itself, refuses non-public addresses unless the host is a
// local name the user approved, and connects to the address it checked, so a
// DNS answer can't change between the check and the connection.
func (s *Script) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if !s.approvedHost(host) {
		return nil, fmt.Errorf("host %s is not approved for this script", host)
	}
	resolve := s.resolve
	if resolve == nil {
		resolve = func(ctx context.Context, h string) ([]netip.Addr, error) {
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", h)
			return ips, err
		}
	}
	ips, err := resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no address for %s", host)
	}
	allowLocal := localName(host)
	for _, ip := range ips {
		if blockedIP(ip) && !allowLocal {
			return nil, fmt.Errorf("%s resolves to a private or loopback address", host)
		}
	}
	var d net.Dialer
	var last error
	for _, ip := range ips {
		c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), port))
		if err == nil {
			return c, nil
		}
		last = err
	}
	return nil, last
}

// checkURL applies the policy that holds for the first request and every redirect.
func (s *Script) checkURL(u *url.URL) error {
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("only http and https URLs are allowed")
	}
	if u.User != nil {
		return errors.New("URLs with a username or password are not allowed")
	}
	if u.Hostname() == "" {
		return errors.New("URL has no host")
	}
	if !s.anyPort && !okPort(u.Port()) {
		return errors.New("only ports 80 and 443 are allowed")
	}
	if !s.approvedHost(u.Hostname()) {
		return fmt.Errorf("host %s is not approved for this script", u.Hostname())
	}
	return nil
}

type httpReq struct {
	method, url, body string
	headers           http.Header
}

// apiHTTP implements irkki.http(url, {method, headers, body}, fn).
func (s *Script) apiHTTP(L *lua.LState) int {
	if !s.granted(PermNet) {
		L.RaiseError("irkki.http needs the %q permission", PermNet)
	}
	rawURL := L.CheckString(1)
	opts := L.OptTable(2, L.NewTable())
	fn := L.CheckFunction(3)
	req := httpReq{method: "GET", url: rawURL, headers: http.Header{}}
	if v, ok := opts.RawGetString("method").(lua.LString); ok {
		req.method = strings.ToUpper(string(v))
	} else if opts.RawGetString("method") != lua.LNil {
		L.ArgError(2, "method must be a string")
	}
	if !slices.Contains(httpMethods, req.method) {
		L.ArgError(2, "method must be one of "+strings.Join(httpMethods, ", "))
	}
	if v, ok := opts.RawGetString("body").(lua.LString); ok {
		req.body = string(v)
	} else if opts.RawGetString("body") != lua.LNil {
		L.ArgError(2, "body must be a string")
	}
	if len(req.body) > maxRequest {
		L.ArgError(2, "body is too large")
	}
	if h, ok := opts.RawGetString("headers").(*lua.LTable); ok {
		n := 0
		var bad string
		h.ForEach(func(k, v lua.LValue) {
			ks, kok := k.(lua.LString)
			vs, vok := v.(lua.LString)
			n++
			switch {
			case !kok || !vok:
				bad = "header names and values must be strings"
			case strings.ContainsAny(string(ks)+string(vs), "\r\n\x00") || strings.ContainsAny(string(ks), ": "):
				bad = "invalid header " + string(ks)
			case strings.EqualFold(string(ks), "host") || strings.EqualFold(string(ks), "content-length"):
				bad = "header " + string(ks) + " can't be set"
			default:
				req.headers.Set(string(ks), string(vs))
			}
		})
		if bad != "" {
			L.ArgError(2, bad)
		}
		if n > maxReqHeaders {
			L.ArgError(2, "too many headers")
		}
	} else if opts.RawGetString("headers") != lua.LNil {
		L.ArgError(2, "headers must be a table")
	}
	if s.inflight.Add(1) > maxInflight {
		s.inflight.Add(-1)
		L.RaiseError("too many requests in flight (max %d)", maxInflight)
	}
	go s.doHTTP(req, fn)
	return 0
}

// doHTTP runs on its own goroutine and hands the outcome to the callback, which
// runs under the script's limits like any other handler.
func (s *Script) doHTTP(req httpReq, fn *lua.LFunction) {
	defer s.inflight.Add(-1)
	status, headers, body, err := s.fetch(req)
	if s.dead.Load() {
		return
	}
	s.callWith(fn, func(L *lua.LState) []lua.LValue {
		if err != nil {
			return []lua.LValue{lua.LString(err.Error()), lua.LNil}
		}
		t := L.CreateTable(0, 3)
		t.RawSetString("status", lua.LNumber(status))
		h := L.CreateTable(0, len(headers))
		for k, v := range headers {
			h.RawSetString(k, lua.LString(v))
		}
		t.RawSetString("headers", h)
		t.RawSetString("body", lua.LString(body))
		return []lua.LValue{lua.LNil, t}
	})
}

func (s *Script) fetch(r httpReq) (int, map[string]string, string, error) {
	u, err := url.Parse(r.url)
	if err != nil {
		return 0, nil, "", errors.New("invalid URL")
	}
	if err := s.checkURL(u); err != nil {
		return 0, nil, "", err
	}
	ctx, cancel := context.WithTimeout(s.runCtx, httpTimeout)
	defer cancel()
	var body io.Reader
	if r.body != "" {
		body = strings.NewReader(r.body)
	}
	hr, err := http.NewRequestWithContext(ctx, r.method, u.String(), body)
	if err != nil {
		return 0, nil, "", err
	}
	hr.Header = r.headers.Clone()
	if hr.Header.Get("User-Agent") == "" {
		hr.Header.Set("User-Agent", "Irkki-script/"+Version)
	}
	tr := &http.Transport{
		DialContext:            s.dial,
		Proxy:                  nil, // a proxy would bypass the host and address checks
		DisableKeepAlives:      true,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  8 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("too many redirects")
			}
			return s.checkURL(req.URL)
		},
	}
	resp, err := client.Do(hr)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, nil, "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return 0, nil, "", err
	}
	if len(data) > maxResponse {
		return 0, nil, "", fmt.Errorf("response is larger than %d bytes", maxResponse)
	}
	headers := map[string]string{}
	for k, v := range resp.Header {
		headers[strings.ToLower(k)] = strings.Join(v, ", ")
	}
	return resp.StatusCode, headers, string(data), nil
}
