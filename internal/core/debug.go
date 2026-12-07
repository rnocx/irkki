package core

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Debug tracing for unread/mention state. It is off by default, writes only
// identifiers, flags and timestamps (never message text) to one local file, and
// is switched on with /debug or IRKKI_DEBUG=1.
var (
	debugOn    atomic.Bool
	debugMu    sync.Mutex
	debugFile  *os.File
	debugBytes int64
)

const maxDebugBytes = 4 << 20

func openDebug(path string) (*os.File, error) {
	if info, err := os.Stat(path); err == nil && info.Size() >= maxDebugBytes {
		if err := os.Remove(path + ".1"); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err := os.Rename(path, path+".1"); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
}

// DebugPath is where the trace is written.
func DebugPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "irkki", "debug.log"), nil
}

// DebugEnable starts (or restarts) tracing and returns the file path.
func DebugEnable() (string, error) {
	path, err := DebugPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	debugMu.Lock()
	if debugFile != nil {
		debugFile.Close()
	}
	f, err := openDebug(path)
	debugFile = f
	debugBytes = 0
	if f != nil {
		if info, e := f.Stat(); e == nil {
			debugBytes = info.Size()
		}
	}
	debugMu.Unlock()
	if err != nil {
		debugOn.Store(false)
		return "", err
	}
	debugOn.Store(true)
	Debugf("---- tracing started ----")
	return path, nil
}

func DebugDisable() {
	if debugOn.Load() {
		Debugf("---- tracing stopped ----")
	}
	debugOn.Store(false)
	debugMu.Lock()
	if debugFile != nil {
		debugFile.Close()
		debugFile = nil
	}
	debugMu.Unlock()
}

func DebugOn() bool { return debugOn.Load() }

// Debugf appends one timestamped line when tracing is on.
func Debugf(format string, args ...any) {
	if !debugOn.Load() {
		return
	}
	debugMu.Lock()
	defer debugMu.Unlock()
	if debugFile != nil {
		line := fmt.Sprintf("%s %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, args...))
		if len(line) > maxDebugBytes {
			line = line[:maxDebugBytes-1] + "\n"
		}
		if debugBytes+int64(len(line)) > maxDebugBytes {
			path := debugFile.Name()
			debugFile.Close()
			// Force rotation even when the next line would cross the limit.
			if err := os.Remove(path + ".1"); err != nil && !os.IsNotExist(err) {
				debugFile = nil
				return
			}
			if err := os.Rename(path, path+".1"); err != nil {
				debugFile = nil
				return
			}
			debugFile, _ = openDebug(path)
			debugBytes = 0
		}
		if debugFile != nil {
			n, _ := debugFile.WriteString(line)
			debugBytes += int64(n)
		}
	}
}

// DebugCaller names the function (and line) skip frames above the caller.
func DebugCaller(skip int) string {
	pc, _, line, ok := runtime.Caller(skip + 1)
	if !ok {
		return "?"
	}
	name := runtime.FuncForPC(pc).Name()
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	return fmt.Sprintf("%s:%d", name, line)
}

func debugTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.UTC().Format("15:04:05.000")
}

// Describe summarises a buffer's unread state for the trace.
func (b *Buffer) Describe() string {
	last := "no entries"
	if n := len(b.Entries); n > 0 {
		e := b.Entries[n-1]
		last = fmt.Sprintf("last=%s unread=%t hl=%t", debugTime(e.At), e.Unread, e.Highlight)
	}
	return fmt.Sprintf("unread=%d hl=%d extra=%d/%d readAt=%s entries=%d %s", b.Unread, b.Highlights, b.extraUnread, b.extraHighlights, debugTime(b.ReadAt), len(b.Entries), last)
}
