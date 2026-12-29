package webbridge

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Send is literal channel text. No raw command or backend address crosses
// this boundary. Target changes when a channel is rebound or reconnects.
type Send struct {
	Network, Buffer, Target uint64
	Text, Peer              string
	Action, Confirmed       bool
}

type Sender interface {
	Send(context.Context, Send) error
}

var (
	ErrTarget   = errors.New("channel is no longer writable")
	ErrText     = errors.New("invalid channel message")
	ErrConfirm  = errors.New("long message needs confirmation")
	ErrDelivery = errors.New("delivery uncertain")
)

func (m Send) Valid() bool {
	body := strings.TrimSpace(m.Text)
	return (m.Peer == "" || (!m.Action && queryName.MatchString(m.Peer))) && m.Network != 0 && m.Buffer != 0 && m.Target != 0 && body != "" &&
		!strings.HasPrefix(body, "/") && len(m.Text) <= 4096 && utf8.ValidString(m.Text) &&
		!strings.ContainsFunc(m.Text, unicode.IsControl) && !strings.ContainsAny(m.Text, "\u2028\u2029")
}
