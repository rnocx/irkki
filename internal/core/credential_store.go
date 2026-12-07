package core

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/credentials"
)

// ResolveCredentialStore may probe an unresponsive OS service. Call it on a
// worker; both frontends use the same config preference and vault location.
func ResolveCredentialStore() (credentials.Store, *credentials.Vault, error) {
	cfg, err := LoadConfig()
	if err != nil && !MissingProfiles(err) {
		return nil, nil, err
	}
	mode := strings.ToLower(cfg.CredentialStore)
	file := mode == "file"
	if mode == "auto" || mode == "" {
		file = !credentials.OSAvailable(2 * time.Second)
	}
	if !file {
		return credentials.OS{}, nil, nil
	}
	path, err := ConfigPath()
	if err != nil {
		return nil, nil, err
	}
	v := credentials.NewVault(filepath.Join(filepath.Dir(path), "credentials.enc"))
	return v, v, nil
}
