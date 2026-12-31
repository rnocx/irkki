package tui

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type chatCell struct {
	main      rune
	combining []rune
	width     int
}
type chatFrame struct {
	x, y, w, h int
	cells      []chatCell
}
type chatPoint struct{ x, y int }
type chatSelection struct {
	classic        bool // drawn in the Classic layout
	buffer         selection
	frame          chatFrame
	start, end     chatPoint
	dragging, held bool
}

func (a *app) updatePrompt() {
	// Scripts and Mentions belong to no network, so there is no nick to show.
	if isHelp(a.selected) {
		a.input.SetLabel("Filter ❯ ")
		return
	}
	if isConsole(a.selected) && a.merged() {
		a.input.SetLabel(a.targetLabel())
		return
	}
	if isVirtual(a.selected) {
		a.input.SetLabel("> ")
		return
	}
	if a.injectedReadOnly() {
		a.input.SetLabel("Read-only · commands ❯ ")
		return
	}
	if s := a.selected; a.classic() && s.n != nil && s.name != "Server" {
		if s.n.recovery.Active {
			a.input.SetLabel("Draft only ❯ ")
			return
		}
		if a.view(s).heldDraft {
			a.input.SetLabel("Review draft ❯ ")
			return
		}
	}
	nick := ""
	if n := a.selected.n; n != nil {
		nick = n.ownNick(a.selected.name)
		if nick == "" {
			nick = n.profile.Nick
		}
	}
	if nick == "" {
		nick = "offline"
	}
	// Input labels interpret tview markup too; a nickname is always literal.
	if a.classic() {
		if a.splitSelection.n != nil && a.selected.n != nil {
			dest := strings.ReplaceAll(a.mentionSource(a.selected.n, a.selected.name), " / ", "/")
			limit := max(8, a.chrome.columns/2)
			if cellWidth(nick)+3+cellWidth(dest) <= limit {
				nick += " → " + dest
			} else {
				nick = fitCells(dest, limit)
			}
		}
		a.input.SetLabel(tview.Escape(clean(nick) + " ❯ "))
		return
	}
	a.input.SetLabel(tview.Escape("[" + clean(nick) + "] > "))
}

func (a *app) drawChatSelection(screen tcell.Screen) {
	a.screen = screen
	a.findGlyphs(screen)
	if a.pages.HasPage("dialog") {
		return
	}
	x, y, w, h := a.chat.GetInnerRect()
	if s := a.chatSelection; s != nil {
		if isMentions(a.splitSelection) {
			x, y, w, h = a.splitChat.GetInnerRect()
		}
		if s.buffer != a.selected || s.frame.x != x || s.frame.y != y || s.frame.w != w || s.frame.h != h {
			a.clearChatSelection()
		} else {
			first, last := s.bounds()
			for i := first; i <= last; i++ {
				c := s.frame.cells[i]
				if c.width == 0 {
					continue
				}
				screen.SetContent(x+i%w, y+i/w, c.main, c.combining, a.selectedStyle())
			}
			return
		}
	}
	f := chatFrame{x: x, y: y, w: w, h: h}
	for row := 0; row < h; row++ {
		for col := 0; col < w; col++ {
			r, c, _, width := screen.GetContent(x+col, y+row)
			f.cells = append(f.cells, chatCell{r, append([]rune(nil), c...), width})
			if width == 2 && col+1 < w {
				f.cells = append(f.cells, chatCell{})
				col++
			}
		}
	}
	a.chatFrame = f
	a.drawCursor(screen, f)
	a.drawSaved(screen, f)
}
func (s *chatSelection) bounds() (int, int) {
	first, last := s.start.y*s.frame.w+s.start.x, s.end.y*s.frame.w+s.end.x
	if first > last {
		first, last = last, first
	}
	if first > 0 && s.frame.cells[first].width == 0 {
		first--
	}
	if last > 0 && s.frame.cells[last].width == 0 {
		last--
	}
	return first, last
}
func (s *chatSelection) text() string {
	first, last := s.bounds()
	var result strings.Builder
	for row := first / s.frame.w; row <= last/s.frame.w; row++ {
		var line strings.Builder
		divider := s.wrapDivider(row)
		for i := max(first, row*s.frame.w); i <= min(last, (row+1)*s.frame.w-1); i++ {
			c := s.frame.cells[i]
			if c.width == 0 {
				continue
			}
			if i == divider {
				line.WriteByte(' ')
			} else if c.main >= 32 && c.main != 127 {
				line.WriteRune(c.main)
			}
			for _, r := range c.combining {
				if r >= 32 && r != 127 {
					line.WriteRune(r)
				}
			}
		}
		if row > first/s.frame.w {
			result.WriteByte('\n')
		}
		result.WriteString(strings.TrimRight(line.String(), " "))
	}
	return result.String()
}

