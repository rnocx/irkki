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
//
// Any other build is called <release>-dev-<commit>, after the last release it
// follows. The parts come from what `git describe` was told to stamp on it,
// from what Go records in a checkout, or from archive.txt, which `git archive`
// fills in for a source tree that has no .git.
package version

import (
	_ "embed"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"runtime/debug"
	"strconv"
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

//go:embed archive.txt
var archive string

// describedVersion matches `git describe` away from a release: 0.4.1-22-gf78841c,
// a bare commit hash, and either of them with -dirty.
var describedVersion = regexp.MustCompile(`^(?:v?(\d+\.\d+\.\d+(?:-rc\.?\d+)?)-\d+-g)?([0-9a-f]{7,40})(-dirty)?$`)

// pseudoVersion matches what Go calls a commit that isn't a release:
// v0.4.2-0.20261116101850-448368749abc, after v0.4.1.
var pseudoVersion = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)-(?:(.+)\.0\.|0\.)?\d{14}-([0-9a-f]{12})(?:\+incompatible)?(\+dirty)?$`)

// devVersion names a build that follows base but isn't it.
func devVersion(base, commit string, modified bool) string {
	name := "dev"
	if base != "" && base != "0.0.0" {
		name = base + "-dev"
	}
	if commit != "" {
		name += "-" + commit[:min(len(commit), 7)]
	}
	if modified {
		name += "+dirty"
	}
	return name
}

// previous is the release a pseudo-version follows. Go numbers it one patch on.
func previous(m []string) string {
	major, minor, patch, pre := m[1], m[2], m[3], m[4]
	n, _ := strconv.Atoi(patch)
	switch {
	case pre != "":
		return major + "." + minor + "." + patch + "-" + pre
	case strings.Contains(m[0], "-0."):
		return fmt.Sprintf("%s.%s.%d", major, minor, max(n-1, 0))
	}
	return "" // no release before it
}

// Info is everything /version can say.
type Info struct {
	Release    string // "0.2.0", or "0.2.0-dev-1a2b3c4" for a build after it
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
	return describe(Version, BuildDate, archive, exe, bi, ok)
}

func describe(version, built, stamp, exe string, bi *debug.BuildInfo, ok bool) Info {
	in := Info{BuildDate: built, Go: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH}
	module := ""
	if ok && bi != nil {
		module = bi.Main.Version
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				in.Revision = s.Value
			case "vcs.time":
				in.CommitTime = s.Value
			case "vcs.modified":
				in.Modified = s.Value == "true"
			}
		}
	}
	dev := true
	switch m := describedVersion.FindStringSubmatch(version); {
	case m != nil: // the install scripts stamp `git describe`
		in.Revision, in.Modified = m[2], in.Modified || m[3] != ""
		in.Release = devVersion(m[1], m[2], in.Modified)
	case version != "dev":
		in.Release, dev = version, false
	case taggedVersion.MatchString(module):
		// go install ...@v0.2.0 records the tag.
		in.Release, dev = strings.TrimPrefix(module, "v"), false
	case pseudoVersion.MatchString(module):
		p := pseudoVersion.FindStringSubmatch(module)
		if in.Revision == "" {
			in.Revision = p[5]
		}
		in.Modified = in.Modified || p[6] != ""
		in.Release = devVersion(previous(p), in.Revision, in.Modified)
	case strings.HasSuffix(module, "+dirty") && taggedVersion.MatchString(strings.TrimSuffix(module, "+dirty")):
		in.Modified = true
		in.Release = devVersion(strings.TrimPrefix(strings.TrimSuffix(module, "+dirty"), "v"), in.Revision, true)
	default:
		// A source archive, where git filled archive.txt in.
		if fields := strings.Fields(stamp); len(fields) > 0 && !strings.HasPrefix(fields[0], "$") {
			commit := fields[len(fields)-1]
			base := ""
			if len(fields) == 2 {
				if m := describedVersion.FindStringSubmatch(fields[0]); m != nil {
					base = m[1]
				} else if taggedVersion.MatchString(fields[0]) {
					// Exactly the tagged commit.
					in.Release, dev = strings.TrimPrefix(fields[0], "v"), false
					base = in.Release
				}
			}
			in.Revision = commit
			if dev {
				in.Release = devVersion(base, commit, false)
			}
		} else {
			in.Release = devVersion("", in.Revision, in.Modified)
		}
	}
	if len(in.Revision) > 9 {
		in.Revision = in.Revision[:9]
	}
	switch {
	case runFromSource(exe):
		in.Kind = "go run"
	case dev:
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
	// A source build's version already names its commit.
	if i.Revision != "" && !(i.Kind == "source build" && strings.Contains(i.Release, i.Revision[:min(len(i.Revision), 7)])) {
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
