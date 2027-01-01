package session

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
)

// A network with the irkki backend is a guest of another Irkki's relay. It gets
// whole windows of the host's buffers rather than protocol events, so it has
// its own engine beside the WeeChat one. Each network the host shares becomes a
// child network here.

const guestBackend = "irkki"

// guest is shared by the relay connection and the networks under it. It lives
// as long as one connection does.
type guest struct {
	owner  *Network
	client *relayapi.Client
	// chats maps the host's buffer IDs, which hold within one epoch, to what
	// shows them here. index finds them by network and folded name, and is
	// rebuilt after a change.
	chats map[uint64]*guestChat
	index map[guestKey]*guestChat
	// The limits already reported on this connection.
	manyNetworks, manyBuffers bool
}

type guestKey struct {
	net  *Network
	name string
}

type guestChat struct {
	net  *Network
	name string
	// host is the name the host gave it, which name may differ from.
	host    string
	binding relay.ID
	// last is the newest row from the host, to leave an unchanged one alone.
	last relayapi.Buffer

	more, expanded, writable, pending bool
	// failed is the cursor whose older lines couldn't be fetched. Scrolling
	// doesn't ask for them again, though /history does.
	failed uint64

	// Shared read state: the boundary of the installed window, the newest one
	// asked for, and whether a request is out.
	readTarget, sent uint64
	reading, queued  bool
}

func (n *Network) dialGuest(ctx context.Context, gen int, p core.Profile, password string) {
	dial, tlsConfig, err := core.Transport(p)
	if err != nil {
		n.failed(gen, &irc.AuthError{Reason: err.Error()})
		return
	}
	cfg := relay.Config{URL: p.Address, Password: password, AllowPlain: p.DisableTLS, TLS: tlsConfig, DialContext: dial}
	client, err := relayapi.Connect(ctx, cfg)
	if err != nil {
		n.failed(gen, err)
		return
	}
	var g *guest
	n.m.Update(func() {
		if n.Gen != gen || ctx.Err() != nil {
			return
		}
		g = &guest{owner: n, client: client, chats: map[uint64]*guestChat{}}
		n.guest = g
		n.Client = &guestClient{client: client, net: n, owns: true}
		n.Ready = true
		n.Diag.Connected(nil)
		n.Retry.Reset()
		n.Status = "Connected · synchronizing " + n.Label()
		n.Notice("Server", "Connected to "+n.Label())
		n.emit("connect")
	})
	if g == nil {
		client.Close()
		return
	}
	events := make(chan relay.Event, 16)
	go func() {
		// Run doesn't close the channel itself.
		client.Run(events)
		close(events)
	}()
	for e := range events {
		var state relayapi.Delivery
		if e.Err == nil {
			// Decoded here, so the window isn't held up by it.
			if e.Response.Type != "irkki-state" || json.Unmarshal(e.Response.Body, &state) != nil {
				continue
			}
		}
		n.m.Update(func() {
			if n.Gen != gen || ctx.Err() != nil {
				return
			}
			if e.Err != nil {
				n.lost(gen, e.Err)
				return
			}
			g.apply(state)
		})
	}
	n.m.Update(func() {
		if n.Gen == gen && ctx.Err() == nil {
			n.lost(gen, errors.New("relay event stream closed"))
		}
	})
}

// chatFor finds the shared chat shown as a buffer of this network.
func (n *Network) chatFor(buffer string) *guestChat {
	g := n.guest
	if g == nil {
		return nil
	}
	if g.index == nil {
		g.index = make(map[guestKey]*guestChat, len(g.chats))
		for _, c := range g.chats {
			g.index[guestKey{c.net, c.net.Fold(c.name)}] = c
		}
	}
	return g.index[guestKey{n, n.Fold(buffer)}]
}
