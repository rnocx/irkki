//go:build cgo && !ci

package gioui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/session"
	"github.com/rnocx/irkki/internal/version"
)

func commandNames() []string {
	names := command.Names(false)
	sort.Strings(names)
	return names
}

func sortMentions(m []mentionLine) {
	sort.SliceStable(m, func(i, j int) bool { return m[i].entry.At.Before(m[j].entry.At) })
}

// localNotice writes a note into the current buffer (Server for Mentions).
func (a *App) localNotice(text string) {
	n, _ := a.currentBuffer()
	if n == nil {
		if len(a.networks()) == 0 {
			a.showNotice("Not connected", text)
			return
		}
		n = a.networks()[0]
		a.notice = nil
		n.Notice("Server", text)
		return
	}
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		n.Notice(a.sel.name, l)
	}
}

// submit handles a line typed in the input box: chat text or a slash command.
// Caller holds a.mgr.
func (a *App) submit(text string) {
	text = strings.TrimRight(text, "\r\n")
	if strings.TrimSpace(text) == "" {
		return
	}
	if n, _ := a.currentBuffer(); n != nil {
		v := n.view(a.sel.name)
		if len(v.history) == 0 || v.history[len(v.history)-1] != text {
			v.history = append(v.history, text)
		}
		v.histIdx, v.histScratch, v.draft = -1, "", ""
	}
	a.comp.reset()
	inv := command.Parse(text)
	if inv.Name == "" {
		if inv.Literal {
			text = text[1:]
		}
		a.sendChat(text, false)
		return
	}
	if spec, ok := command.Lookup(inv.Name); ok {
		if err := spec.Check(inv); err != nil {
			a.localNotice(err.Error())
			return
		}
	}
	a.runCommand(inv)
}

func (a *App) sendChat(text string, action bool) {
	n, _ := a.currentBuffer()
	if n == nil || a.sel.name == "Server" {
		a.localNotice("Select a channel or conversation first.")
		return
	}
	a.sendTo(n, a.sel.name, text, action)
}

// sendTo sends a chat line and, when the server will not echo it back, shows
// it locally. The write happens off the UI goroutine.
func (a *App) sendTo(n *network, target, text string, action bool) {
	if n.Client == nil || !n.Ready {
		n.Notice(target, "Not connected.")
		return
	}
	c, gen := n.Client, n.Gen
	go func() {
		echo, err := c.SendChat(target, text, action)
		a.update(func() {
			if n.Gen != gen {
				return
			}
			if err != nil {
				n.Notice(target, "Cannot send: "+err.Error())
				return
			}
			if echo {
				return // the server's echo is the authoritative copy
			}
			line := "<" + n.State.Nick + "> " + text
			if action {
				line = "* " + n.State.Nick + " " + text
			}
			n.State.Buffer(target).Add(core.Entry{Text: line, At: time.Now()})
			if a.sel.net == n && n.State.Roster.Same(a.sel.name, target) {
				a.markSelectedRead()
			}
		})
	}()
}

// do runs an IRC call off the UI goroutine and reports an error as a notice.
func (a *App) do(n *network, fn func(c session.Client) error) {
	if n == nil || n.Client == nil || !n.Ready {
		a.localNotice("Not connected.")
		return
	}
	c, gen, buf := n.Client, n.Gen, a.sel.name
	go func() {
		if err := fn(c); err != nil {
			a.update(func() {
				if n.Gen == gen {
					n.Notice(buf, err.Error())
				}
			})
		}
	}()
}

func (a *App) runCommand(inv command.Invocation) {
	n, _ := a.currentBuffer()
	rest, fields := inv.Rest, inv.Fields
	switch inv.Name {
	case "/help":
		if len(fields) == 1 {
			if d, ok := command.Detail(fields[0]); ok {
				a.localNotice(d)
			} else {
				a.localNotice("Unknown command " + fields[0])
			}
			return
		}
		a.localNotice(command.HelpGrouped(false))
	case "/clear":
		if n != nil {
			b := n.State.Buffer(a.sel.name)
			b.Entries, b.Lines = nil, nil
			b.Unread, b.Highlights = 0, 0
		}
	case "/close":
		a.closeBuffer()
	case "/mentions":
		a.selectBuffer(nil, "")
	case "/events":
		on, ok := core.ParseToggle(rest, a.showEvents)
		if !ok {
			a.localNotice("Usage: /events [on|off]")
			return
		}
		a.showEvents = on
	case "/version":
		a.localNotice(version.Get().String())
	case "/connect":
		a.openConnect("")
	case "/disconnect":
		if n != nil {
			a.disconnect(n)
		}
	case "/reconnect":
		if n != nil {
			a.connectProfile(n.Profile, n.Secret)
		}
	case "/join":
		if n == nil {
			a.localNotice("Select a network first.")
			return
		}
		n.Closed.Reopen(n.State.Roster, fields[0])
		n.JoinFocus = fields[0]
		key := ""
		if len(fields) > 1 {
			key = fields[1]
		}
		a.do(n, func(c session.Client) error { return c.JoinKey(fields[0], key) })
	case "/part":
		if n == nil {
			return
		}
		channel, reason := a.sel.name, rest
		if len(fields) > 0 && isChannel(fields[0]) {
			channel = fields[0]
			reason = strings.TrimSpace(strings.TrimPrefix(rest, fields[0]))
		}
		a.do(n, func(c session.Client) error { return c.Part(channel, reason) })
	case "/query", "/msg":
		if n == nil {
			a.localNotice("Select a network first.")
			return
		}
		target := fields[0]
		n.Closed.Reopen(n.State.Roster, target)
		n.State.Buffer(target)
		a.selectBuffer(n, target)
		if inv.Name == "/msg" {
			a.sendTo(n, target, strings.TrimSpace(strings.TrimPrefix(rest, target)), false)
		}
	case "/me":
		a.sendChat(rest, true)
	case "/nick":
		a.do(n, func(c session.Client) error { return c.Nick(fields[0]) })
	case "/whois":
		a.do(n, func(c session.Client) error { return c.Whois(fields[0]) })
	case "/list":
		a.do(n, func(c session.Client) error { return c.List() })
	case "/topic":
		if n == nil || !isChannel(a.sel.name) {
			a.localNotice("Select a channel first.")
			return
		}
		channel := a.sel.name
		switch rest {
		case "":
			a.do(n, func(c session.Client) error { return c.Topic(channel) })
		case "-":
			a.do(n, func(c session.Client) error { return c.SetTopic(channel, "") })
		default:
			a.do(n, func(c session.Client) error { return c.SetTopic(channel, rest) })
		}
	case "/op", "/deop", "/voice", "/devoice", "/kick", "/ban", "/unban", "/ctcp":
		action, _, err := irc.ParseTool(a.sel.name, inv.Normalized())
		if err != nil {
			a.localNotice(err.Error())
			return
		}
		a.do(n, func(c session.Client) error { return c.Tool(action) })
	default:
		if spec, ok := command.Lookup(inv.Name); ok && spec.Where&command.GUI != 0 {
			a.localNotice(fmt.Sprintf("%s is not yet available in the Gio client.", inv.Name))
			return
		}
		a.localNotice(fmt.Sprintf("Unknown command %s. Type /help for the list.", inv.Name))
	}
}
