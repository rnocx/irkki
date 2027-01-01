package core

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/BurntSushi/toml"
)

// Config is Irkki's shared, human-editable configuration. Secrets are kept in
// the OS keyring, or in an encrypted file, and are deliberately not represented here.
type Config struct {
	// Relay commands have their own namespace. Credentials and remote URLs
	// stay together in the credential store, outside connection profiles.
	RelayListener     []string          `toml:"relay_listener,omitempty"`
	RelayAutostart    bool              `toml:"relay_autostart,omitempty"`
	RemoteAutoconnect map[string]bool   `toml:"remote_autoconnect,omitempty"`
	Web               *WebSettings      `toml:"web,omitempty"`
	Version           int               `toml:"version,omitempty"`
	BindHost          string            `toml:"bind_host,omitempty"`
	CredentialStore   string            `toml:"credential_store,omitempty"` // auto, keychain or file
	HighlightKeywords []string          `toml:"highlight_keywords,omitempty"`
	IgnoreRules       []string          `toml:"ignore_rules,omitempty"` // terminal client
	ScriptKeys        map[string]string `toml:"script_keys,omitempty"`
	HideScriptStatus  bool              `toml:"hide_script_status,omitempty"`
	BufferLayouts     []BufferLayout    `toml:"buffer_layouts,omitempty"`
	Profiles          []Profile         `toml:"profiles"`
	Theme             ThemeSettings     `toml:"theme"`
	Desktop           *DesktopSettings  `toml:"desktop,omitempty"`
	Sharing           *SharingSettings  `toml:"sharing,omitempty"`
	History           *HistorySettings  `toml:"history,omitempty"`
}

// WebSettings does not enable autostart. HTTPSOrigin is only for a TLS proxy.
type WebSettings struct {
	TrustProxyIP bool   `toml:"trust_proxy_ip,omitempty"`
	Listen       string `toml:"listen"`
	Port         int    `toml:"port"`
	HTTPSOrigin  string `toml:"https_origin,omitempty"`
}

func DefaultWebSettings() WebSettings {
	return WebSettings{Listen: "127.0.0.1", Port: 8080}
}

// BufferLayout stores destinations and geometry only. Drafts remain in memory.
type BufferLayout struct {
	Name         string `toml:"name"`
	Profile      string `toml:"profile"`
	Buffer       string `toml:"buffer"`
	OtherProfile string `toml:"other_profile,omitempty"`
	OtherBuffer  string `toml:"other_buffer,omitempty"`
	Horizontal   bool   `toml:"horizontal,omitempty"`
	OtherPercent int    `toml:"other_percent,omitempty"`
	ActiveSecond bool   `toml:"active_second,omitempty"`
}

// SharingSettings holds the default hosts for file uploads and encrypted
// pastes. A blank value means the built-in default, and the per-upload dialogs
// can still override any of them for a single send.
type SharingSettings struct {
	UploadService    string `toml:"upload_service,omitempty"`    // Jirafeau or Litterbox
	JirafeauServer   string `toml:"jirafeau_server,omitempty"`   // base URL of a Jirafeau install
	LitterboxServer  string `toml:"litterbox_server,omitempty"`  // base URL, or the full API URL, of a Litterbox install
	PrivateBinServer string `toml:"privatebin_server,omitempty"` // base URL of a PrivateBin install
}

// CatchUpChannel identifies a channel by the connection and the backend buffer name.
type CatchUpChannel struct {
	Profile string `toml:"profile"`
	Buffer  string `toml:"buffer"`
}

type ThemeSettings struct {
	Name            string           `toml:"name,omitempty"`
	ThemeBackground bool             `toml:"theme_background"`
	ColorNicks      bool             `toml:"color_nicks"`
	ColorChat       bool             `toml:"color_chat"`
	HideBuffers     bool             `toml:"hide_buffers"`
	HideNicks       bool             `toml:"hide_nicks"`
	HideEvents      bool             `toml:"hide_events"`
	CatchUpMode     string           `toml:"catch_up_mode,omitempty"`
	CatchUpChannels []CatchUpChannel `toml:"catch_up_channels,omitempty"`
	CatchUp         bool             `toml:"catch_up,omitempty"`
	StatusFields    string           `toml:"status_fields,omitempty"`
	ExpandEvents    bool             `toml:"expand_events,omitempty"`
	HideMentions    bool             `toml:"hide_mentions"`
	HideIrkki       bool             `toml:"hide_irkki"`
	MergeIrkki      bool             `toml:"merge_irkki"`
	HideScripts     bool             `toml:"hide_scripts"`
	ShowNumbers     bool             `toml:"show_numbers"`
	ShowTyping      bool             `toml:"show_typing"`
	SendTyping      bool             `toml:"send_typing"`
	Notify          string           `toml:"notify,omitempty"`      // off, desktop, terminal or bell
	NickPrefix      string           `toml:"nick_prefix,omitempty"` // text before a nick in chat, such as "<" (config file only)
	NickSuffix      string           `toml:"nick_suffix,omitempty"` // text after a nick in chat, such as ">" (config file only)
	ShowModes       bool             `toml:"show_modes,omitempty"`  // put the nick's highest status symbol before it, such as ~ or @
	SplitHorizontal bool             `toml:"split_horizontal"`
	SplitRatio      int              `toml:"split_ratio"`
	SplitActivePane bool             `toml:"split_active_pane"`
	ClassicLayout   bool             `toml:"classic_layout"`
	Widths          [2]int           `toml:"widths,omitempty"`
	CustomThemes    []CustomTheme    `toml:"custom_themes,omitempty"`

	// DisableStatusSwitcher stops clicks on the Classic status bar from opening
	// the buffer switcher. The clock and the bar's other buttons still work.
	DisableStatusSwitcher bool `toml:"disable_status_switcher,omitempty"`
}

