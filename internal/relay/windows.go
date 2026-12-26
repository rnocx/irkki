package relay

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Windows is owned by the UI event loop. History replies travel through the
// normal event stream so a response cannot overwrite a later rename or edit.
type Windows struct {
	send     func(request)
	timeout  func()
	next     uint64
	waiting  map[ID]int
	queues   [SelectedWindow + 1][]ID
	retried  map[ID]bool
	active   map[string]window
	failed   map[ID]bool
	unloaded map[ID]bool
}
type window struct {
	id       ID
	priority int
	started  time.Time
}

const (
	UnreadWindow    = 1
	HighlightWindow = 2
	SelectedWindow  = 3
)

func (w *Windows) Reset(s Session, buffers []Buffer) {
	*w = Windows{next: w.next}
	c, ok := s.(*Client)
	if !ok || !c.lazy() {
		return
	}
	w.timeout = func() { c.failed.Add(1) }
	w.send = func(r request) {
		go func() {
			if err := c.send(r); err != nil {
				c.transport.Close()
			}
		}()
	}
	w.retried = map[ID]bool{}
	w.failed = map[ID]bool{}
	w.waiting = map[ID]int{}
	w.active = map[string]window{}
	w.unloaded = map[ID]bool{}
	for _, b := range buffers {
		if b.ID > 0 && b.Lines == nil {
			w.unloaded[b.ID] = true
		}
	}
}
func (w *Windows) Pending() int        { return len(w.active) + len(w.waiting) }
func (w *Windows) Retry(id ID)         { delete(w.failed, id); delete(w.retried, id) }
func (w *Windows) Deferred(id ID) bool { return w.unloaded[id] }
func (w *Windows) Forget(id ID) {
	delete(w.failed, id)
	delete(w.unloaded, id)
	delete(w.retried, id)
	delete(w.waiting, id)
	for token, r := range w.active {
		if r.id == id {
			delete(w.active, token)
		}
	}
	w.pump()
}
func (w *Windows) Queue(id ID, priority int) bool {
	if !w.Deferred(id) || priority < UnreadWindow || priority > SelectedWindow {
		return false
	}
	if w.failed[id] {
		return true
	}
	for token, r := range w.active {
		if r.id == id {
			if priority > r.priority {
				r.priority = priority
				w.active[token] = r
			}
			return true
		}
	}
	w.enqueue(id, priority)
	w.pump()
	return true
}

func (w *Windows) enqueue(id ID, p int) {
	if w.waiting[id] >= p {
		return
	}
	w.waiting[id] = p
	w.queues[p] = append(w.queues[p], id)
}

// Expire runs on hotlist replies even if the user never changes selection.
// Only history GETs are replayed. A timed-out token can never be applied.
func (w *Windows) Expire(now time.Time) int {
	failed := 0
	for token, r := range w.active {
		if now.Sub(r.started) < 20*time.Second {
			continue
		}
		delete(w.active, token)
		if w.timeout != nil {
			w.timeout()
		}
		if w.retried[r.id] {
			w.failed[r.id] = true
			failed++
			continue
		}
		w.retried[r.id] = true
		w.enqueue(r.id, r.priority)
	}
	w.pump()
	return failed
}

func (w *Windows) pump() {
	for best := SelectedWindow; best >= UnreadWindow; best-- {
		// Reserve one slot for navigation. Skip stale entries after promotion.
		for len(w.queues[best]) > 0 {
			if len(w.active) >= 4 || best < SelectedWindow && len(w.active) >= 3 {
				return
			}
			id := w.queues[best][0]
			w.queues[best] = w.queues[best][1:]
			if w.waiting[id] != best {
				continue
			}
			delete(w.waiting, id)
			w.next++
			token := fmt.Sprintf("window:%d", w.next)
			w.active[token] = window{id, best, time.Now()}
			path := fmt.Sprintf("GET /api/buffers/%d?lines=-1000&lines_free=-100&nicks=true&colors=ansi", id)
			w.send(request{Request: path, ID: token})
		}
	}

}

// Accept discards replies from a previous snapshot or a closed buffer.
func (w *Windows) Accept(r Response) (handled, valid bool) {
	if !strings.HasPrefix(r.RequestID, "window:") {
		return false, false
	}
	task, ok := w.active[r.RequestID]
	if !ok {
		return true, false
	}
	delete(w.active, r.RequestID)
	defer w.pump()
	var key struct {
		ID ID `json:"id"`
	}
	if r.Code >= 400 || r.Type != "buffer" || json.Unmarshal(r.Body, &key) != nil || key.ID != task.id {
		w.failed[task.id] = true
		return true, false
	}
	delete(w.retried, task.id)
	delete(w.unloaded, task.id)
	return true, true
}
func (c *Client) lazy() bool { return c.onDemand && c.serverInfo().API >= 0x0600 }
