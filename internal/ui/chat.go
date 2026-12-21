package ui

import (
	"fmt"
	"fyne.io/fyne/v2/driver/desktop"
	"hash/fnv"
	"image/color"
	"net/url"
	"regexp"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
)

const historyLimit = 1000
const mentionLimit = 300

type chatLine struct {
	ID                             uint64
	groupOpen                      bool // Expansion belongs to the first retained line in a group.
	At                             time.Time
	Author, Text                   string
	Account, MessageID             string
	Highlight, Action, Saved       bool
	Historical, ServerTime, Unread bool
	Kind                           core.EventKind
	Lock                           otr.Lock // the padlock shown beside the nick
}
type mentionRef struct {
	Buffer string
	ID     uint64
}

func nickColor(nick string) color.Color {
	palette := []color.NRGBA{activePalette.ANSI[2], activePalette.ANSI[3], activePalette.ANSI[4], activePalette.ANSI[5], activePalette.ANSI[6], activePalette.ANSI[9], activePalette.ANSI[13]}
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(nick)))
	return readable(palette[int(h.Sum32())%len(palette)])
}
func containsWord(text, word string) bool { return core.ContainsWord(text, word) }
func (v *view) isHighlight(author, text string) bool {
	return core.IsHighlight(v.roster, v.nick, author, text, v.highlightWords)
}
func (v *view) canonical(target string) string {
	for _, ch := range v.channels {
		if v.roster.Same(ch, target) {
			return ch
		}
	}
	return target
}
func (v *view) atBottom() bool {
	return v.scroll.Offset.Y+v.scroll.Size().Height >= v.feed.MinSize().Height-12
}

