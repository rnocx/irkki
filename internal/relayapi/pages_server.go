//go:build !noweb

package relayapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"time"

	"golang.org/x/net/websocket"
)

type encodedPage struct {
	token string
	data  json.RawMessage
}

// Reserve room for the live notice envelope. Split only between buffers.
func splitState(state State) ([]encodedPage, error) {
	var pages []encodedPage
	total := 0
	var split func(int, int) error
	split = func(start, end int) error {
		page := statePage{State: state, Offset: start}
		page.Buffers = state.Buffers[start:end]
		if end < len(state.Buffers) {
			page.Next = rand.Text()
		}
		data, err := json.Marshal(page)
		if err != nil {
			return err
		}
		if len(data) > maxSnapshot-total || len(pages) >= maxPages {
			return ErrSnapshotTooLarge
		}
		if len(data) > maxState-128 {
			if end-start <= 1 {
				return ErrSnapshotTooLarge
			}
			mid := start + (end-start)/2
			if err := split(start, mid); err != nil {
				return err
			}
			return split(mid, end)
		}
		total += len(data)
		pages = append(pages, encodedPage{page.Next, data})
		return nil
	}
	err := split(0, len(state.Buffers))
	return pages, err
}

type transfer struct {
	next      string
	remaining []encodedPage
	timer     *time.Timer
}

// Protected by Server.mu. Only HTTP needs to pin pages across requests.
func (s *Server) clearTransfer(c *session) {
	if c.pages != nil {
		c.pages.timer.Stop()
		c.pages = nil
		s.transfers--
	}
}

func (s *Server) serveState(ctx context.Context, c *session, w http.ResponseWriter, r *http.Request) {
	paging := r.Header.Get(pagesHeader) == pagesVersion
	var data []byte
	if token := r.Header.Get(nextHeader); token != "" {
		s.mu.Lock()
		p := c.pages
		if !paging || p == nil || token != p.next {
			s.mu.Unlock()
			w.WriteHeader(409)
			return
		}
		page := p.remaining[0]
		data = page.data
		p.next, p.remaining = page.token, p.remaining[1:]
		if len(p.remaining) == 0 {
			s.clearTransfer(c)
		}
		s.mu.Unlock()
	} else {
		snap, err := s.source.Snapshot(ctx, 0)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		state := s.project(forGuest(snap, r.Header.Get(hostHeader) == hostVersion), r.Header.Get(statusHeader) == statusVersion)
		state.Epoch = s.epoch
		data, err = json.Marshal(state)
		if err != nil || (!paging && len(data) > maxState) {
			w.WriteHeader(503)
			return
		}
		if len(data) > maxState {
			if len(data) > maxSnapshot {
				w.WriteHeader(413)
				return
			}
			pages, err := splitState(state)
			if err != nil {
				w.WriteHeader(413)
				return
			}
			data = pages[0].data
			s.mu.Lock()
			s.clearTransfer(c)
			if s.transfers >= 4 {
				s.mu.Unlock()
				w.WriteHeader(429)
				return
			}
			p := &transfer{next: pages[0].token, remaining: pages[1:]}
			c.pages = p
			s.transfers++
			p.timer = time.AfterFunc(30*time.Second, func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				if c.pages == p {
					s.clearTransfer(c)
				}
			})
			s.mu.Unlock()
		}
	}
	if ctx.Err() != nil || c.ctx.Err() != nil {
		w.WriteHeader(401)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

func (s *Server) sendPages(ctx context.Context, ws *websocket.Conn, state State) bool {
	pages, err := splitState(state)
	if err != nil {
		_ = websocket.JSON.Send(ws, notice{TooLarge: true, Revision: state.Revision})
		return false
	}
	for _, page := range pages {
		ws.SetWriteDeadline(s.writeTime(len(page.data)))
		if ctx.Err() != nil || websocket.JSON.Send(ws, notice{Revision: state.Revision, Page: page.data}) != nil {
			return false
		}
	}
	return true
}
