//go:build cgo && !ci

package gioui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/share"
)

// connectedApp joins #go on a fake server and selects it.
func connectedApp(t *testing.T) (*App, *network, *fakeServer) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := newFakeServer(t)
	a := testApp(t)
	p := core.Profile{ID: "sh", Name: "Test", Address: srv.ln.Addr().String(), Nick: "tester", DisableTLS: true, Channels: []string{"#go"}}
	a.mgr.Lock()
	a.connectProfile(p, "")
	n := a.networks()[0]
	a.mgr.Unlock()
	t.Cleanup(func() { a.mgr.Lock(); a.disconnect(n); a.mgr.Unlock() })
	waitFor(t, a, "autojoin", func() bool { return len(n.State.Roster.Members("#go")) == 3 })
	a.mgr.Lock()
	a.selectBuffer(n, "#go")
	a.mgr.Unlock()
	return a, n, srv
}

func action(t *testing.T, d *dialogState, label string) *dlgAction {
	t.Helper()
	for _, act := range d.actions {
		if act.label == label {
			return act
		}
	}
	t.Fatalf("no %q button in %q (have %v)", label, d.title, func() (l []string) {
		for _, a := range d.actions {
			l = append(l, a.label)
		}
		return
	}())
	return nil
}

func TestPasteGuardReviewsMultilineAndSendsAsText(t *testing.T) {
	a, n, srv := connectedApp(t)
	a.pasteSpacing = time.Millisecond
	a.mgr.Lock()
	// A short single line goes straight into the input.
	a.onPaste("hello there\n")
	if a.dlg != nil || a.input.Text() != "hello there" {
		t.Fatalf("plain paste: dlg=%v input=%q", a.dlg, a.input.Text())
	}
	a.input.SetText("")
	a.onPaste("first line\n/quit now\nthird")
	d := a.dlg
	a.mgr.Unlock()
	if d == nil || d.title != "Review paste" || !strings.Contains(d.preview, "/quit now") {
		t.Fatalf("no review: %+v", d)
	}
	a.mgr.Lock()
	act := action(t, d, "Send as 3 lines")
	if act.disabled {
		t.Fatal("send is disabled while connected")
	}
	act.run()
	a.mgr.Unlock()
	if a.pasteJob == nil {
		t.Fatal("no paste job")
	}
	waitFor(t, a, "all three lines", func() bool { return a.pasteJob == nil && srv.count("PRIVMSG #go") == 3 })
	if !srv.received("PRIVMSG #go :/quit now") {
		t.Error("slash line was not sent as plain text")
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.dlg != nil {
		t.Error("progress dialog left open")
	}
	// The sent lines are in the transcript.
	found := 0
	for _, e := range n.State.Buffer("#go").Entries {
		if strings.Contains(e.Text, "<tester> ") {
			found++
		}
	}
	if found != 3 {
		t.Errorf("%d local lines", found)
	}
}

func TestPasteGuardJoinAndCancel(t *testing.T) {
	a, _, srv := connectedApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.onPaste("one\ntwo\n  three ")
	action(t, a.dlg, "Join into one line").run()
	if a.dlg != nil || a.input.Text() != "one two three" {
		t.Fatalf("join: dlg=%v input=%q", a.dlg, a.input.Text())
	}
	a.input.SetText("")
	a.onPaste("x\ny")
	action(t, a.dlg, "Cancel").run()
	if a.dlg != nil || srv.count("PRIVMSG #go") != 0 {
		t.Error("cancel sent something")
	}
	// A pasted slash line becomes a literal draft.
	a.onPaste("/join #evil\nnext")
	action(t, a.dlg, "Join into one line").run()
	if a.input.Text() != "//join #evil next" {
		t.Errorf("draft %q is a command", a.input.Text())
	}
	// Paste too big to post.
	a.input.SetText("")
	a.onPaste(strings.Repeat("line\n", 12))
	if !strings.Contains(strings.Join(a.dlg.paras, " "), "PrivateBin") {
		t.Errorf("no advice for a long paste: %v", a.dlg.paras)
	}
	a.closeDialog()
}

func TestPrivateBinReviewUploadsEncryptedPaste(t *testing.T) {
	var body string
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body = string(data)
		io.WriteString(w, `{"status":0,"id":"abc123","deletetoken":"del"}`)
	}))
	defer ts.Close()
	a, _, _ := connectedApp(t)
	a.http = ts.Client()
	a.mgr.Lock()
	a.onPaste("secret one\nsecret two")
	action(t, a.dlg, "PrivateBin…").run()
	d := a.dlg
	if d.title != "Encrypted paste" || len(d.rows) != 3 {
		t.Fatalf("dialog %q rows=%d", d.title, len(d.rows))
	}
	d.rows[0].ed.SetText("http://insecure.example")
	action(t, d, "Encrypt & upload").run()
	if d.err == "" || a.transfer != nil {
		t.Error("plain http accepted")
	}
	d.rows[0].ed.SetText(ts.URL)
	action(t, d, "Encrypt & upload").run()
	a.mgr.Unlock()
	waitFor(t, a, "result", func() bool { return a.dlg != nil && a.dlg.title == "Upload complete" })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if strings.Contains(body, "secret") {
		t.Error("plaintext reached the server")
	}
	if !strings.Contains(a.dlg.preview, "/?abc123#") {
		t.Errorf("link %q", a.dlg.preview)
	}
	// Nothing is posted until asked; "Insert in draft" puts the link in the input.
	action(t, a.dlg, "Insert in draft").run()
	if !strings.Contains(a.input.Text(), "abc123") {
		t.Errorf("draft %q", a.input.Text())
	}
}