// updateScrollIndicator shows the jump-to-bottom arrow while the reader is
// above the live edge. Its importance represents no unread, unread, or a new
// highlight respectively.
func (v *view) updateScrollIndicator() {
	if v.newMessages == nil || v.scroll == nil || v.feed == nil || v.atBottom() {
		if v.newMessages != nil {
			v.newMessages.Hide()
		}
		return
	}
	v.newMessages.SetText("↓")
	switch {
	case v.counts != nil && v.counts.Highlights(v.target) > 0:
		v.newMessages.Importance = widget.HighImportance
	case v.counts != nil && v.counts.Unread(v.target) > 0:
		v.newMessages.Importance = widget.MediumImportance
	default:
		v.newMessages.Importance = widget.LowImportance
	}
	v.newMessages.Show()
	v.newMessages.Refresh()
}
func (v *view) markRead(target string) {
	if v.timeline.merging {
		return
	}
	lines := v.history[target]
	// Following a live buffer calls this on every line. If nothing was
	// unread, no badge changes, so don't repaint.
	changed := v.counts.Unread(target) > 0 || v.counts.Highlights(target) > 0
	for i := range lines {
		changed = changed || lines[i].Unread
		lines[i].Unread = false
	}
	v.advanceReadMarker(target, lines)
	if len(lines) > 0 {
		v.lastRead[target] = lines[len(lines)-1].ID
	}
	if changed {
		v.counts.Clear(target)
		v.updateMentionButton()
		v.sidebar.Refresh()
		if v.workspace != nil {
			v.workspace.refreshTab(v)
		}
	}
	if target == v.target {
		v.updateScrollIndicator()
	}
}
func (v *view) addLine(target string, line chatLine, incoming bool) {
	target = v.canonical(target)
	if line.MessageID != "" {
		for _, old := range v.history[target] {
			if old.MessageID == line.MessageID {
				return
			}
		}
	}
	v.nextID++
	line.ID = v.nextID
	if line.At.IsZero() {
		line.At = time.Now()
	}
	if incoming {
		line.Highlight = line.Highlight || v.isHighlight(line.Author, line.Text)
	}
	if line.Author != "" && line.Kind == core.EventNone && (incoming || line.MessageID != "") && !strings.HasPrefix(line.MessageID, "relay:") && v.profile.Backend == "" {
		core.LogLine(v.profile.ID, v.roster, target, line.MessageID, line.At, line.Author, line.Text, core.EventNone, line.Highlight, line.Action)
	}
	follow := v.transcriptVisible() && target == v.target && v.atBottom() && v.search.Text == ""
	line.Unread = incoming && !follow && line.Author != ""
	muted := v.profile.BufferFlag(v.roster, target, core.FlagMute)
	if muted && !line.Highlight {
		line.Unread = false // a muted buffer counts only the lines that mention you
	}
	if read := v.timeline.readTimes[v.roster.Fold(target)]; !read.IsZero() && !line.At.After(read) {
		line.Unread = false
	}
	evicted := len(v.history[target]) >= historyLimit
	firstLine := len(v.history[target]) == 0
	old := v.history[target]
	rebuildHead := evicted && (old[0].Kind.Hideable() || v.divider != 0 || v.recoveredID(target) != 0 || core.DayChanged(old[0].At, old[1].At))
	if evicted && old[0].groupOpen && v.eventEnd(old, 0, v.recoveredID(target)) > 1 {
		old[1].groupOpen = true
	}
	lines := append(old, line)
	if len(lines) > historyLimit {
		lines = lines[len(lines)-historyLimit:]
	}
	v.history[target] = lines
	if incoming && line.Author != "" {
		if line.Unread {
			v.counts.Add(target, line.Highlight)
			if target == v.target {
				v.newMessages.Show()
			}
		}
		if line.Highlight {
			v.mentions = append(v.mentions, mentionRef{target, line.ID})
			if len(v.mentions) > mentionLimit {
				v.mentions = v.mentions[len(v.mentions)-mentionLimit:]
			}
			v.updateMentionButton()
		}
		if v.notifications && !muted && line.Unread && !line.Historical && (line.Highlight || !isChannel(target)) {
			v.app.SendNotification(fyne.NewNotification(v.profile.Name+" · "+target+" · "+line.Author, line.Text))
		}
	}
	if target == v.target {
		hideEvent := (v.hideEvents || v.profile.BufferFlag(v.roster, target, core.FlagHideEvents)) && line.Kind.Hideable()
		// A busy channel may receive hundreds of consecutive membership
		// events. Update just the summary while the end of the feed is folded.
		tail := v.foldedTail
		v.foldedTail = nil
		switch {
		case tail != nil && !evicted && len(old) >= v.tailStart+2 && !hideEvent && line.Kind.Hideable() && !line.Highlight && !core.DayChanged(old[len(old)-1].At, line.At):
			tail.SetText(eventSummary(lines[v.tailStart:]))
			v.foldedTail = tail
		case hideEvent && !evicted && !firstLine && v.search.Text == "":
			// Hidden line, nothing evicted: the feed looks the same.
		case hideEvent || v.search.Text != "" || rebuildHead ||
			!firstLine && (core.DayChanged(old[len(old)-1].At, line.At) ||
				!v.individualEvents && line.Kind.Hideable() && old[len(old)-1].Kind.Hideable()):
			v.renderLines()
		default:
			offset := v.scroll.Offset
			if evicted && len(v.feed.Objects) > 0 {
				first := v.feed.Objects[0]
				offset.Y = max(0, offset.Y-first.Size().Height-2)
				v.feed.Remove(first)
			}
			v.feed.Add(v.cachedMessageRow(line))
			v.scroll.Refresh()
			v.empty.Hide()
			if !follow {
				v.scroll.ScrollToOffset(offset)
			}
		}
		if follow {
			v.scroll.ScrollToBottom()
			v.markRead(target)
		}
		if target == v.target {
			v.updateScrollIndicator()
		}
	}

	// Only an evicted line can orphan a stored mention.
	if evicted && len(v.mentions) > 0 {
		v.updateMentionButton()
	}
	// The sidebar shows names and unread badges. A line you can see changes neither.
	if line.Unread || line.Highlight || firstLine {
		v.sidebar.Refresh()
		if v.workspace != nil {
			v.workspace.refreshTab(v)
		}
	}
}

