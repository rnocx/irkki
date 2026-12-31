package relayapi

import (
	"encoding/json"
	"errors"
	"net/http"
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
