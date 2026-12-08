package relay

import (
	"crypto/pbkdf2"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestHashedCredential(t *testing.T) {
	now := time.Unix(1700000000, 0)
	a := authInfo{algorithm: "pbkdf2+sha512", iterations: 100000}
	if err := a.validate(false); err != nil {
		t.Fatal(err)
	}
	got, err := a.credential("secret", now)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := pbkdf2.Key(sha512.New, "secret", []byte("1700000000"), 100000, sha512.Size)
	if want := "hash:pbkdf2+sha512:1700000000:100000:" + hex.EncodeToString(key); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	h, _ := authInfo{algorithm: "sha256"}.header("secret", now)
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(h, "Basic "))
	if !strings.HasPrefix(string(raw), "hash:sha256:1700000000:") || strings.Count(string(raw), ":") != 3 {
		t.Fatalf("sha256 credential: %s", raw)
	}
	if c, _ := plainAuth().credential("pw", now); c != "plain:pw" {
		t.Fatal(c)
	}
}

func TestAuthValidation(t *testing.T) {
	for _, tc := range []struct {
		a     authInfo
		plain bool
		ok    bool
	}{
		{authInfo{algorithm: "pbkdf2+sha256", iterations: 1}, false, true},
		{authInfo{algorithm: "pbkdf2+sha256", iterations: 1000001}, false, false},
		{authInfo{algorithm: "pbkdf2+sha512", iterations: 0}, false, false},
		{authInfo{algorithm: "plain"}, false, false},
		{authInfo{algorithm: "plain"}, true, true},
		{authInfo{algorithm: "md5"}, true, false},
	} {
		if err := tc.a.validate(tc.plain); (err == nil) != tc.ok {
			t.Errorf("%+v plain=%v: %v", tc.a, tc.plain, err)
		}
	}
}

func TestTOTPMustBeSixDigits(t *testing.T) {
	for code, ok := range map[string]bool{"": true, "123456": true, "12345": false, "1234567": false, "12a456": false} {
		if (checkTOTP(code) == nil) != ok {
			t.Errorf("%q", code)
		}
	}
}

func TestResponseCompatibility(t *testing.T) {
	var nested, flat, list Response
	json.Unmarshal([]byte(`{"code":0,"message":"Event","event":{"name":"buffer_line_added","buffer_id":42},"body_type":"line","body":{}}`), &nested)
	json.Unmarshal([]byte(`{"code":0,"message":"Event","event_name":"buffer_line_added","buffer_id":42,"body_type":"line","body":{}}`), &flat)
	if nested.Event != "buffer_line_added" || nested.BufferID != 42 || flat.Event != nested.Event || flat.BufferID != 42 {
		t.Fatalf("%+v %+v", nested, flat)
	}
	json.Unmarshal([]byte(`{"code":200,"request":"GET /api/buffers","body_type":"buffer","body":[{"id":1}]}`), &list)
	if list.Type != "buffers" {
		t.Fatalf("type %q", list.Type)
	}
	var one Response
	json.Unmarshal([]byte(`{"code":200,"body_type":"buffer","body":{"id":1}}`), &one)
	if one.Type != "buffer" {
		t.Fatal("single buffer must stay a buffer")
	}
}

func TestBufferWithoutReadMarker(t *testing.T) {
	var old, current Buffer
	json.Unmarshal([]byte(`{"id":1,"name":"x"}`), &old)
	json.Unmarshal([]byte(`{"id":1,"name":"x","last_read_line_id":0}`), &current)
	if old.LastRead != -1 || current.LastRead != 0 {
		t.Fatalf("%d %d", old.LastRead, current.LastRead)
	}
}

func TestUnlabelledRepliesMatchOldestRequest(t *testing.T) {
	c := &Client{}
	c.track("GET /api/hotlist", "a")
	c.track("GET /api/hotlist", "b")
	r := Response{Request: "GET /api/hotlist"}
	c.claim(&r)
	if r.RequestID != "a" {
		t.Fatal(r.RequestID)
	}
	r = Response{Request: "GET /api/hotlist"}
	c.claim(&r)
	if r.RequestID != "b" || len(c.inflight) != 0 {
		t.Fatal(r.RequestID, c.inflight)
	}
	r = Response{Request: "GET /api/hotlist", RequestID: "z"}
	c.claim(&r)
	if r.RequestID != "z" {
		t.Fatal("explicit ids win")
	}
}

type otrStub struct {
	Session
	have    bool
	version string
}

func (s otrStub) NativeOTR() (bool, string) { return s.have, s.version }

func TestOTRCommandNeedsDevelopmentBranch(t *testing.T) {
	old, dev := otrStub{have: false, version: "4.10.4"}, otrStub{have: true, version: "5.0.0-dev"}
	if err := OTRCommandError(old, "/otr start"); err == nil || !strings.Contains(err.Error(), "development branch") || !strings.Contains(err.Error(), "4.10.4") {
		t.Fatalf("old WeeChat must be refused with its version: %v", err)
	}
	if err := OTRCommandError(dev, "/OTR status"); err != nil {
		t.Fatal(err)
	}
	if err := OTRCommandError(old, "/join #go"); err != nil {
		t.Fatal("only /otr is gated:", err)
	}
	if err := OTRCommandError(nil, "/otr"); err == nil {
		t.Fatal("a session that cannot say must not be assumed to have OTR")
	}
}

func TestNativeOTRFromVersion(t *testing.T) {
	for _, tc := range []struct {
		number int
		want   bool
	}{{0x04030000, false}, {0x040a0400, false}, {0x04ffffff, false}, {0x05000000, true}, {0x05000100, true}} {
		c := &Client{info: serverInfo{WeeChat: tc.number}}
		if got, _ := c.NativeOTR(); got != tc.want {
			t.Errorf("%#x: got %v", tc.number, got)
		}
	}
}
