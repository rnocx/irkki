package tui

import (
	"fmt"
	"time"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/share"
)

func (a *app) sendIRCChat(n *network, target, body string, action, approved bool) {
	client, gen := n.irc, n.generation
	parts, err := client.ChatParts(target, body, action)
	if err != nil {
		a.message(err.Error())
		return
	}
	if len(parts) > irc.ConfirmChatParts && !approved {
		form := tview.NewForm().AddTextView("", fmt.Sprintf("Send this message to %s as %d parts?", clean(target), len(parts)), 54, 2, false, false)
		form.AddButton("Cancel", func() {
			a.dismiss()
			draft := share.LiteralDraft(body)
			if action {
				draft = "/me " + body
			}
			a.input.SetText(draft)
		}).AddButton("Send", func() {
			a.dismiss()
			if n.generation != gen || n.irc != client || !a.selectionExists(selection{n, target}) {
				a.message("The destination changed; message not sent")
				return
			}
			a.sendIRCChat(n, target, body, action, true)
		})
		a.modal("Long message", form)
		return
	}
	a.deliverIRC(n, target, parts, action, nil)
}

// deliverIRC shares pending echoes with the terminal. A browser send must
// leave the terminal scroll position and selection untouched.
func (a *app) deliverIRC(n *network, target string, parts []string, action bool, result chan<- error) {
	client, gen := n.irc, n.generation
	for _, part := range parts {
		id := a.queuePending(n, target, part, action)
		line := "<" + n.ownNick(target) + "> " + part
		if action {
			line = "* " + n.ownNick(target) + " " + part
		}
		n.state.Buffer(target).Add(core.Entry{ID: id, Text: line, At: time.Now(), Live: true, Lock: outgoingLock(client, target)})
	}
	if result == nil {
		a.sentTo(selection{n, target}, gen)
	} else {
		a.render()
	}
	go func() {
		for i, part := range parts {
			echo, err := client.SendChat(target, part, action)
			if err == nil && !echo {
				a.post(func() {
					if n.generation == gen {
						a.confirmPending(n, target, part, action)
					}
				})
			}
			if err != nil {
				a.post(func() {
					if n.generation != gen {
						return
					}
					for _, unsent := range parts[i:] {
						a.failPending(n, target, unsent, action)
					}
					if result == nil {
						a.message(err.Error())
					} else {
						a.render()
					}
				})
				if result != nil {
					result <- err
				}
				return
			}
		}
		if result != nil {
			result <- nil
		}
	}()
}
