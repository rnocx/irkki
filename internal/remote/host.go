package remote

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/scripthost"
)

// What a guest asks a relay host to do with its networks, shared by the apps.

// Connecting and disconnecting for someone who is not at this computer, such as
// a relay guest. Nothing here opens a dialog or moves the selection, and every
// refusal is a fixed code that is safe to send.
const (
	HostUnknown    = "unknown-network"
	HostBusyCode   = "busy"
	HostAlready    = "already"
	HostChanged    = "changed"
	HostLocked     = "locked"
	HostNoPassword = "no-password"
	HostStoreError = "store-unavailable"
	HostNeedsCode  = "needs-code"
	HostHasChild   = "has-child-networks"
	HostOffline    = "not-connected"
	HostNoJoin     = "no-join"
)

type HostClient interface {
	Host(string) (relayapi.HostReply, error)
	HostNetworks() ([]relayapi.HostNet, error)
	ChangeNetwork(verb, id, channel string) (string, error)
}

// HostRequest reads "status", "networks" or "disconnect NAME" and the like.
func HostRequest(words []string) (verb, target string, ok bool) {
	if len(words) == 0 {
		return "", "", false
	}
	verb, target = strings.ToLower(words[0]), strings.Join(words[1:], " ")
	switch {
	case verb == "networks" || slices.Contains(relayapi.HostReports, verb):
		return verb, "", target == ""
	case verb == "join":
		// The network's name, then the channel.
		return verb, target, len(words) > 2 && IsChannelName(words[len(words)-1])
	case slices.Contains(relayapi.HostVerbs, verb):
		return verb, target, target != ""
	}
	return "", "", false
}

func IsChannelName(name string) bool { return len(name) > 1 && strings.ContainsAny(name[:1], "#&!+") }

func HostAnswer(client HostClient, verb, target string) (string, []string, error) {
	if slices.Contains(relayapi.HostReports, verb) {
		reply, err := client.Host(verb)
		return scripthost.Clean(reply.Title), HostRows(reply), err
	}
	networks, err := client.HostNetworks()
	if err != nil {
		if errors.Is(err, relayapi.ErrUncertain) {
			err = errors.New("the host didn't answer · try again")
		}
		return "", nil, err
	}
	if verb == "networks" {
		var rows []string
		for _, n := range networks {
			rows = append(rows, fmt.Sprintf("%-20s %s", scripthost.Clean(n.Name), scripthost.Clean(n.State)))
		}
		if len(rows) == 0 {
			rows = []string{"No saved networks you can change"}
		}
		return "Host networks", rows, nil
	}
	channel := ""
	if verb == "join" {
		i := strings.LastIndex(target, " ")
		target, channel = target[:i], target[i+1:]
	}
	var found []relayapi.HostNet
	for _, n := range networks {
		if strings.EqualFold(OneSpaced(n.Name), target) {
			found = append(found, n)
		}
	}
	switch len(found) {
	case 0:
		return scripthost.Clean(target) + " isn't one of the host's networks · ask for networks", nil, nil
	case 1:
	default:
		return "Several host networks are called " + scripthost.Clean(target) + " · rename one on the host", nil, nil
	}
	code, err := client.ChangeNetwork(verb, found[0].ID, channel)
	if err != nil {
		return "", nil, err
	}
	if verb == "join" && code == "" {
		return "Joining " + scripthost.Clean(channel) + " on " + scripthost.Clean(found[0].Name), nil, nil
	}
	return HostOutcome(verb, scripthost.Clean(found[0].Name), code), nil, nil
}

// OneSpaced is a network name as typed back, word by word.
func OneSpaced(name string) string { return strings.Join(strings.Fields(scripthost.Clean(name)), " ") }

// HostOutcome says what became of a request to change a network.
func HostOutcome(verb, name, code string) string {
	switch code {
	case "":
		return map[string]string{"connect": "Connecting to " + name, "disconnect": "Disconnected " + name, "reconnect": "Reconnecting " + name}[verb]
	case HostAlready:
		if verb == "disconnect" {
			return name + " is already disconnected"
		}
		return name + " is already connected or connecting"
	case HostBusyCode:
		return "The host is busy · try again"
	case HostChanged:
		return name + " changed on the host meanwhile · try again"
	case HostLocked:
		return "The host's saved passwords are locked · unlock them on the host"
	case HostNoPassword:
		return "Do " + name + " on the host · it has no saved password that would sign in"
	case HostStoreError:
		return "The host can't read its saved passwords"
	case HostNeedsCode:
		return name + " needs a one-time code · do it on the host"
	case HostOffline:
		return name + " isn't connected on the host"
	case HostNoJoin:
		return "Join a channel on " + name + " from the host"
	case HostHasChild:
		return name + " is a bouncer with networks open · do it on the host"
	}
	return "The host refused to " + verb + " " + name
}

// HostRows lays a report out in this computer's time zone. A row starts with
// its time when it has one.
func HostRows(reply relayapi.HostReply) []string {
	rows := make([]string, 0, len(reply.Rows))
	for _, row := range reply.Rows {
		text := scripthost.Clean(row.Text)
		if at := row.At.Local(); !row.At.IsZero() {
			layout := "15:04:05"
			if at.Format(time.DateOnly) != time.Now().Format(time.DateOnly) {
				layout = "Jan 2 15:04:05"
			}
			text = at.Format(layout) + "  " + text
		}
		rows = append(rows, text)
	}
	return rows
}
