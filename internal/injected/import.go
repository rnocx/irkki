package injected

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ImportedSession is transient. Callers only save Token through the OS vault.
type ImportedSession struct{ Token, Username string }

var tokenPattern = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)

func candidates(data []byte, now time.Time) []string {
	result := []string{}
	for _, match := range tokenPattern.FindAllIndex(data, -1) {
		if match[1]-match[0] > 16384 {
			continue
		}
		start := max(0, match[0]-8192)
		if !strings.Contains(string(data[start:match[0]]), "injected_token") {
			continue
		}
		token := string(data[match[0]:match[1]])
		parts := strings.Split(token, ".")
		payload, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			continue
		}
		var claims struct{ Exp int64 }
		if json.Unmarshal(payload, &claims) != nil || (claims.Exp > 0 && claims.Exp <= now.Unix()) {
			continue
		}
		result = append(result, token)
		if len(result) >= 32 {
			break
		}
	}
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result
}
func findCandidates(folder string) ([]string, error) {
	if folder == "" {
		return nil, errors.New("choose the Injected desktop app's data folder")
	}
	path := folder
	if filepath.Base(filepath.Clean(path)) != "leveldb" {
		path = filepath.Join(path, "Local Storage", "leveldb")
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, errors.New("cannot read the selected Injected Local Storage directory")
	}
	type file struct {
		path string
		at   time.Time
		size int64
	}
	files := []file{}
	for _, entry := range entries {
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".log" && ext != ".ldb" && ext != ".sst" {
			continue
		}
		info, e := entry.Info()
		if e != nil || !info.Mode().IsRegular() || entry.Type()&os.ModeSymlink != 0 || info.Size() > 32<<20 {
			continue
		}
		files = append(files, file{filepath.Join(path, entry.Name()), info.ModTime(), info.Size()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].at.After(files[j].at) })
	budget := int64(128 << 20)
	result := []string{}
	seen := map[string]bool{}
	for _, file := range files {
		if file.size > budget {
			continue
		}
		budget -= file.size
		f, e := os.Open(file.path)
		if e != nil {
			continue
		}
		data, e := io.ReadAll(io.LimitReader(f, file.size+1))
		f.Close()
		if e != nil || int64(len(data)) > file.size {
			continue
		}
		for _, token := range candidates(data, time.Now()) {
			if !seen[token] {
				result = append(result, token)
				seen[token] = true
			}
			if len(result) >= 16 {
				return result, nil
			}
		}
	}
	if len(result) == 0 {
		return nil, errors.New("no readable unexpired Injected session found; sign in to the official desktop app again or enter a token manually")
	}
	return result, nil
}

// ImportSession reads only the explicitly selected app storage folder. Imported
// credentials are always verified against the official HTTPS service, never an
// editable profile endpoint. No browser profile or keychain is scanned.
func ImportSession(ctx context.Context, folder string) (ImportedSession, error) {
	tokens, err := findCandidates(folder)
	if err != nil {
		return ImportedSession{}, err
	}
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return verifyCandidates(ctx, tokens, client, "https://injected-irc.com/api/me")
}
func verifyCandidates(ctx context.Context, tokens []string, client *http.Client, endpoint string) (ImportedSession, error) {
	for _, token := range tokens {
		req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
		if err != nil {
			return ImportedSession{}, errors.New("invalid verification endpoint")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		response, err := client.Do(req)
		if err != nil {
			return ImportedSession{}, errors.New("cannot verify the Injected session; check connectivity and try again")
		}
		data, e := io.ReadAll(io.LimitReader(response.Body, (64<<10)+1))
		response.Body.Close()
		if response.StatusCode == 401 || response.StatusCode == 403 {
			continue
		}
		if response.StatusCode != 200 || e != nil || len(data) > 64<<10 {
			return ImportedSession{}, errors.New("Injected could not verify this session")
		}
		var user struct{ Username string }
		if json.Unmarshal(data, &user) != nil || user.Username == "" || len(user.Username) > 256 || strings.ContainsAny(user.Username, "\r\n\x00") {
			return ImportedSession{}, errors.New("Injected returned an invalid account response")
		}
		return ImportedSession{Token: token, Username: user.Username}, nil
	}
	return ImportedSession{}, errors.New("the saved Injected session was rejected; sign in again and retry")
}
