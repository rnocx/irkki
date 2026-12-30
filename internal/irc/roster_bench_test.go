package irc

import (
	"fmt"
	"testing"
)

func BenchmarkRosterFold(b *testing.B) {
	r := NewRoster()
	for _, nick := range []string{"user000001", "Nick[Ops]^"} {
		b.Run(nick, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r.Fold(nick)
			}
		})
	}
}

func BenchmarkRosterMembers(b *testing.B) {
	r := NewRoster()
	members := make([]Member, 100)
	for i := range members {
		members[i].Nick = fmt.Sprintf("User%06d", i)
	}
	r.ReplaceMembers("#room", members)
	b.ReportAllocs()
	for b.Loop() {
		r.Members("#room")
	}
}

func BenchmarkRosterReplaceMembers(b *testing.B) {
	r := NewRoster()
	members := make([]Member, 100)
	for i := range 300 {
		for j := range members {
			members[j].Nick = fmt.Sprintf("user%06d", i*len(members)+j)
		}
		r.ReplaceMembers(fmt.Sprintf("#room%d", i), members)
	}
	b.ReportAllocs()
	for b.Loop() {
		r.ReplaceMembers("#room299", members)
	}
}
