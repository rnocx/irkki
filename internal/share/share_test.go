package share

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func TestPasteGuardAndUTF8Splitting(t *testing.T) {
	for _, text := range []string{"one\ntwo", "one\r\ntwo", "/quit", strings.Repeat("a", InlineBytes+1)} {
		if !NeedsGuard(text, InlineBytes) {
			t.Fatal("unguarded", text)
		}
	}
	if NeedsGuard("hello", InlineBytes) {
		t.Fatal("ordinary paste intercepted")
	}
	input := " /quit\r\n\r\n" + strings.Repeat("🙂", 200)
	messages, err := PasteMessages(input, MessageBudget("#go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) < 3 || messages[0] != " /quit" {
		t.Fatalf("%v", messages)
	}
	for _, s := range messages {
		if !utf8.ValidString(s) || len(s) > MessageBudget("#go") {
			t.Fatal("invalid split")
		}
	}
	if strings.Join(messages[1:], "") != strings.Repeat("🙂", 200) {
		t.Fatal("split lost characters")
	}
	if LiteralDraft("/quit") != "//quit" || OneLine(" a\n  b\t c ") != "a b c" {
		t.Fatal("unsafe insertion")
	}
	if _, err := PasteMessages("bad\x00data", MessageBudget("#go")); err == nil {
		t.Fatal("NUL accepted")
	}
	if _, err := PasteMessages(strings.Repeat("line\n", 201), MessageBudget("#go")); err == nil {
		t.Fatal("unbounded queue")
	}
}
func TestLitterboxMultipart(t *testing.T) {
	var received atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("reqtype") != "fileupload" || r.FormValue("time") != "24h" {
			t.Error("invalid fields")
		}
		f, h, err := r.FormFile("fileToUpload")
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		data, _ := io.ReadAll(f)
		if string(data) != "hello\nworld" || h.Filename != "paste.txt" {
			t.Error("file changed")
		}
		received.Store(true)
		io.WriteString(w, "https://files.example.org/upload.txt\n")
	}))
	defer server.Close()
	var sent atomic.Int64
	result, err := Upload(context.Background(), Text("paste.txt", "hello\nworld"), Options{Service: "Litterbox", Endpoint: server.URL, Expiry: "24h"}, server.Client(), func(n, total int64) { sent.Store(n) })
	if err != nil || result.URL != "https://files.example.org/upload.txt" || !received.Load() || sent.Load() != 11 {
		t.Fatalf("%+v %v", result, err)
	}
}
func TestJirafeauMultipartAndLink(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files/script.php" {
			t.Error(r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("time") != "day" || r.FormValue("upload_password") != "temporary" {
			t.Error("missing options")
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		f.Close()
		io.WriteString(w, "abc123\ndeletekey\nkey%2Bvalue\n")
	}))
	defer server.Close()
	result, err := Upload(context.Background(), Text("text.txt", "data"), Options{Service: "Jirafeau", Endpoint: server.URL + "/files/", Expiry: "day", UploadPassword: "temporary"}, server.Client(), nil)
	if err != nil || !strings.Contains(result.URL, "/files/f.php?h=abc123&k=key%2Bvalue&p=1") {
		t.Fatalf("%+v %v", result, err)
	}
}
func TestJirafeauImagesUseDirectLink(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		io.WriteString(w, "abc123\ndeletekey\nkey%2Bvalue\n")
	}))
	defer server.Close()
	for _, filename := range []string{"image.png", "Screen shot #1.PNG", "blå bild.jpeg"} {
		result, err := Upload(context.Background(), Text(filename, "image bytes"), Options{Service: "Jirafeau", Endpoint: server.URL + "/files/", Expiry: "day"}, server.Client(), nil)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(result.URL)
		if err != nil {
			t.Fatal(err)
		}
		if u.Path != "/files/f.php" || u.Query().Get("h") != "abc123" || u.Query().Get("k") != "key+value" || u.Query().Get("p") != "1" || u.Fragment != filename {
			t.Fatalf("incorrect direct image link: %s", result.URL)
		}
	}
	result, err := Upload(context.Background(), Text("notes.txt", "notes"), Options{Service: "Jirafeau", Endpoint: server.URL + "/files/", Expiry: "day"}, server.Client(), nil)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(result.URL)
	if u.Query().Get("p") != "1" || u.Fragment != "" {
		t.Fatal("non-image link must be a preview link without fragment", result.URL)
	}
}

func TestUploadErrorsRedirectsAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		status int
		reply  string
	}{{500, "failure"}, {200, "not a URL"}, {200, "http://insecure.example/file"}, {200, "https://example.org/file\nQUIT"}, {200, "Error denied"}} {
		t.Run(tc.reply, func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.reply)
			}))
			defer s.Close()
			if _, err := Upload(context.Background(), Text("x.txt", "test"), Options{Service: "Litterbox", Endpoint: s.URL, Expiry: "1h"}, s.Client(), nil); err == nil {
				t.Fatal("invalid result accepted")
			}
		})
	}
	var redirected atomic.Bool
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/other" {
			redirected.Store(true)
		}
		io.Copy(io.Discard, r.Body)
		http.Redirect(w, r, "/other", 307)
	}))
	defer s.Close()
	if _, err := Upload(context.Background(), Text("x", "hello"), Options{Service: "Litterbox", Endpoint: s.URL, Expiry: "24h"}, s.Client(), nil); err == nil || redirected.Load() {
		t.Fatal("redirect followed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Upload(ctx, Text("x", "hello"), Options{Service: "Litterbox", Endpoint: s.URL, Expiry: "24h"}, s.Client(), nil); err == nil {
		t.Fatal("cancel ignored")
	}
}
func TestSourcesAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.txt")
	os.WriteFile(path, []byte("original"), 0600)
	source, err := File(path)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, []byte("changed size"), 0600)
	if _, err = source.Open(); err == nil {
		t.Fatal("changed file accepted")
	}
	for _, endpoint := range []string{"http://host", "https://user:pass@host", "https://host/#fragment", "not a URL"} {
		if _, err := HTTPS(endpoint); err == nil {
			t.Fatal(endpoint)
		}
	}
	opened := false
	source = Source{Name: "big", Size: MaxSize + 1, Open: func() (io.ReadCloser, error) { opened = true; return io.NopCloser(strings.NewReader("")), nil }}
	if _, err := Upload(context.Background(), source, Options{Service: "Litterbox", Expiry: "24h"}, nil, nil); err == nil || opened {
		t.Fatal("oversized source read")
	}
}
func TestCancellationInterruptsRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.Copy(io.Discard, r.Body); close(started); <-release }))
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := Upload(ctx, Text("x.txt", "test"), Options{Service: "Litterbox", Endpoint: s.URL, Expiry: "24h"}, s.Client(), nil)
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request never started")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Error("cancelled upload succeeded")
		}
	case <-time.After(time.Second):
		t.Error("request did not cancel")
	}
	close(release)
}

func TestPacedQueueSendsLiteralTextAndCancels(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sent := []string{}
	var times []time.Time
	err := SendPaced(ctx, []string{"/quit", "second", "third"}, 10*time.Millisecond, func(line string) error { sent = append(sent, line); times = append(times, time.Now()); return nil }, func(n int, _ string) {
		if n == 2 {
			cancel()
		}
	})
	if err != context.Canceled || len(sent) != 2 || sent[0] != "/quit" {
		t.Fatalf("sent=%v err=%v", sent, err)
	}
	if times[1].Sub(times[0]) < 8*time.Millisecond {
		t.Fatal("messages not paced")
	}
}
func TestPacedQueueStopsAtFirstFailure(t *testing.T) {
	calls := 0
	want := io.ErrUnexpectedEOF
	err := SendPaced(context.Background(), []string{"one", "two"}, 0, func(string) error { calls++; return want }, nil)
	if err != want || calls != 1 {
		t.Fatal("queue continued after failed write")
	}
}

func TestReadTextFileLimitsAndValidates(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "a.txt")
	os.WriteFile(good, []byte("one\r\ntwo"), 0o600)
	if got, err := ReadTextFile(good); err != nil || got != "one\ntwo" {
		t.Fatalf("%q %v", got, err)
	}
	bin := filepath.Join(dir, "b.bin")
	os.WriteFile(bin, []byte{0xff, 0xfe}, 0o600)
	if _, err := ReadTextFile(bin); err == nil {
		t.Fatal("binary accepted")
	}
	big := filepath.Join(dir, "c.txt")
	os.WriteFile(big, make([]byte, MaxPasteBytes+1), 0o600)
	if _, err := ReadTextFile(big); err == nil {
		t.Fatal("oversize accepted")
	}
	if _, err := ReadTextFile(dir); err == nil {
		t.Fatal("directory accepted")
	}
	if DefaultExpiry("Litterbox") != "24h" || DefaultExpiry("Jirafeau") != "day" {
		t.Fatal("expiry defaults")
	}
}

func TestLongPasteThreshold(t *testing.T) {
	seven := strings.Repeat("line\n", 7)
	if LineCount(seven) != 7 || TooLongToInline(seven) {
		t.Fatalf("seven lines: %d", LineCount(seven))
	}
	eight := seven + "more"
	if LineCount(eight) != 8 || !TooLongToInline(eight) {
		t.Fatalf("eight lines: %d", LineCount(eight))
	}
	if LineCount("") != 0 || LineCount("a\r\nb\r\n\r\n") != 2 {
		t.Fatal("line counting")
	}
}

func TestLitterboxBareHostGetsStandardPath(t *testing.T) {
	for host, want := range map[string]string{
		"https://litter.example.org":                   "https://litter.example.org/resources/internals/api.php",
		"https://litter.example.org/":                  "https://litter.example.org/resources/internals/api.php",
		"https://litter.example.org/custom/upload.php": "https://litter.example.org/custom/upload.php",
		"": LitterboxEndpoint,
	} {
		got, err := Options{Service: "Litterbox", Endpoint: host, Expiry: "24h"}.Destination()
		if err != nil || got != want {
			t.Errorf("%q gave %q, %v; want %q", host, got, err, want)
		}
	}
}

// A line that will go out in a few messages is typed text, not a paste.
func TestOneLongLineIsNotAPaste(t *testing.T) {
	line := strings.Repeat("word ", 60)
	if NeedsGuard(line, InlineLimit(nil, false, "#go")) || NeedsGuard(line, InlineLimit(nil, true, "#go")) {
		t.Fatal("a 300 byte line was held for review")
	}
	if !NeedsGuard(strings.Repeat("x", InlineBytes+1), InlineLimit(nil, false, "#go")) || !NeedsGuard(strings.Repeat("x", RelayBytes), InlineLimit(nil, true, "#go")) {
		t.Fatal("too long a line went straight in")
	}
	messages, err := PasteMessages(strings.Repeat("word ", 100)+"\nshort", RelayBytes)
	if err != nil || len(messages) != 3 || !strings.HasSuffix(messages[0], "word ") {
		t.Fatal(messages, err)
	}
}