// wrapDivider finds the divider in front of a wrapped Classic line, or returns
// -1. Only wrapped lines have nothing to the left of it. It is decoration, so
// copied text gets a space there.
func (s *chatSelection) wrapDivider(row int) int {
	if !s.classic {
		return -1
	}
	for i := row * s.frame.w; i < (row+1)*s.frame.w; i++ {
		switch s.frame.cells[i].main {
		case 0, ' ':
		case '│':
			return i
		default:
			return -1
		}
	}
	return -1
}
func (a *app) clearChatSelection() {
	if s := a.chatSelection; s != nil {
		if s.buffer.n != nil {
			a.view(s.buffer).Hold = s.held
		}
		a.chatSelection = nil
	}
}
func (a *app) chatMouse(e *tcell.EventMouse, action tview.MouseAction) (*tcell.EventMouse, tview.MouseAction) {
	if e == nil {
		return nil, action
	}
	if a.pages.HasPage("dialog") {
		return e, action
	}
	x, y := e.Position()
	if a.classic() && a.connectionBannerRows > 0 && a.connectionBanner.InRect(x, y) {
		if action == tview.MouseLeftDown {
			_, top, _, _ := a.connectionBanner.GetRect()
			if i := y - top; i >= 0 && i < len(a.bannerNetworks) {
				a.showNetworkStatus(a.bannerNetworks[i])
			}
		}
		return nil, action
	}
	if a.classic() && a.studio.open && a.studio.pane != nil && a.studio.pane.InRect(x, y) {
		if a.studioMouse(x, y, action) {
			return nil, action
		}
		return e, action
	}
	if action == tview.MouseLeftDown && a.classic() && a.classicClick(x, y) {
		return nil, action
	}
	if action == tview.MouseLeftDown && a.classic() && a.channelSelected() {
		left, top, width, _ := a.chrome.topic.GetRect()
		count := a.nickToggle(width)
		if count != "" && y == top && x >= left+width-1-cellWidth(count) && x < left+width {
			a.toggleNicks()
			return nil, action
		}
	}
	if action == tview.MouseLeftDown && !a.studio.open && a.splitSelection.n != nil && a.inInactiveSplit(x, y) {
		if isMentions(a.splitSelection) {
			return a.mentionsSplitMouse(e, action)
		}
		a.focusSplit()
		return nil, action
	}
	if a.chatSelection != nil && isMentions(a.splitSelection) {
		return a.mentionsSplitMouse(e, action)
	}
	if action == tview.MouseLeftDown && a.scrollIndicatorClicked(x, y) {
		if a.selected.n != nil {
			a.chrome.cursor = ""
			a.view(a.selected).Hold = false
			a.chat.ScrollToEnd()
			a.render()
		}
		return nil, action
	}
	if a.glyphClick(action, x, y) {
		return nil, action
	}
	if a.treeMouse(e, action) {
		return nil, action
	}
	if a.resizePanel(e, action, x) {
		return nil, action
	}
	if a.fsetMouse(e, action, x, y) {
		return nil, action
	}
	if a.helpMouse(action, x, y) {
		return nil, action
	}
	if action == tview.MouseLeftDown && !a.classic() && a.nicksVisible() && a.channelSelected() && a.selected.n.profile.Backend == "irkki" {
		left, top, width, height := a.nicks.GetInnerRect()
		offset, _ := a.nicks.GetScrollOffset()
		i := y - top + offset
		if x >= left && x < left+width && y >= top && y < top+height && i >= 0 && i < len(a.chrome.names) && a.chrome.names[i] != "" {
			a.remoteNickMenu(a.chrome.names[i])
			return nil, action
		}
	}
	f := a.chatFrame
	inside := f.w > 0 && f.h > 0 && x >= f.x && x < f.x+f.w && y >= f.y && y < f.y+f.h
	point := func() chatPoint { return chatPoint{max(0, min(f.w-1, x-f.x)), max(0, min(f.h-1, y-f.y))} }
	switch action {
	case tview.MouseLeftDown:
		if inside {
			a.clearChatSelection()
			held := false
			if a.selected.n != nil {
				held = a.view(a.selected).Hold
				a.view(a.selected).Hold = true
			}
			p := point()
			a.chatSelection = &chatSelection{classic: a.classic(), buffer: a.selected, frame: f, start: p, end: p, dragging: true, held: held}
			a.ui.SetFocus(a.chat)
			return nil, action
		}
		a.clearChatSelection()
	case tview.MouseMove, tview.MouseLeftUp:
		if s := a.chatSelection; s != nil && s.dragging {
			s.end = point()
			// tview can derive an up action from the same event after move.
			// Keep its original event alive until that up action is delivered.
			if action == tview.MouseMove {
				return e, action
			}
			if action == tview.MouseLeftUp {
				s.dragging = false
				if s.start == s.end {
					if raw := a.linkAt(s.start.x+f.x, s.start.y+f.y); raw != "" {
						a.clearChatSelection()
						go func() {
							if err := openTerminalLink(raw); err != nil {
								a.post(func() { a.message("Could not open link: " + err.Error()) })
							}
						}()
						return nil, action
					}
					a.clearChatSelection()
					if a.clickRow(s.start.x, s.start.y) {
						return nil, action
					}
					a.render()
				}
			}
			return nil, action
		}
	case tview.MouseScrollUp, tview.MouseScrollDown:
		a.clearChatSelection()
		if inside && a.selected.n != nil {
			row, _ := a.chat.GetScrollOffset()
			if action == tview.MouseScrollUp {
				row--
				if row <= 0 {
					a.remoteScrollTop()
				}
			} else {
				row++
			}
			if a.followAtEnd(row) {
				return nil, action
			}
			a.chrome.cursor = ""
			a.view(a.selected).Hold = true
			a.updateScrollIndicator()
		}
	}
	return e, action
}

