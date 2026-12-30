package irc

import (
	"reflect"
	"testing"
)

func TestRosterLifecycle(t *testing.T) {
	r := NewRoster()
	apply := func(line string) {
		m, e := Parse(line)
		if e != nil {
			t.Fatal(e)
		}
		r.Apply(m, "me")
	}
	apply(":me!u@h JOIN :#go")
	apply(":s 353 me = #go :@alice +bob me")
	apply(":s 353 me = #go :carol @alice")
	apply(":s 366 me #go :End")
	want := []Member{{Nick: "alice", Prefix: "@"}, {Nick: "bob", Prefix: "+"}, {Nick: "carol", Prefix: ""}, {Nick: "me", Prefix: ""}}
	if got := membershipOnly(r.Members("#GO")); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	apply(":dave!u@h JOIN #go")
	apply(":bob!u@h NICK :bobby")
	apply(":alice!u@h MODE #go +ov-v carol dave bobby")
	apply(":carol!u@h PART #go :bye")
	apply(":alice!u@h KICK #go dave :bye")
	apply(":alice!u@h QUIT :gone")
	if got := membershipOnly(r.Members("#go")); !reflect.DeepEqual(got, []Member{{Nick: "bobby", Prefix: ""}, {Nick: "me", Prefix: ""}}) {
		t.Fatalf("got %+v", got)
	}
	apply(":op!u@h KICK #go me :bye")
	if r.Has("#go") {
		t.Fatal("self kick retained membership")
	}
}
func TestNamesChunksAndDepartures(t *testing.T) {
	r := NewRoster()
	for _, line := range []string{":me JOIN #a", ":s 353 me = #a :me alice", ":alice PART #a", ":bob QUIT :bye", ":s 353 me = #a :alice bob carol", ":s 366 me #a :End"} {
		m, _ := Parse(line)
		r.Apply(m, "me")
	}
	if got := membershipOnly(r.Members("#a")); !reflect.DeepEqual(got, []Member{{Nick: "carol", Prefix: ""}, {Nick: "me", Prefix: ""}}) {
		t.Fatal(got)
	}
	if r.Loading("#a") {
		t.Fatal("NAMES never completed")
	}
	m, _ := Parse(":me PART #a")
	r.Apply(m, "me")
	if r.Has("#a") {
		t.Fatal("part retained users")
	}
}
func TestAdvertisedPrefixesAndModeArguments(t *testing.T) {
	r := NewRoster()
	for _, line := range []string{":s 005 me PREFIX=(qaohv)~&@%+ CHANMODES=beI,k,l,imnpst CASEMAPPING=ascii :supported", ":me JOIN #a", ":s 353 me = #a :~owner &admin @op %half +voice me", ":s 366 me #a :end", ":op MODE #a +kl-o+v secret 42 op me"} {
		m, _ := Parse(line)
		r.Apply(m, "me")
	}
	want := []Member{{Nick: "owner", Prefix: "~"}, {Nick: "admin", Prefix: "&"}, {Nick: "half", Prefix: "%"}, {Nick: "me", Prefix: "+"}, {Nick: "voice", Prefix: "+"}, {Nick: "op", Prefix: ""}}
	if got := membershipOnly(r.Members("#a")); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}
func TestChannelsAreIsolatedAndCaseFolded(t *testing.T) {
	r := NewRoster()
	for _, line := range []string{":me JOIN #a", ":me JOIN #b", ":s 353 me = #a :@Nick[", ":s 353 me = #b :other", ":nick{ NICK :renamed"} {
		m, _ := Parse(line)
		r.Apply(m, "me")
	}
	if got := membershipOnly(r.Members("#a")); !reflect.DeepEqual(got, []Member{{Nick: "renamed", Prefix: "@"}, {Nick: "me", Prefix: ""}}) {
		t.Fatal(got)
	}
	if len(r.Members("#b")) != 2 {
		t.Fatal("changed another channel")
	}
}
func TestMalformedRosterMessages(t *testing.T) {
	r := NewRoster()
	for _, cmd := range []string{"JOIN", "353", "366", "PART", "KICK", "NICK", "MODE", "005"} {
		r.Apply(Message{Command: cmd}, "me")
	}
}

func TestNickChangeBeforeNamesChunk(t *testing.T) {
	r := NewRoster()
	for _, line := range []string{":me JOIN #a", ":alice NICK :ally", ":ally NICK :al", ":s 353 me = #a :me @alice", ":s 366 me #a :end"} {
		m, _ := Parse(line)
		r.Apply(m, "me")
	}
	if got := membershipOnly(r.Members("#a")); !reflect.DeepEqual(got, []Member{{Nick: "al", Prefix: "@"}, {Nick: "me", Prefix: ""}}) {
		t.Fatal(got)
	}
}

func membershipOnly(members []Member) []Member {
	for i := range members {
		members[i].UserInfo = UserInfo{}
	}
	return members
}

func TestObservedChannelFlags(t *testing.T) {
	r := NewRoster()
	for _, line := range []string{":me!me@s JOIN #test", ":s 324 me #test +ntk secret", ":op MODE #test -n+i"} {
		m, err := Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		r.Apply(m, "me")
	}
	if got := r.ChannelFlags("#test"); got != "+ti" {
		t.Fatalf("channel flags = %q", got)
	}
}

func TestRosterCaseMappingChanges(t *testing.T) {
	r := NewRoster()
	for _, tc := range []struct{ name, mapping, want string }{
		{"default", "", "a{b}|~"},
		{"ascii", "ascii", "a[b]\\^"},
		{"strict", "strict-rfc1459", "a{b}|^"},
		{"full", "rfc1459", "a{b}|~"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.mapping != "" {
				r.Apply(Message{Command: "005", Params: []string{"me", "CASEMAPPING=" + tc.mapping}}, "me")
			}
			if got := r.Fold("A[B]\\^"); got != tc.want {
				t.Fatalf("folded %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRosterSnapshotIdentityAndOrder(t *testing.T) {
	r := NewRoster()
	r.ReplaceMembers("#other", []Member{{Nick: "alice", UserInfo: UserInfo{Host: "other"}}})
	r.ReplaceMembers("#room", []Member{
		{Nick: "zed"}, {Nick: "ABC"}, {Nick: "Alice"}, {Nick: "Nick[", Prefix: "@", UserInfo: UserInfo{Host: "first"}},
		{Nick: "nick{", Prefix: "+", UserInfo: UserInfo{Host: "last"}}, {Nick: ""},
	})
	want := []Member{{Nick: "Nick[", Prefix: "@+", UserInfo: UserInfo{Host: "last"}}, {Nick: "ABC"}, {Nick: "Alice"}, {Nick: "zed"}}
	if got := r.Members("#room"); !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected roster %+v", got)
	}
	if got := r.Members("#other"); len(got) != 1 || got[0].Host != "other" {
		t.Fatal(got)
	}
}
