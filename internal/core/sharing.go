package core

import (
	"fmt"
	"strings"

	"github.com/rnocx/irkki/internal/share"
)

// SharingOrEmpty returns the [sharing] table, or blank settings when the file
// has none.
func (c Config) SharingOrEmpty() SharingSettings {
	if c.Sharing == nil {
		return SharingSettings{}
	}
	return *c.Sharing
}

// SharingDefaults is the sharing configuration with every blank value replaced by its
// built-in default. Litterbox stays blank when it uses the official service.
type SharingDefaults struct {
	Service    string
	Jirafeau   string
	Litterbox  string
	PrivateBin string
}

// ResolveSharing fills in defaults. The service name is matched without
// regard to case, and an unknown name falls back to the default service.
func ResolveSharing(c SharingSettings) SharingDefaults {
	s := SharingDefaults{
		Service:    share.DefaultUploadService,
		Jirafeau:   strings.TrimSpace(c.JirafeauServer),
		Litterbox:  strings.TrimSpace(c.LitterboxServer),
		PrivateBin: strings.TrimSpace(c.PrivateBinServer),
	}
	if name, ok := canonicalService(c.UploadService); ok {
		s.Service = name
	}
	if s.Jirafeau == "" {
		s.Jirafeau = share.DefaultJirafeauServer
	}
	if s.PrivateBin == "" {
		s.PrivateBin = share.DefaultPrivateBinServer
	}
	return s
}

// CurrentSharing reads config.toml. It reads the file on every call, so a hand
// edit takes effect the next time a dialog opens. A missing or unreadable file
// gives the defaults.
func CurrentSharing() SharingDefaults {
	cfg, _ := LoadConfig()
	return ResolveSharing(cfg.SharingOrEmpty())
}

// ValidateSharing checks the values a person typed. Blank values are fine.
func ValidateSharing(c SharingSettings) error {
	if strings.TrimSpace(c.UploadService) != "" {
		if _, ok := canonicalService(c.UploadService); !ok {
			return fmt.Errorf("choose Jirafeau or Litterbox as the upload service")
		}
	}
	if v := strings.TrimSpace(c.JirafeauServer); v != "" {
		if _, err := (share.Options{Service: "Jirafeau", Endpoint: v, Expiry: share.DefaultJirafeauExpiry}).Destination(); err != nil {
			return fmt.Errorf("Jirafeau server: %w", err)
		}
	}
	if v := strings.TrimSpace(c.LitterboxServer); v != "" {
		if _, err := (share.Options{Service: "Litterbox", Endpoint: v, Expiry: share.DefaultLitterboxExpiry}).Destination(); err != nil {
			return fmt.Errorf("Litterbox server: %w", err)
		}
	}
	if v := strings.TrimSpace(c.PrivateBinServer); v != "" {
		if _, err := share.HTTPS(v); err != nil {
			return fmt.Errorf("PrivateBin server: %w", err)
		}
	}
	return nil
}

func canonicalService(name string) (string, bool) {
	for _, s := range []string{"Jirafeau", "Litterbox"} {
		if strings.EqualFold(strings.TrimSpace(name), s) {
			return s, true
		}
	}
	return "", false
}

// SaveSharing validates the settings and writes them to config.toml, leaving
// everything else in the file as it was.
func SaveSharing(c SharingSettings) error {
	c = c.Cleaned()
	if err := ValidateSharing(c); err != nil {
		return err
	}
	return UpdateConfig(func(cfg *Config) error {
		cfg.Sharing = &c
		return nil
	})
}

// Cleaned trims whitespace and spells the service name the way Irkki expects.
func (c SharingSettings) Cleaned() SharingSettings {
	c.UploadService = strings.TrimSpace(c.UploadService)
	if name, ok := canonicalService(c.UploadService); ok {
		c.UploadService = name
	}
	c.JirafeauServer = strings.TrimSpace(c.JirafeauServer)
	c.LitterboxServer = strings.TrimSpace(c.LitterboxServer)
	c.PrivateBinServer = strings.TrimSpace(c.PrivateBinServer)
	return c
}
