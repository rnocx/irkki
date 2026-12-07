package ui

import (
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
)

func credentialKey(p connectionProfile, ssh bool) string { return core.CredentialKey(p, ssh) }
func prepareCredentials(store credentials.Store, old connectionProfile, p *connectionProfile, password *string, connect bool) error {
	return core.PrepareCredentials(store, old, p, password, connect)
}
