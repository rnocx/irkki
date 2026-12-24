package injected

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/irc"
)

func TestChannelCommandsReachTheAPI(t *testing.T) {
	var requests []string
	c := closeClient(t, &requests)
	var sent []string
	c.api.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		sent = append(sent, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]+" "+string(body))
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: make(http.Header)}, nil
	})}
	b := c.open("net", "#go")

	// Moderation arrives in the form the frontends send it.
	moderation := func(input string) string {
		action, handled, err := irc.ParseTool("#go", input)
		if !handled || err != nil {
			t.Fatal(input, err)
		}
		return action.RelayCommand()
	}
	raw := func(line string) string { return `raw {"line":"` + line + `"}` }
	for _, tt := range []struct{ input, want string }{
		{moderation("/op bob"), raw("MODE #go +o bob")},
		{moderation("/deop bob"), raw("MODE #go -o bob")},
		{moderation("/voice bob"), raw("MODE #go +v bob")},
		{moderation("/devoice bob"), raw("MODE #go -v bob")},
		{moderation("/ban *!*@host"), raw("MODE #go +b *!*@host")},
		{moderation("/unban *!*@host"), raw("MODE #go -b *!*@host")},
		{moderation("/kick bob"), raw("KICK #go bob")},
		{moderation("/kick bob too loud"), raw("KICK #go bob :too loud")},
		{moderation("/ctcp bob VERSION"), raw(`PRIVMSG bob :\u0001VERSION\u0001`)},
		{"/kick #other bob bye", raw("KICK #other bob :bye")},
		{"/mode +m", raw("MODE #go +m")},
		{"/mode #other +t", raw("MODE #other +t")},
		{"/invite bob", raw("INVITE bob #go")},
		{"/whois bob", raw("WHOIS bob")},
		{"/topic -delete", raw("TOPIC #go :")},
		{"/part #other later", `part {"channel":"#other","reason":"later"}`},
		{"/part later", `part {"channel":"#go","reason":"later"}`},
	} {
		sent = nil
		if err := c.Input(b.wire.ID, tt.input); err != nil {
			t.Errorf("%s: %v", tt.input, err)
		} else if len(sent) != 1 || sent[0] != tt.want {
			t.Errorf("%s sent %q, want %q", tt.input, sent, tt.want)
		}
	}
}
