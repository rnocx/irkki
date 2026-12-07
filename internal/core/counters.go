package core

// Counters tracks unread and highlight totals per buffer key. A zero value is
// not usable; call NewCounters. Keys are chosen by the caller (the desktop
// frontend uses case-folded buffer names).
type Counters struct {
	unread, highlights map[string]int
}

func NewCounters() *Counters {
	return &Counters{unread: map[string]int{}, highlights: map[string]int{}}
}

func (c *Counters) Unread(key string) int     { return c.unread[key] }
func (c *Counters) Highlights(key string) int { return c.highlights[key] }

// Add records one new unread message, optionally also a highlight.
func (c *Counters) Add(key string, highlight bool) {
	c.unread[key]++
	if highlight {
		c.highlights[key]++
	}
}

// Set replaces both totals; zero totals are stored as absent.
func (c *Counters) Set(key string, unread, highlights int) {
	c.unread[key], c.highlights[key] = max(0, unread), max(0, highlights)
}

// Clear marks the buffer read.
func (c *Counters) Clear(key string) {
	delete(c.unread, key)
	delete(c.highlights, key)
}

// Rename moves a buffer's totals to a new key, replacing any existing ones.
func (c *Counters) Rename(old, key string) {
	c.unread[key], c.highlights[key] = c.unread[old], c.highlights[old]
	if old != key {
		c.Clear(old)
	}
}

// Reset forgets every buffer.
func (c *Counters) Reset() {
	c.unread, c.highlights = map[string]int{}, map[string]int{}
}
