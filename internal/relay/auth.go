package relay

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Hashed algorithms the relay may choose, strongest first. WeeChat picks one
// from the list the client offers, so offering them all lets a relay that
// refuses plain-text passwords still accept Irkki.
var hashedAlgorithms = []string{"pbkdf2+sha512", "pbkdf2+sha256", "sha512", "sha256"}

// WeeChat refuses fewer than 1 or more than 1,000,000 iterations; a relay
// asking for more is not one to hand a password to.
const maxIterations = 1_000_000

var totpDigits = regexp.MustCompile(`^[0-9]{6}$`)

// authInfo is what the handshake settled on for this connection.
type authInfo struct {
	algorithm  string
	iterations int
	// Hashes are salted with the time, which the relay only accepts inside a
	// short window. Offset is how far the relay's clock runs ahead of ours.
	offset time.Duration
}

func plainAuth() authInfo { return authInfo{algorithm: "plain"} }

// offered lists the algorithms to request. Plain-text is only offered over
// TLS or when the user chose an unencrypted connection on purpose.
func offered(allowPlain bool) []string {
	list := append([]string(nil), hashedAlgorithms...)
	if allowPlain {
		list = append(list, "plain")
	}
	return list
}

func (a authInfo) validate(allowPlain bool) error {
	if !slices.Contains(offered(allowPlain), a.algorithm) {
		return errors.New("relay requires a password hash algorithm Irkki does not support")
	}
	if strings.HasPrefix(a.algorithm, "pbkdf2") && (a.iterations < 1 || a.iterations > maxIterations) {
		return fmt.Errorf("relay asked for %d password hash iterations", a.iterations)
	}
	return nil
}

// credential is the text that goes inside the Basic authorization header.
func (a authInfo) credential(password string, now time.Time) (string, error) {
	if a.algorithm == "" || a.algorithm == "plain" {
		return "plain:" + password, nil
	}
	stamp := strconv.FormatInt(now.Add(a.offset).Unix(), 10)
	var sum []byte
	switch a.algorithm {
	case "sha256":
		h := sha256.Sum256([]byte(stamp + password))
		sum = h[:]
	case "sha512":
		h := sha512.Sum512([]byte(stamp + password))
		sum = h[:]
	case "pbkdf2+sha256", "pbkdf2+sha512":
		var newHash func() hash.Hash = sha256.New
		size := sha256.Size
		if a.algorithm == "pbkdf2+sha512" {
			newHash, size = sha512.New, sha512.Size
		}
		key, err := pbkdf2.Key(newHash, password, []byte(stamp), a.iterations, size)
		if err != nil {
			return "", err
		}
		sum = key
	default:
		return "", errors.New("relay requires a password hash algorithm Irkki does not support")
	}
	out := "hash:" + a.algorithm + ":" + stamp + ":"
	if strings.HasPrefix(a.algorithm, "pbkdf2") {
		out += strconv.Itoa(a.iterations) + ":"
	}
	return out + hex.EncodeToString(sum), nil
}

// header builds the Authorization value for one request.
func (a authInfo) header(password string, now time.Time) (string, error) {
	credential, err := a.credential(password, now)
	if err != nil {
		return "", err
	}
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(credential)), nil
}

// checkTOTP stops a malformed code before it is sent. Current relays reject
// anything but exactly six digits, with an error that reads like a wrong code.
func checkTOTP(code string) error {
	if code != "" && !totpDigits.MatchString(code) {
		return &AuthError{TOTP: true, Reason: "The TOTP code must be exactly 6 digits"}
	}
	return nil
}
