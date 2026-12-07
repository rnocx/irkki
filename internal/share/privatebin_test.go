package share

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func decode58(s string) []byte {
	alphabet := "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	n := new(big.Int)
	for _, r := range s {
		n.Mul(n, big.NewInt(58))
		n.Add(n, big.NewInt(int64(strings.IndexRune(alphabet, r))))
	}
	leading := 0
	for _, r := range s {
		if r != '1' {
			break
		}
		leading++
	}
	return append(make([]byte, leading), n.Bytes()...)
}
func TestPrivateBinEncryptionAndTransport(t *testing.T) {
	var captured privateBinEnvelope
	text := "private content <hello>\n/quit ✓"
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if strings.Contains(string(data), "private content") || r.URL.Fragment != "" {
			t.Error("plaintext or key leaked")
		}
		if r.Header.Get("X-Requested-With") != "JSONHttpRequest" {
			t.Error("missing API header")
		}
		if err := json.Unmarshal(data, &captured); err != nil {
			t.Error(err)
		}
		io.WriteString(w, `{"status":0,"id":"abc123","deletetoken":"delete123"}`)
	}))
	defer s.Close()
	result, err := CreatePrivateBin(context.Background(), PrivateBinOptions{Server: s.URL, Expiry: "1day", Burn: true}, text, s.Client())
	if err != nil {
		t.Fatal(err)
	}
	link, _ := url.Parse(result.URL)
	key := decode58(link.Fragment)
	if len(key) != 32 || !strings.Contains(result.DeleteURL, "deletetoken=delete123") {
		t.Fatal("invalid result links")
	}
	spec := captured.AData[0].([]any)
	if captured.V != 2 || spec[7] != "none" || spec[2].(float64) != 100000 || captured.AData[3].(float64) != 1 || captured.Meta["expire"] != "1day" {
		t.Fatalf("invalid PrivateBin v2 envelope: %+v", captured)
	}
	iv, _ := base64.StdEncoding.DecodeString(spec[0].(string))
	salt, _ := base64.StdEncoding.DecodeString(spec[1].(string))
	derived, _ := pbkdf2.Key(sha256.New, string(key), salt, 100000, 32)
	block, _ := aes.NewCipher(derived)
	gcm, _ := cipher.NewGCMWithNonceSize(block, 16)
	ct, _ := base64.StdEncoding.DecodeString(captured.CT)
	aad, _ := json.Marshal(captured.AData)
	plain, err := gcm.Open(nil, iv, ct, aad)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]string
	json.Unmarshal(plain, &decoded)
	if decoded["paste"] != text {
		t.Fatal("browser-compatible decryption lost text")
	}
	captured.AData[3] = 0
	tampered, _ := json.Marshal(captured.AData)
	if _, err = gcm.Open(nil, iv, ct, tampered); err == nil {
		t.Fatal("tampered burn metadata accepted")
	}
}
func TestPrivateBinValidationAndBase58(t *testing.T) {
	if base58(make([]byte, 32)) != strings.Repeat("1", 32) {
		t.Fatal("leading zero key corrupted")
	}
	for _, server := range []string{"http://bad", "https://user:pw@host", "https://host/?query"} {
		if _, err := CreatePrivateBin(context.Background(), PrivateBinOptions{Server: server, Expiry: "1day"}, "text", nil); err == nil {
			t.Fatal("invalid endpoint accepted")
		}
	}
}
