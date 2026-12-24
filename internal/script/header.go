package script

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Header is the metadata a script declares about itself.
type Header struct {
	Name         string   `toml:"name"`
	Version      string   `toml:"version"`
	Author       string   `toml:"author"`
	Description  string   `toml:"description"`
	Permissions  []string `toml:"permissions"`
	Dependencies []string `toml:"dependencies"`
	Hosts        []string `toml:"hosts"`
}

// Known permissions. exec is deliberately absent.
const (
	PermLog = "log"
	PermNet = "net"
	// PermSysinfo exposes OS, hardware and uptime without machine identity.
	PermSysinfo = "sysinfo"
	// PermMedia reads metadata published by local media players.
	PermMedia = "media"
	// PermControl lets a script switch buffers, edit the ignore list, join and
	// leave channels, open conversations and set an away message.
	PermControl = "control"
	// PermEncryption grants session controls, fingerprint trust and plaintext opt-out.
	PermEncryption = "encryption"
)

var labelRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// validHost accepts a lowercase hostname or IPv4 literal: dot separated labels of
// letters, digits and hyphens, none starting or ending with a hyphen.
func validHost(h string) bool {
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for _, l := range strings.Split(h, ".") {
		if !labelRE.MatchString(l) {
			return false
		}
	}
	return true
}

var nameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// ValidName reports whether name is safe to use as a script name and as a
// directory name under data/ and logs/.
func ValidName(name string) bool { return nameRE.MatchString(name) && !reserved[name] }

// Folders inside the scripts folder that belong to Irkki.
var reserved = map[string]bool{"data": true, "logs": true, "state": true, "autoload": true}

// AutoloadDir is the folder inside the scripts folder whose scripts load at
// startup.
const AutoloadDir = "autoload"

// Validate checks the header after the name has been defaulted.
func (h *Header) Validate() error {
	if !ValidName(h.Name) {
		return fmt.Errorf("invalid script name %q", h.Name)
	}
	deps := map[string]bool{}
	for _, d := range h.Dependencies {
		if !ValidName(d) || d == h.Name || deps[d] {
			return fmt.Errorf("invalid dependency %q", d)
		}
		deps[d] = true
	}
	seen := map[string]bool{}
	for _, p := range h.Permissions {
		if p != PermLog && p != PermNet && p != PermControl && p != PermEncryption && p != PermSysinfo && p != PermMedia {
			return fmt.Errorf("unknown permission %q", p)
		}
		if seen[p] {
			return fmt.Errorf("duplicate permission %q", p)
		}
		seen[p] = true
	}
	if seen[PermNet] && len(h.Hosts) == 0 {
		return errors.New(`permission "net" needs a hosts list`)
	}
	if !seen[PermNet] && len(h.Hosts) > 0 {
		return errors.New(`hosts is only valid with permission "net"`)
	}
	for i, host := range h.Hosts {
		host = strings.ToLower(strings.TrimSpace(host))
		if !validHost(host) {
			return fmt.Errorf("invalid host %q", h.Hosts[i])
		}
		h.Hosts[i] = host
	}
	return nil
}

// Has reports whether the script requested permission p.
func (h Header) Has(p string) bool {
	for _, q := range h.Permissions {
		if q == p {
			return true
		}
	}
	return false
}

const (
	blockOpen  = "--[[irkki"
	blockClose = "]]"
)

// parseBlock reads the --[[irkki ... ]] comment at the top of src.
func parseBlock(src []byte) (Header, error) {
	var h Header
	s := bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
	s = bytes.TrimLeft(s, " \t\r\n")
	if !bytes.HasPrefix(s, []byte(blockOpen)) {
		return h, nil
	}
	s = s[len(blockOpen):]
	end := bytes.Index(s, []byte(blockClose))
	if end < 0 {
		return h, errors.New("unterminated --[[irkki header")
	}
	if _, err := toml.Decode(string(s[:end]), &h); err != nil {
		return h, fmt.Errorf("header: %w", err)
	}
	return h, nil
}

// source is a script found on disk.
type source struct {
	header   Header
	entry    string // path of the Lua file to run
	dir      string // set for folder scripts
	autoload bool   // lives in the autoload folder
}

// find locates the script called name: name.lua or name/init.lua, in root or
// in root/autoload. A name present in both places is an error.
func find(root, name string) (source, error) {
	if !ValidName(name) {
		return source{}, fmt.Errorf("invalid script name %q", name)
	}
	a, aerr := findIn(root, name)
	b, berr := findIn(filepath.Join(root, AutoloadDir), name)
	b.autoload = true
	switch {
	case exists(root, name) && exists(filepath.Join(root, AutoloadDir), name):
		return source{}, fmt.Errorf("%s is in both the scripts folder and %s/; remove one", name, AutoloadDir)
	case exists(filepath.Join(root, AutoloadDir), name):
		return b, berr
	default:
		return a, aerr
	}
}

// exists reports whether dir holds a script file or folder called name.
func exists(dir, name string) bool {
	return isFile(filepath.Join(dir, name+".lua")) || isFile(filepath.Join(dir, name, "init.lua"))
}

func findIn(root, name string) (source, error) {
	file := filepath.Join(root, name+".lua")
	dir := filepath.Join(root, name)
	var src source
	var hdr Header
	switch {
	case isFile(file):
		b, err := os.ReadFile(file)
		if err != nil {
			return src, err
		}
		if hdr, err = parseBlock(b); err != nil {
			return src, err
		}
		src = source{entry: file}
	case isFile(filepath.Join(dir, "init.lua")):
		src = source{entry: filepath.Join(dir, "init.lua"), dir: dir}
		if p := filepath.Join(dir, "script.toml"); isFile(p) {
			if _, err := toml.DecodeFile(p, &hdr); err != nil {
				return src, fmt.Errorf("script.toml: %w", err)
			}
		}
	default:
		return src, fmt.Errorf("no script named %q", name)
	}
	if hdr.Name == "" {
		hdr.Name = name
	}
	if hdr.Name != name {
		return src, fmt.Errorf("header name %q does not match file name %q", hdr.Name, name)
	}
	if err := hdr.Validate(); err != nil {
		return src, err
	}
	src.header = hdr
	return src, nil
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// Available lists the script names present in root and in root/autoload.
func Available(root string) []string {
	seen := map[string]bool{}
	var out []string
	for _, dir := range []string{root, filepath.Join(root, AutoloadDir)} {
		for _, n := range listDir(dir) {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// Autoloaded lists the script names in root/autoload, sorted.
func Autoloaded(root string) []string {
	out := listDir(filepath.Join(root, AutoloadDir))
	sort.Strings(out)
	return out
}

func listDir(root string) []string {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		n := e.Name()
		switch {
		case e.IsDir() && isFile(filepath.Join(root, n, "init.lua")) && ValidName(n):
			out = append(out, n)
		case !e.IsDir() && strings.HasSuffix(n, ".lua") && ValidName(strings.TrimSuffix(n, ".lua")):
			out = append(out, strings.TrimSuffix(n, ".lua"))
		}
	}
	return out
}
