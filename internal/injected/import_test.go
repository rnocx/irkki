package injected

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testToken(exp int64) string {
	return "eyJhbGciOiJIUzI1NiJ9." + base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, exp))) + ".signature"
}
func TestImportReadsOnlySelectedStorageCandidates(t *testing.T) {
	dir := t.TempDir()
	storage := filepath.Join(dir, "Local Storage", "leveldb")
	os.MkdirAll(storage, 0700)
	valid := testToken(time.Now().Add(time.Hour).Unix())
	expired := testToken(1)
	os.WriteFile(filepath.Join(storage, "unrelated.txt"), []byte("injected_token "+valid), 0600)
	if _, err := findCandidates(dir); err == nil {
		t.Fatal("unrelated extension scanned")
	}
	os.WriteFile(filepath.Join(storage, "000001.log"), []byte("injected_token "+expired+"\x00injected_token "+valid), 0600)
	values, err := findCandidates(dir)
	if err != nil || len(values) != 1 || values[0] != valid {
		t.Fatal("wrong candidates", len(values), err)
	}
	if len(candidates([]byte(valid), time.Now())) != 0 {
		t.Fatal("token without storage key imported")
	}
	if _, err := findCandidates(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing directory accepted")
	}
}
func TestImportedTokenVerificationRejectsInvalidAndDoesNotRedirect(t *testing.T) {
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "Bearer valid-canary" {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"username":"alice"}`))
	}))
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	session, err := verifyCandidates(context.Background(), []string{"expired-canary", "valid-canary"}, client, server.URL)
	if err != nil || session.Username != "alice" || session.Token != "valid-canary" || requests != 2 {
		t.Fatal("verification failed", err)
	}
	redirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", server.URL)
		w.WriteHeader(302)
	}))
	defer redirect.Close()
	httpClient := redirect.Client()
	httpClient.CheckRedirect = client.CheckRedirect
	_, err = verifyCandidates(context.Background(), []string{"valid-canary"}, httpClient, redirect.URL)
	if err == nil || strings.Contains(err.Error(), "canary") || requests != 2 {
		t.Fatal("unsafe verification redirect/error", err)
	}
}
