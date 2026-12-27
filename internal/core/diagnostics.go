package core

import (
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

var DiagnosticPages = []string{"Overview", "Capabilities", "Server log", "Report"}

// Diagnostics is owned by the UI loop. Keep only the last connection's
// measurements and bounded lifecycle entries, never raw server lines.
type Diagnostics struct {
	last           irc.LinkStats
	since, offline time.Time
	registrations  int
	log            []diagnosticEvent
}

type diagnosticEvent struct {
	at   time.Time
	text string
}

func (d *Diagnostics) record(text string) {
	if len(d.log) >= 40 {
		d.log = d.log[1:]
	}
	d.log = append(d.log, diagnosticEvent{time.Now(), text})
}

func (d *Diagnostics) Dial() { d.record("Connecting") }
func (d *Diagnostics) Connected(c *irc.Client) {
	d.since = time.Now()
	d.offline = time.Time{}
	d.registrations++
	d.last = c.LinkStats()
	if c == nil {
		d.record("Relay connected")
		return
	}
	d.record(fmt.Sprintf("IRC registered · %s · %d capabilities", d.last.Transport, len(d.last.Capabilities)))
}

func (d *Diagnostics) End(c *irc.Client, err error) {
	if c != nil && !d.since.IsZero() {
		d.last = c.LinkStats()
	}
	if d.offline.IsZero() {
		d.offline = time.Now()
	}
	d.since = time.Time{}
	switch {
	case err == nil:
		d.record("Disconnected")
	case AuthFailed(err):
		d.record("Authentication failed")
	default:
		d.record("Connection lost or unavailable")
	}
}

// OfflineSince is when the connection last ended in this run, or the zero
// time if it has not been connected yet.
func (d *Diagnostics) OfflineSince() time.Time { return d.offline }

func (d *Diagnostics) Retry(delay time.Duration) {
	if delay == 0 {
		d.record("Retry canceled")
		return
	}
	d.record("Retry scheduled in " + delay.String())
}

func (d *Diagnostics) Restored(count int) {
	if count > 0 {
		d.record(fmt.Sprintf("History · %d messages restored", count))
	}
}

type NetworkSnapshot struct {
	InjectedFields                                                         [][2]string // aggregate operational data only
	RelaySync, RelayRead                                                   string
	Server, Transport, Nick, Status, Duration, LastReply, History, Latency string
	Channels, Reconnects                                                   int
	Online                                                                 bool
	Capabilities                                                           []string
	RelayFeatures                                                          []string
	Samples                                                                []irc.PingSample
	Log                                                                    []string
}

// Never display relay URL user info, paths or query strings.
func diagnosticHost(address string) string {
	if strings.Contains(address, "://") {
		u, err := url.Parse(address)
		if err != nil {
			return ""
		}
		address = u.Host
	}
	if strings.ContainsAny(address, "/@?# \r\n\t") {
		return ""
	}
	return address
}

func (d *Diagnostics) Snapshot(p Profile, c *irc.Client, online bool, nick string, channels int) NetworkSnapshot {
	stats := d.last
	if online && c != nil {
		stats = c.LinkStats()
	}
	s := NetworkSnapshot{
		Server: diagnosticHost(p.Address), Transport: stats.Transport, Nick: nick,
		Online: online, Channels: channels, Reconnects: max(0, d.registrations-1),
		Status: "Offline", Duration: "—", Latency: "—", LastReply: "—", History: "Unknown",
		Capabilities: stats.Capabilities, Samples: stats.Samples,
	}
	if s.Server == "" {
		s.Server = "—"
	}
	if s.Transport == "" {
		s.Transport = "TLS configured"
		if p.DisableTLS {
			s.Transport = "Plain IRC configured"
		}
	}
	if p.Backend == "weechat" || IsInjectedBackend(p.Backend) {
		s.Transport = "Relay"
		if IsInjectedBackend(p.Backend) {
			s.Transport = "Injected"
		}
		s.History = "Backend managed"
	} else if stats.Transport != "" {
		s.History = "Unavailable"
		if stats.History {
			s.History = "Available"
		}
	}
	if p.SSHHost != "" {
		s.Transport += " over SSH"
	}
	since := d.offline
	if online {
		s.Status = "Connected"
		since = d.since
	}
	if !since.IsZero() {
		s.Duration = time.Since(since).Truncate(time.Second).String()
	}
	if !stats.LastReply.IsZero() {
		s.LastReply = time.Since(stats.LastReply).Truncate(time.Second).String() + " ago"
	}
	events := slices.Clone(d.log)
	for _, sample := range s.Samples {
		value := pingText(sample)
		events = append(events, diagnosticEvent{sample.At, "Keepalive · " + value})
		if online {
			s.Latency = value
		}
	}
	slices.SortStableFunc(events, func(a, b diagnosticEvent) int { return a.at.Compare(b.at) })
	for _, e := range events {
		s.Log = append(s.Log, e.at.Format("15:04:05")+"  "+e.text)
	}
	if online && len(s.Samples) > 0 {
		latest := s.Samples[len(s.Samples)-1]
		if latest.Missed {
			s.Status = "Missed reply"
		} else if latest.RTT >= time.Second {
			s.Status = "High latency"
		}
	}
	return s
}

func pingText(p irc.PingSample) string {
	if p.Missed {
		return "No reply"
	}
	if p.RTT < time.Millisecond {
		return "<1 ms"
	}
	return fmt.Sprintf("%d ms", p.RTT.Milliseconds())
}

func (s NetworkSnapshot) Fields() [][2]string {
	duration, count := "Uptime", "joined"
	if !s.Online {
		duration, count = "Offline for", "cached"
	}
	rows := [][2]string{
		{"Server", s.Server}, {"Transport", s.Transport}, {"Nickname", s.Nick}, {"Channels", fmt.Sprintf("%d %s", s.Channels, count)},
		{duration, s.Duration}, {"Reconnects", strconv.Itoa(s.Reconnects)}, {"Last reply", s.LastReply}, {"History", s.History}, {"Latency", s.Latency},
	}
	if s.RelaySync != "" {
		rows = append(rows, [2]string{"Relay sync", s.RelaySync}, [2]string{"Read marker", s.RelayRead})
	}
	return append(rows, s.InjectedFields...)
}

func (s NetworkSnapshot) Overview() string {
	var rows []string
	for _, f := range s.Fields() {
		rows = append(rows, fmt.Sprintf("%-12s %s", f[0], f[1]))
	}
	return strings.Join(rows, "\n")
}

func (s NetworkSnapshot) PingSummary() string {
	if len(s.InjectedFields) > 0 {
		return "API latency measures time to response headers, excluding queue delays."
	}
	if len(s.Samples) == 0 {
		return "No keepalive samples"
	}
	missed := 0
	var low, high irc.PingSample
	for _, p := range s.Samples {
		if p.Missed {
			missed++
			continue
		}
		if low.At.IsZero() || p.RTT < low.RTT {
			low = p
		}
		if p.RTT > high.RTT {
			high = p
		}
	}
	if missed == len(s.Samples) {
		return fmt.Sprintf("%d missed replies", missed)
	}
	return fmt.Sprintf("Low %s · peak %s · %d missed", pingText(low), pingText(high), missed)
}

func (s NetworkSnapshot) Sparkline() string {
	var peak time.Duration
	for _, p := range s.Samples {
		peak = max(peak, p.RTT)
	}
	var b strings.Builder
	for _, p := range s.Samples {
		if p.Missed {
			b.WriteString("× ")
			continue
		}
		b.WriteRune([]rune("▁▂▃▄▅▆▇█")[int(7*float64(p.RTT)/float64(max(1, peak)))])
		b.WriteByte(' ')
	}
	return b.String()
}

var capabilityInfo = map[string]string{
	"server-time":                     "Server timestamps",
	"message-tags":                    "Message metadata",
	"multi-prefix":                    "All channel ranks",
	"away-notify":                     "Away status changes",
	"account-notify":                  "Account changes",
	"account-tag":                     "Sender accounts",
	"extended-join":                   "Account and real name on join",
	"userhost-in-names":               "Host details in NAMES",
	"chghost":                         "Host changes",
	"invite-notify":                   "Channel invitations",
	"echo-message":                    "Confirm outgoing messages",
	"standard-replies":                "Structured server replies",
	"batch":                           "Grouped responses",
	"draft/chathistory":               "Replay missed messages",
	"chathistory":                     "Replay missed messages",
	"draft/read-marker":               "Sync read position",
	"soju.im/read":                    "Sync read position",
	"znc.in/self-message":             "Messages from other sessions",
	"znc.in/playback":                 "ZNC playback",
	"soju.im/bouncer-networks":        "Bouncer networks",
	"soju.im/bouncer-networks-notify": "Bouncer network changes",
	"draft/bouncer-networks":          "Bouncer networks",
	"draft/bouncer-networks-notify":   "Bouncer network changes",
	"sasl":                            "Account authentication",
}

func (s NetworkSnapshot) CapabilityText() string {
	if len(s.RelayFeatures) > 0 {
		return "WeeChat API features\n" + strings.Join(s.RelayFeatures, "\n")
	}
	if len(s.Capabilities) == 0 {
		return "No negotiated IRC capabilities available."
	}
	heading := "Negotiated IRCv3 capabilities"
	if !s.Online {
		heading = "Last negotiated IRCv3 capabilities"
	}
	lines := []string{heading}
	for _, name := range s.Capabilities {
		desc := capabilityInfo[name]
		if desc != "" {
			name += " · " + desc
		}
		lines = append(lines, name)
	}
	return strings.Join(lines, "\n")
}

func (s NetworkSnapshot) ServerLog() string {
	if len(s.Log) == 0 {
		return "No connection events recorded."
	}
	return strings.Join(s.Log, "\n")
}

// Report uses only generated fields, a DNS endpoint and known capability
// names. Profile labels, nicks, IPs, raw errors and logs are not exported.
func (s NetworkSnapshot) Report() string {
	server := "omitted"
	host, port, err := net.SplitHostPort(s.Server)
	if err != nil {
		host = s.Server
		port = ""
	}
	if net.ParseIP(host) == nil && strings.Contains(host, ".") && strings.Trim(host, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-") == "" {
		server = host
		if n, err := strconv.ParseUint(port, 10, 16); err == nil {
			server += ":" + strconv.Itoa(int(n))
		}
	}
	var caps []string
	for _, name := range s.Capabilities {
		if capabilityInfo[name] != "" {
			caps = append(caps, name)
		}
	}
	report := fmt.Sprintf("Irkki network diagnostics\nServer: %s\nStatus: %s\nTransport: %s\nChannels: %d\nReconnects: %d\nLast reply: %s\nHistory: %s\nLatency: %s\n%s\nIRCv3: %s", server, s.Status, s.Transport, s.Channels, s.Reconnects, s.LastReply, s.History, s.Latency, s.PingSummary(), strings.Join(caps, " "))
	if s.RelaySync != "" {
		report += "\nRelay sync: " + s.RelaySync + "\nRead marker: " + s.RelayRead + "\nRelay features: " + strings.Join(s.RelayFeatures, ", ")
	}
	for _, f := range s.InjectedFields {
		report += "\n" + f[0] + ": " + f[1]
	}
	return report
}

// ApplyWeeChat reports relay observations without copying user input or URLs.
func (s *NetworkSnapshot) ApplyWeeChat(client relay.Session, buffers []*Buffer, historyPending int, localReads bool) {
	m, ok := relay.Statistics(client)
	if !ok {
		return
	}
	stamp := func(v int64) string {
		if v == 0 {
			return "—"
		}
		return time.Unix(v, 0).Format("15:04:05")
	}
	missing := 0
	for _, b := range buffers {
		if b.NeedsRelayLines() {
			missing++
		}
	}
	s.RelayFeatures = []string{"Buffer history", "Hotlist and read markers"}
	s.LastReply = "Hotlist " + stamp(m.Hotlist)
	s.RelaySync = "Waiting for snapshot"
	if !m.LastSync.IsZero() {
		s.RelaySync = "Completed " + m.LastSync.Format("15:04:05")
	}
	if m.Syncing {
		s.RelaySync = "Synchronizing…"
	} else if m.Polling {
		s.LastReply += " · refreshing"
	}
	s.RelayRead = "Sent " + stamp(m.ReadAccepted) + " · verified " + stamp(m.Verified)
	if localReads {
		s.RelayRead = "Local only"
	}
	s.History = fmt.Sprintf("%d gaps · %d history loads · %d pending · %d failed", missing, historyPending, m.Pending, m.Failed)
	s.Log = append(s.Log, "Last read request accepted "+stamp(m.ReadAccepted)+" · last marker verified "+stamp(m.Verified))
	s.Samples = nil
	for _, p := range m.Samples {
		s.Samples = append(s.Samples, irc.PingSample{At: p.At, RTT: p.RTT})
		s.Latency = p.RTT.Round(time.Millisecond).String()
	}
	if gate, ok := client.(relay.TypingGate); ok && gate.TypingAvailable() {
		s.RelayFeatures = append(s.RelayFeatures, "Typing notifications")
	}
	if relay.OptionsAvailable(client) {
		s.RelayFeatures = append(s.RelayFeatures, "Remote options")
	}
}
