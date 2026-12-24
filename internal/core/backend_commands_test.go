package core

import "testing"

func TestBackendCommandsDistinguishLocalAndServerCommands(t *testing.T) {
	for _, backend := range []string{"injected-api"} {
		for _, text := range []string{"hello", "//literal", "/me waves", "/msg alice hi", "/away lunch", "/whois alice", "/notice alice hi", "/mode +m", "/invite alice", "/kick alice", "/ctcp alice VERSION"} {
			if err := BackendCommandError(backend, text); err != nil {
				t.Fatal(err)
			}
		}
		for _, text := range []string{"/script-only-command", "/list", "/save"} {
			if err := BackendCommandError(backend, text); err == nil {
				t.Fatalf("%s forwarded on %s", text, backend)
			}
		}
	}
	if BackendCommandError("weechat", "/set weechat.look.buffer_time_format %H:%M") != nil {
		t.Fatal("WeeChat registry blocked")
	}
	if BackendCommandError("injected-api", "/raw WHOIS nick") != nil {
		t.Fatal("/raw blocked on the API backend")
	}
}
