package core

import (
	"errors"
	"strconv"
	"strings"
)

// ErrSSHPort is returned for a malformed SSH port field.
var ErrSSHPort = errors.New("enter a valid SSH port")

// ParseSSHPort validates an optional SSH port field. Empty means "use the
// OpenSSH default" and yields 0.
func ParseSSHPort(text string) (int, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > 65535 {
		return 0, ErrSSHPort
	}
	return n, nil
}

// InheritTransport copies the connection-route settings (TLS, SSH, CA) that a
// bouncer child shares with its authenticated parent.
func InheritTransport(parent Profile, child *Profile) {
	child.DisableTLS = parent.DisableTLS
	child.SSHHost = parent.SSHHost
	child.SSHPort = parent.SSHPort
	child.SSHKey = parent.SSHKey
	child.SSHKnownHosts = parent.SSHKnownHosts
	child.SSHAuth = parent.SSHAuth
	child.SSHSecret = parent.SSHSecret
	child.CAFile = parent.CAFile
	child.TLSName = parent.TLSName
	child.TLSPin, child.TLSPinFor = parent.TLSPin, parent.TLSPinFor
	child.BindAddress = parent.BindAddress
}

// SameTransport reports whether two profiles reach their server the same way.
func SameTransport(a, b Profile) bool {
	return a.DisableTLS == b.DisableTLS && a.Backend == b.Backend && a.SSHHost == b.SSHHost && a.SSHPort == b.SSHPort && a.SSHKey == b.SSHKey && a.SSHKnownHosts == b.SSHKnownHosts && a.SSHAuth == b.SSHAuth && a.SSHSecret == b.SSHSecret && a.CAFile == b.CAFile && a.TLSName == b.TLSName && a.TLSPin == b.TLSPin && a.TLSPinFor == b.TLSPinFor && a.BindAddress == b.BindAddress
}
