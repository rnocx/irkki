package upgrade

import (
	"errors"
	"io"

	"golang.org/x/sys/unix"
)

// Limit is the most a handoff may hold.
const Limit = 512 << 20

// hold keeps the handoff in an anonymous memory file.
func hold(data []byte) (int, error) {
	// Some systems only allow a memory file that can never be run. Kernels
	// before 6.3 don't know the flag.
	fd, err := unix.MemfdCreate("irkki-upgrade", unix.MFD_CLOEXEC|unix.MFD_NOEXEC_SEAL)
	if errors.Is(err, unix.EINVAL) {
		fd, err = unix.MemfdCreate("irkki-upgrade", unix.MFD_CLOEXEC)
	}
	if err != nil {
		return -1, err
	}
	for rest := data; len(rest) > 0; {
		n, err := unix.Write(fd, rest)
		if err != nil {
			unix.Close(fd)
			return -1, err
		}
		rest = rest[n:]
	}
	if _, err := unix.Seek(fd, 0, io.SeekStart); err != nil {
		unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

// oldProgram is the running file, which Linux can start even after it has been
// replaced.
func oldProgram() string { return "/proc/self/exe" }

// self names the running program, which may already have been replaced.
func self(string) string { return "/proc/self/exe" }