// mentionsSplitMouse keeps the read-only Mentions pane selectable without
// promoting it to the input buffer. The normal chat selection and clipboard
// paths are reused so dragging, Ctrl+C, and single-click links behave the same.
func (a *app) mentionsSplitMouse(e *tcell.EventMouse, action tview.MouseAction) (*tcell.EventMouse, tview.MouseAction) {
	x, y := e.Position()
	rx, ry, rw, rh := a.splitChat.GetInnerRect()
	point := func() chatPoint { return chatPoint{max(0, min(rw-1, x-rx)), max(0, min(rh-1, y-ry))} }
	inside := rw > 0 && rh > 0 && x >= rx && x < rx+rw && y >= ry && y < ry+rh
	switch action {
	case tview.MouseLeftDown:
		if !inside {
			return e, action
		}
		a.clearChatSelection()
		p := point()
		a.chatSelection = &chatSelection{classic: a.classic(), buffer: a.selected, frame: a.splitFrame(), start: p, end: p, dragging: true}
		return nil, action
	case tview.MouseMove, tview.MouseLeftUp:
		if s := a.chatSelection; s != nil && s.dragging {
			s.end = point()
			if action == tview.MouseMove {
				return e, action
			}
			s.dragging = false
			if s.start == s.end {
				if raw := a.linkAt(s.start.x+s.frame.x, s.start.y+s.frame.y); raw != "" {
					a.clearChatSelection()
					go func() {
						if err := openTerminalLink(raw); err != nil {
							a.post(func() { a.message("Could not open link: " + err.Error()) })
						}
					}()
					return nil, action
				}
				a.clearChatSelection()
				a.render()
			}
			return nil, action
		}
	}
	return e, action
}

