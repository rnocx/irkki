// Package version describes the running Irkki binary: its release, the commit
// it was built from, when it was built, and whether it came from `go run`.
//
// A release build sets the first two with
//
//	-ldflags "-X github.com/rnocx/irkki/internal/version.Version=0.2.0 \
//	          -X github.com/rnocx/irkki/internal/version.BuildDate=2026-11-16T10:00:00Z"
//
// Go records no compile time of its own, so without BuildDate the commit time
// is shown instead and labelled as such.
package version

import (
	"fmt"
	"os"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
)

// Set at build time; see the package comment. Version "dev" means unset.
var (
	Version   = "dev"
	BuildDate = ""
)

// taggedVersion matches v1.2.3 and v1.2.3-rc1 but not pseudo-versions such as
// v1.2.4-0.20261116101850-448368749+dirty.
var taggedVersion = regexp.MustCompile(`^v\d+\.\d+\.\d+(-[0-9A-Za-z]+(\.[0-9A-Za-z]+)*)?$`)

// Info is everything /version can say.
type Info struct {
	Release    string // "0.2.0", or "dev"
	Kind       string // "release", "go run", "source build"
	Revision   string // short commit hash, if the build recorded one
	CommitTime string // commit time, RFC 3339
	Modified   bool   // built from a tree with uncommitted changes
	BuildDate  string // compile time, only when set with -ldflags
	Go         string // toolchain, "go1.25.0"
	Platform   string // "darwin/arm64"
}

// Get reads the build information of the running binary.
func Get() Info {
	exe, _ := os.Executable()
	bi, ok := debug.ReadBuildInfo()
	return describe(Version, BuildDate, exe, bi, ok)
}

func describe(version, built, exe string, bi *debug.BuildInfo, ok bool) Info {
	in := Info{Release: version, BuildDate: built, Go: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH}
	if ok && bi != nil {
		if in.Release == "dev" && taggedVersion.MatchString(bi.Main.Version) {
			// go install ...@v0.2.0 records the tag. A build inside a checkout
			// records a pseudo-version instead, which is not a release.
			in.Release = strings.TrimPrefix(bi.Main.Version, "v")
		}
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				in.Revision = s.Value
				if len(in.Revision) > 9 {
					in.Revision = in.Revision[:9]
				}
			case "vcs.time":
				in.CommitTime = s.Value
			case "vcs.modified":
				in.Modified = s.Value == "true"
			}
		}
	}
	switch {
	case runFromSource(exe):
		in.Kind = "go run"
	case in.Release == "dev":
		in.Kind = "source build"
	default:
		in.Kind = "release"
	}
	return in
}

// runFromSource reports a binary that `go run` built into its temporary folder.
func runFromSource(exe string) bool {
	if exe == "" {
		return false
	}
	for _, part := range strings.Split(strings.ReplaceAll(exe, `\`, "/"), "/") {
		if strings.HasPrefix(part, "go-build") {
			return true
		}
	}
	return false
}

// String is the one-line description.
func (i Info) String() string {
	var b strings.Builder
	b.WriteString("Irkki " + i.Release)
	switch i.Kind {
	case "go run":
		b.WriteString(" · running from source with go run")
	case "source build":
		b.WriteString(" · built from source")
	default:
		b.WriteString(" · release")
	}
	if i.Revision != "" {
		b.WriteString(" · commit " + i.Revision)
		if i.Modified {
			b.WriteString("+dirty")
		}
	}
	switch {
	case i.BuildDate != "":
		b.WriteString(" · compiled " + i.BuildDate)
	case i.Kind == "go run":
		b.WriteString(" · compiled just now")
	case i.CommitTime != "":
		b.WriteString(" · commit date " + i.CommitTime + " (compile time not recorded)")
	default:
		b.WriteString(" · compile time not recorded")
	}
	return fmt.Sprintf("%s · %s %s", b.String(), i.Go, i.Platform)
}
