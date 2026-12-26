package relay

import "time"

// Session is the buffer-oriented connection shared by relay-style backends.
// Implementations retain their own wire protocol and authentication.
type Session interface {
	Close() error
	Run(chan<- Event)
	Input(ID, string) error
	Read(ID) error
	Fetch(ID, int) (Response, error)
	Request(string, any) (Response, error)
}

// ReadAt preserves the exact displayed boundary for backends that support
// timestamp markers. WeeChat's native read operation is buffer-scoped.
func ReadAt(session Session, id ID, at time.Time) error {
	if reader, ok := session.(interface{ ReadAt(ID, time.Time) error }); ok {
		return reader.ReadAt(id, at)
	}
	return session.Read(id)
}

// ReadsPosition reports whether the backend can be told how far a buffer was
// read. Without it a read clears the whole buffer.
func ReadsPosition(session Session) bool {
	_, ok := session.(interface{ ReadAt(ID, time.Time) error })
	return ok
}

// Typing is the body of a "typing" Response: someone started or stopped typing
// in BufferID. State is "active", "paused" or "done".
type Typing struct {
	Nick  string `json:"nick"`
	State string `json:"state"`
}

// Typer is implemented by sessions that can tell the other people in a buffer
// that we are typing (Injected and WeeChat 5.0 relay API 0.7.0+ do).
type Typer interface {
	Typing(ID, string) error
}

// TypingGate is implemented by sessions whose typing support depends on the
// server they are connected to. A Typer without it always supports typing.
type TypingGate interface {
	TypingAvailable() bool
}

// Describe identifies WeeChat relays without imposing a version API on other backends.
func Describe(s Session) string {
	if client, ok := s.(interface{ RelayDescription() string }); ok {
		return client.RelayDescription()
	}
	return ""
}
