package tui

import (
	"github.com/rnocx/irkki/internal/completion"
	"github.com/rnocx/irkki/internal/relay"
)

func (a *app) complete() { a.completeDirection(false) }
func (a *app) completeDirection(back bool) {
	text, cursor := a.input.GetText(), a.input.cursor()
	if filled, ok := completion.TopicFill(text, cursor, a.currentTopic()); ok {
		a.completion = nil
		a.input.setCompletion(filled, len([]rune(filled)))
		return
	}
	if a.completion.Cycle(text, cursor, back) {
		value, pos := a.completion.Apply()
		a.input.setCompletion(value, pos)
		return
	}
	a.completion = nil
	if a.completion = completion.Profiles(text, cursor, a.profileNames()); a.completion != nil {
		a.input.setCompletion(a.completion.Apply())
		return
	}
	n := a.selected.n
	local := func() {
		nicks, channels := []string{}, []string{}
		if n != nil {
			for _, m := range n.state.Roster.Members(a.selected.name) {
				nicks = append(nicks, m.Nick)
			}
			for _, b := range n.state.Buffers {
				channels = append(channels, n.bufferLabel(b.Name))
			}
		}
		a.completion = completion.Begin(text, cursor, nicks, channels, append(completion.CommandsFor(true), a.scriptCommandNames()...))
		if a.completion != nil {
			value, pos := a.completion.Apply()
			a.input.setCompletion(value, pos)
		}
	}
	if n == nil || n.profile.Backend != "weechat" || n.profile.WeeChat.LocalCompletion || n.relay == nil {
		local()
		return
	}
	if a.completionBusy {
		return
	}
	a.completionRequest++
	request := a.completionRequest
	a.completionBusy = true
	selected, gen, session, id := a.selected, n.generation, n.relay, n.remote[a.selected.name]
	commands := append(completion.CommandsFor(true), a.scriptCommandNames()...)
	go func() {
		state, err := relay.CompleteInput(session, id, text, cursor, true, commands)
		a.post(func() {
			if request != a.completionRequest {
				return
			}
			a.completionBusy = false
			if a.selected != selected || n.generation != gen || a.input.GetText() != text || a.input.cursor() != cursor {
				return
			}
			if state == nil {
				local()
				if err != nil {
					a.message("Remote completion unavailable; using local matches")
				}
				return
			}
			a.completion = state
			if back {
				state.Index = len(state.Matches) - 1
			}
			value, pos := state.Apply()
			a.input.setCompletion(value, pos)
		})
	}()
}

// currentTopic is the topic of the selected channel, or "" when there isn't
// one to show. It reads the same sources as a bare /topic.
func (a *app) currentTopic() string {
	n := a.selected.n
	if n == nil || isVirtual(a.selected) || !a.channelSelected() {
		return ""
	}
	topic := n.metadata[a.selected.name].Title
	if topic == "" {
		topic = n.state.Buffer(a.selected.name).Topic
	}
	return clean(topic)
}
