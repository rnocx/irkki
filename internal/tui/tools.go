package tui

import (
	"errors"
	"strings"
	"time"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/version"
)

func (a *app) toolCommand(text string) bool {
	target := pasteTarget(a.selected)
	action, handled, err := irc.ParseTool(target, text)
	if !handled {
		return false
	}
	n := a.selected.n
	if err != nil {
		a.message(err.Error())
		return true
	}
	if n == nil || n.status != "connected" {
		a.message("Select a connected network")
		return true
	}
	if n.profile.Backend == "irkki" {
		a.sendRelayInput(n, a.selected.name, text, false)
		return true
	}
	client, session, id, gen := n.irc, n.relay, n.remote[a.selected.name], n.generation
	go func() {
		var err error
		switch {
		case client != nil:
			err = client.Tool(action)
		case session != nil:
			err = session.Input(id, action.RelayCommand())
		default:
			err = errors.New("connection unavailable")
		}
		a.post(func() {
			if n.generation == gen {
				if err != nil {
					a.message(err.Error())
				} else {
					a.message("Action sent; server permissions determine the result")
				}
			}
		})
	}()
	return true
}
func (a *app) nickActions() {
	if a.selected.n == nil {
		return
	}
	names := []string{}
	for _, m := range a.selected.n.state.Roster.Members(a.selected.name) {
		names = append(names, m.Nick)
	}
	if len(names) == 0 {
		a.message("No channel members available")
		return
	}
	selected, generation := a.selected, a.selected.n.generation
	if selected.n.profile.Backend == "irkki" {
		list := tview.NewList().ShowSecondaryText(false)
		for _, name := range names {
			list.AddItem(tview.Escape(clean(name)), "", 0, func() {
				a.dismiss()
				if a.selected == selected && selected.n.generation == generation {
					a.remoteNickMenu(name)
				}
			})
		}
		a.listModal("Relay nickname actions", list, len(names))
		return
	}
	form := tview.NewForm()
	nick := tview.NewDropDown().SetLabel("Nickname ").SetOptions(names, nil).SetCurrentOption(0)
	// Talking to someone and looking them up are one action each. CTCP and the
	// channel moderation commands are groups with a second choice, so the list
	// stays short.
	actions := []string{"Message", "Whois", "User info", "CTCP"}
	groups := map[string][]string{"CTCP": {"Version", "Ping", "Time"}}
	if a.channelSelected() {
		actions = append(actions, "Moderation")
		groups["Moderation"] = []string{"Op", "Deop", "Voice", "Devoice", "Kick", "Ban", "Kick + ban", "Unban"}
	}
	choices := func(action string) []string {
		if list := groups[action]; list != nil {
			return list
		}
		return []string{"-"}
	}
	// Bans ask for a mask style as well, the other commands leave it at "-".
	styles := []string{}
	for _, m := range irc.BanMasks {
		styles = append(styles, m.Label)
	}
	mask := tview.NewDropDown().SetLabel("Mask ").SetOptions([]string{"-"}, nil).SetCurrentOption(0)
	isBan := func(sub string) bool { return sub == "Ban" || sub == "Kick + ban" || sub == "Unban" }
	onDetail := func(text string, _ int) {
		if isBan(text) {
			mask.SetOptions(styles, nil).SetCurrentOption(0)
		} else {
			mask.SetOptions([]string{"-"}, nil).SetCurrentOption(0)
		}
	}
	detail := tview.NewDropDown().SetLabel("Command ").SetOptions(choices("User info"), onDetail).SetCurrentOption(0)
	action := tview.NewDropDown().SetLabel("Action ").SetOptions(actions, func(text string, _ int) {
		detail.SetOptions(choices(text), onDetail).SetCurrentOption(0)
	}).SetCurrentOption(2)
	form.AddFormItem(nick).AddFormItem(action).AddFormItem(detail).AddFormItem(mask)
	form.AddButton("Run", func() {
		if a.selected != selected || selected.n.generation != generation {
			a.message("Conversation changed; open nickname actions again")
			a.dismiss()
			return
		}
		_, target := nick.GetCurrentOption()
		_, chosen := action.GetCurrentOption()
		_, sub := detail.GetCurrentOption()
		if chosen == "" || target == "" {
			a.message("Choose a nickname and action")
			return
		}
		a.dismiss()
		switch chosen {
		case "Message":
			a.send("/query " + target)
		case "Whois":
			a.send("/whois " + target)
		case "User info":
			a.showUserInfo(target)
		case "CTCP":
			a.toolCommand("/ctcp " + target + " " + strings.ToUpper(sub))
		case "Moderation":
			if !isBan(sub) {
				a.toolCommand("/" + strings.ToLower(sub) + " " + target)
				return
			}
			index, _ := mask.GetCurrentOption()
			info, _ := selected.n.state.Roster.Info(target)
			ban, err := irc.BanMask(irc.BanMasks[index].Key, target, info)
			if err != nil {
				a.message(err.Error())
				return
			}
			switch sub {
			case "Unban":
				a.toolCommand("/unban " + ban)
			case "Ban":
				a.toolCommand("/ban " + ban)
			default:
				a.toolCommand("/ban " + ban)
				a.toolCommand("/kick " + target)
			}
		}
	}).AddButton("Cancel", a.dismiss)
	a.modal("Nickname actions", form)
}

