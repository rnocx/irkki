//go:build !windows

package upgrade

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The helper replaces itself, as Irkki does, and the program it becomes reports
// what reached it.
func TestExecHandsOver(t *testing.T) {
	switch os.Getenv("UPGRADE_HELPER") {
	case "old":
		request, err := Prepare(os.Args[0], map[string]string{"secret": "canary-42"})
		if err != nil {
			fmt.Println("prepare:", err)
			os.Exit(1)
		}
		os.Setenv("UPGRADE_HELPER", "new")
		fmt.Println("pid", os.Getpid())
		fmt.Println(request.Exec([]string{"-test.run=^TestExecHandsOver$"}))
		os.Exit(1)
	case "broken":
		request, err := Prepare("/nonexistent/irkki", map[string]string{"secret": "canary-42"})
		if err != nil {
			fmt.Println("prepare:", err)
			os.Exit(1)
		}
		os.Setenv("UPGRADE_HELPER", "fallback")
		fmt.Println("failed", request.Exec([]string{"-test.run=^TestExecHandsOver$"}) != nil)
		os.Exit(0)
	case "fallback":
		data, err := Inherited()
		_, still := os.LookupEnv(envFD)
		_, marked := os.LookupEnv(envFailed)
		fmt.Println("got", string(data), err, FellBack, still, marked)
		os.Exit(0)
	case "new":
		data, err := Inherited()
		_, still := os.LookupEnv(envFD)
		leaked := strings.Contains(strings.Join(append(os.Environ(), os.Args...), " "), "canary")
		fmt.Println("pid", os.Getpid())
		fmt.Println("got", string(data), err, still, leaked)
		os.Exit(0)
	}
	command := exec.Command(os.Args[0], "-test.run=^TestExecHandsOver$")
	command.Env = append(os.Environ(), "UPGRADE_HELPER=old")
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 3 || lines[0] != lines[1] || lines[2] != `got {"secret":"canary-42"} <nil> false false` {
		t.Fatal(string(out))
	}
}

// A program that won't start leaves the old one running: Linux starts it again
// with the same handoff, and elsewhere it is reported.
func TestExecThatFails(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^TestExecHandsOver$")
	command.Env = append(os.Environ(), "UPGRADE_HELPER=broken")
	out, err := command.Output()
	if err != nil {
		t.Fatal(err, string(out))
	}
	want := "failed true"
	if runtime.GOOS == "linux" {
		want = `got {"secret":"canary-42"} <nil> true false false`
	}
	if strings.TrimSpace(string(out)) != want {
		t.Fatal(string(out))
	}
}

func TestNothingInheritedByDefault(t *testing.T) {
	if data, err := Inherited(); data != nil || err != nil {
		t.Fatal(data, err)
	}
	for _, bad := range []string{"x", "0", "2"} {
		t.Setenv(envFD, bad)
		if _, err := Inherited(); err == nil {
			t.Error("accepted", bad)
		}
	}
}

func TestOnlyATrustedProgram(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "irkki")
	check := func() error {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return trusted(path, info)
	}
	if err := os.WriteFile(path, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := check(); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0o757, 0o644} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if check() == nil {
			t.Error("accepted mode", mode)
		}
	}
	os.Chmod(path, 0o755)
	os.Chmod(dir, 0o777)
	if check() == nil {
		t.Error("accepted a folder anyone can write to")
	}
}

func TestLostFeatures(t *testing.T) {
	if got := lost("libotr,gui", "noweb"); strings.Join(got, ",") != "OTR,the desktop interface,web and relay hosting" {
		t.Fatal(got)
	}
	if got := lost("libotr", "libotr,gui"); got != nil {
		t.Fatal(got)
	}
}
