package relayapi

import "time"

const (
	prefix   = "/api/v1/"
	origin   = "https://relay.irkki.invalid"
	maxState = 8 << 20
)

type Member struct {
	Nick   string `json:"nick"`
	Prefix string `json:"prefix"`
}

type login struct {
	Token string `json:"token"`
}
type notice struct {
	Revision uint64 `json:"revision"`
}
type State struct {
	Epoch    string   `json:"epoch"`
	Revision uint64   `json:"revision"`
	Buffers  []Buffer `json:"buffers"`
}
type Buffer struct {
	Network uint64   `json:"network"`
	Group   uint64   `json:"group"`
	ID      uint64   `json:"id"`
	Target  uint64   `json:"target"`
	Server  string   `json:"server"`
	Name    string   `json:"name"`
	Nick    string   `json:"nick"`
	Topic   string   `json:"topic"`
	Members []Member `json:"members"`
	Lines   []Line   `json:"lines"`
}
type Line struct {
	At         time.Time `json:"at"`
	Text       string    `json:"text"`
	Highlight  bool      `json:"highlight,omitempty"`
	Unread     bool      `json:"unread,omitempty"`
	Mode       bool      `json:"mode,omitempty"`
	Membership bool      `json:"membership,omitempty"`
}
type Message struct {
	Network uint64 `json:"network"`
	Buffer  uint64 `json:"buffer"`
	Target  uint64 `json:"target"`
	Text    string `json:"text"`
}