// append is for local status text and compatibility with simple transcript fixtures.
func (v *view) append(target, text string) {
	line := chatLine{Text: text}
	if strings.HasPrefix(text, "<") {
		if author, body, ok := strings.Cut(text[1:], "> "); ok {
			line.Author, line.Text = author, body
		}
	}
	v.addLine(target, line, false)
}
func (v *view) updateMentionButton() {
	if len(v.mentions) > mentionLimit {
		v.mentions = v.mentions[len(v.mentions)-mentionLimit:]
	}
	refs := v.mentions[:0]
	v.mentionsUnseen = 0
	for _, ref := range v.mentions {
		if line, ok := v.findLine(ref); ok {
			refs = append(refs, ref)
			if ref.ID > v.mentionSeenThrough && line.Unread {
				v.mentionsUnseen++
			}
		}
	}
	v.mentions = refs
	if v.sidebar != nil {
		v.sidebar.Refresh()
	}
	if v.workspace != nil && v.workspace.pane == "mentions" {
		v.workspace.refreshMentions()
	}
}

func (v *view) renderLines() {
	v.rendering = true
	defer func() { v.rendering = false }()
	offset := v.scroll.Offset
	objects := make([]fyne.CanvasObject, 0, len(v.history[v.target])+1)
	count := 0
	recoveredID := v.recoveredID(v.target)
	query := strings.ToLower(v.search.Text)
	hideHere := v.profile.BufferFlag(v.roster, v.target, core.FlagHideEvents)
	var prevAt time.Time
	lines := v.history[v.target]
	group := query == "" && !v.individualEvents && !v.hideEvents && !hideHere
	v.foldedTail = nil
	groups, expanded := 0, 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if query != "" && !strings.Contains(strings.ToLower(line.Author+" "+plainIRC(line.Text)), query) {
			continue
		}
		if (v.hideEvents || hideHere) && line.Kind.Hideable() {
			continue
		}
		if query == "" && core.DayChanged(prevAt, line.At) {
			day := canvas.NewText(core.DayLabel(line.At), muted)
			day.TextSize = 11
			day.Alignment = fyne.TextAlignCenter
			objects = append(objects, horizontalInset(container.NewBorder(nil, nil, newRule(), newRule(), day), 0, 4))
		}
		prevAt = line.At
		if recoveredID != 0 && line.ID == recoveredID && query == "" {
			marker := canvas.NewText("Recovered history", accent)
			marker.TextSize = 11
			objects = append(objects, container.NewBorder(nil, nil, nil, marker, newRule()))
		}
		if line.ID == v.divider && query == "" {
			marker := canvas.NewText("New messages", accent)
			marker.TextSize = 11
			marker.TextStyle.Bold = true
			objects = append(objects, horizontalInset(container.NewBorder(nil, nil, nil, horizontalInset(marker, 8, 2), newRule()), 0, 4))
		}
		end := i + 1
		if group && line.Kind.Hideable() {
			end = v.eventEnd(lines, i, recoveredID)
		}
		if end-i >= 2 {
			groups++
			objects = append(objects, v.groupRow(lines[i:end], i))
			if !line.groupOpen {
				i = end - 1
				continue
			}
			expanded++
		}
		for _, item := range lines[i:end] {
			objects = append(objects, v.cachedMessageRow(item))
			count++
		}
		i = end - 1
	}
	// Publish once: Add/RemoveAll each trigger layout, making a rebuild quadratic.
	v.clearRowSelection()
	v.feed.Objects = objects
	v.updateGroupButton(groups, expanded)
	if len(v.history[v.target]) == 0 {
		v.empty.Show()
	} else {
		v.empty.Hide()
	}
	v.searchCount.SetText(fmt.Sprintf("%d messages", count))
	v.scroll.Refresh()
	v.scroll.ScrollToOffset(offset)
}
func (v *view) render() {
	if v.workspace != nil && v.workspace.paneShowing(v) {
		v.paintPaneHeader(v.workspace.pane)
		return
	}
	v.windowAction.Hide()
	v.title.Text = v.target
	if !isChannel(v.target) && v.workspace != nil && v.workspace.unified && v.profile.Name != "" {
		v.title.Text = v.profile.Name + " / " + v.target
	}
	v.subtitle.SetText("Private conversation")
	if info, ok := v.roster.Info(v.target); ok && info.OnlineKnown {
		status := "Offline"
		if info.Online {
			status = "Online"
		}
		v.subtitle.SetText("Private conversation · " + status)
	}
	if isChannel(v.target) {
		topic := v.topics[v.canonical(v.target)]
		if topic == "" {
			topic = "No topic set · /topic to set one"
		}
		v.subtitle.SetText(plainIRC(topic))
	}
	if v.target == "Server" {
		v.title.Text = "Server activity"
		if v.workspace != nil && v.workspace.unified && v.profile.Name != "" {
			v.title.Text = v.profile.Name + " / server"
		}
		v.subtitle.SetText("Connection events and network notices")
	}
	if v.topicArea != nil {
		v.topicArea.Objects = []fyne.CanvasObject{v.subtitle}
		if topic := v.topics[v.canonical(v.target)]; isChannel(v.target) && plainIRC(topic) != topic {
			formatted := newFormattedText(topic)
			formatted.singleLine = true
			v.topicArea.Objects = []fyne.CanvasObject{formatted}
		}
		v.topicArea.Refresh()
	}
	v.title.Refresh()
	v.updateHistoryButton()
	v.renderLines()
	v.updateComposer()
	v.refreshMembers()
}

