// Package openurl opens a web link in the user's browser. Only http and https
// links are opened, and never through a shell.
package openurl

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Open starts the system browser for link.
func Open(link string) error {
	if !Valid(link) {
		return errors.New("only http and https links can be opened")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", link)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	default:
		cmd = exec.Command("xdg-open", link)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// OpenFile opens a local file in the system's default application. The path
// must be absolute and name an existing regular file; it is passed as one
// argument, never through a shell.
func OpenFile(path string) error {
	cmd, err := fileCommand(runtime.GOOS, path)
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// OpenInEditor opens a local file in the system's text editor, under the same
// rules as OpenFile. onFail, when not nil, is told if the opener exits with an
// error after it has started.
func OpenInEditor(path string, onFail func(error)) error {
	cmd, err := editorCommand(runtime.GOOS, path)
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		if err := cmd.Wait(); err != nil && onFail != nil {
			onFail(err)
		}
	}()
	return nil
}

// editorCommand is fileCommand, except on macOS, where "-t" asks for the text
// editor: there may be no application for the file's extension.
func editorCommand(goos, path string) (*exec.Cmd, error) {
	cmd, err := fileCommand(goos, path)
	if err == nil && goos == "darwin" {
		cmd = exec.Command("open", "-t", "--", path)
	}
	return cmd, err
}

// fileCommand builds the opener for goos. It is separate so tests can check
// the arguments without starting anything.
func fileCommand(goos, path string) (*exec.Cmd, error) {
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\r\n\x00") {
		return nil, errors.New("not an absolute file path")
	}
	if fi, err := os.Stat(path); err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	switch goos {
	case "darwin":
		// "--" so a path can never be read as an option.
		return exec.Command("open", "--", path), nil
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", path), nil
	default:
		return exec.Command("xdg-open", path), nil
	}
}

// Valid reports whether link is an http(s) URL with a host.
func Valid(link string) bool {
	u, err := url.Parse(link)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && !strings.ContainsAny(link, " \r\n\x00")
}

var linkPattern = regexp.MustCompile(`https?://[^\s<>"']+`)

// Find returns the web links in text, in order, without trailing punctuation.
func Find(text string) []string {
	var out []string
	for _, m := range linkPattern.FindAllString(text, -1) {
		m = strings.TrimRight(m, ".,;:!?)]}")
		if Valid(m) {
			out = append(out, m)
		}
	}
	return out
}

// Short is a link cut to a length that fits a chip.
func Short(link string, max int) string {
	s := strings.TrimPrefix(strings.TrimPrefix(link, "https://"), "http://")
	s = strings.TrimSuffix(s, "/")
	if r := []rune(s); len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