// versionCommand handles /version [-o]. Without -o the line is shown only to
// you, in the current buffer; with -o it is sent there like /sysinfo.
func (a *app) versionCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "/version") {
		return false
	}
	info := version.Get().String()
	if len(fields) == 1 {
		if a.selected.n == nil || isVirtual(a.selected) {
			a.message(info)
			return true
		}
		a.selected.n.state.Buffer(a.selected.name).Add(core.Entry{Text: info, At: time.Now()})
		a.render()
		return true
	}
	if len(fields) > 2 || fields[1] != "-o" {
		a.message("Usage: /version [-o]")
		return true
	}
	if a.selected.n == nil || a.selected.name == "Server" || isVirtual(a.selected) {
		a.message("Select a channel or query to send it to, or use /version without -o")
		return true
	}
	a.send(info)
	return true
}

// topicCommand handles a bare /topic: it shows the channel's current topic in
// the buffer, to you only. /topic with text still sets the topic.
//
// Direct IRC asks the server, so the topic is current, and the answer is
// printed when it arrives. Relay and Injected push the topic as the buffer
// title whenever it changes, so what the client holds is already current.
func (a *app) topicCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) != 1 || !strings.EqualFold(fields[0], "/topic") {
		return false
	}
	n := a.selected.n
	if n == nil || isVirtual(a.selected) || !a.channelSelected() {
		return false
	}
	name := a.selected.name
	if n.irc == nil || n.relay != nil {
		topic := n.metadata[name].Title
		if topic == "" {
			topic = n.state.Buffer(name).Topic
		}
		a.echoTopic(n, name, topic, "")
		return true
	}
	if n.topicAsked == nil {
		n.topicAsked = map[string]time.Time{}
	}
	key := n.state.Roster.Fold(name)
	asked := time.Now()
	n.topicAsked[key] = asked
	client, generation := n.irc, n.generation
	go func() {
		if err := client.Topic(name); err != nil {
			a.post(func() { delete(n.topicAsked, key); a.message(err.Error()) })
		}
	}()
	// If the server never answers, say what is known rather than nothing.
	time.AfterFunc(5*time.Second, func() {
		a.post(func() {
			if n.generation != generation || !n.topicAsked[key].Equal(asked) {
				return
			}
			delete(n.topicAsked, key)
			a.echoTopic(n, name, n.state.Buffer(name).Topic, " (the server did not answer; this is the last known topic)")
		})
	})
	return true
}

// answerTopicQuery prints the topic when the server answers a bare /topic.
func (a *app) answerTopicQuery(n *network, m irc.Message) {
	if len(n.topicAsked) == 0 || (m.Command != "332" && m.Command != "331") {
		return
	}
	target, topic, ok := core.TopicChange(m)
	if !ok {
		return
	}
	key := n.state.Roster.Fold(target)
	if _, waiting := n.topicAsked[key]; !waiting {
		return
	}
	delete(n.topicAsked, key)
	a.echoTopic(n, target, topic, "")
}

// echoTopic adds the topic line to the buffer. Only you see it: nothing is sent.
func (a *app) echoTopic(n *network, name, topic, note string) {
	line := "Topic for " + name + ": " + topic
	if strings.TrimSpace(topic) == "" {
		line = "No topic set for " + name
	}
	n.state.Buffer(name).Add(core.Entry{Text: line + note, At: time.Now()})
	if a.selected.n == n {
		a.render()
	}
}
