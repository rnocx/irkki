package core

import "testing"

func TestBackendCommandsDistinguishLocalAndServerCommands(t *testing.T) {
	for _, backend := range []string{"injected", "injected-api"} {
		for _, text := range []string{"hello", "//literal", "/me waves", "/msg alice hi", "/away lunch"} {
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
	if BackendCommandError("injected-api", "/whois nick") == nil || BackendCommandError("injected", "/whois nick") != nil {
		t.Fatal("backend-specific capabilities ignored")
	}
}
