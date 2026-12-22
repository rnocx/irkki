package core

import (
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/irc"
)

// Bouncer discovery rules shared by the desktop and terminal frontends.
const (
	MaxBouncerChildren   = 32
	SojuDiscoveryTimeout = 15 * time.Second
	ZNCDiscoveryTimeout  = 20 * time.Second
)

// DiscoveredNetwork is one upstream network announced by a bouncer.
type DiscoveredNetwork struct {
	ID, Name, State                              string
	Host, Nickname, Username, Realname, Password string
	// Error is why the bouncer could not reach the network, when it says so.
	Error   string
	Port    int
	TLS     bool
	Removed bool
}

// ValidNetworkToken reports whether a bouncer-supplied network identifier is
// safe to embed in a derived profile ID and in IRC commands.
func ValidNetworkToken(s string) bool {
	return s != "" && len(s) <= 128 && !strings.ContainsAny(s, " /:\r\n\x00")
}

// ParseSojuNetwork interprets BOUNCER NETWORK params (NETWORK <id> <attrs|*>).
// ok is false for malformed lines and unsafe identifiers.
func ParseSojuNetwork(params []string) (DiscoveredNetwork, bool) {
	return ApplySojuNetwork(DiscoveredNetwork{}, params)
}

// ApplySojuNetwork folds a BOUNCER NETWORK line into what is already known
// about that network. A change notification carries only the attributes that
// changed, so the others keep their value; an attribute with no value was
// removed. prev is ignored unless it is the same network.
func ApplySojuNetwork(prev DiscoveredNetwork, params []string) (DiscoveredNetwork, bool) {
	if len(params) < 3 || !strings.EqualFold(params[0], "NETWORK") || !ValidNetworkToken(params[1]) {
		return DiscoveredNetwork{}, false
	}
	n := prev
	if n.ID != params[1] {
		n = DiscoveredNetwork{ID: params[1], TLS: true}
	}
	if params[2] == "*" {
		return DiscoveredNetwork{ID: n.ID, Name: n.Name, Removed: true}, true
	}
	for key, value := range irc.BouncerAttributes(params[2]) {
		switch key {
		case "name":
			n.Name = value
		case "state":
			n.State = value
			if value == "connected" {
				n.Error = ""
			}
		case "error":
			n.Error = value
		case "host":
			n.Host = value
		case "port":
			n.Port, _ = strconv.Atoi(value)
		case "tls":
			n.TLS = value != "0"
		case "nickname":
			n.Nickname = value
		case "username":
			n.Username = value
		case "realname":
			n.Realname = value
		case "pass":
			n.Password = value
		}
	}
	if n.Name == "" {
		n.Name = n.ID
	}
	return n, true
}

// ZNCLogin is the user part of the PASS line ZNC expects: user/network for one
// network, and for the control connection that lists them a client identifier,
// so ZNC tracks its playback apart from the real clients'.
func ZNCLogin(user, network string) string {
	if network != "" {
		return user + "/" + network
	}
	name, client, hasClient := strings.Cut(user, "@")
	if !hasClient {
		client = "irkki"
	}
	return name + "@" + client + "-control"
}

// ParseZNCNetworks reads the *status ListNetworks table.
func ParseZNCNetworks(lines []string) []DiscoveredNetwork {
	var out []DiscoveredNetwork
	seen := map[string]bool{}
	for _, line := range lines {
		line = strings.TrimSpace(appearance.Plain(line))
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if len(cells) < 3 {
			continue
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		name := cells[0]
		if strings.EqualFold(name, "Network") || !ValidNetworkToken(name) || seen[name] {
			continue
		}
		seen[name] = true
		state := "disconnected"
		if strings.EqualFold(cells[1], "yes") {
			state = "connected"
		}
		out = append(out, DiscoveredNetwork{ID: name, Name: name, State: state})
	}
	return out
}

// ValidZNCNetworkTable reports whether rows contain ZNC's table header, so an
// empty result can be told apart from an unrecognized reply.
func ValidZNCNetworkTable(rows []string) bool {
	for _, row := range rows {
		cells := strings.Split(strings.Trim(strings.TrimSpace(appearance.Plain(row)), "|"), "|")
		if len(cells) >= 2 && strings.EqualFold(strings.TrimSpace(cells[0]), "Network") && strings.EqualFold(strings.TrimSpace(cells[1]), "On IRC") {
			return true
		}
	}
	return false
}

// SojuChildID is the derived profile ID of a soju child network.
func SojuChildID(parentID, networkID string) string {
	return parentID + "/soju/" + networkID
}

// ChildProfile derives a bound child profile from its bouncer control profile:
// it inherits the connection route, takes its buffer settings from the
// parent's per-network settings, and never persists credentials.
func ChildProfile(parent Profile, id, networkID, name string) Profile {
	p := parent
	p.ID = id
	p.ParentID = parent.ID
	p.NetworkID = networkID
	p.Name = parent.Name + " / " + name
	p.Channels = nil
	settings := parent.NetworkSettings[networkID]
	p.BufferOrder = append([]string(nil), settings.Order...)
	p.ClosedBuffers = settings.Closed
	p.HiddenBuffers = settings.Hidden
	p.MutedBuffers, p.QuietBuffers = settings.Muted, settings.Quiet
	p.ReadMarkers = map[string]time.Time{}
	for key, at := range settings.Read {
		p.ReadMarkers[key] = at
	}
	p.RememberPassword = false
	p.RememberSSH = false
	return p
}
