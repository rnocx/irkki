package core

import (
	"os"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/share"
)

func isolateConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
}

func TestResolveSharingFillsDefaults(t *testing.T) {
	d := ResolveSharing(SharingSettings{})
	if d.Service != share.DefaultUploadService || d.Jirafeau != share.DefaultJirafeauServer || d.PrivateBin != share.DefaultPrivateBinServer || d.Litterbox != "" {
		t.Fatalf("defaults: %+v", d)
	}
	d = ResolveSharing(SharingSettings{UploadService: " litterbox ", JirafeauServer: " https://files.example ", LitterboxServer: "https://lb.example", PrivateBinServer: "https://bin.example"})
	if d.Service != "Litterbox" || d.Jirafeau != "https://files.example" || d.Litterbox != "https://lb.example" || d.PrivateBin != "https://bin.example" {
		t.Fatalf("configured: %+v", d)
	}
	if got := ResolveSharing(SharingSettings{UploadService: "nonsense"}).Service; got != share.DefaultUploadService {
		t.Fatalf("unknown service gave %q", got)
	}
}

func TestValidateSharing(t *testing.T) {
	if err := ValidateSharing(SharingSettings{}); err != nil {
		t.Fatalf("blank is valid: %v", err)
	}
	good := SharingSettings{UploadService: "Litterbox", JirafeauServer: "https://files.example", LitterboxServer: "https://lb.example", PrivateBinServer: "https://bin.example"}
	if err := ValidateSharing(good); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]SharingSettings{
		"service":    {UploadService: "Dropbox"},
		"plain http": {JirafeauServer: "http://files.example"},
		"query":      {JirafeauServer: "https://files.example/?x=1"},
		"litterbox":  {LitterboxServer: "ftp://lb.example"},
		"privatebin": {PrivateBinServer: "https://user:pw@bin.example"},
	} {
		if err := ValidateSharing(bad); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestSaveSharingKeepsRestOfConfig(t *testing.T) {
	isolateConfig(t)
	if err := UpdateConfig(func(c *Config) error { c.HighlightKeywords = []string{"release"}; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := SaveSharing(SharingSettings{UploadService: "litterbox", PrivateBinServer: " https://bin.example "}); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.SharingOrEmpty(); got.UploadService != "Litterbox" || got.PrivateBinServer != "https://bin.example" || got.JirafeauServer != "" {
		t.Fatalf("saved: %+v", cfg.SharingOrEmpty())
	}
	if len(cfg.HighlightKeywords) != 1 {
		t.Fatalf("highlights lost: %v", cfg.HighlightKeywords)
	}
	if err := SaveSharing(SharingSettings{JirafeauServer: "http://plain.example"}); err == nil {
		t.Fatal("invalid settings were saved")
	}
	if got := CurrentSharing().PrivateBin; got != "https://bin.example" {
		t.Fatalf("current: %q", got)
	}
}

func TestHandEditedSharingTableIsRead(t *testing.T) {
	isolateConfig(t)
	path, err := ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	text := "version = 1\n\n[sharing]\nupload_service = \"Litterbox\"\nlitterbox_server = \"https://lb.example\"\n"
	if err := os.MkdirAll(path[:strings.LastIndexAny(path, `/\`)], 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d := CurrentSharing()
	if d.Service != "Litterbox" || d.Litterbox != "https://lb.example" || d.Jirafeau != share.DefaultJirafeauServer {
		t.Fatalf("read: %+v", d)
	}
	// A later save from elsewhere in the app must not drop the table.
	if err := UpdateConfig(func(c *Config) error { c.HighlightKeywords = []string{"x"}; return nil }); err != nil {
		t.Fatal(err)
	}
	if CurrentSharing().Litterbox != "https://lb.example" {
		t.Fatal("sharing table lost by an unrelated save")
	}
}

func TestEmptySharingStaysOutOfTheFile(t *testing.T) {
	isolateConfig(t)
	if err := UpdateConfig(func(c *Config) error { c.HighlightKeywords = []string{"x"}; return nil }); err != nil {
		t.Fatal(err)
	}
	path, _ := ConfigPath()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "sharing") {
		t.Fatalf("empty sharing table written:\n%s", data)
	}
}
