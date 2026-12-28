package command

import "testing"

func TestWeeChatNamespaces(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		for _, tc := range []struct {
			in, out       string
			local, remote bool
		}{
			{"/WC buffer close", "/buffer close", false, true},
			{"/weechat /script list", "/script list", false, true},
			{"/wc set irc.look.test A  B", "/set irc.look.test A  B", false, true},
			{"/irkki /HELP join", "/help join", true, false},
			{"/irkki script", "/script", true, false},
			{"/irkki clear", "/clear", true, false},
			{"/help join", "/help join", false, false},
			{"/ignore add bob libera #go", "/ignore add bob libera #go", false, true},
			{"/ignore list", "/ignore list", false, true},
			{"/ignore bob", "/ignore bob", false, false},
			{"/irkki ignore bob", "/ignore bob", true, false},
			{"//wc quit", "//wc quit", false, false},
		} {
			got, err := RouteWeeChat(tc.in, terminal)
			if err != nil || got.Text != tc.out || got.Local != tc.local || got.Remote != tc.remote {
				t.Errorf("%q: %+v %v", tc.in, got, err)
			}
		}
		for _, in := range []string{"/wc", "/irkki", "/wc //hello", "/wc save\n/quit", "/irkki wc quit", "/irkki join #go", "/irkki unknown"} {
			if _, err := RouteWeeChat(in, terminal); err == nil {
				t.Errorf("accepted %q", in)
			}
		}
	}
}

func TestWeeChatOptionRouting(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		for in, query := range map[string]string{"/set": "", "/FSET": "", "/set *highlight*": "*highlight*", "/fset irc.look": "irc.look"} {
			got, err := RouteWeeChat(in, terminal)
			if err != nil || !got.Options || got.Remote || got.Text != query {
				t.Errorf("%q: %+v %v", in, got, err)
			}
		}
		for _, in := range []string{"/set diff", "/set env", "/set irc.look.smart_filter on", "/fset -toggle", "/wc fset", "/wc set"} {
			got, err := RouteWeeChat(in, terminal)
			if err != nil || got.Options || !got.Remote {
				t.Errorf("%q: %+v %v", in, got, err)
			}
		}
	}
}