var linkPattern = regexp.MustCompile(`https?://[^\s<>]+`)

func messageSegments(text string) []widget.RichTextSegment {
	var segments []widget.RichTextSegment
	pos := 0
	for _, span := range linkPattern.FindAllStringIndex(text, -1) {
		if span[0] > pos {
			segments = append(segments, &widget.TextSegment{Style: widget.RichTextStyleInline, Text: text[pos:span[0]]})
		}
		candidate := strings.TrimRight(text[span[0]:span[1]], ".,!?;:)]}")
		u, err := url.Parse(candidate)
		if err == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") {
			segments = append(segments, &widget.HyperlinkSegment{Text: candidate, URL: u})
		} else {
			segments = append(segments, &widget.TextSegment{Style: widget.RichTextStyleInline, Text: candidate})
		}
		end := span[0] + len(candidate)
		if end < span[1] {
			segments = append(segments, &widget.TextSegment{Style: widget.RichTextStyleInline, Text: text[end:span[1]]})
		}
		pos = span[1]
	}
	if pos < len(text) || len(segments) == 0 {
		segments = append(segments, &widget.TextSegment{Style: widget.RichTextStyleInline, Text: text[pos:]})
	}
	return segments
}

type messageBox struct {
	selectionOpen bool
	widget.BaseWidget
	content    fyne.CanvasObject
	line       chatLine
	view       *view
	selectText func()
	shell      *fyne.Container // holds the row and, when selected, a tint over it
	row        fyne.CanvasObject
	overlay    *canvas.Rectangle
	selected   bool
}

// Dragging across rows selects whole lines, timestamp and nick included. The
// selection copies with the system copy shortcut.
func (m *messageBox) MouseDown(e *desktop.MouseEvent) {
	if e.Button == desktop.MouseButtonPrimary && m.view != nil {
		m.view.beginRowSelection(m)
	}
}
func (m *messageBox) MouseUp(*desktop.MouseEvent) {}
func (m *messageBox) Dragged(e *fyne.DragEvent) {
	if m.view != nil {
		m.view.extendRowSelection(e.AbsolutePosition)
	}
}
func (m *messageBox) DragEnd() {
	if m.view != nil {
		m.view.finishRowSelection()
	}
}

