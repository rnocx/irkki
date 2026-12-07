package ui

import (
	"encoding/json"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
	"strings"
	"testing"
)

func TestDesktopSavedCredentialHint(t *testing.T) {
	v := featureView(t)
	profiles := []connectionProfile{{ID: "saved", Name: "Saved Injected", Backend: "injected", Address: "injected-irc.com:443", Nick: "irkki", RememberPassword: true}}
	data, _ := json.Marshal(profiles)
	v.app.Preferences().SetString("connections", string(data))
	v.showConnections(false)
	var form *widget.Form
	visitWidgets(v.w.Canvas().Overlays().Top(), func(o fyne.CanvasObject) {
		if f, ok := o.(*widget.Form); ok {
			for _, item := range f.Items {
				if item.Text == "Saved" {
					form = f
				}
			}
		}
	})
	if form == nil {
		t.Fatal("connection form missing")
	}
	find := func(label string) fyne.CanvasObject {
		for _, item := range form.Items {
			if item.Text == label {
				return item.Widget
			}
		}
		t.Fatalf("missing %s", label)
		return nil
	}
	choice := find("Saved").(*widget.Select)
	choice.SetSelected("Saved Injected")
	password := find("Session token").(*widget.Entry)
	if password.Text != "" || !strings.Contains(password.PlaceHolder, "Saved in "+v.credentialStoreName()) {
		t.Fatal("saved credential not indicated", password.PlaceHolder)
	}
	address := find("Host:port / relay URL").(*widget.Entry)
	address.SetText("other.example:443")
	if !strings.Contains(password.PlaceHolder, "Connection changed") {
		t.Fatal("stale destination hint", password.PlaceHolder)
	}
	address.SetText("injected-irc.com:443")
	if !strings.Contains(password.PlaceHolder, "Saved in "+v.credentialStoreName()) {
		t.Fatal("reuse hint not restored")
	}
	choice.SetSelected("New connection")
	if password.PlaceHolder != "" {
		t.Fatal("new connection retained saved indicator")
	}
}
