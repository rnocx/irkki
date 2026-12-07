package share

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type PrivateBinOptions struct {
	Server, Expiry string
	Burn           bool
}
type PrivateBinResult struct{ URL, DeleteURL string }
type privateBinEnvelope struct {
	V     int               `json:"v"`
	AData []any             `json:"adata"`
	CT    string            `json:"ct"`
	Meta  map[string]string `json:"meta"`
}

func base58(data []byte) string {
	const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	n := new(big.Int).SetBytes(data)
	base := big.NewInt(58)
	var out []byte
	for n.Sign() > 0 {
		remainder := new(big.Int)
		n.QuoRem(n, base, remainder)
		out = append(out, alphabet[remainder.Int64()])
	}
	for _, b := range data {
		if b != 0 {
			break
		}
		out = append(out, '1')
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}
func sealPrivateBin(text string, burn bool, rng io.Reader) (privateBinEnvelope, []byte, error) {
	var env privateBinEnvelope
	key, iv, salt := make([]byte, 32), make([]byte, 16), make([]byte, 8)
	for _, b := range [][]byte{key, iv, salt} {
		if _, err := io.ReadFull(rng, b); err != nil {
			return env, nil, err
		}
	}
	derived, err := pbkdf2.Key(sha256.New, string(key), salt, 100000, 32)
	if err != nil {
		return env, nil, err
	}
	block, err := aes.NewCipher(derived)
	if err != nil {
		return env, nil, err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, 16)
	if err != nil {
		return env, nil, err
	}
	burnFlag := 0
	if burn {
		burnFlag = 1
	}
	env.V = 2
	env.AData = []any{[]any{base64.StdEncoding.EncodeToString(iv), base64.StdEncoding.EncodeToString(salt), 100000, 256, 128, "aes", "gcm", "none"}, "plaintext", 0, burnFlag}
	aad, _ := json.Marshal(env.AData)
	plaintext, _ := json.Marshal(map[string]string{"paste": text})
	env.CT = base64.StdEncoding.EncodeToString(gcm.Seal(nil, iv, plaintext, aad))
	return env, key, nil
}
func CreatePrivateBin(ctx context.Context, options PrivateBinOptions, text string, client *http.Client) (PrivateBinResult, error) {
	var result PrivateBinResult
	if strings.TrimSpace(text) == "" || len(text) > MaxPasteBytes {
		return result, errors.New("paste must contain text and be at most 1 MiB")
	}
	server, err := HTTPS(options.Server)
	if err != nil {
		return result, err
	}
	if server.RawQuery != "" {
		return result, errors.New("use a PrivateBin base URL without a query")
	}
	server.Path = strings.TrimRight(server.Path, "/") + "/"
	valid := false
	for _, s := range []string{"5min", "10min", "1hour", "1day", "1week", "1month", "1year", "never"} {
		if options.Expiry == s {
			valid = true
		}
	}
	if !valid {
		return result, errors.New("invalid paste expiry")
	}
	env, key, err := sealPrivateBin(text, options.Burn, rand.Reader)
	if err != nil {
		return result, err
	}
	env.Meta = map[string]string{"expire": options.Expiry}
	body, _ := json.Marshal(env)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.String(), bytes.NewReader(body))
	if err != nil {
		return result, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "JSONHttpRequest")
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	copyClient := *client
	copyClient.Jar = nil
	copyClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := copyClient.Do(req)
	if err != nil {
		return result, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, fmt.Errorf("PrivateBin returned HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 65537))
	if err != nil {
		return result, err
	}
	if len(data) > 65536 {
		return result, errors.New("PrivateBin response too large")
	}
	var reply struct {
		Status  *int   `json:"status"`
		ID      string `json:"id"`
		Token   string `json:"deletetoken"`
		Message string `json:"message"`
	}
	if json.Unmarshal(data, &reply) != nil || reply.Status == nil {
		return result, errors.New("invalid PrivateBin response")
	}
	if *reply.Status != 0 {
		return result, fmt.Errorf("PrivateBin refused the paste: %.200s", reply.Message)
	}
	if !identifier(reply.ID) || !identifier(reply.Token) {
		return result, errors.New("PrivateBin did not return valid paste/deletion identifiers")
	}
	link := *server
	link.RawQuery = reply.ID
	link.Fragment = base58(key)
	result.URL = link.String()
	deletion := *server
	deletion.RawQuery = url.Values{"pasteid": {reply.ID}, "deletetoken": {reply.Token}}.Encode()
	result.DeleteURL = deletion.String()
	return result, nil
}