func (m *messageBox) setSelected(on bool) {
	if m.selected == on || m.shell == nil {
		return
	}
	m.selected = on
	if on {
		if m.overlay == nil {
			m.overlay = canvas.NewRectangle(color.NRGBA{R: 90, G: 140, B: 255, A: 70})
		}
		m.shell.Objects = []fyne.CanvasObject{m.row, m.overlay}
	} else {
		m.shell.Objects = []fyne.CanvasObject{m.row}
	}
	m.shell.Refresh()
}

// copyText is the whole line as you would paste it: time, nick, message.
func (m *messageBox) copyText() string {
	line := m.line
	var b strings.Builder
	if m.view != nil && m.view.timestamps {
		b.WriteString(line.At.Format("15:04:05") + " ")
	}
	text := plainIRC(line.Text)
	switch {
	case line.Kind != core.EventNone:
		b.WriteString(line.Kind.Marker() + " " + core.EventBody(text))
	case line.Author == "":
		b.WriteString("-- " + text)
	case line.Action:
		b.WriteString("* " + line.Author + " " + text)
	default:
		name := m.view.nickText(line.Author)
		b.WriteString(name + " " + text)
	}
	return b.String()
}

func (m *messageBox) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(m.shell) }
func (m *messageBox) DoubleTapped(*fyne.PointEvent) {
	if m.selectText != nil {
		m.selectText()
	}
}

type lineStamp struct {
	widget.BaseWidget
	label  *canvas.Text
	toggle func()
}

func (t *lineStamp) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(t.label) }
func (t *lineStamp) Tapped(*fyne.PointEvent)             { t.toggle() }

func (v *view) messageRow(line chatLine) fyne.CanvasObject {
	var author fyne.CanvasObject
	label := v.nickText(line.Author)
	if line.Action {
		label = "* " + line.Author
	}
	if line.Kind != core.EventNone {
		marker := textLabel(line.Kind.Marker(), 13, readable(activePalette.ANSI[line.Kind.Slot()]), false)
		marker.Alignment = fyne.TextAlignTrailing
		author = marker
	} else if line.Author == "" {
		author = textLabel("--", 13, muted, false)
	} else {
		tag := v.nickTag(line.Author, label)
		if v.workspace != nil {
			tag.find = func() { v.openReview("Search", "from:"+line.Author, false) }
		}
		tag.compact = true
		author = tag
	}
	var stamp fyne.CanvasObject
	if v.timestamps {
		ref := mentionRef{Buffer: v.target, ID: line.ID}
		label := textLabel(line.At.Format("15:04"), 13, muted, false)
		if line.Saved {
			label.Color = accent
			label.TextStyle.Bold = true
		}
		t := &lineStamp{label: label, toggle: func() { v.toggleSaved(ref) }}
		t.ExtendBaseWidget(t)
		stamp = t
	}
	if tag, ok := author.(*nickTag); ok {
		tag.text.Alignment = fyne.TextAlignTrailing
		if line.Lock != otr.LockNone {
			author = container.NewBorder(nil, nil, nil, padlockIcon(line.Lock), tag)
		}
	}
	// Use the same compact renderer for plain and IRC-formatted messages.
	// Per-message theme overrides clear Fyne's global text caches on every
	// refresh, forcing all rows to shape their text again during a switch.
	var message fyne.CanvasObject = newFormattedText(line.Text)
	if slot := line.Kind.Slot(); slot >= 0 {
		// Join/part/quit/mode lines take their colour from the active theme.
		label := textLabel(core.EventBody(plainIRC(line.Text)), 13, readable(activePalette.ANSI[slot]), false)
		label.TextStyle.Italic = false
		message = label
	}
	if controls := v.previewControls(line.Text); controls != nil {
		message = container.NewVBox(message, controls)
	}
	host := container.NewStack(message)
	row := &ircRowLayout{timestamp: stamp, nick: author, body: host, extra: v.nickExtra()}
	objects := []fyne.CanvasObject{author, host}
	if stamp != nil {
		objects = append(objects, stamp)
	}
	var content fyne.CanvasObject = container.New(row, objects...)
	if line.Highlight {
		tint := canvas.NewRectangle(mix(background, accent, .065))
		tint.CornerRadius = 4
		content = container.NewStack(tint, content)
	}
	shell := container.NewStack(content)
	box := &messageBox{content: content, line: line, view: v, shell: shell, row: content}
	box.ExtendBaseWidget(box)
	box.selectText = func() {
		box.selectionOpen = true
		entry := newTranscriptSelection(plainIRC(line.Text))
		entry.restore = func() {
			box.selectionOpen = false
			host.Objects = []fyne.CanvasObject{message}
			host.Refresh()
			v.w.Canvas().Focus(v.input)
		}
		host.Objects = []fyne.CanvasObject{entry}
		host.Refresh()
		v.w.Canvas().Focus(entry)
	}
	return box
}

