package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/core"
	"strings"
	"testing"
)

func dialogForm(p tview.Primitive) *tview.Form {
	switch w := p.(type) {
	case *tview.Form:
		return w
	case *tview.Flex:
		for i := 0; i < w.GetItemCount(); i++ {
			if f := dialogForm(w.GetItem(i)); f != nil {
				return f
			}
		}
	}
	return nil
}
func (a *app) frontForm() *tview.Form { _, p := a.pages.GetFrontPage(); return dialogForm(p) }
func pressButton(f *tview.Form, name string) {
	for i := 0; i < f.GetButtonCount(); i++ {
		b := f.GetButton(i)
		if b.GetLabel() == name {
			b.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(tview.Primitive) {})
			return
		}
	}
}
func TestPasteReviewAndLiteralDraft(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#go")
	a.selected = selection{n, "#go"}
	a.input.PasteHandler()("/quit\nsecond line", func(tview.Primitive) {})
	if !a.pages.HasPage("dialog") || a.ctx.Err() != nil || a.input.GetText() != "" {
		t.Fatal("paste bypassed review or executed")
	}
	form := a.frontForm()
	if form == nil {
		t.Fatal("missing review")
	}
	pressButton(form, "One line")
	if a.input.GetText() != "//quit second line" {
		t.Fatal("slash-prefixed draft was not escaped", a.input.GetText())
	}
	a.job = &shareJob{cancel: func() {}, n: n, target: "#go"}
	a.cancelShare()
	if a.job != nil {
		t.Fatal("job not cleared")
	}
}
func TestSSHFormCollectsUnsavedSettings(t *testing.T) {
	a, _ := workflowFixture(t)
	var saved core.Profile
	a.transportDialog(core.Profile{ID: "saved", Address: "irc.example:6697"}, func(p core.Profile) { saved = p })
	f := a.frontForm()
	if f == nil {
		t.Fatal("missing SSH form")
	}
	f.GetFormItemByLabel("SSH host / alias ").(*tview.InputField).SetText("user@jump")
	f.GetFormItemByLabel("SSH port (blank=config) ").(*tview.InputField).SetText("2222")
	f.GetFormItemByLabel("SSH password / passphrase ").(*tview.InputField).SetText("secret-canary")
	f.GetFormItemByLabel("Save SSH secret in OS keychain ").(*tview.Checkbox).SetChecked(true)
	pressButton(f, "Apply")
	if saved.SSHHost != "user@jump" || saved.SSHPort != 2222 || saved.SSHSecret != "secret-canary" || !saved.RememberSSH {
		t.Fatalf("settings missing: %+v", saved)
	}
}
func TestSharingResultNeverPostsAutomatically(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#go")
	a.selected = selection{n, "#go"}
	a.shareResult(a.selected, n.generation, "https://files.example/test", "https://paste.example/delete")
	f := a.frontForm()
	if f == nil || !strings.Contains(f.GetFormItemByLabel("Link").(*tview.InputField).GetText(), "files.example") {
		t.Fatal("missing reviewable result")
	}
	pressButton(f, "Put link in draft")
	if a.input.GetText() != "https://files.example/test" {
		t.Fatal("result draft missing")
	}
}

func TestInjectedConnectionFormAsksForAPIToken(t *testing.T) {
	a, _ := workflowFixture(t)
	a.connectionDialog()
	f := a.frontForm()
	backend := f.GetFormItemByLabel("Backend ").(*tview.DropDown)
	backend.SetCurrentOption(3)
	if f.GetFormItemByLabel("API token ") == nil {
		t.Fatal("missing token field")
	}
	pressButton(f, "More…")
	menu := a.frontForm()
	actions := menu.GetFormItemByLabel("Action ").(*tview.DropDown)
	for i := 0; i < actions.GetOptionCount(); i++ {
		actions.SetCurrentOption(i)
		if _, label := actions.GetCurrentOption(); strings.Contains(label, "session") {
			t.Fatalf("session action %q still offered", label)
		}
	}
}

func TestPasteReviewVisibleErrorsAndDraftPreservation(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#go")
	a.selected = selection{n, "#go"}
	a.input.SetText("draft ")
	a.reviewPaste("first\nsecond")
	f := a.frontForm()
	review := f.GetFormItemByLabel("Review ").(*tview.TextView)
	if !strings.Contains(review.GetText(true), "2 messages") {
		t.Fatal(review.GetText(true))
	}
	pressButton(f, "Send")
	if !a.pages.HasPage("dialog") || !strings.Contains(review.GetText(true), "connected chat") {
		t.Fatal("error hidden", review.GetText(true))
	}
	pressButton(f, "Cancel")
	if a.input.GetText() != "draft " {
		t.Fatal("cancel lost draft")
	}
	a.reviewPaste("first\nsecond")
	pressButton(a.frontForm(), "One line")
	if a.input.GetText() != "draft first second" {
		t.Fatal("one-line paste replaced draft", a.input.GetText())
	}
}

func TestPasteCommandOpensReviewForEmptyTextAndFiles(t *testing.T) {
	a, _ := workflowFixture(t)
	a.sharingCommand("/paste")
	form := a.frontForm()
	if form == nil || form.GetFormItemByLabel("Review literal text ") == nil {
		t.Fatal("/paste without arguments should open an empty review editor")
	}
	if got := form.GetFormItemByLabel("Review literal text ").(*tview.TextArea).GetText(); got != "" {
		t.Fatalf("editor not empty: %q", got)
	}
	a.dismiss()
	a.sharingCommand("/paste hello there")
	if got := a.frontForm().GetFormItemByLabel("Review literal text ").(*tview.TextArea).GetText(); got != "hello there" {
		t.Fatalf("typed text lost: %q", got)
	}
}

