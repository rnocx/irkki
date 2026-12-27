package injected

import (
	"fmt"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

// ApplyDiagnostics takes a passive snapshot. Do not retain request paths,
// message bodies, account identifiers or credentials in a shareable report.
func ApplyDiagnostics(s *core.NetworkSnapshot, client relay.Session) {
	c, ok := client.(*Client)
	if !ok || c == nil || c.api == nil || !s.Online {
		return
	}
	a := c.api
	now := time.Now()
	a.mu.Lock()
	requests, sends := slots(a.requestTimes[:], now), slots(a.sendTimes[:], now)
	waiting, sending := a.outstandingSends-a.sending, a.sending
	remaining, ends, known := a.remaining, a.windowEnds, a.haveWindow
	cooldown := a.cooldown.Sub(now)
	reply, latency, status := a.lastReply, a.lastLatency, a.lastStatus
	a.mu.Unlock()
	q := &c.background
	q.mu.Lock()
	pending := len(q.items) + q.retrying
	if q.active {
		pending++
	}
	q.mu.Unlock()
	phase, _ := c.syncPhase.Load().(string)
	state := SyncState{State: phase}.Label()
	if state == "" {
		state = "Connecting"
	}
	if c.streamLive.Load() && phase == "" {
		state = "Synchronizing"
	}
	if !reply.IsZero() {
		s.Latency = fmt.Sprintf("%d ms (API)", latency.Milliseconds())
		s.LastReply = fmt.Sprintf("%s · HTTP %d", reply.Format("15:04:05"), status)
	}
	s.History = fmt.Sprintf("%d pending", pending)
	stream := "Offline"
	if c.streamLive.Load() {
		stream = "Live"
	}
	last := "Pending"
	if ms := c.lastSync.Load(); ms > 0 {
		last = time.UnixMilli(ms).Format("02 Jan 15:04:05")
	}
	s.InjectedFields = [][2]string{
		{"Stream", stream}, {"Sync", state}, {"Last sync", last},
		{"API slots", fmt.Sprintf("%d/%d free", requests, len(a.requestTimes))},
		{"Send slots", fmt.Sprintf("%d/%d free", sends, len(a.sendTimes))},
		{"Send queue", fmt.Sprintf("%d waiting · %d active", waiting, sending)},
	}
	if known && ends.After(now) {
		s.InjectedFields = append(s.InjectedFields, [2]string{"API window", fmt.Sprintf("%d left · %s", remaining, ceilSeconds(ends.Sub(now)))})
	}
	if cooldown > 0 {
		s.InjectedFields = append(s.InjectedFields, [2]string{"Retry in", ceilSeconds(cooldown)})
	}
}

func ceilSeconds(d time.Duration) string {
	return fmt.Sprintf("%ds", 1+(d-1)/time.Second)
}

// Local rolling budgets are separate from the server's reported window.
func slots(times []time.Time, now time.Time) int {
	free := len(times)
	cutoff := now.Add(-time.Minute)
	for _, t := range times {
		if t.After(cutoff) {
			free--
		}
	}
	return free
}

// Emit at most one warning per threshold per session, including after sleep.
func expiryWarning(ms int64, now time.Time) (int, string) {
	if ms <= 0 {
		return 0, ""
	}
	end := time.UnixMilli(ms)
	left := end.Sub(now)
	switch {
	case left <= 0:
		return 3, "Injected API token expired. Replace it in Connections."
	case left <= 24*time.Hour:
		return 2, "Injected API token expires within 24 hours (" + end.Format("2 Jan 15:04 MST") + "). Replace it in Connections."
	case left <= 7*24*time.Hour:
		return 1, "Injected API token expires within a week (" + end.Format("2 Jan 15:04 MST") + "). Replace it in Connections."
	}
	return 0, ""
}
