//go:build integration

// Package bouncertest runs disposable loopback bouncers for integration tests.
package bouncertest

import (
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// Start returns a profile and temporary password. ZNC needs upstream ports at startup.
// Tests add soju networks through the client after authentication.
func Start(t *testing.T, kind string, ports ...int) (core.Profile, string) {
	t.Helper()
	dir := t.TempDir()
	password := rand.Text()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	write := func(name, data string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var cmd *exec.Cmd
	if kind == "soju" {
		write("soju.conf", "listen irc+insecure://"+addr+"\ndb sqlite3 soju.db\nmessage-store db\n")
		create := exec.Command("sojudb", "-config", "soju.conf", "create-user", "tester")
		create.Dir = dir
		create.Stdin = strings.NewReader(password + "\n")
		if out, err := create.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		cmd = exec.Command("soju", "-config", "soju.conf")
	} else {
		if err := os.Mkdir(filepath.Join(dir, "configs"), 0700); err != nil {
			t.Fatal(err)
		}
		cfg := fmt.Sprintf(`Version = 1.10.3
ConnectDelay = 1
ServerThrottle = 1
<Listener local>
 Host = 127.0.0.1
 Port = %d
 IPv6 = false
</Listener>
<User tester>
 Pass = %s
 Nick = tester
 AutoClearChanBuffer = false
`, port, password)
		for i, upstream := range ports {
			cfg += fmt.Sprintf(" <Network net%d>\n  Server = 127.0.0.1 %d\n </Network>\n", i, upstream)
		}
		write("configs/znc.conf", cfg+"</User>\n")
		cmd = exec.Command("znc", "--foreground", "--datadir", dir)
	}
	cmd.Dir = dir
	log, err := os.Create(filepath.Join(dir, "daemon.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		cmd.Process.Kill()
		<-done
		if t.Failed() {
			data, _ := os.ReadFile(log.Name())
			t.Log(string(data))
		}
	})
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		select {
		case err := <-done:
			t.Fatalf("daemon exited: %v", err)
		default:
		}
		if c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
			c.Close()
			return core.Profile{ID: "local", Name: "Local", Address: addr, Nick: "tester", SASLUser: "tester", Bouncer: kind, DisableTLS: true}, password
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("daemon failed to listen")
	return core.Profile{}, ""
}