func (a *app) splitFrame() chatFrame {
	x, y, w, h := a.splitChat.GetInnerRect()
	f := chatFrame{x: x, y: y, w: w, h: h}
	for row := 0; row < h; row++ {
		for col := 0; col < w; col++ {
			r, c, _, width := a.screen.GetContent(x+col, y+row)
			f.cells = append(f.cells, chatCell{r, append([]rune(nil), c...), width})
			if width == 2 && col+1 < w {
				f.cells = append(f.cells, chatCell{})
				col++
			}
		}
	}
	return f
}

func (a *app) linkAt(x, y int) string {
	f := a.chatFrame
	if f.w == 0 || f.h == 0 || x < f.x || x >= f.x+f.w || y < f.y || y >= f.y+f.h {
		return ""
	}
	row := y - f.y
	column := x - f.x
	if c := a.transcript(); c != nil {
		// The screen only shows part of a wrapped link. Its tags have all of it.
		top, _ := a.chat.GetScrollOffset()
		if lines := strings.Split(c.text, "\n"); top+row < len(lines) {
			if link := linkInTags(lines[top+row], column); link != "" {
				return link
			}
		}
	}
	runes := make([]rune, 0, f.w)
	columns := make([]int, 0, f.w)
	for col := 0; col < f.w; col++ {
		cell := f.cells[row*f.w+col]
		if cell.width == 0 {
			continue
		}
		runes = append(runes, cell.main)
		columns = append(columns, col)
	}
	line := string(runes)
	for _, match := range chatURL.FindAllStringIndex(line, -1) {
		start, end := len([]rune(line[:match[0]])), len([]rune(line[:match[1]]))
		for i := start; i < end && i < len(columns); i++ {
			if columns[i] != column {
				continue
			}
			raw := line[match[0]:match[1]]
			link := strings.TrimRight(raw, ".,!?;:")
			for _, pair := range [][2]string{{"(", ")"}, {"[", "]"}, {"{", "}"}} {
				for strings.HasSuffix(link, pair[1]) && strings.Count(link, pair[1]) > strings.Count(link, pair[0]) {
					link = strings.TrimSuffix(link, pair[1])
				}
			}
			u, err := url.Parse(link)
			if err == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") {
				return link
			}
		}
	}
	return ""
}
func (a *app) copyChat() {
	if a.chatSelection == nil {
		return
	}
	text := a.chatSelection.text()
	a.clearChatSelection()
	a.render()
	if text == "" {
		return
	}
	a.copyTerminalText(text, "Chat text copied")
}

func (a *app) copyTerminalText(text, success string) {
	// OSC 52 reaches the user's terminal, including over SSH. Acceptance is a
	// terminal preference, so never claim it succeeded without a local helper.
	if a.screen != nil {
		a.screen.SetClipboard([]byte(text))
	}
	a.message("Copy requested through terminal; terminal clipboard permission may be needed")
	// No shell interpolation: selected text goes only to stdin of a fixed helper.
	go func() {
		copyLocal := a.clipboard
		if copyLocal == nil {
			copyLocal = localClipboard
		}
		if err := copyLocal(a.ctx, text); err == nil {
			a.post(func() { a.message(success) })
		}
	}()
}
func localClipboard(parent context.Context, text string) error {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	var name string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		name = "/usr/bin/pbcopy"
	case "windows":
		name = "powershell.exe"
		args = []string{"-NoProfile", "-NonInteractive", "-Command", "[Console]::InputEncoding=[Text.UTF8Encoding]::new(); Set-Clipboard -Value ([Console]::In.ReadToEnd())"}
	default:
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			name = "wl-copy"
		} else if os.Getenv("DISPLAY") != "" {
			name = "xclip"
			args = []string{"-selection", "clipboard"}
		} else {
			return exec.ErrNotFound
		}
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}
