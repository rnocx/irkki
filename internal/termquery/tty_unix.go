//go:build unix

package termquery

import (
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

type tty struct{ f *os.File }

func (t tty) Write(p []byte) (int, error) { return t.f.Write(p) }

// Read waits with select, which also works on macOS terminals where poll does not.
func (t tty) Read(p []byte, timeout time.Duration) (int, error) {
	fd := int(t.f.Fd())
	var set unix.FdSet
	bits := int(unsafe.Sizeof(set.Bits[0]) * 8)
	if fd >= len(set.Bits)*bits {
		return 0, os.ErrInvalid
	}
	set.Bits[fd/bits] |= 1 << (uint(fd) % uint(bits))
	tv := unix.NsecToTimeval(int64(timeout))
	n, err := unix.Select(fd+1, &set, nil, nil, &tv)
	if err == unix.EINTR {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, nil
	}
	return unix.Read(fd, p)
}

// Query asks the controlling terminal for its colors. It reports false when
// there is no terminal to ask (output is piped, TERM=dumb) or it did not answer.
func Query(timeout time.Duration) (Colors, bool) {
	if os.Getenv("TERM") == "dumb" || os.Getenv("IRKKI_NO_TERMQUERY") != "" {
		return Colors{}, false
	}
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return Colors{}, false
	}
	defer f.Close()
	fd := int(f.Fd())
	if !term.IsTerminal(fd) {
		return Colors{}, false
	}
	state, err := term.MakeRaw(fd)
	if err != nil {
		return Colors{}, false
	}
	defer term.Restore(fd, state)
	return Ask(tty{f}, timeout)
}
