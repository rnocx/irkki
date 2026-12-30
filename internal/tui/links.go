package tui

import (
	"context"
	"github.com/rivo/tview"
	"net/url"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var chatURL = regexp.MustCompile(`https?://[^\s<>]+`)

// tview's fourth style field becomes a tcell URL/OSC 8 hyperlink. The visible
// label remains the actual URL; only HTTP(S) targets are generated from text.
// Links are drawn in color and followed by after, the color of the text around
// them. Without a color they are underlined instead.
func terminalLinks(text, color, after string) string {
	start, end := "["+color+":::", "["+after+":::-]"
	if color == "" {
		start, end = "[::u:", "[::U:-]"
	}
	var out strings.Builder
	position := 0
	for _, match := range chatURL.FindAllStringIndex(text, -1) {
		out.WriteString(tview.Escape(text[position:match[0]]))
		raw := text[match[0]:match[1]]
		link := strings.TrimRight(raw, ".,!?;:")
		for _, pair := range [][2]string{{"(", ")"}, {"[", "]"}, {"{", "}"}} {
			for strings.HasSuffix(link, pair[1]) && strings.Count(link, pair[1]) > strings.Count(link, pair[0]) {
				link = strings.TrimSuffix(link, pair[1])
			}
		}
		u, err := url.Parse(link)
		if err == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") {
			target := strings.NewReplacer("[", "%5B", "]", "%5D").Replace(u.String())
			// Keep the OSC 8 target in tview's fourth style field. The color keeps
			// links obvious in terminals that do not render OSC 8 specially.
			out.WriteString(start + target + "]" + tview.Escape(link) + end)
			out.WriteString(tview.Escape(raw[len(link):]))
		} else {
			out.WriteString(tview.Escape(raw))
		}
		position = match[1]
	}
	out.WriteString(tview.Escape(text[position:]))
	return out.String()
}

func openTerminalLink(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var command string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		command, args = "open", []string{u.String()}
	case "windows":
		command, args = "rundll32.exe", []string{"url.dll,FileProtocolHandler", u.String()}
	default:
		command, args = "xdg-open", []string{u.String()}
	}
	return exec.CommandContext(ctx, command, args...).Run()
}