type nickTag struct {
	widget.BaseWidget
	nick, label string
	compact     bool
	header      bool
	prefix      string
	prefixText  *canvas.Text
	text        *canvas.Text
	fontSize    float32
	find        func()
	action      func(string, fyne.Position)
}

func (n *nickTag) set(nick, label string) {
	n.nick, n.label = nick, label
	n.prefix = ""
	n.text.Text = label
	n.text.Color = nickColor(nick)
	n.text.TextSize = activeFontSize
	n.Refresh()
}
func (n *nickTag) Tapped(e *fyne.PointEvent) {
	if n.find != nil {
		n.find()
		return
	}
	n.action(n.nick, e.AbsolutePosition)
}
func (n *nickTag) TappedSecondary(e *fyne.PointEvent)  { n.action(n.nick, e.AbsolutePosition) }
func (n *nickTag) CreateRenderer() fyne.WidgetRenderer { return &nickRenderer{tag: n} }

type nickRenderer struct{ tag *nickTag }

func (r *nickRenderer) Layout(size fyne.Size) {
	n := r.tag
	label := []rune(n.label)
	width := size.Width - 8
	for len(label) > 0 && fyne.MeasureText(string(label), n.text.TextSize, fyne.TextStyle{Monospace: true}).Width > width {
		label = label[:len(label)-1]
	}
	text := string(label)
	if len(label) < len([]rune(n.label)) {
		for len(label) > 0 && fyne.MeasureText(string(label)+"…", n.text.TextSize, fyne.TextStyle{Monospace: true}).Width > width {
			label = label[:len(label)-1]
		}
		text = string(label) + "…"
	}
	prefix := ""
	if n.prefix != "" && strings.HasPrefix(text, n.prefix) {
		prefix = n.prefix
		text = strings.TrimPrefix(text, prefix)
	}
	n.prefixText.Text = prefix
	n.prefixText.TextSize = n.text.TextSize
	prefixWidth := fyne.MeasureText(prefix, n.text.TextSize, fyne.TextStyle{Monospace: true}).Width
	n.text.Text = text
	padding := float32(2)
	if n.header {
		padding += 1
	}
	left := float32(4)
	n.text.Resize(fyne.NewSize(max(0, size.Width-4-left-prefixWidth), max(0, size.Height-2*padding)))
	n.text.Move(fyne.NewPos(left+prefixWidth, padding))
	n.prefixText.Move(fyne.NewPos(left, padding))
	n.prefixText.Resize(fyne.NewSize(prefixWidth, max(0, size.Height-2*padding)))
	n.prefixText.Refresh()
	n.text.Refresh()
}
func (r *nickRenderer) MinSize() fyne.Size {
	n := r.tag
	width := fyne.MeasureText(n.label, n.text.TextSize, fyne.TextStyle{Monospace: true}).Width + 8
	if n.compact {
		width = 24
	}
	height := n.text.TextSize + 5
	if n.header {
		height += 2
	}
	return fyne.NewSize(width, height)
}
func (r *nickRenderer) Refresh() { r.Layout(r.tag.Size()) }
func (r *nickRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.tag.prefixText, r.tag.text}
}
func (r *nickRenderer) Destroy() {}
func (v *view) nickTag(nick, label string) *nickTag {
	n := &nickTag{nick: nick, label: label, action: v.nickMenu, text: textLabel(label, 13, nickColor(nick), false)}
	n.prefixText = textLabel("", 13, foreground, false)
	n.ExtendBaseWidget(n)
	return n
}
func (v *view) nickMenu(nick string, pos fyne.Position) {
	if nick == "" {
		return
	}
	widget.ShowPopUpMenuAtPosition(v.nickMenuFor(nick), v.w.Canvas(), pos)
}

