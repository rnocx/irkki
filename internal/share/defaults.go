package share

import (
	"fmt"
	"io"
	"os"
	"unicode/utf8"
)

// Defaults offered by both frontends. Saved choices override them.
const (
	DefaultUploadService    = "Jirafeau"
	DefaultJirafeauServer   = "https://files.nixsec.se"
	DefaultJirafeauExpiry   = "day"
	DefaultLitterboxExpiry  = "24h"
	DefaultPrivateBinServer = "https://privatebin.net"
)

// DefaultExpiry is the default expiry for an upload service.
func DefaultExpiry(service string) string {
	if service == "Litterbox" {
		return DefaultLitterboxExpiry
	}
	return DefaultJirafeauExpiry
}

// ReadTextFile reads a UTF-8 text file for pasting, up to MaxPasteBytes.
func ReadTextFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("choose a regular text file")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxPasteBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxPasteBytes {
		return "", fmt.Errorf("choose a text file up to 1 MiB")
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("the file is not UTF-8 text; use /upload to share it as a file")
	}
	return NormalizePaste(string(data))
}
