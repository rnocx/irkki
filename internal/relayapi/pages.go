package relayapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"golang.org/x/net/websocket"
)

const (
	pagesHeader  = "X-Irkki-Pages"
	pagesVersion = "pages-v1"
	nextHeader   = "X-Irkki-Next"
	maxSnapshot  = 32 << 20
	maxPages     = 16
)

var ErrSnapshotTooLarge = errors.New("relay snapshot too large · ask the host to limit /relay with -network or -channel")

type statePage struct {
	State
	Offset int    `json:"offset,omitempty"`
	Next   string `json:"next,omitempty"`
}

// Only publish a complete revision. A failed transfer discards the entire base.
func collectPages(read func(string) ([]byte, error)) (State, error) {
	var state State
	var token string
	total := 0
	for i := 0; i < maxPages; i++ {
		data, err := read(token)
		if err != nil {
			return State{}, err
		}
		total += len(data)
		if len(data) > maxState || total > maxSnapshot {
			return State{}, ErrSnapshotTooLarge
		}
		var page statePage
		if json.Unmarshal(data, &page) != nil || page.Offset != len(state.Buffers) ||
			(i != 0 && (state.Epoch != page.Epoch || state.Revision != page.Revision)) ||
			(len(page.Buffers) == 0 && (i != 0 || page.Next != "")) || len(page.Next) > 64 {
			return State{}, errDelta
		}
		state.Epoch, state.Revision = page.Epoch, page.Revision
		state.Buffers = append(state.Buffers, page.Buffers...)
		token = page.Next
		if token == "" {
			return state, nil
		}
	}
	return State{}, ErrSnapshotTooLarge
}

func (c *Client) fetchState() (State, error) {
	return collectPages(func(token string) ([]byte, error) {
		req, _ := http.NewRequestWithContext(c.ctx, "GET", c.base+"state", nil)
		req.Header.Set(pagesHeader, pagesVersion)
		req.Header.Set(statusHeader, statusVersion)
		if !c.noHostWindow {
			req.Header.Set(hostHeader, hostVersion)
		}
		if token != "" {
			req.Header.Set(nextHeader, token)
		}
		return c.do(req, http.StatusOK, maxState)
	})
}

func (c *Client) livePages(event notice) (State, error) {
	revision := event.Revision
	return collectPages(func(token string) ([]byte, error) {
		if token != "" {
			event = notice{}
			if err := websocket.JSON.Receive(c.ws, &event); err != nil {
				return nil, errDelta
			}
			if event.Disconnected {
				return nil, errDisconnected()
			}
		}
		if event.Revision != revision || event.Initial != nil || event.Delta != nil || event.Page == nil || event.TooLarge || len(event.Replay) > 0 {
			return nil, errDelta
		}
		return event.Page, nil
	})
}
