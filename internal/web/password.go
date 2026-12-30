// Package web hosts Irkki's optional loopback browser service.
package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Only accept this exact cost profile. Never allocate based on stored parameters.
const prefix = "$argon2id$v=19$m=65536,t=3,p=2$"

type Verifier struct {
	salt [16]byte
	hash [32]byte
}

func derive(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
}

func NewPassword(password string) (string, error) {
	if len(password) < 12 || len(password) > 1024 {
		return "", errors.New("use a web password of 12 to 1024 bytes")
	}
	var salt [16]byte
	rand.Read(salt[:])
	enc := base64.RawStdEncoding
	return prefix + enc.EncodeToString(salt[:]) + "$" + enc.EncodeToString(derive(password, salt[:])), nil
}

func ParseVerifier(value string) (Verifier, error) {
	var v Verifier
	rest, ok := strings.CutPrefix(value, prefix)
	salt, hash, found := strings.Cut(rest, "$")
	enc := base64.RawStdEncoding.Strict()
	s, e1 := enc.DecodeString(salt)
	h, e2 := enc.DecodeString(hash)
	if !ok || !found || e1 != nil || e2 != nil || len(s) != len(v.salt) || len(h) != len(v.hash) {
		return v, errors.New("invalid web password verifier")
	}
	copy(v.salt[:], s)
	copy(v.hash[:], h)
	return v, nil
}

func (v Verifier) Matches(password string) bool {
	return subtle.ConstantTimeCompare(v.hash[:], derive(password, v.salt[:])) == 1
}
