package irc

import (
	"bufio"
	"context"
	"errors"
	"net"
	"reflect"
	"testing"
	"time"
)

func capFixture(t *testing.T) (*Client, func(string, []string) error) {
	t.Helper()
	a, b := net.Pipe()
	t.Cleanup(func() { a.Close(); b.Close() })
	b.SetDeadline(time.Now().Add(4 * time.Second))
	c := &Client{conn: a, caps: newCapState()}
	r := bufio.NewReader(b)
	exchange := func(line string, want []string) error {
		t.Helper()
		m, err := Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { _, err := c.capMessage(m); done <- err }()
		for _, w := range want {
			got, e := r.ReadString('\n')
			if e != nil || got != w+"\r\n" {
				t.Fatalf("got %q, want %q: %v", got, w, e)
			}
		}
		select {
		case err := <-done:
			return err
		case <-time.After(time.Second):
			t.Fatal("capability handler stalled")
			return nil
		}
	}
	return c, exchange
}
func TestCAP302MultilineSplitAckAndDynamicChanges(t *testing.T) {
	c, x := capFixture(t)
	if err := x(":s CAP n LS * :server-time message-tags echo-message draft/chathistory", nil); err != nil {
		t.Fatal(err)
	}
	if err := x(":s CAP n LS :multi-prefix", []string{"CAP REQ :message-tags server-time multi-prefix echo-message"}); err != nil {
		t.Fatal(err)
	}
	x(":s CAP n ACK :message-tags echo-message", nil)
	if c.HasCapability("server-time") {
		t.Fatal("enabled before ACK")
	}
	x(":s CAP n ACK :server-time multi-prefix", []string{"CAP END"})
	if !reflect.DeepEqual(c.Capabilities(), []string{"cap-notify", "echo-message", "message-tags", "multi-prefix", "server-time"}) {
		t.Fatal(c.Capabilities())
	}
	x(":s CAP n NEW :away-notify", []string{"CAP REQ :away-notify"})
	x(":s CAP n ACK :away-notify", nil)
	if !c.HasCapability("away-notify") {
		t.Fatal("dynamic cap not enabled")
	}
	x(":s CAP n DEL :server-time away-notify", nil)
	if c.HasCapability("server-time") || c.HasCapability("away-notify") {
		t.Fatal("removed caps still enabled")
	}
	x(":s CAP n NEW :away-notify", []string{"CAP REQ :away-notify"})
	x(":s CAP n NAK :away-notify", nil)
	if c.HasCapability("away-notify") {
		t.Fatal("rejected cap enabled")
	}
}
func TestCAPFallbackAndRejectedOptional(t *testing.T) {
	for _, line := range []string{":s CAP n LS :unknown-cap", ":s 421 n CAP :unknown command", ":s 001 n :welcome"} {
		t.Run(line, func(t *testing.T) {
			_, x := capFixture(t)
			var want []string
			if line == ":s CAP n LS :unknown-cap" {
				want = []string{"CAP END"}
			}
			if err := x(line, want); err != nil {
				t.Fatal(err)
			}
		})
	}
	c, x := capFixture(t)
	x(":s CAP n LS :server-time", []string{"CAP REQ :server-time"})
	x(":s CAP n NAK :server-time", []string{"CAP END"})
	if c.HasCapability("server-time") {
		t.Fatal("NAK ignored")
	}
}
func TestCAPSASLWaitsForOtherAcksAndFailsClosed(t *testing.T) {
	c, x := capFixture(t)
	c.auth = &authState{user: "u", password: "secret"}
	x(":s CAP n LS :sasl=PLAIN server-time", []string{"CAP REQ :server-time sasl"})
	x(":s CAP n ACK :sasl", []string{"AUTHENTICATE PLAIN"})
	c.auth.done = true // SASL completed while optional ACK is still pending.
	if err := c.finishCaps(); err != nil {
		t.Fatal(err)
	}
	x(":s CAP n ACK :server-time", []string{"CAP END"})
	for _, line := range []string{":s CAP n NAK :sasl", ":s CAP n DEL :sasl"} {
		t.Run(line, func(t *testing.T) {
			c, x := capFixture(t)
			c.auth = &authState{user: "u", password: "p"}
			c.caps.pending["sasl"] = true
			var auth *AuthError
			if err := x(line, nil); !errors.As(err, &auth) {
				t.Fatalf("SASL failure not permanent: %v", err)
			}
		})
	}
}
func TestMessageTagsUnescapeAndServerTime(t *testing.T) {
	m, err := Parse(`@a=hello\sworld\:x\\y\r\n\q\;flag;empty=;a=last;Case=Upper;case=lower :nick!u@h PRIVMSG #c :hi`)
	if err != nil {
		t.Fatal(err)
	}
	if m.Tags["a"] != "last" || m.Tags["Case"] != "Upper" || m.Tags["case"] != "lower" || m.Command != "PRIVMSG" {
		t.Fatal(m)
	}
	tags := parseTags(`value=hello\sworld\:x\\y\r\n\q\;flag;empty=`)
	if tags["value"] != "hello world;x\\y\r\nq" {
		t.Fatalf("unescaped %q", tags["value"])
	}
	if _, ok := tags["flag"]; !ok {
		t.Fatal("lost valueless tag")
	}
	m, _ = Parse("@time=2026-11-09T10:20:30.123Z;account=alice;msgid=abc :n PRIVMSG #c :hi")
	at := m.Time(time.Now())
	if at.UTC().Format(time.RFC3339Nano) != "2026-11-09T10:20:30.123Z" {
		t.Fatal(at)
	}
	now := time.Now()
	m.Tags["time"] = "invalid"
	if !m.Time(now).Equal(now) {
		t.Fatal("invalid timestamp did not fall back")
	}
	if _, err := Parse("@tag"); err == nil {
		t.Fatal("accepted tags without command")
	}
}
func TestIRCv3IdentityLifecycleAndMultiplePrefixes(t *testing.T) {
	r := NewRoster()
	apply := func(line string) {
		m, e := Parse(line)
		if e != nil {
			t.Fatal(e)
		}
		r.Apply(m, "me")
	}
	for _, line := range []string{":me!self@home JOIN #a * :Me", ":s 353 me = #a :@+alice!u@host me", ":s 366 me #a :end", ":s 352 me #a u host s alice G@+ :0 Alice Smith", ":alice!u@host ACCOUNT alice-account", ":alice!u@host AWAY :At lunch"} {
		apply(line)
	}
	members := r.Members("#a")
	if members[0].Nick != "alice" || members[0].Prefix != "@+" {
		t.Fatal(members)
	}
	info, _ := r.Info("alice")
	if !info.Away || info.Account != "alice-account" || info.RealName != "Alice Smith" || info.Host != "host" {
		t.Fatal(info)
	}
	apply(":me JOIN #b * :Me")
	apply(":alice!u@host JOIN #b alice-account :Alice Smith")
	apply(":alice!u@host CHGHOST newuser newhost")
	apply(":alice!newuser@newhost NICK :ally")
	info, _ = r.Info("ally")
	if info.User != "newuser" || info.Host != "newhost" || !info.Away {
		t.Fatal(info)
	}
	apply(":ally!newuser@newhost ACCOUNT *")
	apply(":ally!newuser@newhost AWAY")
	for _, ch := range []string{"#a", "#b"} {
		for _, m := range r.Members(ch) {
			if m.Nick == "ally" && (m.Away || m.Account != "" || !m.AccountKnown) {
				t.Fatal(m)
			}
		}
	}
	apply("@account=newaccount :ally!newuser@newhost PRIVMSG #a :hello")
	info, _ = r.Info("ally")
	if info.Account != "newaccount" {
		t.Fatal(info)
	}
	apply(":ally MODE #a -o ally")
	if r.Members("#a")[0].Prefix != "+" {
		t.Fatal("lost secondary voice prefix")
	}
	apply(":ally QUIT :bye")
	if _, ok := r.Info("ally"); ok {
		t.Fatal("quit retained identity")
	}
	apply(":s 352 me #a x y s ally G :0 stale")
	if _, ok := r.Info("ally"); ok {
		t.Fatal("late WHO resurrected departed user")
	}
}

