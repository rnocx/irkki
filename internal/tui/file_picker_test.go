package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUploadPathWithSpacesAndTerminalEscaping(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Screenshot with spaces.PNG")
	if err := os.WriteFile(path, []byte("synthetic image"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{path, `"` + path + `"`, "'" + path + "'", strings.ReplaceAll(path, " ", `\ `)} {
		a, _ := workflowFixture(t)
		a.sharingCommand("/upload " + raw)
		form := a.frontForm()
		pressButton(form, "Review file")
		if a.frontForm() == form || a.frontForm().GetButtonIndex("Upload") < 0 {
			t.Fatal("path did not reach upload review", raw, a.status.GetText(false))
		}
	}
}

func TestImagePathPasteOpensUploadInsteadOfTextGuard(t *testing.T) {
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".PNG"} {
		a, _ := workflowFixture(t)
		path := filepath.Join(t.TempDir(), "screen shot"+ext)
		os.WriteFile(path, []byte("image"), 0600)
		a.pasteText(strings.ReplaceAll(path, " ", `\ `))
		form := a.frontForm()
		if form == nil || form.GetFormItemByLabel("File path ") == nil || a.input.GetText() != "" || a.job != nil {
			t.Fatal("image path became a paste or uploaded without review", ext)
		}
	}
	a, _ := workflowFixture(t)
	a.pasteText("please inspect /missing/screenshot.png")
	if a.pages.HasPage("dialog") {
		t.Fatal("ordinary text mistaken for file drop")
	}
}

func TestFileButtonAndBrowserSelectFile(t *testing.T) {
	a, _ := workflowFixture(t)
	a.fileButton.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(tview.Primitive) {})
	upload := a.frontForm()
	if upload == nil {
		t.Fatal("File button did not open upload")
	}
	path := filepath.Join(t.TempDir(), "my screenshot.png")
	os.WriteFile(path, []byte("image"), 0600)
	upload.GetFormItemByLabel("File path ").(*tview.InputField).SetText(path)
	pressButton(upload, "Browse…")
	browser := a.frontForm()
	if browser == upload {
		t.Fatal("missing browser")
	}
	pressButton(browser, "Open")
	if a.frontForm() != upload || upload.GetFormItemByLabel("File path ").(*tview.InputField).GetText() != path {
		t.Fatal("browser did not return selected file")
	}
	if a.job != nil {
		t.Fatal("browse started upload")
	}
}

func TestFileInputPreservesLiteralNamesAndLocalFileURI(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "John's screen shot.png")
	if err := os.WriteFile(path, []byte("image"), 0600); err != nil {
		t.Fatal(err)
	}
	normalized, err := filePathInput(path)
	if err != nil || normalized != path {
		t.Fatal("literal filename changed", normalized, err)
	}
	uriPath := filepath.ToSlash(path)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	uri := (&url.URL{Scheme: "file", Path: uriPath}).String()
	normalized, err = filePathInput(uri)
	if err != nil || normalized != path {
		t.Fatal("local file URI changed", normalized, err)
	}
}

func TestQuotedTextFileUsesPasteReview(t *testing.T) {
	a, _ := workflowFixture(t)
	path := filepath.Join(t.TempDir(), "paste with spaces.txt")
	os.WriteFile(path, []byte("first\nsecond"), 0600)
	a.sharingCommand("/paste \"" + path + "\"")
	form := a.frontForm()
	if form == nil || form.GetFormItemByLabel("Review literal text ") == nil {
		t.Fatal("quoted text file did not open paste review")
	}
}
