package relayapi

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"syscall"
)

// transportError is a network failure with the host's address left out. The
// cause stays reachable through errors.Is and errors.As.
type transportError struct {
	text  string
	cause error
}

func (e transportError) Error() string { return e.text }
func (e transportError) Unwrap() error { return e.cause }

// hide replaces the text of a network failure, which names the address dialled.
// Other errors pass through.
func hide(err error) error {
	var network net.Error
	var certificate *tls.CertificateVerificationError
	if !errors.As(err, &network) && !errors.As(err, &certificate) {
		return err
	}
	var dns *net.DNSError
	text := "lost contact with the relay"
	switch {
	case errors.As(err, &certificate):
		text = "relay TLS certificate verification failed"
	case errors.As(err, &dns):
		text = "cannot resolve the relay host"
	case errors.Is(err, context.Canceled):
		text = "the relay request was cancelled"
	case errors.As(err, &network) && network.Timeout():
		text = "the relay did not answer in time"
	case errors.Is(err, syscall.ECONNREFUSED):
		text = "the relay refused the connection"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.ECONNRESET):
		text = "the relay closed the connection"
	}
	return transportError{text, err}
}
