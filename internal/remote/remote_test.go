package remote

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
)

func testStore(t *testing.T) *credentials.Vault {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("AppData", home)
	v := credentials.NewVault(filepath.Join(home, "credentials.enc"))
	v.SetKDF(credentials.KDF{Time: 1, Memory: 8, Threads: 1})
	if err := v.Create("a long master password"); err != nil {
		t.Fatal(err)
	}
	return v
}

// Remotes saved by earlier versions still load.
func TestStoredFormat(t *testing.T) {
	v := testStore(t)
	if err := v.Set("irkki:remote:v1:home", `{"URL":"https://relay.example.org","Password":"a relay password","AllowPlain":false}`); err != nil {
		t.Fatal(err)
	}
	login, err := Load(v, "home")
	if err != nil || login.URL != "https://relay.example.org" || login.Password != "a relay password" {
		t.Fatal(login, err)
	}
}

// Replacing a destination stops both clients signing in to it by themselves.
func TestSaveTurnsAutoconnectOff(t *testing.T) {
	v := testStore(t)
	login := Login{URL: "https://relay.example.org", Password: "a relay password"}
	if err := Save(v, "home", login); err != nil {
		t.Fatal(err)
	}
	if err := SaveIndex("home", true, false); err != nil {
		t.Fatal(err)
	}
	if err := SetDesktopAutoconnect("home", true); err != nil {
		t.Fatal(err)
	}
	if err := Save(v, "home", login); err != nil {
		t.Fatal(err)
	}
	cfg, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		t.Fatal(err)
	}
	if cfg.RemoteAutoconnect["home"] || len(cfg.Desktop.RemoteAutoconnect) != 0 || !slices.Equal(Names(cfg), []string{"home"}) {
		t.Fatal(cfg.RemoteAutoconnect, cfg.Desktop.RemoteAutoconnect)
	}
	// A failed replacement leaves both settings as they were.
	if err := SaveIndex("home", true, false); err != nil {
		t.Fatal(err)
	}
	if err := SetDesktopAutoconnect("home", true); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	if Save(v, "home", login) == nil {
		t.Fatal("saved into a locked store")
	}
	if cfg, _ = core.LoadConfig(); !cfg.RemoteAutoconnect["home"] || !slices.Equal(cfg.Desktop.RemoteAutoconnect, []string{"home"}) {
		t.Fatal("settings not restored", cfg.RemoteAutoconnect, cfg.Desktop.RemoteAutoconnect)
	}
	if Save(v, "other", login) == nil {
		t.Fatal("saved into a locked store")
	}
	cfg, _ = core.LoadConfig()
	if _, listed := cfg.RemoteAutoconnect["other"]; listed {
		t.Fatal("listed without a password")
	}
	if err := v.Unlock("a long master password"); err != nil {
		t.Fatal(err)
	}
	if err := Remove(v, "home"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Get(Key("home")); !errors.Is(err, credentials.ErrNotFound) {
		t.Fatal("password left", err)
	}
}

func TestMergeAndFresh(t *testing.T) {
	at := time.Now()
	line := func(cursor uint64, text string) relayapi.Line {
		return relayapi.Line{Cursor: cursor, At: at.Add(time.Duration(cursor) * time.Millisecond), Text: text, Highlight: true}
	}
	b := &core.Buffer{}
	first := Merge(b, relayapi.Buffer{HasOlder: true, Lines: []relayapi.Line{line(5, "five"), line(6, "six")}}, nil, false, Window{}, false)
	b.ReplaceRemoteWindow(first.Entries)
	// Older lines fetched here stay across an exact overlap.
	b.ReplaceRemoteWindow(append([]core.Entry{Entry(line(4, "four"), b)}, b.Entries...))
	next := Merge(b, relayapi.Buffer{HasOlder: true, Lines: []relayapi.Line{line(6, "six"), line(7, "seven")}}, nil, false, Window{More: true, Expanded: true}, false)
	if got := texts(next.Entries); !slices.Equal(got, []string{"four", "five", "six", "seven"}) {
		t.Fatal(got)
	}
	// A gap drops what came before.
	gap := Merge(b, relayapi.Buffer{Lines: []relayapi.Line{line(20, "twenty")}}, nil, true, Window{Expanded: true}, false)
	if !gap.Gap || !slices.Equal(texts(gap.Entries), []string{"twenty"}) {
		t.Fatal(gap.Gap, texts(gap.Entries))
	}
	fresh, newest := Fresh(relayapi.Buffer{Lines: []relayapi.Line{line(8, "new")}}, nil, 7)
	if fresh == nil || newest != 8 {
		t.Fatal(fresh, newest)
	}
	if fresh, _ := Fresh(relayapi.Buffer{Lines: []relayapi.Line{line(3, "old")}}, nil, 7); fresh != nil {
		t.Fatal("alerted for an old line")
	}
}

func texts(entries []core.Entry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Text)
	}
	return out
}

func TestRoute(t *testing.T) {
	chats := []Chat{
		{ID: relay.ID(1), Server: "a", Writable: true},
		{ID: relay.ID(2), Server: "a", Writable: true, Channel: true, Has: func(n string) bool { return n == "ann" }},
		{ID: relay.ID(3), Server: "b", Writable: true, Channel: true},
	}
	for _, tc := range []struct {
		server, text string
		want         relay.ID
	}{
		{"a", "/join #x", 2}, {"b", "/join #x", 3}, {"a", "/query ann", 2}, {"a", "/msg NickServ hi", 2},
		{"", "/join #x", 0}, {"a", "/query bob", 0}, {"a", "hello", 0}, {"a", "/op ann", 0}, {"c", "/join #x", 0},
	} {
		if got, err := Route(tc.server, tc.text, chats); got != tc.want || (err == nil) != (tc.want != 0) {
			t.Error(tc.server, tc.text, got, err)
		}
	}
}
