package relayapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rnocx/irkki/internal/relay"
)

const HistoryPageSize = 100

type historyRequest struct {
	Epoch   string `json:"epoch"`
	Network uint64 `json:"network"`
	Buffer  uint64 `json:"buffer"`
	Target  uint64 `json:"target"`
	Before  uint64 `json:"before"`
	Limit   int    `json:"limit"`
}

type HistoryPage struct {
	Before   uint64 `json:"before"`
	HasOlder bool   `json:"has_older"`
	Lines    []Line `json:"lines"`
}

// Older asks only for retained lines preceding an exact displayed cursor.
// Read-only channels can have a zero send target.
func (c *Client) Older(id relay.ID, before uint64, limit int) (HistoryPage, error) {
	c.mu.Lock()
	m, ok := c.targets[id]
	epoch := c.epoch
	c.mu.Unlock()
	var page HistoryPage
	if !ok || before == 0 || limit < 1 || limit > HistoryPageSize {
		return page, errors.New("invalid history selection")
	}
	q := historyRequest{Epoch: epoch, Network: m.Network, Buffer: m.Buffer, Target: m.Target, Before: before, Limit: limit}
	data, err := json.Marshal(q)
	if err != nil {
		return page, err
	}
	req, err := http.NewRequestWithContext(c.ctx, "POST", c.base+"history", bytes.NewReader(data))
	if err != nil {
		return page, err
	}
	req.Header.Set("Content-Type", "application/json")
	data, err = c.do(req, http.StatusOK, maxState)
	if err != nil {
		return page, err
	}
	if json.Unmarshal(data, &page) != nil || page.Before != before || len(page.Lines) > limit || page.HasOlder && len(page.Lines) == 0 {
		return HistoryPage{}, errors.New("invalid relay history page")
	}
	seen := map[uint64]bool{before: true}
	for _, line := range page.Lines {
		if line.Cursor == 0 || seen[line.Cursor] {
			return HistoryPage{}, errors.New("invalid relay history cursor")
		}
		seen[line.Cursor] = true
	}
	return page, nil
}
