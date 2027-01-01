package relayapi

import (
	"encoding/json"
	"time"
)

const (
	repliesHeader  = "X-Irkki-Replies"
	repliesVersion = "v1"
	maxReplies     = 100
	// A guest sends statusHeader to get server buffers. Older guests would show
	// them as channels.
	statusHeader  = "X-Irkki-Status"
	statusVersion = "status-v1"
	// A guest sends hostHeader to get the host's Irkki window. One that only
	// knows server buffers would run /relay typed there on its own computer.
	hostHeader = "X-Irkki-Host"
	prefix     = "/api/v1/"
	origin     = "https://relay.irkki.invalid"
	maxState   = 8 << 20
)

type Member struct {
	Nick   string `json:"nick"`
	Prefix string `json:"prefix"`
}

type login struct {
	Capabilities []string `json:"capabilities,omitempty"`
	Token        string   `json:"token"`
}
type notice struct {
	Page         json.RawMessage   `json:"page,omitempty"`
	TooLarge     bool              `json:"too_large,omitempty"`
	Replay       map[uint64][]Line `json:"replay,omitempty"`
	Initial      *State            `json:"initial,omitempty"`
	Delta        *delta            `json:"delta,omitempty"`
	Disconnected bool              `json:"disconnected,omitempty"`
	Revision     uint64            `json:"revision"`
}
type State struct {
	Epoch    string   `json:"epoch"`
	Revision uint64   `json:"revision"`
	Buffers  []Buffer `json:"buffers"`
}
type operation struct {
	Network uint64 `json:"network"`
	Buffer  uint64 `json:"buffer"`
	Target  uint64 `json:"target"`
	Name    string `json:"name,omitempty"`
	Args    string `json:"args,omitempty"`
}
type Buffer struct {
	Private    bool     `json:"private,omitempty"`
	Status     bool     `json:"status,omitempty"`
	Host       bool     `json:"host,omitempty"` // the host's Irkki window
	ReadTarget uint64   `json:"read_target,omitempty"`
	HasOlder   bool     `json:"has_older,omitempty"`
	Network    uint64   `json:"network"`
	Group      uint64   `json:"group"`
	ID         uint64   `json:"id"`
	Target     uint64   `json:"target"`
	Close      uint64   `json:"close,omitempty"` // for /close where Target is 0
	Server     string   `json:"server"`
	Name       string   `json:"name"`
	Nick       string   `json:"nick"`
	Topic      string   `json:"topic"`
	Members    []Member `json:"members"`
	Lines      []Line   `json:"lines"`
	Typing     string   `json:"typing,omitempty"`
}
type Line struct {
	Cursor     uint64    `json:"cursor,omitempty"`
	At         time.Time `json:"at"`
	Text       string    `json:"text"`
	Lock       string    `json:"lock,omitempty"`
	Playback   bool      `json:"playback,omitempty"`
	Highlight  bool      `json:"highlight,omitempty"`
	Unread     bool      `json:"unread,omitempty"`
	Mode       bool      `json:"mode,omitempty"`
	Membership bool      `json:"membership,omitempty"`
	MOTD       bool      `json:"motd,omitempty"`
}
type Message struct {
	Peer    string `json:"peer,omitempty"`
	Action  bool   `json:"action,omitempty"`
	Network uint64 `json:"network"`
	Buffer  uint64 `json:"buffer"`
	Target  uint64 `json:"target"`
	Text    string `json:"text"`
	// Confirmed approves a long message. Older hosts reject the field, so it
	// is sent only after a codeConfirm refusal.
	Confirmed bool   `json:"confirmed,omitempty"`
	Close     uint64 `json:"-"`
}

// failure says why a send or command got a 409. Older hosts leave the body
// empty.
type failure struct {
	Code string `json:"code"`
}

const (
	codeStale   = "stale_target"
	codeInvalid = "invalid"
	codeConfirm = "confirm"
	codeUnknown = "delivery_unknown"
)

// Host reports let a guest ask about the host's relay. The capability is named
// briefly because older guests cap the login reply.
const (
	hostVersion = "host-v1"
	maxHostRows = 128
	maxHostRow  = 256
)

// A guest that may look after the host can also list its saved networks and
// connect or disconnect them. IDs are meaningful only to this listener.
const netsVersion = "nets-v1"

// The same guest may add, edit and remove saved servers.
const serversVersion = "srv-v1"

// Hosts that name this also add bouncer, WeeChat and Injected servers.
const serverTypesVersion = "srv-v2"

// Hosts that name this also show, pin and unpin a saved server's certificate.
const certVersion = "cert-v1"

// The most names of a certificate that go into a reply.
const maxCertNames = 16

// HostCertificate is what the host's handshake with one of its servers showed.
// Code is set instead when there is nothing to show.
type HostCertificate struct {
	Code      string    `json:"code,omitempty"`
	Server    string    `json:"server,omitempty"`
	Subject   string    `json:"subject,omitempty"`
	Issuer    string    `json:"issuer,omitempty"`
	Names     []string  `json:"names,omitempty"`
	NotBefore time.Time `json:"not_before,omitzero"`
	NotAfter  time.Time `json:"not_after,omitzero"`
	SHA256    string    `json:"sha256,omitempty"`
	// Problems holds fixed codes, never the certificate's or an error's text.
	Problems []string `json:"problems,omitempty"`
	Pinned   string   `json:"pinned,omitempty"`
	// Offer names this showing. A pin has to quote it.
	Offer string `json:"offer,omitempty"`
}

// HostPin asks about one server's certificate. Offer and SHA256 are for a pin.
type HostPin struct {
	ID     string `json:"id"`
	Offer  string `json:"offer,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// ServerVerbs change the host's list of saved servers.
var ServerVerbs = []string{"add", "edit", "remove"}

// HostServer is a change to one saved server. A missing field is left alone.
type HostServer struct {
	ID       string    `json:"id,omitempty"`
	Type     string    `json:"type,omitempty"`
	Name     *string   `json:"name,omitempty"`
	Address  *string   `json:"address,omitempty"`
	Nick     *string   `json:"nick,omitempty"`
	Account  *string   `json:"account,omitempty"`
	Password *string   `json:"password,omitempty"`
	Join     *[]string `json:"join,omitempty"`
}

// HostVerbs change one of the host's networks.
var HostVerbs = []string{"connect", "disconnect", "reconnect", "join"}

type HostNet struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
	// Network is the one in the guest's buffer list, while the network is open.
	// Names alone can't tell it apart from a server inside another connection.
	Network uint64 `json:"network,omitempty"`
}

type HostNets struct {
	Networks []HostNet `json:"networks"`
}

type HostChange struct {
	ID string `json:"id"`
	// Channel is for join, which works before the network has any channel to
	// carry a command.
	Channel string `json:"channel,omitempty"`
}

// HostChanged carries no code when the change is under way.
type HostChanged struct {
	Code string `json:"code,omitempty"`
}

// HostReports are the reports a guest can ask for.
var HostReports = []string{"status", "clients", "logins", "list"}

type HostRow struct {
	At   time.Time `json:"at,omitzero"`
	Text string    `json:"text"`
}

type HostReply struct {
	Title string    `json:"title"`
	Rows  []HostRow `json:"rows"`
}
