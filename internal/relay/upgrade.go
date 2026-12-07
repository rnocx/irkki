package relay

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// x/net/websocket discards non-101 HTTP responses. Capture only the bounded
// handshake prefix to report the status without logging auth/request headers.
type upgradeConn struct {
	net.Conn
	capture bool
	prefix  []byte
}

func (c *upgradeConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if c.capture && len(c.prefix) < 32768 {
		count := min(n, 32768-len(c.prefix))
		c.prefix = append(c.prefix, p[:count]...)
	}
	return n, err
}
func (c *upgradeConn) status() int {
	response, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(c.prefix)), &http.Request{Method: "GET"})
	if err != nil {
		return 0
	}
	return response.StatusCode
}
func upgradeError(status int) error {
	reason := "check the API endpoint and reverse-proxy WebSocket Upgrade forwarding"
	switch status {
	case 401:
		reason = "authentication was rejected during upgrade; check the relay password and fresh TOTP code"
	case 403:
		reason = "check relay.network.websocket_allowed_origins: Irkki sends Origin irkki://app; also check proxy access rules"
	case 404:
		reason = "use the API relay endpoint ending in /api and check proxy routing"
	case 301, 302, 303, 307, 308:
		reason = "use the final WebSocket URL; upgrade redirects are not followed"
	}
	label := "an invalid HTTP response"
	if status > 0 {
		label = fmt.Sprintf("HTTP %d %s", status, http.StatusText(status))
	}
	return &AuthError{TOTP: status == 401, Reason: "Relay WebSocket upgrade returned " + strings.TrimSpace(label) + "; " + reason}
}
