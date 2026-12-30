package irc

import (
	"cmp"
	"slices"
	"strings"
)

// Roster tracks channel membership on the caller's goroutine. NAMES replies can
// span multiple messages; tombstones prevent late chunks resurrecting departures.
type UserInfo struct {
	Channels                                   string
	Account, RealName, User, Host, AwayMessage string
	Away, AwayKnown, AccountKnown              bool
	Online, OnlineKnown, Secure                bool
	IdleKnown                                  bool
	Server                                     string
	IdleSeconds, Signon                        int64
}
type Member struct {
	NickColor, PrefixColor string
	Nick, Prefix           string
	UserInfo
}
type membership struct {
	nick  string
	modes map[byte]bool
	info  UserInfo
}
type channelMembers struct {
	ordered []Member
	flags   string
	users   map[string]*membership
	loading bool
	removed map[string]bool
	renamed map[string]string
}
type Roster struct {
	people                                  map[string]UserInfo
	channels                                map[string]*channelMembers
	prefixModes, prefixSymbols, caseMapping string
	channelModes                            []string
}

func NewRoster() *Roster {
	return &Roster{people: map[string]UserInfo{}, channels: map[string]*channelMembers{}, prefixModes: "ov", prefixSymbols: "@+", caseMapping: "rfc1459", channelModes: []string{"beI", "k", "l", "imnpst"}}
}

// The mappings are immutable. Select one per lookup so a new 005 reply
// takes effect without caching a previous server's case mapping.
var (
	strictRFC1459 = strings.NewReplacer("[", "{", "]", "}", "\\", "|")
	fullRFC1459   = strings.NewReplacer("[", "{", "]", "}", "\\", "|", "^", "~")
)

func (r *Roster) key(s string) string {
	s = strings.ToLower(s)
	switch r.caseMapping {
	case "ascii":
		return s
	case "strict-rfc1459":
		return strictRFC1459.Replace(s)
	default:
		return fullRFC1459.Replace(s)
	}
}

// Fold applies the server-advertised nickname/channel case mapping.
func (r *Roster) Fold(s string) string    { return r.key(s) }
func (r *Roster) Same(a, b string) bool   { return r.key(a) == r.key(b) }
func (r *Roster) Has(channel string) bool { return r.channels[r.key(channel)] != nil }
func (r *Roster) Loading(channel string) bool {
	c := r.channels[r.key(channel)]
	return c != nil && c.loading
}
func (r *Roster) add(c *channelMembers, nick string, modes map[byte]bool) {
	key := r.key(nick)
	if nick == "" || c.removed[key] {
		return
	}
	u := c.users[key]
	if u == nil {
		u = &membership{nick: nick, modes: map[byte]bool{}}
		// Preserve known identity when someone joins another shared channel.
		for _, shared := range r.channels {
			if peer := shared.users[key]; peer != nil {
				u.info = peer.info
				break
			}
		}
		c.users[key] = u
	}
	for m := range modes {
		u.modes[m] = true
	}
}
func (r *Roster) remove(c *channelMembers, nick string) {
	key := r.key(nick)
	delete(c.users, key)
	if c.loading {
		c.removed[key] = true
	}
}

// Prefix returns a member's status symbols in a channel, highest first, or ""
// when they have none or are not listed.
func (r *Roster) Prefix(channel, nick string) string {
	c := r.channels[r.key(channel)]
	if c == nil {
		return ""
	}
	u := c.users[r.key(nick)]
	if u == nil {
		return ""
	}
	return r.symbols(u)
}

func (r *Roster) symbols(u *membership) string {
	p := ""
	for i := 0; i < len(r.prefixModes); i++ {
		if u.modes[r.prefixModes[i]] {
			p += string(r.prefixSymbols[i])
		}
	}
	return p
}

func (r *Roster) Members(channel string) []Member {
	c := r.channels[r.key(channel)]
	if c == nil {
		return nil
	}
	if c.ordered != nil {
		return append([]Member(nil), c.ordered...)
	}
	// Fold once per member and sort small records instead of moving full
	// UserInfo values and folding both names on every comparison.
	type row struct {
		user        *membership
		key, prefix string
		rank        int
	}
	rows := make([]row, 0, len(c.users))
	for _, u := range c.users {
		p := r.symbols(u)
		rank := len(r.prefixSymbols)
		if p != "" {
			rank = strings.IndexByte(r.prefixSymbols, p[0])
		}
		rows = append(rows, row{u, r.key(u.nick), p, rank})
	}
	slices.SortFunc(rows, func(a, b row) int {
		if a.rank != b.rank {
			return cmp.Compare(a.rank, b.rank)
		}
		return strings.Compare(a.key, b.key)
	})
	result := make([]Member, len(rows))
	for i, v := range rows {
		result[i] = Member{Nick: v.user.nick, Prefix: v.prefix, UserInfo: v.user.info}
	}
	return result
}

