package tunnel

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func init() {
	if os.Getenv("IRKKI_TEST_SSH_PROCESS") == "1" {
		if os.Getenv("IRKKI_TEST_SSH_FAIL") == "1" {
			os.Stderr.WriteString("Host key verification failed\n")
			os.Exit(1)
		}
		os.Stderr.WriteString("debug2: channel 0: open confirm rwindow 2097152 rmax 32768\n")
		io.Copy(os.Stdout, os.Stdin)
		os.Exit(0)
	}
}
func fakeSSH(t *testing.T) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := "ssh"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	source, e := os.Open(exe)
	if e != nil {
		t.Fatal(e)
	}
	defer source.Close()
	dest, e := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY, 0700)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = io.Copy(dest, source); e != nil {
		t.Fatal(e)
	}
	dest.Close()
	t.Setenv("PATH", dir)
	t.Setenv("IRKKI_TEST_SSH_PROCESS", "1")
}
func TestSSHArgumentsNeverContainSecrets(t *testing.T) {
	cfg := Config{Server: "user@alias", KeyFile: "key with spaces", KnownHosts: "known hosts", Secret: "memory-secret", Port: 2222}
	args, e := cfg.Args("127.0.0.1:6667")
	if e != nil {
		t.Fatal(e)
	}
	joined := strings.Join(args, " ")
	if strings.Contains(joined, cfg.Secret) || !strings.Contains(joined, "StrictHostKeyChecking=yes") || !strings.Contains(joined, "127.0.0.1:6667") {
		t.Fatal(args)
	}
	if _, e = (Config{Server: "-oProxyCommand=bad"}).Args("host:1"); e == nil {
		t.Fatal("option injection")
	}
}
func TestTunnelForwardingDeadlinesAndProbe(t *testing.T) {
	fakeSSH(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := Test(ctx, Config{Server: "test-alias"}, "127.0.0.1:6667"); err != nil {
		t.Fatal(err)
	}
	socket, err := Dial(ctx, Config{Server: "test-alias"}, "127.0.0.1:6667")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	socket.SetDeadline(time.Now().Add(time.Second))
	go socket.Write([]byte("probe"))
	data := make([]byte, 5)
	if _, err = io.ReadFull(socket, data); err != nil || string(data) != "probe" {
		t.Fatal(string(data), err)
	}
}
func TestTunnelProbeReportsFailure(t *testing.T) {
	fakeSSH(t)
	t.Setenv("IRKKI_TEST_SSH_FAIL", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := Test(ctx, Config{Server: "test"}, "127.0.0.1:6667")
	if err == nil || !strings.Contains(err.Error(), "Host key") {
		t.Fatal(err)
	}
}

func TestTunnelProcessExitUnblocksReader(t *testing.T) {
	fakeSSH(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	socket, err := Dial(ctx, Config{Server: "test"}, "127.0.0.1:6667")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	read := make(chan error, 1)
	go func() {
		_, err := socket.Read(make([]byte, 1))
		read <- err
	}()
	// Stop only the SSH process, as happens when a tunnel dies independently
	// of the IRC session that owns it.
	socket.(*conn).cancel()
	select {
	case err := <-read:
		if err == nil || ctx.Err() != nil {
			t.Fatal("tunnel failure was not delivered to its still-live session", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("dead SSH process left a reader blocked")
	}
}

func TestArgsBindAddress(t *testing.T) {
	args, err := Config{Server: "host", BindAddress: "203.0.113.5"}.Args("irc.example:6697")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for i, a := range args {
		if a == "-b" && i+1 < len(args) && args[i+1] == "203.0.113.5" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing -b: %v", args)
	}
	if _, err := (Config{Server: "host", BindAddress: "-oProxyCommand=x"}).Args("irc.example:6697"); err == nil {
		t.Fatal("non-IP bind address must be refused")
	}
	args, _ = Config{Server: "host"}.Args("irc.example:6697")
	for _, a := range args {
		if a == "-b" {
			t.Fatal("-b without a bind address")
		}
	}
}
