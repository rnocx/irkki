//go:build !windows

package upgrade

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// Supported reports that a running program can be replaced here.
const Supported = true

// trusted refuses a program that someone else could have written.
func trusted(path string, info os.FileInfo) error {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	folder, err := os.Stat(filepath.Dir(resolved))
	if err != nil {
		return err
	}
	for _, at := range []os.FileInfo{info, folder} {
		owner, ok := at.Sys().(*syscall.Stat_t)
		if !ok || int(owner.Uid) != os.Getuid() && owner.Uid != 0 {
			return fmt.Errorf("%s belongs to another user", path)
		}
		if at.Mode().Perm()&0o002 != 0 && at.Mode()&os.ModeSticky == 0 {
			return fmt.Errorf("%s or its folder can be written by anyone", path)
		}
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("%s is not a program", path)
	}
	return nil
}

// Prepare stores the handoff in memory for the next program. Nothing is torn
// down yet, so a failure leaves this one running.
func Prepare(path string, handoff any) (*Request, error) {
	data, err := json.Marshal(handoff)
	if err != nil {
		return nil, err
	}
	fd, err := hold(data)
	if err != nil {
		return nil, err
	}
	return &Request{Path: path, fd: fd}, nil
}

// Discard drops a handoff that won't be used.
func (r *Request) Discard() { unix.Close(r.fd) }

// Exec replaces this process. It only returns if that failed.
func (r *Request) Exec(args []string) error {
	// Held so that nothing started meanwhile inherits the descriptor.
	syscall.ForkLock.Lock()
	defer syscall.ForkLock.Unlock()
	if _, err := unix.FcntlInt(uintptr(r.fd), unix.F_SETFD, 0); err != nil {
		return err
	}
	env := append(os.Environ(), envFD+"="+strconv.Itoa(r.fd))
	err := syscall.Exec(r.Path, append([]string{r.Path}, args...), env)
	// The old program carries on from the same handoff where it can still be run.
	if old := oldProgram(); old != "" {
		if _, seek := unix.Seek(r.fd, 0, io.SeekStart); seek == nil {
			fmt.Fprintf(os.Stderr, "irkki: %s would not start (%v) · going back to the running one\n", r.Path, err)
			err = syscall.Exec(old, append([]string{r.Path}, args...), append(env, envFailed+"=1"))
		}
	}
	unix.Close(r.fd)
	return errors.Join(errors.New("the new Irkki would not start · run it again yourself"), err)
}

// Inherited reads what the program before this one handed over, if any. It
// closes the descriptor and forgets its name, so no child process sees either.
func Inherited() ([]byte, error) {
	FellBack = os.Getenv(envFailed) != ""
	os.Unsetenv(envFailed)
	name, ok := os.LookupEnv(envFD)
	if !ok {
		return nil, nil
	}
	os.Unsetenv(envFD)
	fd, err := strconv.Atoi(name)
	if err != nil || fd < 3 {
		return nil, errors.New("the handoff from the last run can't be read")
	}
	unix.CloseOnExec(fd)
	file := os.NewFile(uintptr(fd), "handoff")
	if file == nil {
		return nil, errors.New("the handoff from the last run can't be read")
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, 1<<30))
}
