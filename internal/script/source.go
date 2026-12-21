package script

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Source is the code of one script, for reading.
type Source struct {
	Name, Version string
	Path          string // the file shown, empty for an online script
	Online        bool   // fetched from the script repository, not installed
	Folder        bool   // a folder script: Path is its init.lua, other files are not shown
	Text          string
	Truncated     bool // the file was longer than the size a script may have
}

// Source returns the code of the script called name. An installed script is read
// from disk. One that is only published is downloaded and checked against the
// index hash first, so what you read is what /script install would keep. It can
// go to the network, so call it off the UI goroutine.
func (m *Manager) Source(ctx context.Context, name string) (Source, error) {
	if src, err := m.LocalSource(name); err == nil || !ValidName(name) || exists(m.Root, name) || exists(filepath.Join(m.Root, AutoloadDir), name) {
		return src, err
	}
	m.omu.Lock()
	online := append([]CatalogEntry(nil), m.online...)
	m.omu.Unlock()
	entry := pick(online, name)
	if entry == nil {
		catalog, err := m.Catalog(ctx)
		if err != nil {
			return Source{}, err
		}
		entry = pick(catalog, name)
	}
	if entry == nil {
		return Source{}, fmt.Errorf("no script called %q here or in the official list", name)
	}
	data, err := m.fetch(ctx, m.catalogBase()+entry.Path, maxScriptSize)
	if err != nil {
		return Source{}, err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != strings.ToLower(entry.SHA256) {
		return Source{}, fmt.Errorf("%s does not match its published checksum; it is not shown", name)
	}
	return Source{Name: name, Version: entry.Version, Online: true, Text: string(data)}, nil
}

func pick(list []CatalogEntry, name string) *CatalogEntry {
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	return nil
}

// LocalSource reads the installed entry point without contacting the catalog.
func (m *Manager) LocalSource(name string) (Source, error) {
	if !ValidName(name) {
		return Source{}, fmt.Errorf("invalid script name %q", name)
	}
	if src, err := find(m.Root, name); err == nil {
		f, err := os.Open(src.entry)
		if err != nil {
			return Source{}, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxScriptSize+1))
		if err != nil {
			return Source{}, err
		}
		out := Source{Name: name, Version: src.header.Version, Path: src.entry, Folder: src.dir != ""}
		if len(data) > maxScriptSize {
			data, out.Truncated = data[:maxScriptSize], true
		}
		out.Text = string(data)
		return out, nil
	} else {
		return Source{}, err
	}
}
