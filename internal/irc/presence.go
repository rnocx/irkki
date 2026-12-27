package irc

import (
	"errors"
	"strconv"
	"strings"
)

// Monitor retains desired private contacts until ISUPPORT and registration are
// ready. Calls are deduplicated and the server's advertised limit is respected.
func (c *Client) Monitor(nick string, enabled bool) error {
	if !token(nick) || strings.ContainsAny(nick, ",#&!+*") {
		return errors.New("invalid monitor nickname")
	}
	c.capMu.Lock()
	defer c.capMu.Unlock()
	if c.monitored == nil {
		c.monitored = map[string]string{}
	}
	if c.monitorSent == nil {
		c.monitorSent = map[string]bool{}
	}
	key := strings.ToLower(nick)
	if !enabled {
		delete(c.monitored, key)
		if c.monitorSent[key] {
			delete(c.monitorSent, key)
			if err := c.write("MONITOR - " + nick); err != nil {
				return err
			}
			return c.flushMonitorLocked()
		}
		return nil
	}
	if len(c.monitored) >= 256 && c.monitored[key] == "" {
		return errors.New("Irkki monitor limit reached (256)")
	}
	c.monitored[key] = nick
	return c.flushMonitorLocked()
}
func (c *Client) flushMonitor() error {
	c.capMu.Lock()
	defer c.capMu.Unlock()
	return c.flushMonitorLocked()
}
func (c *Client) flushMonitorLocked() error {
	if !c.monitorSupported || !c.monitorReady {
		return nil
	}
	if c.monitorSent == nil {
		c.monitorSent = map[string]bool{}
	}
	for key, nick := range c.monitored {
		if c.monitorSent[key] {
			continue
		}
		if c.monitorLimit >= 0 && len(c.monitorSent) >= c.monitorLimit {
			return errors.New("server MONITOR list is full")
		}
		if err := c.write("MONITOR + " + nick); err != nil {
			return err
		}
		c.monitorSent[key] = true
	}
	return nil
}

func (r *Roster) remember(nick string, update func(*UserInfo)) {
	if !token(nick) || strings.Contains(nick, ",") {
		return
	}
	if r.people == nil {
		r.people = map[string]UserInfo{}
	}
	if _, ok := r.people[r.key(nick)]; !ok {
		if len(r.people) >= 10000 {
			return
		}
		info, _ := r.Info(nick)
		r.people[r.key(nick)] = info
	}
	r.updateUser(nick, update)
}
func (r *Roster) presenceMessage(m Message) {
	p := m.Params
	switch m.Command {
	case "730", "731":
		if len(p) < 2 {
			return
		}
		for _, mask := range strings.Split(p[1], ",") {
			nick, host, found := strings.Cut(mask, "!")
			r.remember(nick, func(info *UserInfo) {
				info.OnlineKnown = true
				info.Online = m.Command == "730"
				if found {
					info.User, info.Host, _ = strings.Cut(host, "@")
				}
			})
		}
	case "311":
		if len(p) >= 6 {
			r.remember(p[1], func(i *UserInfo) {
				i.User, i.Host, i.RealName = p[2], p[3], p[5]
				i.OnlineKnown = true
				i.Online = true
				i.AwayKnown = true
				i.Away = false
				i.AwayMessage = ""
			})
		}
	case "312":
		if len(p) >= 3 {
			r.remember(p[1], func(i *UserInfo) { i.Server = p[2] })
		}
	case "330":
		if len(p) >= 3 {
			r.remember(p[1], func(i *UserInfo) { i.Account = p[2]; i.AccountKnown = true })
		}
	case "301":
		if len(p) >= 3 {
			r.remember(p[1], func(i *UserInfo) { i.Away = true; i.AwayKnown = true; i.AwayMessage = p[2] })
		}
	case "317":
		if len(p) >= 4 {
			r.remember(p[1], func(i *UserInfo) {
				var err error
				i.IdleSeconds, err = strconv.ParseInt(p[2], 10, 64)
				i.IdleKnown = err == nil && i.IdleSeconds >= 0
				i.Signon, _ = strconv.ParseInt(p[3], 10, 64)
			})
		}
	case "671":
		if len(p) >= 2 {
			r.remember(p[1], func(i *UserInfo) { i.Secure = true })
		}
	case "354": // Our WHOX token: token, channel, user, host, nick, flags, account.
		if len(p) >= 8 && p[1] == "152" {
			r.remember(p[5], func(i *UserInfo) {
				i.User, i.Host = p[3], p[4]
				i.Account = p[7]
				if i.Account == "0" || i.Account == "*" {
					i.Account = ""
				}
				i.AccountKnown = true
				i.AwayKnown = true
				i.Away = strings.Contains(p[6], "G")
				i.OnlineKnown = true
				i.Online = true
			})
		}
	case "QUIT":
		r.updateUser(m.Nick(), func(i *UserInfo) { i.OnlineKnown = true; i.Online = false })
	}
}

func (c *Client) hasWHOX() bool { c.capMu.RLock(); defer c.capMu.RUnlock(); return c.whox }

// RememberWhois updates the identity cache and any existing shared memberships.
func (r *Roster) RememberWhois(nick string, info UserInfo) {
	r.remember(nick, func(old *UserInfo) {
		if info.User == "" {
			info.User = old.User
		}
		if info.Host == "" {
			info.Host = old.Host
		}
		if info.RealName == "" {
			info.RealName = old.RealName
		}
		if info.Server == "" {
			info.Server = old.Server
		}
		if !info.AccountKnown {
			info.Account, info.AccountKnown = old.Account, old.AccountKnown
		}
		if !info.AwayKnown {
			info.Away, info.AwayKnown, info.AwayMessage = old.Away, old.AwayKnown, old.AwayMessage
		}
		info.Secure = info.Secure || old.Secure
		*old = info
	})
}
