// Package tunnel provides cancellable OpenSSH stdio forwarding, with no local
// listener and no direct fallback. OpenSSH verifies keys using known_hosts.
package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Server, KeyFile, KnownHosts, Auth, Secret string
	Port                                      int
	BindAddress                               string // local IP for OpenSSH -b
}

func (c Config) Args(target string) ([]string, error) {
	if strings.ContainsAny(c.Secret, "\r\n\x00") {
		return nil, errors.New("SSH secret cannot contain line breaks")
	}
	host, port, err := net.SplitHostPort(target)
	if err != nil || host == "" || strings.ContainsAny(host, " \r\n\x00") {
		return nil, errors.New("SSH destination must be host:port")
	}
	n, e := strconv.Atoi(port)
	if e != nil || n < 1 || n > 65535 {
		return nil, errors.New("invalid SSH destination port")
	}
	server := strings.TrimSpace(c.Server)
	if server == "" || strings.HasPrefix(server, "-") || strings.ContainsAny(server, " \t\r\n\x00") {
		return nil, errors.New("enter an SSH host or config alias, optionally user@host")
	}
	args := []string{"-T", "-o", "StrictHostKeyChecking=yes", "-o", "ExitOnForwardFailure=yes", "-o", "ConnectTimeout=15", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=2", "-o", "NumberOfPasswordPrompts=1", "-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes"}
	if c.Port < 0 || c.Port > 65535 {
		return nil, errors.New("invalid SSH port")
	}
	if c.Port > 0 {
		args = append(args, "-p", strconv.Itoa(c.Port))
	}
	if c.BindAddress != "" {
		ip := net.ParseIP(c.BindAddress)
		if ip == nil {
			return nil, errors.New("SSH bind address must be an IP address")
		}
		args = append(args, "-b", ip.String())
	}
	batch := "yes"
	if c.Secret != "" {
		batch = "no"
	}
	args = append(args, "-o", "BatchMode="+batch)
	if c.Auth == "password" {
		args = append(args, "-o", "PreferredAuthentications=password,keyboard-interactive", "-o", "PubkeyAuthentication=no")
	}
	if c.KeyFile != "" {
		args = append(args, "-i", expand(c.KeyFile), "-o", "IdentitiesOnly=yes")
	}
	if c.KnownHosts != "" {
		args = append(args, "-o", "UserKnownHostsFile="+strconv.Quote(expand(c.KnownHosts)))
	}
	// host:port is an OpenSSH -W argument, not a shell expression.
	args = append(args, "-W", net.JoinHostPort(host, port), "--", server)
	return args, nil
}
func expand(path string) string {
	if strings.HasPrefix(path, "~/") {
		if home, e := os.UserHomeDir(); e == nil {
			return home + path[1:]
		}
	}
	return path
}

type boundedLog struct {
	mu    sync.Mutex
	text  string
	ready chan struct{}
	once  sync.Once
}

func (b *boundedLog) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.text += string(p)
	if len(b.text) > 8192 {
		b.text = b.text[len(b.text)-8192:]
	}
	if b.ready != nil && strings.Contains(b.text, "channel 0: open confirm") {
		b.once.Do(func() { close(b.ready) })
	}
	return len(p), nil
}
func (b *boundedLog) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(b.text)
}

type conn struct {
	net.Conn
	cancel context.CancelFunc
	log    *boundedLog
	done   chan struct{}
	once   sync.Once
}

func (c *conn) Close() error { c.once.Do(func() { c.cancel(); c.Conn.Close() }); return nil }
func (c *conn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if err != nil {
		select {
		case <-c.done:
		case <-time.After(100 * time.Millisecond):
		}
		if message := c.log.String(); message != "" {
			return n, fmt.Errorf("SSH tunnel: %s", message)
		}
	}
	return n, err
}
func Dial(ctx context.Context, cfg Config, target string) (net.Conn, error) {
	return start(ctx, cfg, target, false)
}
func start(ctx context.Context, cfg Config, target string, trace bool) (net.Conn, error) {
	args, err := cfg.Args(target)
	if err != nil {
		return nil, err
	}
	if trace {
		args = append([]string{"-vv"}, args...)
	}
	program, err := exec.LookPath("ssh")
	if err != nil {
		return nil, errors.New("OpenSSH is not installed or is not on PATH")
	}
	run, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(run, program, args...)
	log := &boundedLog{ready: make(chan struct{})}
	cmd.Stderr = log
	if cfg.Secret != "" {
		exe, e := os.Executable()
		if e != nil {
			cancel()
			return nil, e
		}
		cmd.Env = append(os.Environ(), "SSH_ASKPASS="+exe, "SSH_ASKPASS_REQUIRE=force", "DISPLAY=irkki:0", "IRKKI_SSH_ASKPASS=1", "IRKKI_SSH_SECRET="+cfg.Secret)
	}
	input, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	local, peer := net.Pipe()
	c := &conn{Conn: local, cancel: cancel, log: log, done: make(chan struct{})}
	go func() { io.Copy(input, peer); input.Close() }()
	go func() { io.Copy(peer, output); peer.Close() }()
	running.Add(1)
	go func() { cmd.Wait(); running.Done(); close(c.done); peer.Close(); cancel() }()
	return c, nil
}

// running counts the ssh processes that haven't been reaped.
var running sync.WaitGroup

// Drain waits, for at most the time given, until every tunnel has exited. It is
// for a process about to replace itself, which would otherwise keep them as
// zombies.
func Drain(limit time.Duration) {
	done := make(chan struct{})
	go func() { running.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(limit):
	}
}

// Askpass is checked before creating any GUI. Only password/passphrase prompts
// receive the memory-only secret; host-key confirmation is never answered.
func Askpass() bool {
	if os.Getenv("IRKKI_SSH_ASKPASS") != "1" {
		return false
	}
	if len(os.Args) < 2 {
		os.Exit(1)
	}
	prompt := strings.ToLower(os.Args[1])
	secret := os.Getenv("IRKKI_SSH_SECRET")
	if secret == "" || (!strings.Contains(prompt, "password") && !strings.Contains(prompt, "passphrase")) {
		os.Exit(1)
	}
	fmt.Println(secret)
	return true
}

// Test waits for OpenSSH's confirmation that the destination channel opened.
// It sends no IRC, relay authentication, or TLS payload to that destination.
func Test(ctx context.Context, cfg Config, target string) error {
	socket, err := start(ctx, cfg, target, true)
	if err != nil {
		return err
	}
	defer socket.Close()
	c := socket.(*conn)
	select {
	case <-c.log.ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		message := c.log.String()
		if message == "" {
			message = "SSH exited before confirming the destination"
		}
		return errors.New(message)
	}
}