// Apply accepts parsed server messages. self is the client's current nickname.
func (r *Roster) Apply(m Message, self string) {
	p := m.Params
	defer r.applyIdentity(m)
	switch m.Command {
	case "005":
		for _, s := range p {
			if v, ok := strings.CutPrefix(s, "PREFIX=("); ok {
				modes, symbols, found := strings.Cut(v, ")")
				if found && len(modes) == len(symbols) && len(modes) > 0 {
					r.prefixModes, r.prefixSymbols = modes, symbols
				}
			}
			if v, ok := strings.CutPrefix(s, "CHANMODES="); ok {
				groups := strings.Split(v, ",")
				if len(groups) == 4 {
					r.channelModes = groups
				}
			}
			if v, ok := strings.CutPrefix(s, "CASEMAPPING="); ok && (v == "ascii" || v == "rfc1459" || v == "strict-rfc1459") {
				r.caseMapping = v
			}
		}
	case "JOIN":
		if len(p) < 1 {
			return
		}
		key := r.key(p[0])
		if r.Same(m.Nick(), self) {
			r.channels[key] = &channelMembers{users: map[string]*membership{}, loading: true, removed: map[string]bool{}, renamed: map[string]string{}}
		}
		if c := r.channels[key]; c != nil {
			delete(c.removed, r.key(m.Nick()))
			r.add(c, m.Nick(), nil)
		}
	case "353":
		if len(p) < 4 {
			return
		}
		c := r.channels[r.key(p[len(p)-2])]
		if c == nil {
			return
		}
		for _, entry := range strings.Fields(p[len(p)-1]) {
			modes := map[byte]bool{}
			for len(entry) > 0 {
				idx := strings.IndexByte(r.prefixSymbols, entry[0])
				if idx < 0 {
					break
				}
				modes[r.prefixModes[idx]] = true
				entry = entry[1:]
			}
			nick, _, _ := strings.Cut(entry, "!")
			if renamed := c.renamed[r.key(nick)]; renamed != "" {
				nick = renamed
			}
			r.add(c, nick, modes)
			if _, mask, ok := strings.Cut(entry, "!"); ok {
				user, host, _ := strings.Cut(mask, "@")
				r.updateUser(nick, func(info *UserInfo) {
					if info.User == "" {
						info.User = user
					}
					if info.Host == "" {
						info.Host = host
					}
				})
			}
		}
	case "366":
		if len(p) < 2 {
			return
		}
		if c := r.channels[r.key(p[1])]; c != nil {
			c.loading = false
			c.removed = map[string]bool{}
			c.renamed = map[string]string{}
		}
	case "PART", "KICK":
		if len(p) < 1 {
			return
		}
		nick := m.Nick()
		if m.Command == "KICK" {
			if len(p) < 2 {
				return
			}
			nick = p[1]
		}
		for _, ch := range strings.Split(p[0], ",") {
			key := r.key(ch)
			if r.Same(nick, self) {
				delete(r.channels, key)
			} else if c := r.channels[key]; c != nil {
				r.remove(c, nick)
			}
		}
	case "QUIT":
		for _, c := range r.channels {
			r.remove(c, m.Nick())
		}
	case "NICK":
		if len(p) < 1 {
			return
		}
		for _, c := range r.channels {
			old := c.users[r.key(m.Nick())]
			if c.loading {
				for key, nick := range c.renamed {
					if r.Same(nick, m.Nick()) {
						c.renamed[key] = p[0]
					}
				}
				c.renamed[r.key(m.Nick())] = p[0]
				r.remove(c, m.Nick())
			}
			if old != nil {
				r.remove(c, m.Nick())
				delete(c.removed, r.key(p[0]))
				r.add(c, p[0], old.modes)
				c.users[r.key(p[0])].info = old.info
			}
		}
	case "MODE", "324":
		if m.Command == "324" && len(p) >= 3 {
			p = p[1:]
		}
		if len(p) < 2 {
			return
		}
		c := r.channels[r.key(p[0])]
		if c == nil {
			return
		}
		if m.Command == "324" {
			c.flags = ""
		}
		adding := true
		arg := 2
		for _, mode := range []byte(p[1]) {
			if mode == '+' {
				adding = true
				continue
			}
			if mode == '-' {
				adding = false
				continue
			}
			prefix := strings.IndexByte(r.prefixModes, mode) >= 0
			if !prefix && strings.IndexByte(r.channelModes[3], mode) >= 0 {
				if adding && strings.IndexByte(c.flags, mode) < 0 {
					c.flags += string(mode)
				} else if !adding {
					c.flags = strings.ReplaceAll(c.flags, string(mode), "")
				}
			}
			consumes := prefix || strings.IndexByte(r.channelModes[0]+r.channelModes[1], mode) >= 0 || (adding && strings.IndexByte(r.channelModes[2], mode) >= 0)
			if !consumes {
				continue
			}
			if arg >= len(p) {
				return
			}
			value := p[arg]
			arg++
			if prefix {
				if u := c.users[r.key(value)]; u != nil {
					if adding {
						u.modes[mode] = true
					} else {
						delete(u.modes, mode)
					}
				}
			}
		}
	}
}