func TestIRCv3RegistrationWithoutSASLAndInitialWho(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	b.SetDeadline(time.Now().Add(3 * time.Second))
	c := &Client{conn: a}
	defer c.Close()
	r := bufio.NewReader(b)
	read := func(want string) {
		t.Helper()
		line, e := r.ReadString('\n')
		if e != nil || line != want+"\r\n" {
			t.Fatalf("got %q want %q: %v", line, want, e)
		}
	}
	done := make(chan error, 1)
	go func() { done <- c.register(Config{Nick: "me", User: "me", RealName: "Test"}) }()
	read("CAP LS 302")
	read("NICK me")
	read("USER me 0 * :Test")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan Event, 8)
	go c.Run(ctx, events)
	write := func(line string) {
		t.Helper()
		if _, err := b.Write([]byte(line + "\r\n")); err != nil {
			t.Fatal(err)
		}
	}
	write(":s CAP * LS :server-time away-notify echo-message")
	read("CAP REQ :server-time away-notify echo-message")
	write("PING :during-cap")
	read("PONG :during-cap")
	write(":s CAP * ACK :server-time away-notify echo-message")
	read("CAP END")
	write(":s 001 me :welcome")
	write(":me!u@h JOIN #go")
	read("WHO #go")
	write(":s 352 me #go a host s alice G :0 Alice")
	for _, want := range []string{"001", "JOIN", "352"} {
		select {
		case e := <-events:
			if e.Err != nil || e.Message.Command != want {
				t.Fatal(e)
			}
		case <-time.After(time.Second):
			t.Fatalf("missing %s", want)
		}
	}
}
