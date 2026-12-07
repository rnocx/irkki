package irc

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"
)

func TestHistoryBatchesAreAtomicAndNested(t *testing.T) {
	var tracker batchTracker
	apply := func(line string) *HistoryBatch {
		t.Helper()
		m, e := Parse(line)
		if e != nil {
			t.Fatal(e)
		}
		handled, batch, e := tracker.apply(m)
		if e != nil || !handled {
			t.Fatal(handled, e)
		}
		return batch
	}
	apply("@draft/chathistory-end :s BATCH +outer chathistory #go")
	apply("@batch=outer :s BATCH +nested vendor/example")
	if got := apply("@batch=nested;time=2026-11-09T10:00:00.000Z :alice PRIVMSG #go :older"); got != nil {
		t.Fatal("partial history escaped")
	}
	apply("@batch=outer :s BATCH -nested")
	batch := apply(":s BATCH -outer")
	if batch == nil || batch.Target != "#go" || !batch.Exhausted || len(batch.Messages) != 1 || tracker.bytes != 0 || tracker.messages != 0 || len(tracker.nodes) != 0 {
		t.Fatal(batch, tracker)
	}
	apply(":s BATCH +x znc.in/playback #go")
	apply("@batch=x :alice JOIN #wrong")
	batch = apply(":s BATCH -x")
	if len(batch.Messages) != 1 || batch.Kind != "znc.in/playback" {
		t.Fatal(batch)
	}
	apply(":s BATCH +other vendor/type")
	m, _ := Parse("@batch=other :alice PRIVMSG #go :live")
	handled, _, err := tracker.apply(m)
	if handled || err != nil {
		t.Fatal("unknown non-history batch lost live message")
	}
}
func TestBatchLimitsRejectFloods(t *testing.T) {
	var tracker batchTracker
	for i := 0; i < 64; i++ {
		m := Message{Command: "BATCH", Params: []string{"+" + strings.Repeat("a", i+1), "unknown"}}
		if _, _, e := tracker.apply(m); e != nil {
			t.Fatal(e)
		}
	}
	if _, _, e := tracker.apply(Message{Command: "BATCH", Params: []string{"+overflow", "unknown"}}); e == nil {
		t.Fatal("unbounded batches")
	}
	tracker = batchTracker{}
	tracker.apply(Message{Command: "BATCH", Params: []string{"+h", "chathistory", "#c"}})
	tracker.messages = 5000
	if _, _, e := tracker.apply(Message{Command: "PRIVMSG", Tags: map[string]string{"batch": "h"}, Params: []string{"#c", "overflow"}}); e == nil {
		t.Fatal("unbounded messages")
	}
}
func TestHistoryAndReadMarkerWire(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	b.SetDeadline(time.Now().Add(3 * time.Second))
	r := bufio.NewReader(b)
	c := &Client{conn: a, caps: newCapState()}
	for _, cap := range []string{"batch", "server-time", "message-tags", "draft/chathistory", "draft/read-marker"} {
		c.caps.enabled[cap] = true
	}
	c.supportMessage(Message{Command: "005", Params: []string{"n", "CHATHISTORY=50", "MSGREFTYPES=timestamp,msgid"}})
	at := time.Date(2026, 11, 9, 10, 20, 30, 123000000, time.UTC)
	ref, e := c.HistoryReference("message-id", at)
	if e != nil || ref != "timestamp=2026-11-09T10:20:30.123Z" {
		t.Fatal(ref, e)
	}
	for _, step := range []struct {
		run  func() error
		want string
	}{
		{func() error { return c.History("#c", "LATEST", "*", 100) }, "CHATHISTORY LATEST #c * 50"},
		{func() error { return c.History("#c", "BEFORE", ref, 25) }, "CHATHISTORY BEFORE #c timestamp=2026-11-09T10:20:30.123Z 25"},
		{func() error { return c.ReadMarker("#c", at) }, "MARKREAD #c timestamp=2026-11-09T10:20:30.123Z"},
		{func() error { return c.ReadMarker("friend", time.Time{}) }, "MARKREAD friend"},
	} {
		done := make(chan error, 1)
		go func() { done <- step.run() }()
		got, err := r.ReadString('\n')
		if err != nil || got != step.want+"\r\n" {
			t.Fatal(got, err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if c.History("#c\r\nJOIN #x", "LATEST", "*", 50) == nil {
		t.Fatal("history injection allowed")
	}
	if c.ReadMarker("#c\n", at) == nil {
		t.Fatal("marker injection allowed")
	}
}
func TestSojuBindingPrecedesCapEnd(t *testing.T) {
	c, x := capFixture(t)
	c.config = Config{Bouncer: "soju", BindNetwork: "42"}
	c.auth = &authState{done: true}
	x(":s CAP n LS :soju.im/bouncer-networks", []string{"CAP REQ :soju.im/bouncer-networks"})
	if err := x(":s CAP n ACK :soju.im/bouncer-networks", []string{"BOUNCER BIND 42", "CAP END"}); err != nil {
		t.Fatal(err)
	}
	c, x = capFixture(t)
	c.config = Config{Bouncer: "soju", BindNetwork: "42"}
	if err := x(":s CAP n LS :unknown", nil); err == nil {
		t.Fatal("binding silently fell back to unbound")
	}
}

type observedWriteConn struct {
	net.Conn
	entered chan struct{}
}

func (c *observedWriteConn) Write(p []byte) (int, error) {
	select {
	case c.entered <- struct{}{}:
	default:
	}
	return c.Conn.Write(p)
}
func TestEchoPolicyIsCapturedAtSerializedSend(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	b.SetDeadline(time.Now().Add(3 * time.Second))
	conn := &observedWriteConn{Conn: a, entered: make(chan struct{}, 1)}
	c := &Client{conn: conn, caps: newCapState()}
	c.caps.enabled["echo-message"] = true
	c.caps.ended = true
	type outcome struct {
		echo bool
		err  error
	}
	sent := make(chan outcome, 1)
	go func() { echo, err := c.SendChat("#c", "hello", false); sent <- outcome{echo, err} }()
	<-conn.entered
	changed := make(chan error, 1)
	go func() { m, _ := Parse(":s CAP n DEL :echo-message"); _, err := c.capMessage(m); changed <- err }()
	r := bufio.NewReader(b)
	if got, err := r.ReadString('\n'); err != nil || got != "PRIVMSG #c :hello\r\n" {
		t.Fatal(got, err)
	}
	first := <-sent
	if first.err != nil || !first.echo {
		t.Fatal(first)
	}
	if err := <-changed; err != nil {
		t.Fatal(err)
	}
	go func() { echo, err := c.SendChat("#c", "waves", true); sent <- outcome{echo, err} }()
	if got, err := r.ReadString('\n'); err != nil || got != "PRIVMSG #c :\x01ACTION waves\x01\r\n" {
		t.Fatal(got, err)
	}
	second := <-sent
	if second.err != nil || second.echo {
		t.Fatal(second)
	}
}

func TestSojuDiscoveryCapabilityFamilies(t *testing.T) {
	for _, base := range []string{"soju.im/bouncer-networks", "draft/bouncer-networks"} {
		t.Run(base, func(t *testing.T) {
			c, x := capFixture(t)
			c.config.Bouncer = "soju"
			x(":s CAP n LS * :message-tags batch", nil)
			if e := x(":s CAP n LS :"+base+" "+base+"-notify", []string{"CAP REQ :message-tags batch " + base + " " + base + "-notify"}); e != nil {
				t.Fatal(e)
			}
			if e := x(":s CAP n ACK :message-tags batch "+base+" "+base+"-notify", []string{"CAP END"}); e != nil {
				t.Fatal(e)
			}
			if !c.HasCapability(base) {
				t.Fatal("all-networks capability missing")
			}
		})
	}
}