// nickMenuFor builds the menu for a nickname. Talking to the person and looking
// them up stay at the top level, one item each. CTCP and the channel
// moderation commands each get a submenu, so the list stays short.
func (v *view) nickMenuFor(nick string) *fyne.Menu {
	origin, generation := v.target, v.generation
	run := func(command string) {
		if v.generation == generation {
			v.toolCommandAt(origin, command)
		}
	}
	menu := fyne.NewMenu(nick,
		fyne.NewMenuItem("Message "+nick, func() { v.openQuery(nick) }),
		fyne.NewMenuItem("Whois", func() { v.perform(func(c chatClient) error { return c.Whois(nick) }, nil) }),
		fyne.NewMenuItem("User info", func() { v.showUserInfo(nick) }),
		fyne.NewMenuItem("Mention", func() { v.input.SetText(v.input.Text + nick + ": "); v.w.Canvas().Focus(v.input) }),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Ignore nickname", func() { v.setIgnore(nick, false) }),
		fyne.NewMenuItem("Unignore nickname", func() { v.setIgnore(nick, true) }),
		fyne.NewMenuItem("Copy nickname", func() { v.w.Clipboard().SetContent(nick) }))

	ctcp := fyne.NewMenuItem("CTCP", nil)
	ctcp.ChildMenu = fyne.NewMenu("CTCP")
	for _, query := range []string{"VERSION", "PING", "TIME"} {
		query := query
		ctcp.ChildMenu.Items = append(ctcp.ChildMenu.Items, fyne.NewMenuItem(strings.ToUpper(query[:1])+strings.ToLower(query[1:]), func() { run("/ctcp " + nick + " " + query) }))
	}
	menu.Items = append(menu.Items, fyne.NewMenuItemSeparator(), ctcp)

	if isChannel(v.target) {
		moderation := fyne.NewMenuItem("Moderation", nil)
		moderation.ChildMenu = fyne.NewMenu("Moderation")
		for _, action := range []string{"op", "deop", "voice", "devoice", "kick"} {
			action := action
			moderation.ChildMenu.Items = append(moderation.ChildMenu.Items, fyne.NewMenuItem(strings.ToUpper(action[:1])+action[1:], func() { run("/" + action + " " + nick) }))
		}
		// Each ban style gets its own entry, so the menu never guesses a mask.
		banMenu := func(label string, actions ...string) *fyne.MenuItem {
			item := fyne.NewMenuItem(label, nil)
			item.ChildMenu = fyne.NewMenu(label)
			for _, style := range irc.BanMasks {
				style := style
				item.ChildMenu.Items = append(item.ChildMenu.Items, fyne.NewMenuItem(style.Label, func() {
					info, _ := v.roster.Info(nick)
					mask, err := irc.BanMask(style.Key, nick, info)
					if err != nil {
						dialog.ShowError(err, v.w)
						return
					}
					for _, action := range actions {
						if action == "kick" {
							run("/kick " + nick)
						} else {
							run("/" + action + " " + mask)
						}
					}
				}))
			}
			return item
		}
		moderation.ChildMenu.Items = append(moderation.ChildMenu.Items, banMenu("Ban", "ban"), banMenu("Kick + ban", "ban", "kick"), banMenu("Unban", "unban"))
		menu.Items = append(menu.Items, moderation)
	}
	return menu
}
