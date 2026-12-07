package ui

import (
	"time"
)

// chatClient keeps UI actions independent of the transport/backend. Read loops
// remain protocol-specific; the existing IRC engine satisfies this unchanged.
type chatClient interface {
	Close() error
	Join(string) error
	JoinKey(channel, key string) error
	Part(string, string) error
	Nick(string) error
	Whois(string) error
	Topic(string) error
	SetTopic(string, string) error
	List() error
	Privmsg(string, string) error
	SendChat(string, string, bool) (bool, error)
	HasCapability(string) bool
	TypingSupported() bool
	Typing(string, string) error
	Capabilities() []string
	HasHistory() bool
	HistoryReference(string, time.Time) (string, error)
	History(string, string, string, int) error
	HistoryTargets() error
	ReadMarker(string, time.Time) error
	ReadCommand() string
	BouncerNetworks() error
	ZNCNetworks(string) error
	Playback() error
}
