package script

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyEditRestoresAndGuardsSource(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
	defer m.Close()
	path := filepath.Join(m.Root, "demo.lua")
	original := `irkki.status("ok")`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.Load("demo"); err != nil {
		t.Fatal(err)
	}
	src, err := m.Source(t.Context(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"function (", `error("failure")`, "--[[irkki\nname='other'\n]]"} {
		if err = m.ApplyEdit(src, bad); err == nil {
			t.Fatal("accepted", bad)
		}
		if b, _ := os.ReadFile(path); string(b) != original || m.Scripts()[0].Status() != "ok" {
			t.Fatal("failed to restore", bad)
		}
	}
	var approval *ApprovalError
	if err = m.ApplyEdit(src, "--[[irkki\npermissions=['log']\n]]"); !errors.As(err, &approval) {
		t.Fatal(err)
	}
	if err = m.ApplyEdit(src, `irkki.status("changed")`); err != nil {
		t.Fatal(err)
	}
	if err = m.ApplyEdit(src, original); err == nil {
		t.Fatal("stale edit overwrote file")
	}
}

func TestInstallReviewedDependencies(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
	defer m.Close()
	m.online = []CatalogEntry{{Name: "demo", Dependencies: []string{"util"}}, {Name: "util", Dependencies: []string{"demo"}}}
	if _, err := m.InstallPlan("demo"); err == nil {
		t.Fatal("cycle")
	}
	m.online[1].Dependencies = nil
	files := map[string]string{"/scripts/demo.lua": "--[[irkki\nname='demo'\ndependencies=['util']\n]]", "/scripts/util.lua": "--[[irkki\nname='util'\n]]"}
	for i, e := range m.online {
		path := "scripts/" + e.Name + ".lua"
		m.online[i].Path = path
		m.online[i].SHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(files["/"+path])))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, files[r.URL.Path]) }))
	defer srv.Close()
	m.CatalogBase = srv.URL
	plan, err := m.InstallPlan("demo")
	if err != nil || len(plan) != 2 || plan[0].Name != "util" {
		t.Fatal(plan, err)
	}
	if _, err = m.InstallReviewed(t.Context(), plan, false); err != nil {
		t.Fatal(err)
	}
	if len(m.Scripts()) != 0 || len(Available(m.Root)) != 2 {
		t.Fatal("expected both installed, neither loaded")
	}
	if err = m.Load("demo"); err != nil {
		t.Fatal(err)
	}
}

func TestShutdownDeliveredOnce(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
	if err := os.WriteFile(filepath.Join(m.Root, "demo.lua"), []byte(`irkki.on("shutdown",function() end)`), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	m.Trace = func(name, event string, err error) {
		if event == "shutdown" && err == nil {
			calls++
		}
	}
	if err := m.Load("demo"); err != nil {
		t.Fatal(err)
	}
	m.Close()
	m.Close()
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestTryEventCapturesOutput(t *testing.T) {
	result, err := TryEvent(`irkki.on("message",function(ev) irkki.say(ev.nick) end)`, "message")
	if err != nil || result != "Would send iris" {
		t.Fatal(result, err)
	}
	if _, err = TryEvent(`irkki.on("shutdown",function() error("boom") end)`, "shutdown"); err == nil {
		t.Fatal("missing error")
	}
}

func TestLuaGuideTrial(t *testing.T) {
	guide, err := os.ReadFile("../../docs/writing-scripts.md")
	if err != nil {
		t.Fatal(err)
	}
	// A Windows checkout can have CRLF line endings.
	text := strings.ReplaceAll(string(guide), "\r\n", "\n")
	parts := strings.Split(text, "```lua\n")
	if len(parts) < 3 {
		t.Fatal("missing Lua guide examples")
	}
	hello, _, _ := strings.Cut(parts[1], "```")
	extension, _, _ := strings.Cut(parts[2], "```")
	if got, err := TryEvent(hello+extension, "reconnected"); err != nil || got != "Back on sample" {
		t.Fatal(got, err)
	}
}
