package version

import (
	"runtime/debug"
	"strings"
	"testing"
)

func settings(kv ...string) *debug.BuildInfo {
	bi := &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}
	for i := 0; i < len(kv); i += 2 {
		bi.Settings = append(bi.Settings, debug.BuildSetting{Key: kv[i], Value: kv[i+1]})
	}
	return bi
}

func TestKinds(t *testing.T) {
	cases := []struct {
		name, version, built, exe string
		bi                        *debug.BuildInfo
		want                      []string
	}{
		{"go run on unix", "dev", "", "/var/folders/x/T/go-build123/b001/exe/irkki", settings(), []string{"Irkki dev", "running from source with go run", "compiled just now"}},
		{"go run on windows", "dev", "", `C:\Users\u\AppData\Local\Temp\go-build9\b001\exe\irkki.exe`, settings(), []string{"go run"}},
		{"plain go build", "dev", "", "/home/u/irkki", settings("vcs.revision", "0123456789abcdef", "vcs.time", "2026-11-01T09:00:00Z", "vcs.modified", "true"),
			[]string{"Irkki dev-0123456+dirty", "built from source", "commit date 2026-11-01T09:00:00Z (compile time not recorded)"}},
		{"release", "0.2.0", "2026-11-02T10:00:00Z", "/usr/local/bin/irkki", settings("vcs.revision", "abc"),
			[]string{"Irkki 0.2.0", "· release", "commit abc", "compiled 2026-11-02T10:00:00Z"}},
		{"go install module version", "dev", "", "/home/u/go/bin/irkki", &debug.BuildInfo{Main: debug.Module{Version: "v0.3.1"}}, []string{"Irkki 0.3.1", "· release"}},
		{"checkout build is not a release", "dev", "", "/home/u/irkki", &debug.BuildInfo{Main: debug.Module{Version: "v0.3.1-0.20261116101850-44836874984c+dirty"}}, []string{"Irkki 0.3.0-dev-4483687+dirty", "built from source"}},
		{"no build info", "dev", "", "/x/irkki", nil, []string{"built from source", "compile time not recorded"}},
	}
	for _, c := range cases {
		got := describe(c.version, c.built, "$Format:%(describe:tags=true) %H$\n", c.exe, c.bi, c.bi != nil).String()
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q lacks %q", c.name, got, w)
			}
		}
		if strings.ContainsAny(got, "\r\n") {
			t.Errorf("%s: multi-line", c.name)
		}
	}
}

func TestGetRuns(t *testing.T) {
	if s := Get().String(); !strings.HasPrefix(s, "Irkki ") {
		t.Fatal(s)
	}
}

// Whatever a build is made from, it is named after the release it follows.
func TestDevVersions(t *testing.T) {
	const hash = "f78841c0123456789abcdef0123456789abcdef0"
	module := func(v string) *debug.BuildInfo { return &debug.BuildInfo{Main: debug.Module{Version: v}} }
	for _, c := range []struct {
		name, version, stamp string
		bi                   *debug.BuildInfo
		want                 string
	}{
		{"git archive after a release", "dev", "v0.4.1-22-gf78841c " + hash, module("(devel)"), "0.4.1-dev-f78841c"},
		{"git archive of a release", "dev", "v0.4.1 " + hash, module("(devel)"), "0.4.1"},
		{"git archive without tags", "dev", " " + hash, module("(devel)"), "dev-f78841c"},
		{"install script", "0.4.1-22-gf78841c", "", nil, "0.4.1-dev-f78841c"},
		{"install script, changed tree", "0.4.1-22-gf78841c-dirty", "", nil, "0.4.1-dev-f78841c+dirty"},
		{"install script without tags", "f78841c", "", nil, "dev-f78841c"},
		{"release candidate", "0.5.0-rc1", "", nil, "0.5.0-rc1"},
		{"checkout after a release", "dev", "", module("v0.4.2-0.20261116101850-f78841c01234"), "0.4.1-dev-f78841c"},
		{"checkout after a candidate", "dev", "", module("v0.5.0-rc1.0.20261116101850-f78841c01234"), "0.5.0-rc1-dev-f78841c"},
		{"checkout before any release", "dev", "", module("v0.0.0-20261116101850-f78841c01234"), "dev-f78841c"},
		{"changed tree on a tag", "dev", "", module("v0.4.1+dirty"), "0.4.1-dev+dirty"},
		{"nothing known", "dev", "", nil, "dev"},
	} {
		if got := describe(c.version, "", c.stamp, "/x/irkki", c.bi, c.bi != nil).Release; got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
