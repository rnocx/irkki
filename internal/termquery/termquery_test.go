package termquery

import (
	"image/color"
	"testing"
	"time"
)

type fakeConn struct {
	chunks  [][]byte
	written []byte
}

func (f *fakeConn) Write(p []byte) (int, error) {
	f.written = append(f.written, p...)
	return len(p), nil
}
func (f *fakeConn) Read(p []byte, _ time.Duration) (int, error) {
	if len(f.chunks) == 0 {
		return 0, nil
	}
	n := copy(p, f.chunks[0])
	f.chunks = f.chunks[1:]
	return n, nil
}

func eq(c *color.NRGBA, r, g, b uint8) bool { return c != nil && *c == color.NRGBA{r, g, b, 255} }

func TestParseMixedTerminatorsAndDigitCounts(t *testing.T) {
	got := Parse([]byte("\x1b]11;rgb:1e1e/2e2e/3e3e\x1b\\junk\x1b]10;rgb:c0/c1/c2\a\x1b]4;1;rgb:f/0/8\a\x1b]4;15;#ffeedd\x1b\\\x1b]4;99;rgb:00/00/00\a\x1b[?62;c"))
	if !eq(got.Background, 0x1e, 0x2e, 0x3e) {
		t.Errorf("background = %v", got.Background)
	}
	if !eq(got.Foreground, 0xc0, 0xc1, 0xc2) {
		t.Errorf("foreground = %v", got.Foreground)
	}
	if !eq(got.ANSI[1], 0xff, 0, 0x88) {
		t.Errorf("one-digit parts = %v", got.ANSI[1])
	}
	if !eq(got.ANSI[15], 0xff, 0xee, 0xdd) {
		t.Errorf("hex form = %v", got.ANSI[15])
	}
	if got.ANSI[0] != nil || got.ANSI[2] != nil {
		t.Error("slots the terminal did not answer must stay empty")
	}
}

func TestParseIgnoresBrokenReplies(t *testing.T) {
	got := Parse([]byte("\x1b]11;rgb:zz/00/00\a\x1b]10;rgb:00/00\a\x1b]11;rgb:1/2/3/4\a\x1b]4;x;rgb:0/0/0\a\x1b]11;rgb:00/00/00"))
	if got.Background != nil || got.Foreground != nil || anyColor(got.ANSI) {
		t.Errorf("parsed %+v", got)
	}
}

func TestAskStopsAtTheDeviceAttributesReply(t *testing.T) {
	c := &fakeConn{chunks: [][]byte{
		[]byte("\x1b]11;rgb:0000/0000/0000\x1b\\\x1b]10;rgb:ffff"),
		[]byte("/ffff/ffff\x1b\\\x1b[?62;4c"),
		[]byte("never read before the answer is complete"),
	}}
	got, ok := Ask(c, time.Second)
	if !ok || !eq(got.Background, 0, 0, 0) || !eq(got.Foreground, 255, 255, 255) {
		t.Fatalf("ok=%v %+v", ok, got)
	}
	if len(c.written) == 0 || c.written[len(c.written)-3] != 0x1b || string(c.written[len(c.written)-3:]) != "\x1b[c" {
		t.Errorf("the device attributes request must come last: %q", c.written)
	}
}

func TestAskWithOnlyTheDeviceAttributesReplyFindsNoColors(t *testing.T) {
	c := &fakeConn{chunks: [][]byte{[]byte("\x1b[?6c")}}
	if _, ok := Ask(c, time.Second); ok {
		t.Error("a terminal that ignores color queries has no colors to report")
	}
}

func TestAskTimesOutWithoutAnyReply(t *testing.T) {
	start := time.Now()
	if _, ok := Ask(&fakeConn{}, 30*time.Millisecond); ok {
		t.Error("no reply, no colors")
	}
	if time.Since(start) > 2*time.Second {
		t.Error("took too long")
	}
}

func TestAskDrainsLateReplies(t *testing.T) {
	// The colors arrive after the sentinel, as they can over a slow link.
	c := &fakeConn{chunks: [][]byte{[]byte("\x1b[?6c"), []byte("\x1b]11;rgb:10/20/30\a")}}
	got, ok := Ask(c, time.Second)
	if !ok || !eq(got.Background, 0x10, 0x20, 0x30) || len(c.chunks) != 0 {
		t.Errorf("ok=%v %+v left=%d", ok, got, len(c.chunks))
	}
}
