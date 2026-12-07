package core

import (
	"fmt"
	"strings"

	"github.com/rnocx/irkki/internal/command"
)

// BackendCommandError applies after local handlers, before forwarding input.
// WeeChat owns its extensible command registry; Injected has a fixed API.
func BackendCommandError(backend, text string) error {
	if !IsInjectedBackend(backend) || !strings.HasPrefix(text, "/") || strings.HasPrefix(text, "//") {
		return nil
	}
	name, _, _ := strings.Cut(text, " ")
	name = strings.ToLower(name)
	allowed := map[string]bool{"/join": true, "/part": true, "/query": true, "/msg": true, "/me": true, "/nick": true, "/topic": true, "/away": true}
	if backend == "injected-api" {
		allowed["/raw"] = true
		allowed["/close"] = true
		allowed["/buffer"] = true
	} else {
		for _, c := range []string{"/whois", "/close", "/buffer", "/connect", "/upstream-connect"} {
			allowed[c] = true
		}
	}
	if allowed[name] {
		return nil
	}
	if _, known := command.Lookup(name); known {
		return fmt.Errorf("%s is not available on Injected", name)
	}
	return fmt.Errorf("unknown command %s on Injected; use /help, or load the script that provides it with /script load name", name)
}
