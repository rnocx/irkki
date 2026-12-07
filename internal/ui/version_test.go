package ui

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"github.com/rnocx/irkki/internal/version"
)

// Fyne's test driver runs Do callbacks on the calling worker. Queue them so the
// send acknowledgement finishes on the test thread before cleanup.
type versionTestDriver struct {
	fyne.Driver
	jobs chan func()
}

func (d *versionTestDriver) DoFromGoroutine(fn func(), wait bool) {
	done := make(chan struct{})
	d.jobs <- func() { fn(); close(done) }
	if wait {
		<-done
	}
}

type versionTestApp struct {
	fyne.App
	driver fyne.Driver
}

func (a *versionTestApp) Driver() fyne.Driver { return a.driver }

func TestVersionCommandStaysLocalOnEveryBackend(t *testing.T) {
	for _, backend := range []string{"", "weechat", "injected", "injected-api"} {
		t.Run("backend="+backend, func(t *testing.T) {
			_, v, _, chat := scriptFixture(t, nil)
			v.profile.Backend = backend
			v.input.SetText("/version")
			v.input.OnSubmitted("/version")
			lines := v.history["#go"]
			if len(lines) != 1 || lines[0].Text != version.Get().String() || lines[0].Author != "" {
				t.Fatalf("local version output = %+v", lines)
			}
			if len(chat.writes()) != 0 || v.input.Text != "" {
				t.Fatal("local command was sent or left in the composer")
			}
		})
	}
}

func TestVersionCommandCanSendToConversation(t *testing.T) {
	_, v, _, chat := scriptFixture(t, nil)
	app := fyne.CurrentApp()
	driver := &versionTestDriver{Driver: app.Driver(), jobs: make(chan func(), 8)}
	fyne.SetCurrentApp(&versionTestApp{App: app, driver: driver})
	t.Cleanup(func() { fyne.SetCurrentApp(app) })
	v.input.SetText("/version -o")
	v.input.OnSubmitted("/version -o")
	deadline := time.After(3 * time.Second)
	for {
		select {
		case fn := <-driver.jobs:
			fn()
			if v.input.Text != "" {
				continue
			}
			sent := chat.writes()
			if len(sent) != 1 || sent[0] != "#go "+version.Get().String() {
				t.Fatalf("sent = %v", sent)
			}
			return
		case <-deadline:
			t.Fatal("explicit version output was not acknowledged")
		}
	}
}

func TestVersionCommandRejectsInvalidArguments(t *testing.T) {
	for _, text := range []string{"/version -x", "/version -o extra"} {
		if _, err := parseCommand(text, "#go"); err == nil || !strings.Contains(err.Error(), "/version [-o]") {
			t.Fatalf("%q returned %v", text, err)
		}
	}
	_, v, _, chat := scriptFixture(t, nil)
	v.selectBuffer("Server")
	v.input.OnSubmitted("/version -o")
	if len(chat.writes()) != 0 || len(v.history["Server"]) != 0 {
		t.Fatal("version output was sent without a conversation")
	}
}
