package ui

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"github.com/rnocx/irkki/internal/irc"
)

func (v *view) sendChatCommand(cmd inputCommand, original, origin string, approved bool) {
	parts := []string{cmd.Text}
	action := cmd.Name == "me"
	if splitter, ok := v.client.(interface {
		ChatParts(string, string, bool) ([]string, error)
	}); ok {
		var err error
		parts, err = splitter.ChatParts(cmd.Target, cmd.Text, action)
		if err != nil {
			dialog.ShowError(err, v.w)
			return
		}
	}
	if len(parts) > irc.ConfirmChatParts && !approved {
		client, generation := v.client, v.generation
		dialog.ShowConfirm("Long message", fmt.Sprintf("Send this message to %s as %d parts?", cmd.Target, len(parts)), func(ok bool) {
			if !ok {
				return
			}
			if v.client != client || v.generation != generation {
				dialog.ShowInformation("Destination changed", "Message not sent. Review the connection and try again.", v.w)
				return
			}
			v.sendChatCommand(cmd, original, origin, true)
		}, v.w)
		return
	}
	if cmd.Name == "msg" {
		v.ensureBuffer(cmd.Target, false)
	}
	v.addPendingChat(cmd.Target, parts, action)
	v.performChat(func(c chatClient) error {
	// The line is already on screen, so clear the input now instead of after
	// the network round trip. A failed send puts the text back.
	v.finishInput(origin, original)
		for _, part := range parts {
			if _, err := c.SendChat(cmd.Target, part, action); err != nil {
				return err
			}
		}
		return nil
	}, nil, func() {
		for _, part := range parts {
			v.markPendingFailed(cmd.Target, part, action)
		}
	})
		v.restoreInput(origin, original)
}

// addPendingChat shows lines you just sent, before the server confirms them.
// restoreInput puts back text that was cleared when its send started and then
// failed. Anything typed since wins, so a new draft is never overwritten.
func (v *view) restoreInput(origin, text string) {
	if v.target == origin && v.input.Text == "" {
		v.input.setTextAtEnd(text)
	}
}

// The server's echo (or the timeout) settles each one.
func (v *view) addPendingChat(target string, parts []string, action bool) {
	if v.pendingEchoes == nil {
		v.pendingEchoes = map[string][]pendingEcho{}
	}
	for _, part := range parts {
		created := time.Now()
		v.pendingEchoes[target] = append(v.pendingEchoes[target], pendingEcho{target: target, text: part, action: action, lineID: v.nextID + 1, created: created})
		v.addLine(target, chatLine{Author: v.nick, Text: part, Action: action, At: created}, false)
		time.AfterFunc(10*time.Second, func() { fyne.Do(func() { v.expirePending(target, part, action, created) }) })
	}
	v.renderLines()
}
