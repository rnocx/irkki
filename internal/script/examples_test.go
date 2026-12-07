package script

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// officialScripts is a checkout of the irkki-scripts repository: the folder
// named by IRKKI_SCRIPTS, or an irkki-scripts folder next to this repository.
// The tests that need it skip when it is not there.
func officialScripts(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("IRKKI_SCRIPTS")
	if dir == "" {
		dir = "../../../irkki-scripts"
	}
	dir = filepath.Join(dir, "scripts")
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Skip("no irkki-scripts checkout; set IRKKI_SCRIPTS to its folder")
	}
	return dir
}

// The scripts in the irkki-scripts repository are what the guide points
// people at, so they must load and behave as described.
func TestShippedExamplesWork(t *testing.T) {
	files := map[string]string{}
	paths, _ := filepath.Glob(filepath.Join(officialScripts(t), "*.lua"))
	if len(paths) < 6 {
		t.Fatalf("found %d examples", len(paths))
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(p)] = string(b)
	}
	m, h, k := withHost(t, files)
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".lua")
		if src, err := find(m.Root, name); err == nil && len(src.header.Permissions) > 0 {
			approve(t, m, name)
		}
		if err := m.Load(name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if out := k.all(); out != "" {
		t.Fatalf("reports while loading: %s", out)
	}

	// autoreply answers !ping once, then waits.
	ping := msg("!ping")
	ping.Time = time.Unix(1000, 0)
	m.Message(ping)
	ping.Time = time.Unix(1003, 0)
	m.Message(ping)
	if len(h.sends) != 1 || h.sends[0].text != "pong" {
		t.Fatalf("sends %+v", h.sends)
	}
	// hide-spam hides and shortens.
	if v := m.Message(msg("get FREE followers now")); !v.Hide {
		t.Error("spam not hidden")
	}
	if v := m.Message(msg("so    good")); !v.Changed || v.Text != "so good" {
		t.Errorf("shorten: %+v", v)
	}
	// shrug rewrites typed input; hello prints.
	in := m.Input(InputEvent{Network: "libera", Buffer: "#go", Text: "shrug"})
	if !in.Changed || !strings.Contains(in.Text, "ツ") {
		t.Errorf("shrug: %+v", in)
	}
	if err := m.RunCommand("/hello", "Ada", CommandContext{Network: "libera", Buffer: "#go"}); err != nil {
		t.Error(err)
	}
	time.Sleep(100 * time.Millisecond)
	h.mu.Lock()
	defer h.mu.Unlock()
	got := strings.Join(h.prints, "\n")
	if !strings.Contains(got, "Hello, Ada!") {
		t.Errorf("prints: %q", got)
	}
}

func TestSlapExampleSendsRotatingActions(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(officialScripts(t), "slap.lua"))
	if err != nil {
		t.Fatal(err)
	}
	m, h, _ := withHost(t, map[string]string{"slap.lua": string(b)})
	if err := m.Load("slap"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if err := m.RunCommand("/slap", "bob extra", CommandContext{Network: "libera", Buffer: "#go"}); err != nil {
			t.Fatal(err)
		}
	}
	m.RunCommand("/hug", "al", CommandContext{Network: "libera", Buffer: "#go"})
	m.RunCommand("/slap", "", CommandContext{Network: "libera", Buffer: "#go"})
	want := []string{"slaps bob around a bit with a large trout", "slaps bob with a wet haddock", "slaps bob with a rubber chicken", "slaps bob around a bit with a large trout", "hugs al"}
	if len(h.sends) != len(want) {
		t.Fatalf("sends %+v", h.sends)
	}
	for i, w := range want {
		if h.sends[i].text != w || !h.sends[i].action || h.sends[i].name != "#go" {
			t.Errorf("send %d = %+v, want action %q", i, h.sends[i], w)
		}
	}
	if len(h.prints) != 1 || !strings.Contains(h.prints[0], "Usage: /slap") {
		t.Errorf("prints %v", h.prints)
	}
}
