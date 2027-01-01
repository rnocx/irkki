//go:build !linux && !windows

package upgrade

import (
	"errors"
	"syscall"

	"golang.org/x/sys/unix"
)

// Limit is the most a handoff may hold: what a pipe takes with nobody reading.
const Limit = 60 << 10

// hold keeps the handoff in a pipe, filled before the next program exists.
func hold(data []byte) (int, error) {
	var p [2]int
	syscall.ForkLock.RLock()
	err := unix.Pipe(p[:])
	if err == nil {
		unix.CloseOnExec(p[0])
		unix.CloseOnExec(p[1])
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return -1, err
	}
	defer unix.Close(p[1])
	// A full pipe must fail rather than wait for a reader.
	if err = unix.SetNonblock(p[1], true); err == nil {
		for rest := data; len(rest) > 0; {
			var n int
			if n, err = unix.Write(p[1], rest); err != nil {
				err = errors.New("there is too much to hand over")
				break
			}
			rest = rest[n:]
		}
	}
	if err != nil {
		unix.Close(p[0])
		return -1, err
	}
	return p[0], nil
}

func oldProgram() string { return "" }

// self names the running program.
func self(exe string) string { return exe }