// DefaultDesktopScrollback is the desktop client's scrollback when
// [desktop] scrollback_lines is not set.
const DefaultDesktopScrollback = 10000

// DesktopScrollback is the per-buffer line limit the desktop client uses for
// d (which may be nil): the default when unset, otherwise clamped to range.
func DesktopScrollback(d *DesktopSettings) int {
	if d == nil || d.ScrollbackLines == 0 {
		return DefaultDesktopScrollback
	}
	return ClampScrollback(d.ScrollbackLines)
}

// DesktopSettings holds what only the desktop client uses. It lives in its own
// table so the terminal client, which rewrites [theme] wholesale, cannot drop it.
type DesktopSettings struct {
	// RemoteAutoconnect names the saved remotes the desktop client connects
	// when it starts. The terminal client has its own setting.
	RemoteAutoconnect []string `toml:"remote_autoconnect,omitempty"`
	Font              string   `toml:"font,omitempty"`
	// FontFile is a TTF or OTF file chosen as the font; Font then holds its
	// "Custom: name".
	FontFile string `toml:"font_file,omitempty"`
	FontSize int    `toml:"font_size,omitempty"`
	// HidePreviews removes the "preview" buttons from links. Previews are
	// never fetched until one is pressed, whatever this says.
	HidePreviews bool `toml:"hide_link_previews,omitempty"`
	// PlainChat draws IRC colour and style codes as plain text instead of
	// bold, italic and colours.
	PlainChat bool `toml:"plain_chat,omitempty"`
	// IndividualEvents lists every join, part and quit line instead of folding
	// runs of them into one summary row.
	IndividualEvents bool `toml:"individual_events,omitempty"`
	// QuietEvents keeps join, part, quit and nick lines to people who spoke
	// in the last five minutes.
	QuietEvents bool `toml:"quiet_events,omitempty"`
	// SidebarWidth and NicklistWidth are the dragged panel widths in dp, 0 for
	// the defaults.
	SidebarWidth  int `toml:"sidebar_width,omitempty"`
	NicklistWidth int `toml:"nicklist_width,omitempty"`
	// SidebarTabs shows one network's buffers at a time in the sidebar (the
	// others fold to their header) instead of every network's tree.
	SidebarTabs bool `toml:"sidebar_tabs,omitempty"`
	// HideMentionsRow, HideCatchupRow, HideSavedRow and HideScriptsRow remove
	// those rows from the top of the sidebar. The views stay reachable by key
	// and command.
	HideMentionsRow bool `toml:"hide_mentions_row,omitempty"`
	HideCatchupRow  bool `toml:"hide_catchup_row,omitempty"`
	HideSavedRow    bool `toml:"hide_saved_row,omitempty"`
	HideScriptsRow  bool `toml:"hide_scripts_row,omitempty"`
	HideIrkkiRow    bool `toml:"hide_irkki_row,omitempty"`
	// ShowNumbers puts each buffer's number in the sidebar.
	ShowNumbers bool `toml:"show_numbers,omitempty"`
	// MergeIrkki shows relay hosts' Irkki windows in this computer's.
	MergeIrkki bool `toml:"merge_irkki,omitempty"`
	// CompactInput swaps the rounded message box for a one-line prompt with a
	// status line under it.
	CompactInput bool `toml:"compact_input,omitempty"`
	// FlatNicklist lists channel members in one run, without the rank
	// headings. PlainNicklist draws their names in the text colour instead of
	// a colour per nick. Both are the Fyne client's nicklist options.
	FlatNicklist  bool `toml:"flat_nicklist,omitempty"`
	PlainNicklist bool `toml:"plain_nicklist,omitempty"`
	// FlatNetworkList draws the networks of a bouncer or relay level with
	// their connection instead of indented under it.
	FlatNetworkList bool `toml:"flat_network_list,omitempty"`
	// HideTimestamps removes the time column from the transcript.
	HideTimestamps bool `toml:"hide_timestamps,omitempty"`
	// ScrollbackLines is how many lines each buffer keeps in memory, 100 to
	// 100000; zero means the default (10000). The terminal client has its own
	// fixed limit and ignores this.
	ScrollbackLines int `toml:"scrollback_lines,omitempty"`
	// AdaptivePalette tints the theme with colours read from the desktop
	// wallpaper.
	AdaptivePalette bool `toml:"adaptive_palette,omitempty"`
	// AdaptiveImage is an image to take those colours from instead of the
	// desktop wallpaper.
	AdaptiveImage string `toml:"adaptive_image,omitempty"`
}

