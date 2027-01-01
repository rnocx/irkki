package upgrade

import (
	"errors"
	"os"
)

// Supported reports that a running program can be replaced here.
const Supported = false

// Limit is the most a handoff may hold.
const Limit = 0

var errUnsupported = errors.New("this system can't restart in place")

func trusted(string, os.FileInfo) error { return errUnsupported }

// Prepare always fails on Windows.
func Prepare(string, any) (*Request, error) { return nil, errUnsupported }

// Discard does nothing on Windows.
func (r *Request) Discard() {}

// Exec always fails on Windows.
func (r *Request) Exec([]string) error { return errUnsupported }

// Inherited has nothing to read on Windows.
func Inherited() ([]byte, error) { return nil, nil }

func self(exe string) string { return exe }
