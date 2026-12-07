package script

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

const (
	maxLogLine = 4000
	maxLogFile = 10 << 20
)

// A log name is a plain file name: no separator, no "..", nothing hidden.
var logNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func validLogName(name string) bool {
	return logNameRE.MatchString(name) && !strings.Contains(name, "..")
}

func (s *Script) granted(perm string) bool { return s.Header.Has(perm) && s.approved }

// apiLog implements irkki.log(name, line).
func (s *Script) apiLog(L *lua.LState) int {
	if !s.granted(PermLog) {
		L.RaiseError("irkki.log needs the %q permission", PermLog)
	}
	name := L.CheckString(1)
	line := L.CheckString(2)
	if !validLogName(name) {
		L.ArgError(1, "log name must be a plain file name")
	}
	if len(line) > maxLogLine || strings.ContainsAny(line, "\r\n\x00") {
		L.ArgError(2, "log line must be one line of at most 4000 bytes")
	}
	if err := s.appendLog(name, line); err != nil {
		L.RaiseError("log: %v", err)
	}
	return 0
}

// appendLog writes into logs/<script>/<name>. The folder is opened as a root so
// that a symlink inside it can't lead the write anywhere else.
func (s *Script) appendLog(name, line string) error {
	if s.logDir == "" {
		return errors.New("logging is not available")
	}
	if err := os.MkdirAll(s.logDir, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.logDir)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", name)
	}
	if st.Size()+int64(len(line))+1 > maxLogFile {
		return fmt.Errorf("%s is full (%d MB)", name, maxLogFile>>20)
	}
	_, err = f.WriteString(line + "\n")
	return err
}
