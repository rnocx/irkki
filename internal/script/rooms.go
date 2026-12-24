package script

import (
	"strconv"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

const (
	maxChannelName = 50
	maxNickName    = 32
	maxJoinKey     = 64
	maxReason      = 300
)

// netByName finds a network in the snapshot, ignoring case.
func (s *Script) netByName(name string) *NetContext {
	c := s.ctx()
	if c == nil {
		return nil
	}
	for i := range c.Networks {
		if strings.EqualFold(c.Networks[i].Name, name) {
			return &c.Networks[i]
		}
	}
	return nil
}

// info returns what the snapshot knows about a buffer, or false when the
// network or buffer is missing.
func (s *Script) info(network, name string) (BufferInfo, bool) {
	n := s.netByName(network)
	if n == nil {
		return BufferInfo{}, false
	}
	for _, b := range n.Buffers {
		if strings.EqualFold(b, name) {
			return n.Info[b], true
		}
	}
	return BufferInfo{}, false
}

// apiMembers implements irkki.members(buffer): a list of {nick, prefix, away}
// for a channel, in the order the client lists them. A buffer that is not a
// channel, or is not there, gives an empty list.
func (s *Script) apiMembers(L *lua.LState) int {
	network, name := s.bufferArg(L, 1)
	t := L.NewTable()
	if info, ok := s.info(network, name); ok {
		for _, m := range info.Members {
			e := L.CreateTable(0, 3)
			e.RawSetString("nick", lua.LString(m.Nick))
			e.RawSetString("prefix", lua.LString(m.Prefix))
			e.RawSetString("away", lua.LBool(m.Away))
			t.Append(e)
		}
	}
	L.Push(t)
	return 1
}

// apiTopic implements irkki.topic(buffer): the topic as the client last saw
// it, or nil when there is none.
func (s *Script) apiTopic(L *lua.LState) int {
	network, name := s.bufferArg(L, 1)
	if info, ok := s.info(network, name); ok && info.Topic != "" {
		L.Push(lua.LString(info.Topic))
	} else {
		L.Push(lua.LNil)
	}
	return 1
}

// apiUnread implements irkki.unread(buffer): {unread, highlights}, or nil for a
// buffer that does not exist.
func (s *Script) apiUnread(L *lua.LState) int {
	network, name := s.bufferArg(L, 1)
	info, ok := s.info(network, name)
	if !ok {
		L.Push(lua.LNil)
		return 1
	}
	t := L.CreateTable(0, 2)
	t.RawSetString("unread", lua.LNumber(info.Unread))
	t.RawSetString("highlights", lua.LNumber(info.Highlights))
	L.Push(t)
	return 1
}

// optNetwork reads an optional network name at argument n and falls back to the
// selected network. It raises when the network is not in the snapshot.
func (s *Script) optNetwork(L *lua.LState, n int) *NetContext {
	var net *NetContext
	if L.GetTop() >= n && L.Get(n) != lua.LNil {
		net = s.netByName(L.CheckString(n))
	} else {
		net = s.ctx().Current()
	}
	if net == nil {
		L.RaiseError("no such network")
	}
	return net
}

// apiIsAway implements irkki.is_away([network]).
func (s *Script) apiIsAway(L *lua.LState) int {
	L.Push(lua.LBool(s.optNetwork(L, 1).Away))
	return 1
}

// apiIsConnected implements irkki.is_connected([network]).
func (s *Script) apiIsConnected(L *lua.LState) int {
	L.Push(lua.LBool(s.optNetwork(L, 1).Connected))
	return 1
}

// rooms returns the frontend's room hooks after the permission check.
func (s *Script) rooms(L *lua.LState, fn string) Rooms {
	if !s.granted(PermControl) {
		L.RaiseError("irkki.%s needs the %q permission", fn, PermControl)
	}
	r, ok := s.host.(Rooms)
	if !ok {
		L.RaiseError("irkki.%s is not available in this client", fn)
	}
	return r
}

// plainArg checks a string for the characters that would end an IRC line or
// start another one, and caps its length.
func plainArg(L *lua.LState, n int, what string, max int) string {
	v := L.CheckString(n)
	if len(v) > max || strings.ContainsAny(v, "\r\n\x00") {
		L.ArgError(n, what+" must be one line of at most "+strconv.Itoa(max)+" bytes")
	}
	return v
}

func isChannelName(name string) bool {
	if name == "" || len(name) > maxChannelName || !strings.ContainsRune("#&+!", rune(name[0])) {
		return false
	}
	for _, r := range name {
		if r < 0x21 || r == 0x7f || r == ',' {
			return false
		}
	}
	return true
}

func isNickName(name string) bool {
	if name == "" || len(name) > maxNickName || strings.ContainsRune("#&+!$:", rune(name[0])) {
		return false
	}
	for _, r := range name {
		if r < 0x21 || r == 0x7f || strings.ContainsRune(",!@*?", r) {
			return false
		}
	}
	return true
}

// roomNetwork returns the name of the network a room call is about. The
// network has to be known to the client already.
func (s *Script) roomNetwork(L *lua.LState, network string) string {
	n := s.netByName(network)
	if n == nil {
		L.RaiseError("no such network: %s", network)
	}
	return n.Name
}

func (s *Script) roomRate(L *lua.LState) {
	if !s.allowSend() {
		L.RaiseError("calling too fast (limit %d, then one per second)", sendBurst)
	}
}

// apiJoin implements irkki.join(channel, key): channel is a name for the
// selected network or a {network, name} table.
func (s *Script) apiJoin(L *lua.LState) int {
	r := s.rooms(L, "join")
	network, name := s.bufferArg(L, 1)
	if !isChannelName(name) {
		L.ArgError(1, "not a channel name")
	}
	key := ""
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		key = plainArg(L, 2, "key", maxJoinKey)
		if strings.ContainsAny(key, " ,") {
			L.ArgError(2, "key cannot hold spaces or commas")
		}
	}
	network = s.roomNetwork(L, network)
	s.roomRate(L)
	r.Join(network, name, key)
	return 0
}

// apiPart implements irkki.part(channel, reason) for a channel the client has
// a buffer for.
func (s *Script) apiPart(L *lua.LState) int {
	r := s.rooms(L, "part")
	network, name := s.bufferArg(L, 1)
	if !isChannelName(name) {
		L.ArgError(1, "not a channel name")
	}
	reason := ""
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		reason = plainArg(L, 2, "reason", maxReason)
	}
	network = s.roomNetwork(L, network)
	if !s.hasBuffer(network, name) {
		L.RaiseError("no such buffer: %s %s", network, name)
	}
	s.roomRate(L)
	r.Part(network, name, reason)
	return 0
}

// apiQuery implements irkki.query(nick): open a conversation with someone and
// show it. nick is a name for the selected network or a {network, name} table.
func (s *Script) apiQuery(L *lua.LState) int {
	r := s.rooms(L, "query")
	network, nick := s.bufferArg(L, 1)
	if !isNickName(nick) {
		L.ArgError(1, "not a nickname")
	}
	network = s.roomNetwork(L, network)
	s.roomRate(L)
	r.Query(network, nick)
	return 0
}

// apiAway implements irkki.away(reason, network). An empty reason clears the
// away state. The network defaults to the selected one.
func (s *Script) apiAway(L *lua.LState) int {
	r := s.rooms(L, "away")
	reason := plainArg(L, 1, "reason", maxReason)
	net := s.optNetwork(L, 2)
	s.roomRate(L)
	r.Away(net.Name, reason)
	return 0
}
