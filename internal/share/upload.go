// Package share uploads explicitly selected files, independently of IRC and GUI.
package share

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const MaxSize int64 = 32 << 20
const litterboxAPIPath = "/resources/internals/api.php"
const LitterboxEndpoint = "https://litterbox.catbox.moe" + litterboxAPIPath

type Source struct {
	Name string
	Size int64
	Open func() (io.ReadCloser, error)
}
type Options struct{ Service, Endpoint, Expiry, UploadPassword string }
type Result struct{ URL string }

func File(path string) (Source, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Source{}, err
	}
	if !info.Mode().IsRegular() {
		return Source{}, errors.New("choose a regular file")
	}
	s := Source{Name: filepath.Base(path), Size: info.Size()}
	if s.Size <= 0 || s.Size > MaxSize {
		return Source{}, errors.New("choose a nonempty file up to 32 MiB")
	}
	s.Open = func() (io.ReadCloser, error) {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		now, err := f.Stat()
		if err != nil || !now.Mode().IsRegular() || now.Size() != s.Size {
			f.Close()
			return nil, errors.New("file changed; select it again")
		}
		return f, nil
	}
	return s, nil
}
func Text(name, text string) Source {
	data := []byte(text)
	return Source{Name: name, Size: int64(len(data)), Open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }}
}
func HTTPS(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("enter an HTTPS URL without credentials or a fragment")
	}
	return u, nil
}
func (o Options) Destination() (string, error) {
	switch o.Service {
	case "Litterbox":
		if o.Expiry != "1h" && o.Expiry != "12h" && o.Expiry != "24h" && o.Expiry != "72h" {
			return "", errors.New("invalid Litterbox expiry")
		}
		endpoint := LitterboxEndpoint
		if o.Endpoint != "" {
			endpoint = o.Endpoint
		}
		u, err := HTTPS(endpoint)
		if err != nil {
			return "", err
		}
		// A bare host such as https://litter.example.org gets the standard path.
		if u.Path == "" || u.Path == "/" {
			u.Path = litterboxAPIPath
		}
		return u.String(), nil
	case "Jirafeau":
		valid := false
		for _, s := range []string{"hour", "day", "week", "month"} {
			if o.Expiry == s {
				valid = true
			}
		}
		if !valid {
			return "", errors.New("invalid Jirafeau expiry")
		}
		u, err := HTTPS(o.Endpoint)
		if err != nil {
			return "", err
		}
		if u.RawQuery != "" {
			return "", errors.New("use the Jirafeau server base URL")
		}
		u.Path = strings.TrimRight(u.Path, "/")
		for _, suffix := range []string{"/script.php", "/f.php", "/index.php"} {
			u.Path = strings.TrimSuffix(u.Path, suffix)
		}
		u.Path += "/script.php"
		return u.String(), nil
	default:
		return "", errors.New("choose Litterbox or Jirafeau")
	}
}

type countedReader struct {
	ctx      context.Context
	r        io.Reader
	sent     atomic.Int64
	total    int64
	progress func(int64, int64)
}

func (r *countedReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > 64<<10 {
		p = p[:64<<10]
	}
	n, err := r.r.Read(p)
	sent := r.sent.Add(int64(n))
	if n > 0 && r.progress != nil {
		r.progress(sent, r.total)
	}
	return n, err
}

