package ui

import (
	"errors"
	"fmt"
	"fyne.io/fyne/v2/dialog"
	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/scripthost"
	"github.com/rnocx/irkki/internal/share"
	"github.com/rnocx/irkki/internal/version"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type inputCommand struct{ Name, Target, Text string }

type pendingEcho struct {
	target, text string
	action       bool
	lineID       uint64
	created      time.Time
}

func parseCommand(text, current string) (inputCommand, error) {
	if strings.HasPrefix(text, "/paste ") && !strings.ContainsRune(text, '\x00') {
		return inputCommand{Name: "paste", Target: current, Text: strings.TrimPrefix(text, "/paste ")}, nil
	}
	if strings.ContainsAny(text, "\r\n\x00") {
		return inputCommand{}, errors.New("Send one line at a time")
	}
	if text == "" {
		return inputCommand{}, errors.New("Enter a message")
	}
	if strings.HasPrefix(text, "//") {
		return inputCommand{Name: "say", Target: current, Text: text[1:]}, nil
	}
	if !strings.HasPrefix(text, "/") {
		return inputCommand{Name: "say", Target: current, Text: text}, nil
	}
	name, rest, _ := strings.Cut(text[1:], " ")
	name = strings.ToLower(name)
	rest = strings.TrimSpace(rest)
	c := inputCommand{Name: name, Target: current, Text: rest}
	if spec, ok := command.Lookup("/" + name); ok && spec.Where&command.GUI != 0 {
		if err := spec.Check(command.Parse(text)); err != nil {
			return c, err
		}
	}
	switch name {
	case "catchup", "saved", "find", "netstatus", "reconnect", "list", "buffer", "hide", "close", "move", "ignore", "unignore", "quiet", "events", "typing", "script", "mute", "hideevents", "save", "search":
	case "share", "paste":
	case "join":
		fields := strings.Fields(rest)
		if len(fields) < 1 || len(fields) > 2 {
			return c, errors.New("Usage: /join #channel [key]")
		}
		c.Target, c.Text = fields[0], ""
		if len(fields) == 2 {
			c.Text = fields[1]
		}
	case "query", "nick", "whois":
		if rest == "" || strings.IndexFunc(rest, unicode.IsSpace) >= 0 {
			return c, errors.New("Usage: /" + name + " <name>")
		}
		c.Target = rest
		c.Text = ""
	case "msg":
		c.Target, c.Text, _ = strings.Cut(rest, " ")
		if c.Target == "" || c.Text == "" {
			return c, errors.New("Usage: /msg <nick or channel> <message>")
		}
	case "part":
		if isChannel(rest) {
			c.Target, c.Text, _ = strings.Cut(rest, " ")
		}
		if !isChannel(c.Target) {
			return c, errors.New("Select a channel or use /part #channel [reason]")
		}
	case "me":
		if rest == "" {
			return c, errors.New("Usage: /me <action>")
		}
	case "topic":
		if !isChannel(current) {
			return c, errors.New("Select a channel first")
		}
	case "cap":
		if rest != "" && rest != "offered" {
			return c, errors.New("Usage: /cap [offered]")
		}
	case "version":
		if rest != "" && rest != "-o" {
			return c, errors.New("Usage: /version [-o]")
		}
	case "clear", "help", "mentions", "history", "networks":
	default:
		return c, errors.New("Unknown command /" + name + ". Use /help for available commands")
	}
	if (name == "join") && !isChannel(c.Target) {
		return c, errors.New("Channel names start with # or &")
	}
	if name == "query" && (isChannel(c.Target) || strings.ContainsAny(c.Target, ",:\x01")) {
		return c, errors.New("Use /query with a nickname")
	}
	return c, nil
}

var commandHelp = command.HelpGrouped(false) + "\n" + `Tab completes nicknames, channels, commands and common emoji.
Up/Down recalls this buffer's input history.
Ctrl/Cmd+P switches buffers; Ctrl/Cmd+F searches this buffer.
Ctrl/Cmd+K jumps to the next unread buffer.`

// send takes a line the user entered. Scripts see it first: /script, commands a
// script registered, and plain chat for the input handlers, which answer later.
func (v *view) send(text string) {
	if v.holdDraft(text) {
		return
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	if v.workspace != nil {
		if _, ok := scripthost.ParseCommand(text); ok {
			v.typingSender.Sent()
			v.workspace.scriptCommand(text)
			v.finishInput(v.target, text)
			return
		}
		if v.scriptCommandLine(text) {
			v.typingSender.Sent()
			return
		}
		if v.scriptInput(text) {
			v.typingSender.Sent()
			return
		}
	}
	v.sendNow(text)
}

// sendNow carries out a line without offering it to scripts again.
func (v *view) sendNow(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	v.typingSender.Sent()
	if text == "/save" || strings.HasPrefix(text, "/save ") {
		v.saveConfiguration()
		v.finishInput(v.target, text)
		return
	}
	if text == "/settings" || strings.HasPrefix(text, "/settings ") {
		v.showSettings()
		v.finishInput(v.target, text)
		return
	}
	if fields := strings.Fields(text); len(fields) > 0 && fields[0] == "/userinfo" {
		if len(fields) != 2 {
			dialog.ShowInformation("User information", "Use /userinfo nickname", v.w)
		} else {
			v.showUserInfo(fields[1])
			v.finishInput(v.target, text)
		}
		return
	}
	if text == "/keybinds" {
		v.showKeybindings()
		v.finishInput(v.target, text)
		return
	}
	if v.toolCommand(text) {
		return
	}
	// WeeChat has its own /help; "/help irkki ..." is how to reach ours there.
	parsed := text
	if forward, local := core.WeeChatHelp(v.backendKind(), text); forward {
		if client, ok := v.client.(*relayCommands); ok && safeRelayText(text) {
			origin := v.target
			v.perform(func(chatClient) error { return client.input(origin, text) }, func() { v.finishInput(origin, text) })
			return
		}
	} else {
		parsed = local
	}
	cmd, err := parseCommand(parsed, v.target)
	if err != nil {
		name, _, _ := strings.Cut(text, " ")
		_, known := command.Lookup(name)
		if backendErr := core.BackendCommandError(v.profile.Backend, text); backendErr != nil {
			dialog.ShowError(backendErr, v.w)
			return
		}
		if client, ok := v.client.(*relayCommands); ok && !known && strings.HasPrefix(text, "/") && safeRelayText(text) {
			if otrErr := relay.OTRCommandError(client.session, text); otrErr != nil {
				dialog.ShowError(otrErr, v.w)
				return
			}
			origin := v.target
			v.perform(func(chatClient) error { return client.input(origin, text) }, func() { v.finishInput(origin, text) })
			return
		}
		dialog.ShowError(err, v.w)
		return
	}
	origin := v.target
	complete := func() { v.finishInput(origin, text) }
	switch cmd.Name {
	case "catchup", "saved", "find":
		if cmd.Name == "catchup" && cmd.Text != "" && !strings.EqualFold(cmd.Text, "filter") {
			dialog.ShowInformation("Catch up", "Usage: /catchup [filter]", v.w)
			return
		}
		complete()
		switch cmd.Name {
		case "catchup":
			if cmd.Text != "" {
				v.catchSettingsDialog()
			} else {
				v.openReview("Unread", "", false)
			}
		case "saved":
			v.openReview("Saved", "", false)
		case "find":
			v.openReview("Search", cmd.Text, false)
		}
		return
	case "netstatus":
		complete()
		v.networkStatus()
		return
	case "reconnect":
		complete()
		v.retryNow()
		return
	case "version":
		info := version.Get().String()
		if cmd.Text == "" {
			v.append(origin, info)
			complete()
			return
		}
		if v.workspace != nil && v.workspace.paneShowing(v) {
			dialog.ShowInformation("Choose a conversation", "Select a channel or query to send it to, or use /version without -o.", v.w)
			return
		}
		cmd.Name, cmd.Text = "say", info
	case "history":
		complete()
		v.requestHistory(origin, true)
		return
	case "search":
		complete()
		v.searchHistory(cmd.Text)
		return
	case "networks":
		complete()
		if root := v.connectionRoot(); core.IsInjectedBackend(root.profile.Backend) {
			v.manageInjectedNetworks()
			return
		}
		if root := v.connectionRoot(); root.profile.Bouncer == "soju" {
			v.manageSojuNetworks()
			return
		}
		v.refreshNetworks()
		return
	case "list":
		complete()
		v.showChannelBrowser(cmd.Text)
		return
	case "buffer":
		complete()
		v.manageBuffers()
		return
	case "hide":
		complete()
		v.hideBuffer(origin)
		return
	case "close":
		complete()
		if v.workspace != nil && v.workspace.pane != "" {
			v.workspace.closeShownPane()
			return
		}
		v.closeBuffer(origin)
		return
	case "move":
		n, err := strconv.Atoi(cmd.Text)
		if err != nil || n < 1 {
			dialog.ShowError(errors.New("Usage: /move <buffer position, starting at 1>"), v.w)
			return
		}
		complete()
		for i, ch := range v.channels {
			if ch == origin {
				v.moveBuffer(ch, n-i)
				break
			}
		}
		return
	case "ignore", "unignore":
		complete()
		v.setIgnore(cmd.Text, cmd.Name == "unignore")
		return
	case "mute", "hideevents":
		complete()
		v.bufferFlagCommand(cmd.Name, cmd.Text, origin)
		return
	case "quiet":
		complete()
		v.quietEvents = !v.quietEvents
		v.app.Preferences().SetBool("quietEvents", v.quietEvents)
		v.append(origin, fmt.Sprintf("Quiet events: %t", v.quietEvents))
		return
	case "events":
		show, ok := core.ParseToggle(cmd.Text, !v.hideEvents)
		if !ok {
			dialog.ShowError(errors.New("Usage: /events [on|off]"), v.w)
			return
		}
		complete()
		mode := eventsHidden
		if show {
			mode = eventsGrouped
			if v.individualEvents {
				mode = eventsIndividual
			}
		}
		v.setEventMode(mode)
		if show {
			v.append(origin, "Join/part/quit lines shown")
		} else {
			v.append(origin, "Join/part/quit lines hidden")
		}
		return
	case "typing":
		complete()
		v.typingCommand(origin, cmd.Text)
		return
	case "cap":
		complete()
		caps := []string{}
		if v.client != nil {
			caps = v.client.Capabilities()
			if cmd.Text == "offered" {
				if provider, ok := v.client.(interface{ AdvertisedCapabilities() []string }); ok {
					caps = provider.AdvertisedCapabilities()
				}
			}
		}
		label := "IRCv3 capabilities: "
		if cmd.Text == "offered" {
			label = "Server-advertised capabilities: "
		}
		v.append(origin, label+strings.Join(caps, ", "))
		return
	case "help":
		if cmd.Text != "" {
			text, ok := command.Detail(cmd.Text)
			if !ok {
				text, ok = v.workspace.scriptCommandDetail(cmd.Text)
			}
			if !ok {
				text = "No such command: " + cmd.Text + " · /help lists them"
			}
			dialog.ShowInformation("Irkki commands", text, v.w)
			complete()
			return
		}
		dialog.ShowInformation("Irkki commands", commandHelp+v.workspace.scriptHelp(), v.w)
		complete()
		return
	case "mentions":
		v.showMentions()
		complete()
		return
	case "share":
		if cmd.Text == "" {
			complete()
			v.chooseShareFile(origin)
		} else {
			source, err := share.File(cmd.Text)
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			complete()
			v.reviewUpload(source, origin, v.generation)
		}
		return

	case "paste":
		complete()
		paste := cmd.Text
		if paste == "" {
			paste = v.w.Clipboard().Content()
		} else if info, err := os.Stat(paste); err == nil && info.Mode().IsRegular() {
			text, err := share.ReadTextFile(paste)
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			paste = text
		}
		v.reviewPaste(paste)
		return
	case "query":
		complete()
		v.openQuery(cmd.Target)
		return
	case "clear":
		v.history[origin] = nil
		v.updateMentionButton()
		v.markRead(origin)
		v.divider = 0
		v.renderLines()
		complete()
		return
	}
	if cmd.Name == "say" || cmd.Name == "me" {
		if origin == "Server" {
			dialog.ShowInformation("Choose a conversation", "Join a channel or use /query nick first.", v.w)
			return
		}
		if isChannel(origin) && !v.roster.Has(origin) {
			dialog.ShowInformation("Not in channel", "Rejoin this channel before sending.", v.w)
			return
		}
	}
	if cmd.Name == "join" {
		if cmd.Text != "" {
			v.rememberJoinKey(cmd.Target, cmd.Text)
		}
		for _, ch := range strings.Split(cmd.Target, ",") {
			v.reopenClosedBuffer(ch)
		}
	}
	// Messaging someone you closed reopens the chat.
	if (cmd.Name == "msg" || cmd.Name == "query") && (v.isRelay() || v.relayOwner != nil) {
		v.reopenClosedBuffer(cmd.Target)
	}
	if cmd.Name == "say" || cmd.Name == "msg" || cmd.Name == "me" {
		v.sendChatCommand(cmd, text, origin, false)
		return
	}
	v.performChat(func(c chatClient) error {
		switch cmd.Name {
		case "say", "msg":
			var err error
			_, err = c.SendChat(cmd.Target, cmd.Text, false)
			return err
		case "join":
			return c.JoinKey(cmd.Target, cmd.Text)
		case "part":
			return c.Part(cmd.Target, cmd.Text)
		case "me":
			var err error
			_, err = c.SendChat(cmd.Target, cmd.Text, true)
			return err
		case "nick":
			return c.Nick(cmd.Target)
		case "whois":
			return c.Whois(cmd.Target)
		case "topic":
			if cmd.Text == "" {
				return c.Topic(cmd.Target)
			}
			if cmd.Text == "-" {
				return c.SetTopic(cmd.Target, "")
			}
			return c.SetTopic(cmd.Target, cmd.Text)
		}
		return errors.New("unsupported command")
	}, func() {
		complete()
	}, func() {
		v.markPendingFailed(cmd.Target, cmd.Text, cmd.Name == "me")
	})
}

func (v *view) expirePending(target, text string, action bool, created time.Time) {
	queue := v.pendingEchoes[target]
	for i, p := range queue {
		if p.text != text || p.action != action || !p.created.Equal(created) {
			continue
		}
		v.pendingEchoes[target] = append(queue[:i], queue[i+1:]...)
		return
	}
}

func (v *view) markPendingFailed(target, text string, action bool) {
	queue := v.pendingEchoes[target]
	for i, p := range queue {
		if p.text != text || p.action != action {
			continue
		}
		v.pendingEchoes[target] = append(queue[:i], queue[i+1:]...)
		for j := range v.history[target] {
			if v.history[target][j].ID == p.lineID {
				v.history[target][j].Text += " [failed]"
				v.history[target][j].Lock = otr.LockNone // it never went out encrypted
				v.renderLines()
				return
			}
		}
		return
	}
}

// A completed write must only clear the submitted draft, even if the user has
// switched buffers or started typing a new message while the worker was running.
func (v *view) finishInput(origin, text string) {
	v.recordInput(origin, text)
	if v.target == origin && v.input.Text == text {
		v.input.setTextAtEnd("")
	}
	if v.drafts[origin] == text {
		delete(v.drafts, origin)
	}
}