// Info returns identity learned from shared channels. Unknown initial account
// and away state remain unknown until extended JOIN, WHO or notifications arrive.
func (r *Roster) Info(nick string) (UserInfo, bool) {
	if info, ok := r.people[r.key(nick)]; ok {
		return info, true
	}
	for _, c := range r.channels {
		if u := c.users[r.key(nick)]; u != nil {
			return u.info, true
		}
	}
	return UserInfo{}, false
}
func (r *Roster) updateUser(nick string, update func(*UserInfo)) {
	if info, ok := r.people[r.key(nick)]; ok {
		update(&info)
		r.people[r.key(nick)] = info
	}
	for _, c := range r.channels {
		if u := c.users[r.key(nick)]; u != nil {
			update(&u.info)
		}
	}
}
func (r *Roster) applyIdentity(m Message) {
	r.presenceMessage(m)
	nick := m.Nick()
	p := m.Params
	if m.Command == "NICK" && len(p) > 0 {
		nick = p[0]
	}
	r.updateUser(nick, func(info *UserInfo) {
		if _, mask, ok := strings.Cut(m.Prefix, "!"); ok {
			info.User, info.Host, _ = strings.Cut(mask, "@")
		}
		if account, ok := m.Tags["account"]; ok {
			info.Account = account
			info.AccountKnown = true
		}
		switch m.Command {
		case "JOIN":
			if len(p) >= 3 {
				info.Account = p[1]
				if info.Account == "*" {
					info.Account = ""
				}
				info.AccountKnown = true
				info.RealName = p[2]
			}
		case "ACCOUNT":
			if len(p) > 0 {
				info.Account = p[0]
				if info.Account == "*" {
					info.Account = ""
				}
				info.AccountKnown = true
			}
		case "AWAY":
			info.AwayKnown = true
			info.Away = len(p) > 0
			info.AwayMessage = ""
			if info.Away {
				info.AwayMessage = p[0]
			}
		case "CHGHOST":
			if len(p) >= 2 {
				info.User, info.Host = p[0], p[1]
			}
		}
	})
	// Standard WHO reply: recipient, channel, user, host, server, nick, flags,
	// then hopcount and real name. Do not resurrect departed members.
	if m.Command == "352" && len(p) >= 8 {
		r.updateUser(p[5], func(info *UserInfo) {
			info.User, info.Host = p[2], p[3]
			info.AwayKnown = true
			info.Away = strings.Contains(p[6], "G")
			if !info.Away {
				info.AwayMessage = ""
			}
			_, info.RealName, _ = strings.Cut(p[7], " ")
		})
	}
}

// ReplaceMembers supplies an authoritative snapshot from a non-IRC backend.
func (r *Roster) ReplaceMembers(channel string, members []Member) {
	c := &channelMembers{users: make(map[string]*membership, len(members)), removed: map[string]bool{}, renamed: map[string]string{}}
	r.channels[r.key(channel)] = c
	// The snapshot supplies identity directly. Only incremental IRC joins
	// need add's search for the same user in other channels.
	for _, member := range members {
		if member.Nick == "" {
			continue
		}
		key := r.key(member.Nick)
		u := c.users[key]
		if u == nil {
			u = &membership{nick: member.Nick, modes: map[byte]bool{}}
			c.users[key] = u
		}
		u.info = member.UserInfo
		for _, p := range []byte(member.Prefix) {
			if i := strings.IndexByte(r.prefixSymbols, p); i >= 0 {
				u.modes[r.prefixModes[i]] = true
			}
		}
	}
}

// ChannelFlags reports observed argument-free modes, never channel keys.
func (r *Roster) ChannelFlags(name string) string {
	if c := r.channels[r.key(name)]; c != nil && c.flags != "" {
		return "+" + c.flags
	}
	return ""
}

// ReplaceOrderedMembers retains plugin-defined ordering and prefix symbols.
func (r *Roster) ReplaceOrderedMembers(channel string, members []Member) {
	r.ReplaceMembers(channel, members)
	r.channels[r.key(channel)].ordered = append([]Member(nil), members...)
}

// ForgetRelayChannel removes a closed or renamed remote roster.
func (r *Roster) ForgetRelayChannel(name string) { delete(r.channels, r.key(name)) }
