//go:build !noweb

package relayapi

import (
	"testing"

	"github.com/rnocx/irkki/internal/webbridge"
)

func TestServerBufferAccess(t *testing.T) {
	snap := webbridge.Snapshot{Networks: []webbridge.Network{{ProfileID: "p", ID: 1, Name: "Net", Buffers: []webbridge.Buffer{
		{ID: 2, Status: true, Label: "Server", Lines: []webbridge.Line{{Cursor: 1, Text: "banner", MOTD: true}}},
	}}}}
	for _, tc := range []struct {
		name   string
		access Access
		header bool
		want   int
	}{
		{"default", Access{}, true, 1},
		{"read-only", Access{ReadOnly: true}, true, 1},
		{"older guest", Access{}, false, 0},
		{"-no-status", Access{NoStatus: true}, true, 0},
		{"-channel", Access{Channels: []string{"#go"}}, true, 0},
		{"own network", Access{Networks: []string{"p"}}, true, 1},
		{"other network", Access{Networks: []string{"q"}}, true, 0},
	} {
		s := &Server{access: tc.access}
		rows := s.project(snap, tc.header).Buffers
		if len(rows) != tc.want {
			t.Error(tc.name, len(rows))
			continue
		}
		if tc.want == 1 && (!rows[0].Status || rows[0].Target != 0 || !rows[0].Lines[0].MOTD) {
			t.Error(tc.name, rows[0])
		}
	}
}
