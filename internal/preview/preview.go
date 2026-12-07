// Package preview fetches explicitly requested chat previews. It never executes
// page content and connects only to validated public addresses.
package preview

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"golang.org/x/net/html"
)

type Result struct {
	URL, Title, Description, ImageURL string
	Image                             image.Image
}
type Fetcher struct {
	client   *http.Client
	validate func(string) (*url.URL, error)
}

func New() *Fetcher {
	transport := &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 8 * time.Second, ResponseHeaderTimeout: 10 * time.Second, MaxResponseHeaderBytes: 64 << 10, DisableKeepAlives: true, DialContext: publicDial}
	f := &Fetcher{client: &http.Client{Transport: transport, Timeout: 20 * time.Second}, validate: publicURL}
	f.client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many preview redirects")
		}
		_, err := publicURL(req.URL.String())
		return err
	}
	return f
}
func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, block := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32", "2001::/23", "2002::/16", "64:ff9b::/96", "64:ff9b:1::/48"} {
		if netip.MustParsePrefix(block).Contains(ip) {
			return false
		}
	}
	return true
}
func publicURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return nil, errors.New("preview requires a public HTTP(S) URL without credentials")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.Contains(host, "%") {
		return nil, errors.New("local preview addresses are blocked")
	}
	if ip, err := netip.ParseAddr(host); err == nil && !publicIP(ip) {
		return nil, errors.New("private preview addresses are blocked")
	}
	if port := u.Port(); port != "" && port != "80" && port != "443" {
		return nil, errors.New("preview supports standard web ports only")
	}
	return u, nil
}
func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	var last error
	for _, ip := range ips {
		if !publicIP(ip) {
			continue
		}
		conn, err := (&net.Dialer{Timeout: 8 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	if last == nil {
		last = errors.New("host has no public preview address")
	}
	return nil, last
}
func (f *Fetcher) get(ctx context.Context, raw string, limit int64) ([]byte, string, string, error) {
	u, err := f.validate(raw)
	if err != nil {
		return nil, "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", "", err
	}
	req.Header.Set("User-Agent", "IrkkiIRC/0.1 (user-requested preview)")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", "", fmt.Errorf("preview returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > limit {
		return nil, "", "", errors.New("preview exceeds download limit")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", "", err
	}
	if int64(len(data)) > limit {
		return nil, "", "", errors.New("preview exceeds download limit")
	}
	return data, resp.Header.Get("Content-Type"), resp.Request.URL.String(), nil
}
func (f *Fetcher) Image(ctx context.Context, raw string) (*Result, error) {
	data, _, final, err := f.get(ctx, raw, 8<<20)
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("unsupported preview image (use PNG, JPEG, GIF or WebP)")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 4_000_000/cfg.Height {
		return nil, errors.New("preview image exceeds 4 megapixels")
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	width, height := cfg.Width, cfg.Height
	if width > 960 || height > 540 {
		scale := min(960/float64(width), 540/float64(height))
		width = max(1, int(float64(width)*scale))
		height = max(1, int(float64(height)*scale))
	}
	thumb := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(thumb, thumb.Bounds(), decoded, decoded.Bounds(), draw.Over, nil)
	return &Result{URL: final, Image: thumb}, nil
}
func clean(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
func (f *Fetcher) Page(ctx context.Context, raw string) (*Result, error) {
	data, contentType, final, err := f.get(ctx, raw, 1<<20)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(strings.ToLower(contentType), "text/html") && !strings.Contains(strings.ToLower(contentType), "application/xhtml+xml") {
		return nil, errors.New("link does not return an HTML page")
	}
	result := &Result{URL: final}
	z := html.NewTokenizer(bytes.NewReader(data))
	inTitle := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return result, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			token := z.Token()
			switch token.Data {
			case "title":
				inTitle = true
			case "meta":
				attrs := map[string]string{}
				for _, a := range token.Attr {
					attrs[strings.ToLower(a.Key)] = a.Val
				}
				name := strings.ToLower(attrs["property"])
				if name == "" {
					name = strings.ToLower(attrs["name"])
				}
				switch name {
				case "og:title":
					result.Title = clean(attrs["content"], 200)
				case "description", "og:description":
					result.Description = clean(attrs["content"], 400)
				case "og:image":
					base, _ := url.Parse(final)
					ref, e := url.Parse(attrs["content"])
					if e == nil {
						resolved := base.ResolveReference(ref).String()
						if _, e = f.validate(resolved); e == nil {
							result.ImageURL = resolved
						}
					}
				}
			}
		case html.EndTagToken:
			if z.Token().Data == "title" {
				inTitle = false
			}
		case html.TextToken:
			if inTitle && result.Title == "" {
				result.Title = clean(string(z.Text()), 200)
			}
		}
	}
}