func TestFileUploadReviewConfirmsThenReportsLink(t *testing.T) {
	var gotName, gotTime string
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		gotTime = r.FormValue("time")
		f, h, err := r.FormFile("file")
		if err == nil {
			gotName = h.Filename
			f.Close()
		}
		io.WriteString(w, "abc123\ndeletekey\nkey%2Bvalue\n")
	}))
	defer ts.Close()
	a, _, srv := connectedApp(t)
	a.http = ts.Client()
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("some notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.submit("/share " + path)
	d := a.dlg
	if d == nil || d.title != "Review file upload" || !strings.Contains(d.paras[0], "notes.txt") {
		t.Fatalf("review: %+v", d)
	}
	// Cancelling uploads nothing.
	action(t, d, "Cancel").run()
	if a.dlg != nil || a.transfer != nil {
		t.Fatal("cancel did not close")
	}
	a.submit("/share " + path)
	d = a.dlg
	d.rows[1].ed.SetText(ts.URL + "/files/")
	d.refresh()
	if !strings.HasSuffix(d.paras[1], "/files/script.php") {
		t.Errorf("destination %q", d.paras[1])
	}
	action(t, d, "Upload").run()
	a.mgr.Unlock()
	waitFor(t, a, "result", func() bool { return a.dlg != nil && a.dlg.title == "Upload complete" })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if gotName != "notes.txt" || gotTime != "day" || !strings.Contains(a.dlg.preview, "h=abc123") {
		t.Errorf("name=%q time=%q link=%q", gotName, gotTime, a.dlg.preview)
	}
	if srv.count("PRIVMSG #go") != 0 {
		t.Error("link was posted without asking")
	}
	action(t, a.dlg, "Send link").run()
	a.mgr.Unlock()
	waitFor(t, a, "link posted", func() bool { return srv.received("PRIVMSG #go :https://") })
	a.mgr.Lock()
	if _, err := share.File(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("sanity")
	}
	a.submit("/share /nonexistent/file")
	if a.dlg != nil {
		t.Error("dialog for a missing file")
	}
}

func TestSourceOfCopiesStreams(t *testing.T) {
	src, cleanup, err := sourceOf(io.NopCloser(strings.NewReader("stream data")))
	if err != nil || cleanup == nil || src.Size != 11 {
		t.Fatalf("%+v %v", src, err)
	}
	cleanup()
}

func TestStage5DesktopArt(t *testing.T) {
	a := demoNew(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n, _ := a.currentBuffer()
	n.Profile.Backend = "injected-api"
	a.reviewPaste("one\n\nthree")
	d := a.dlg
	action(t, d, "Send 2")
	d.rows[0].check.Value = true
	d.refresh()
	action(t, d, "Send 3")
	a.reviewPaste("ok\n" + strings.Repeat("x", 401))
	d = a.dlg
	d.rows[0].check.Value = true
	d.refresh()
	if !action(t, d, "Send").disabled || !strings.Contains(d.paras[1], "row 2") {
		t.Fatal(d.paras)
	}
}
