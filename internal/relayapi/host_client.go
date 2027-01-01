package relayapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
)

// Host asks the relay host for one of HostReports.
func (c *Client) Host(report string) (HostReply, error) {
	var reply HostReply
	if !slices.Contains(HostReports, report) {
		return reply, errors.New("unknown host report")
	}
	if !c.Supports(hostVersion) {
		return reply, errors.New("not available · update the host, or allow commands on it without a channel or server filter")
	}
	req, err := http.NewRequestWithContext(c.ctx, "GET", c.base+"host/"+report, nil)
	if err != nil {
		return reply, err
	}
	data, err := c.do(req, 200, 64<<10)
	if err != nil {
		return reply, err
	}
	if json.Unmarshal(data, &reply) != nil || len(reply.Rows) > maxHostRows {
		return HostReply{}, errors.New("invalid relay host report")
	}
	return reply, nil
}

// HostNetworks lists the networks the host lets this guest change.
func (c *Client) HostNetworks() ([]HostNet, error) {
	var reply HostNets
	err := c.nets("GET", "host/networks", nil, &reply)
	return reply.Networks, err
}

// ChangeNetwork asks the host to connect, disconnect or reconnect a network
// or to join a channel there. It returns the host's refusal code, empty when the
// change is under way.
func (c *Client) ChangeNetwork(verb, id, channel string) (string, error) {
	if !slices.Contains(HostVerbs, verb) {
		return "", errors.New("unknown host command")
	}
	var reply HostChanged
	err := c.nets("POST", "host/"+verb, HostChange{id, channel}, &reply)
	return reply.Code, err
}

func (c *Client) nets(method, path string, body, reply any) error {
	if !c.Supports(netsVersion) {
		return errors.New("not available · update the host, or allow commands on it without a channel or server filter")
	}
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req, err := http.NewRequestWithContext(c.ctx, method, c.base+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	if data, err = c.do(req, 200, 64<<10); err != nil {
		if method == "POST" {
			err = uncertain(err)
		}
		return err
	}
	if json.Unmarshal(data, reply) != nil {
		return errors.New("invalid relay reply")
	}
	return nil
}

// ChangeServer adds, edits or removes one of the host's saved servers. It
// returns the host's refusal code, empty when the change was saved.
func (c *Client) ChangeServer(verb string, change HostServer) (string, error) {
	if !slices.Contains(ServerVerbs, verb) {
		return "", errors.New("unknown host command")
	}
	if !c.Supports(serversVersion) {
		return "", errors.New("not available · update the host, or allow commands on it without a channel or server filter")
	}
	if change.Type != "" && !c.Supports(serverTypesVersion) {
		return "", errors.New("the host needs a newer Irkki to add that type of server")
	}
	// Unencrypted is fine only when it never leaves this computer.
	if u, err := url.Parse(c.base); change.Password != nil && (err != nil || u.Scheme != "https" && !net.ParseIP(u.Hostname()).IsLoopback()) {
		return "", errors.New("a password isn't sent over an unencrypted relay")
	}
	var reply HostChanged
	err := c.nets("POST", "host/server-"+verb, change, &reply)
	return reply.Code, err
}

const oldHostCerts = "the host needs a newer Irkki, or to allow commands without a channel or server filter, for certificates"

// HostCertificate asks the host what one of its saved servers presents.
func (c *Client) HostCertificate(id string) (HostCertificate, error) {
	var reply HostCertificate
	if !c.Supports(certVersion) {
		return reply, errors.New(oldHostCerts)
	}
	data, _ := json.Marshal(HostPin{ID: id})
	req, err := http.NewRequestWithContext(c.ctx, "POST", c.base+"host/server-cert", bytes.NewReader(data))
	if err != nil {
		return reply, err
	}
	// Nothing changes on the host, so a failure here is only a failure.
	if data, err = c.do(req, 200, 64<<10); err != nil {
		return reply, err
	}
	if json.Unmarshal(data, &reply) != nil || len(reply.Names) > maxCertNames || len(reply.Problems) > 8 {
		return HostCertificate{}, errors.New("invalid relay reply")
	}
	return reply, nil
}

// HostPin trusts on the host the certificate it showed under this offer.
func (c *Client) HostPin(id, offer, sha256 string) (string, error) {
	if !c.Supports(certVersion) {
		return "", errors.New(oldHostCerts)
	}
	if u, err := url.Parse(c.base); err != nil || u.Scheme != "https" && !net.ParseIP(u.Hostname()).IsLoopback() {
		return "", errors.New("a certificate isn't pinned over an unencrypted relay")
	}
	var reply HostChanged
	err := c.nets("POST", "host/server-pin", HostPin{id, offer, sha256}, &reply)
	return reply.Code, err
}

// HostUnpin goes back to the usual checks for one of the host's servers.
func (c *Client) HostUnpin(id string) (string, error) {
	if !c.Supports(certVersion) {
		return "", errors.New(oldHostCerts)
	}
	var reply HostChanged
	err := c.nets("POST", "host/server-unpin", HostPin{ID: id}, &reply)
	return reply.Code, err
}
