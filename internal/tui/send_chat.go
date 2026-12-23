package tui

import (
	"fmt"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/share"
	"github.com/rivo/tview"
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
	for _, part := range parts {
		id := a.queuePending(n, target, part, action)
		line := "<" + n.ownNick(target) + "> " + part
		if action {
			line = "* " + n.ownNick(target) + " " + part
		}
		n.state.Buffer(target).Add(core.Entry{ID: id, Text: line, At: time.Now(), Live: true, Lock: outgoingLock(client, target)})
	}
	a.sentTo(selection{n, target}, gen)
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
					a.message(err.Error())
				})
				return
			}
		}
	}()
}