func TestSharingDefaults(t *testing.T) {
	a, _ := workflowFixture(t)
	a.uploadDialog("")
	form := a.frontForm()
	if got := form.GetFormItemByLabel("Server ").(*tview.InputField).GetText(); got != "https://files.nixsec.se" {
		t.Fatalf("upload server default %q", got)
	}
	if _, name := form.GetFormItemByLabel("Service ").(*tview.DropDown).GetCurrentOption(); name != "Jirafeau" {
		t.Fatalf("upload service default %q", name)
	}
	if _, name := form.GetFormItemByLabel("Expires ").(*tview.DropDown).GetCurrentOption(); name != "day" {
		t.Fatalf("upload expiry default %q", name)
	}
	a.dismiss()
	a.privateBinDialog("text", a.selected)
	if got := a.frontForm().GetFormItemByLabel("PrivateBin HTTPS URL ").(*tview.InputField).GetText(); got != "https://privatebin.net" {
		t.Fatalf("privatebin default %q", got)
	}
}

func TestRemovedShareCommandsAreGone(t *testing.T) {
	for _, name := range []string{"/pastefile", "/privatebin"} {
		if _, ok := command.Lookup(name); ok {
			t.Fatalf("%s should be removed", name)
		}
	}
}

func TestLongPasteSuggestsPrivateBin(t *testing.T) {
	a, _ := workflowFixture(t)
	a.reviewPaste(strings.Repeat("line\n", 8))
	form := a.frontForm()
	if form == nil {
		t.Fatal("no review")
	}
	summary := form.GetFormItemByLabel("Review ").(*tview.TextView).GetText(true)
	if !strings.Contains(summary, "PrivateBin") || !strings.Contains(summary, "8 lines") {
		t.Fatalf("no suggestion: %q", summary)
	}
	if _, button := form.GetFocusedItemIndex(); button != form.GetButtonIndex("PrivateBin") || button < 0 {
		t.Fatalf("focused button %d is not PrivateBin", button)
	}
	a.dismiss()
	a.reviewPaste(strings.Repeat("line\n", 3))
	if s := a.frontForm().GetFormItemByLabel("Review ").(*tview.TextView).GetText(true); strings.Contains(s, "Recommended") {
		t.Fatalf("short paste got advice: %q", s)
	}
}

func TestSharingSettingsSectionSavesAndFeedsUploadForm(t *testing.T) {
	a, n := workflowFixture(t)
	a.persist = true // the test config directory is a temp folder (see TestMain)
	if _, ok := findSettingsSection("privatebin"); !ok {
		t.Fatal("sharing section missing")
	}
	a.sharingDialog()
	f := a.frontForm()
	if f == nil {
		t.Fatal("no sharing form")
	}
	f.GetFormItemByLabel("Jirafeau server ").(*tview.InputField).SetText("https://files.example")
	f.GetFormItemByLabel("PrivateBin server ").(*tview.InputField).SetText("https://bin.example")
	f.GetFormItemByLabel("Litterbox server ").(*tview.InputField).SetText("https://lb.example")
	f.GetFormItemByLabel("Default upload service ").(*tview.DropDown).SetCurrentOption(1)
	pressButton(f, "Save")
	got := core.CurrentSharing()
	if got.Service != "Litterbox" || got.Jirafeau != "https://files.example" || got.PrivateBin != "https://bin.example" || got.Litterbox != "https://lb.example" {
		t.Fatalf("saved %+v", got)
	}
	if hint := a.sharingHint(); !strings.Contains(hint, "Litterbox") || !strings.Contains(hint, "lb.example") {
		t.Fatalf("hint %q", hint)
	}
	n.state.Buffer("#go")
	a.selected = selection{n, "#go"}
	a.uploadForm(nil, "", a.selected, n.generation)
	u := a.frontForm()
	if _, name := u.GetFormItemByLabel("Service ").(*tview.DropDown).GetCurrentOption(); name != "Litterbox" {
		t.Fatalf("upload form service %q", name)
	}
	if text := u.GetFormItemByLabel("Server ").(*tview.InputField).GetText(); text != "https://lb.example" {
		t.Fatalf("upload form server %q", text)
	}
	a.dismiss()
	a.privateBinDialog("some text", a.selected)
	p := a.frontForm()
	if text := p.GetFormItemByLabel("PrivateBin HTTPS URL ").(*tview.InputField).GetText(); text != "https://bin.example" {
		t.Fatalf("privatebin server %q", text)
	}
}

func TestSharingSettingsRejectPlainHTTP(t *testing.T) {
	a, _ := workflowFixture(t)
	a.persist = true
	a.sharingDialog()
	f := a.frontForm()
	f.GetFormItemByLabel("Jirafeau server ").(*tview.InputField).SetText("http://plain.example")
	pressButton(f, "Save")
	if core.CurrentSharing().Jirafeau == "http://plain.example" {
		t.Fatal("plain HTTP host was saved")
	}
}

func TestStage5TerminalArt(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "injected-api"
	a.reviewPaste("one\n\nthree")
	f := a.frontForm()
	box := f.GetFormItemByLabel("IRC art · keep spacing and blank rows ").(*tview.Checkbox)
	summary := f.GetFormItemByLabel("Review ").(*tview.TextView)
	if !strings.Contains(summary.GetText(false), "2 messages") {
		t.Fatal(summary.GetText(false))
	}
	box.SetChecked(true)
	if !strings.Contains(summary.GetText(false), "3 messages") {
		t.Fatal(summary.GetText(false))
	}
	f.GetFormItem(0).(*tview.TextArea).SetText("ok\n"+strings.Repeat("x", 401), false)
	pressButton(f, "Send")
	if !strings.Contains(summary.GetText(false), "row 2") || a.job != nil {
		t.Fatal(summary.GetText(false))
	}
}