type CustomTheme struct {
	Name string `toml:"name"`
	Text string `toml:"text"`
}

func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "irkki", "config.toml"), nil
}

const legacyProfiles = "connections.json"

func LegacyProfilesPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "irkki", legacyProfiles), nil
}

func LoadConfig() (Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return Config{}, err
	}
	return loadConfigFrom(path)
}

// loadConfigFrom reads the settings at path, or the profiles an older version
// left beside it. An update reads and writes the same path through this, even if
// the environment that names the settings folder changes meanwhile.
func loadConfigFrom(path string) (Config, error) {
	cfg, err := loadConfigAt(path)
	if err == nil {
		migrateSessionProfiles(cfg.Profiles)
		return cfg, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}
	legacy := filepath.Join(filepath.Dir(path), legacyProfiles)
	profiles, err := loadJSONProfiles(legacy)
	if err != nil {
		return cfg, err
	}
	migrateSessionProfiles(profiles)
	cfg.Version = 1
	cfg.Profiles = profiles
	return cfg, nil
}

// migrateSessionProfiles moves profiles saved for the removed Injected session
// backend onto the API backend. A session token is not an API token, so the
// saved token goes and the profile asks for a new one on the next connect.
// Credentials are keyed by backend, so the old keychain entry can't be reached
// from the migrated profile.
func migrateSessionProfiles(profiles []Profile) {
	for i := range profiles {
		if profiles[i].Backend != "injected" {
			continue
		}
		profiles[i].Backend = "injected-api"
		profiles[i].Password = ""
		profiles[i].RememberPassword = false
	}
}

func SaveConfig(cfg Config) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	unlock, err := lockSettings(path)
	if err != nil {
		return err
	}
	defer unlock()
	return saveConfigAt(path, cfg)
}

func UpdateConfig(update func(*Config) error) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	unlock, err := lockSettings(path)
	if err != nil {
		return err
	}
	defer unlock()
	cfg, err := loadConfigFrom(path)
	if err != nil && !MissingProfiles(err) {
		return err
	}
	if cfg.Version == 0 {
		cfg.Version = 1
	}
	if err := update(&cfg); err != nil {
		return err
	}
	return saveConfigAt(path, cfg)
}

func loadConfigAt(path string) (Config, error) {
	// Decode over the defaults so an explicit false survives later saves.
	cfg := Config{Theme: ThemeSettings{ClassicLayout: true, ThemeBackground: true, ColorChat: true, ColorNicks: true, ShowTyping: true}}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	meta, err := toml.Decode(string(data), &cfg)
	if cfg.Web != nil {
		defaults := DefaultWebSettings()
		if !meta.IsDefined("web", "port") {
			cfg.Web.Port = defaults.Port
		}
		if !meta.IsDefined("web", "listen") {
			cfg.Web.Listen = defaults.Listen
		}
	}
	mergeState(&cfg, path)
	return cfg, err
}

func saveConfigAt(path string, cfg Config) error {
	if cfg.Version == 0 {
		cfg.Version = 1
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	cfg, state := splitState(cfg)
	if err := saveStateAt(path, state); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(0600); err == nil {
		err = toml.NewEncoder(f).Encode(cfg)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	if hook := configWriteHook.Load(); hook != nil {
		(*hook)(path)
	}
	return nil
}

var configWriteHook atomic.Pointer[func(path string)]

// OnConfigWrite registers f to run after this process has written
// config.toml, so a client that watches the file can tell its own saves from
// a hand edit. It replaces any earlier hook; nil removes it. f runs with the
// settings lock held and must not save settings.
func OnConfigWrite(f func(path string)) {
	if f == nil {
		configWriteHook.Store(nil)
		return
	}
	configWriteHook.Store(&f)
}
