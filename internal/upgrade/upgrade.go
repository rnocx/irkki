// Package upgrade replaces the running Irkki with the one now installed, and
// hands it what it needs to carry on.
//
// The old process writes a handoff into memory, never to disk, and execs the
// new binary with that file descriptor open. Open server connections can't
// cross over, as TLS state can't be moved, so the new process connects again.
package upgrade

import (
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// Format is the version of the handoff. A binary that reads another one
	// starts afresh.
	Format = 1
	// CheckFlag asks a binary whether it can take over.
	CheckFlag = "upgrade-check"
	// envFD names the descriptor the handoff is read from.
	envFD     = "IRKKI_UPGRADE"
	envFailed = "IRKKI_UPGRADE_FAILED"
	banner    = "irkki-upgrade"
	module    = "github.com/rnocx/irkki"
)

// Answer is what a binary prints for CheckFlag.
func Answer(release string) string { return fmt.Sprintf("%s %d\n%s\n", banner, Format, release) }

// running is the program this process was started from. The file stays open, so
// it can still be read after another has been moved into its place.
var running struct {
	path string
	file *os.File
}

// Remember notes what is running. Call it before anything can replace it.
func Remember() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	running.file, _ = os.Open(self(exe))
	running.path = exe
	// The name it was started by may be a link that an installer moves, which
	// the resolved path would not follow.
	if found, err := exec.LookPath(os.Args[0]); err == nil {
		if abs, err := filepath.Abs(found); err == nil {
			running.path = abs
		}
	}
}

// FellBack reports that the installed program would not start, and this one was
// started again in its place.
var FellBack bool

// Path is where the installed program is looked for.
func Path() string { return running.path }

// Candidate is the installed program, checked and ready to take over.
type Candidate struct {
	Path, Release string
	Sum, Current  string // short hashes of the new and the running file
	NewFormat     bool   // it can't read what this one would hand over
	Lacks         []string
	stamp         os.FileInfo
}

// Same reports that the installed file is the one already running.
func (c Candidate) Same() bool { return c.Sum == c.Current }

// Unchanged reports that the file is still the one that was checked.
func (c Candidate) Unchanged() bool {
	now, err := os.Stat(c.Path)
	return err == nil && c.stamp != nil && os.SameFile(now, c.stamp) && now.Size() == c.stamp.Size() && now.ModTime().Equal(c.stamp.ModTime())
}

func sum(f io.ReaderAt) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(f, 0, 1<<62)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:12], nil
}

// Check looks at the installed program. Nothing of it runs until the file has
// passed the checks on who may write to it and on what it was built from.
func Check(ctx context.Context) (Candidate, error) {
	c := Candidate{Path: running.path}
	if !Supported {
		return c, errors.New("this system can't restart in place · quit and start Irkki again")
	}
	if running.file == nil {
		return c, errors.New("the running program can't be read, so it can't be compared")
	}
	var err error
	if c.Current, err = sum(running.file); err != nil {
		return c, err
	}
	if c.stamp, err = os.Stat(c.Path); err != nil {
		return c, fmt.Errorf("nothing is installed at %s", c.Path)
	}
	if err := trusted(c.Path, c.stamp); err != nil {
		return c, err
	}
	file, err := os.Open(c.Path)
	if err != nil {
		return c, err
	}
	defer file.Close()
	if c.Sum, err = sum(file); err != nil {
		return c, err
	}
	info, err := buildinfo.Read(file)
	if err != nil || info.Main.Path != module && info.Main.Path != module+"/cmd/irkki" && !strings.HasPrefix(info.Path, module+"/") {
		return c, fmt.Errorf("%s is not Irkki", c.Path)
	}
	settings := map[string]string{}
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	if settings["GOOS"] != "" && (settings["GOOS"] != runtime.GOOS || settings["GOARCH"] != runtime.GOARCH) {
		return c, fmt.Errorf("%s was built for %s/%s", c.Path, settings["GOOS"], settings["GOARCH"])
	}
	c.Lacks = lost(ownTags(), settings["-tags"])
	run, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	out, err := exec.CommandContext(run, c.Path, "--"+CheckFlag).Output()
	lines := strings.Split(string(out), "\n")
	var format int
	if err != nil || len(lines) < 2 {
		return c, errors.New("the installed Irkki can't take over a running one · quit and start it yourself")
	}
	if _, err := fmt.Sscanf(lines[0], banner+" %d", &format); err != nil {
		return c, errors.New("the installed Irkki can't take over a running one · quit and start it yourself")
	}
	c.NewFormat, c.Release = format != Format, lines[1]
	if !c.Unchanged() {
		return c, errors.New("the installed file changed while it was checked · try again")
	}
	return c, nil
}

// lost names the build features this program has and the other doesn't.
func lost(own, other string) []string {
	has := func(tags, name string) bool {
		for _, t := range strings.Split(tags, ",") {
			if t == name {
				return true
			}
		}
		return false
	}
	var out []string
	for _, f := range []struct{ tag, name string }{{"libotr", "OTR"}, {"gui", "the desktop interface"}, {"libsignal", "Signal"}} {
		if has(own, f.tag) && !has(other, f.tag) {
			out = append(out, f.name)
		}
	}
	if !has(own, "noweb") && has(other, "noweb") {
		out = append(out, "web and relay hosting")
	}
	return out
}

func ownTags() string {
	if running.file == nil {
		return ""
	}
	info, err := buildinfo.Read(running.file)
	if err != nil {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == "-tags" {
			return s.Value
		}
	}
	return ""
}

// Request is returned by the interface when it has closed down to be replaced.
type Request struct {
	Path string
	// fd holds the handoff.
	fd int
}

func (r *Request) Error() string { return "restarting into " + r.Path }