// Upload streams a bounded file over verified HTTPS. Redirects are not followed,
// so a receiving server cannot silently send the upload to another host.
func Upload(ctx context.Context, source Source, options Options, client *http.Client, progress func(int64, int64)) (Result, error) {
	var result Result
	endpoint, err := options.Destination()
	if err != nil {
		return result, err
	}
	if source.Size <= 0 || source.Size > MaxSize || source.Open == nil {
		return result, errors.New("choose a nonempty file up to 32 MiB")
	}
	if strings.ContainsAny(source.Name, "\r\n\x00") {
		return result, errors.New("invalid file name")
	}
	file, err := source.Open()
	if err != nil {
		return result, err
	}
	defer file.Close()
	var header bytes.Buffer
	form := multipart.NewWriter(&header)
	fields := map[string]string{"time": options.Expiry}
	field := "file"
	if options.Service == "Litterbox" {
		fields["reqtype"] = "fileupload"
		field = "fileToUpload"
	} else if options.UploadPassword != "" {
		fields["upload_password"] = options.UploadPassword
	}
	for key, value := range fields {
		if err = form.WriteField(key, value); err != nil {
			return result, err
		}
	}
	// Send the real content type like a browser does; Jirafeau only offers a
	// preview page for types it recognises, and octet-stream is never previewed.
	partHeader := textproto.MIMEHeader{}
	partHeader.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, field, escapeQuotes(source.Name)))
	partHeader.Set("Content-Type", contentType(source.Name))
	if _, err = form.CreatePart(partHeader); err != nil {
		return result, err
	}
	prefix := append([]byte(nil), header.Bytes()...)
	header.Reset()
	if err = form.Close(); err != nil {
		return result, err
	}
	suffix := append([]byte(nil), header.Bytes()...)
	reader := &countedReader{ctx: ctx, r: io.LimitReader(file, source.Size), total: source.Size, progress: progress}
	body := io.MultiReader(bytes.NewReader(prefix), reader, bytes.NewReader(suffix))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return result, err
	}
	request.ContentLength = int64(len(prefix)+len(suffix)) + source.Size
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("User-Agent", "Irkki-IRC/0.1")
	if client == nil {
		transport := &http.Transport{Proxy: http.ProxyFromEnvironment, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
		defer transport.CloseIdleConnections()
		client = &http.Client{Transport: transport, Timeout: 5 * time.Minute}
	}
	copyClient := *client
	copyClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	copyClient.Jar = nil
	response, err := copyClient.Do(request)
	if err != nil {
		return result, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 64<<10+1))
	if err != nil {
		return result, err
	}
	if len(data) > 64<<10 {
		return result, errors.New("upload server response too large")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, fmt.Errorf("upload server returned HTTP %d", response.StatusCode)
	}
	text := strings.TrimSpace(string(data))
	if strings.HasPrefix(strings.ToLower(text), "error") {
		return result, fmt.Errorf("upload rejected: %.200s", text)
	}
	if reader.sent.Load() != source.Size {
		return result, errors.New("file could not be fully read")
	}
	if options.Service == "Litterbox" {
		if strings.ContainsAny(text, "\r\n\t ") {
			return result, errors.New("unexpected upload link")
		}
		u, err := HTTPS(text)
		if err != nil {
			return result, errors.New("upload server did not return an HTTPS link")
		}
		result.URL = u.String()
	} else {
		lines := strings.Split(text, "\n")
		code := strings.TrimSpace(lines[0])
		if !identifier(code) {
			return result, errors.New("unexpected Jirafeau response")
		}
		u, _ := url.Parse(endpoint)
		u.Path = strings.TrimSuffix(u.Path, "script.php") + "f.php"
		query := url.Values{"h": []string{code}}
		if len(lines) > 2 {
			key := strings.TrimSpace(lines[2])
			if key != "" {
				if strings.ContainsAny(key, "\r\n\x00") {
					return result, errors.New("invalid download key")
				}
				decoded, err := url.QueryUnescape(key)
				if err != nil {
					return result, errors.New("invalid download key")
				}
				query.Set("k", decoded)
			}
		}
		// Always share the preview (view) link, never the download page.
		query.Set("p", "1")
		if strings.HasPrefix(mime.TypeByExtension(strings.ToLower(filepath.Ext(source.Name))), "image/") {
			u.Fragment = source.Name
		}
		u.RawQuery = query.Encode()
		result.URL = u.String()
	}
	return result, nil
}
func identifier(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, "\\\"")

func escapeQuotes(s string) string { return quoteEscaper.Replace(s) }

// contentType guesses a media type from the file extension, without parameters.
func contentType(name string) string {
	if t, _, err := mime.ParseMediaType(mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))); err == nil && t != "" {
		return t
	}
	return "application/octet-stream"
}
