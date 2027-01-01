package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

type BufferSettings struct {
	Order  []string             `toml:"order,omitempty" json:"Order,omitempty"`
	Closed map[string]bool      `toml:"closed,omitempty" json:"Closed,omitempty"`
	Read   map[string]time.Time `toml:"read,omitempty" json:"Read,omitempty"`
	Hidden map[string]bool      `toml:"hidden,omitempty" json:"Hidden,omitempty"`
	// Muted buffers raise no alerts and show no plain unread count. Quiet ones
	// hide join, part and quit lines. Both are keyed like Closed.
	Muted map[string]bool `toml:"muted,omitempty" json:"Muted,omitempty"`
	Quiet map[string]bool `toml:"quiet,omitempty" json:"Quiet,omitempty"`
}
type Profile struct {
	InjectedCountUnmarked bool `toml:"injected_count_unmarked,omitempty" json:"InjectedCountUnmarked,omitempty"`

	WeeChat          WeeChatPreferences        `toml:"weechat,omitempty" json:"WeeChat,omitzero"`
	AccountName      string                    `toml:"account_name,omitempty" json:"AccountName,omitempty"`
	NetworkSettings  map[string]BufferSettings `toml:"network_settings,omitempty" json:"NetworkSettings,omitempty"`
	BufferOrder      []string                  `toml:"buffer_order,omitempty" json:"BufferOrder,omitempty"`
	ClosedBuffers    map[string]bool           `toml:"closed_buffers,omitempty" json:"ClosedBuffers,omitempty"`
	HiddenBuffers    map[string]bool           `toml:"hidden_buffers,omitempty" json:"HiddenBuffers,omitempty"`
	MutedBuffers     map[string]bool           `toml:"muted_buffers,omitempty" json:"MutedBuffers,omitempty"`
	QuietBuffers     map[string]bool           `toml:"quiet_buffers,omitempty" json:"QuietBuffers,omitempty"`
	ReadMarkers      map[string]time.Time      `toml:"read_markers,omitempty" json:"ReadMarkers,omitempty"`
	RememberPassword bool                      `toml:"remember_password,omitempty" json:"RememberPassword,omitempty"`
	RememberSSH      bool                      `toml:"remember_ssh,omitempty" json:"RememberSSH,omitempty"`
	DisableTLS       bool                      `toml:"disable_tls,omitempty" json:"DisableTLS,omitempty"`
	Backend          string                    `toml:"backend,omitempty" json:"Backend,omitempty"`
	SSHHost          string                    `toml:"ssh_host,omitempty" json:"SSHHost,omitempty"`
	SSHKey           string                    `toml:"ssh_key,omitempty" json:"SSHKey,omitempty"`
	SSHKnownHosts    string                    `toml:"ssh_known_hosts,omitempty" json:"SSHKnownHosts,omitempty"`
	SSHAuth          string                    `toml:"ssh_auth,omitempty" json:"SSHAuth,omitempty"`
	CAFile           string                    `toml:"ca_file,omitempty" json:"CAFile,omitempty"`
	TLSName          string                    `toml:"tls_name,omitempty" json:"TLSName,omitempty"`
	TLSPin           string                    `toml:"tls_pin,omitempty" json:"TLSPin,omitempty"`
	TLSPinFor        string                    `toml:"tls_pin_for,omitempty" json:"TLSPinFor,omitempty"`
	SSHPort          int                       `toml:"ssh_port,omitempty" json:"SSHPort,omitempty"`
	BindAddress      string                    `toml:"bind_address,omitempty" json:"BindAddress,omitempty"`
	SSHSecret        string                    `toml:"-" json:"-"`
	RelayTOTP        string                    `toml:"-" json:"-"`
	ID               string                    `toml:"id" json:"ID"`
	Name             string                    `toml:"name" json:"Name"`
	Address          string                    `toml:"address,omitempty" json:"Address,omitempty"`
	Nick             string                    `toml:"nick,omitempty" json:"Nick,omitempty"`
	// Password is an account, relay or API-token password kept as plain text in
	// config.toml. It is for people who accept that. The keychain and the
	// encrypted vault are safer, and the docs recommend them.
	Password  string   `toml:"password,omitempty" json:"Password,omitempty"`
	SASLUser  string   `toml:"sasl_user,omitempty" json:"SASLUser,omitempty"`
	Bouncer   string   `toml:"bouncer,omitempty" json:"Bouncer,omitempty"`
	NetworkID string   `toml:"network_id,omitempty" json:"NetworkID,omitempty"`
	ParentID  string   `toml:"parent_id,omitempty" json:"ParentID,omitempty"`
	Channels  []string `toml:"channels,omitempty" json:"Channels,omitempty"`
	Reconnect bool     `toml:"reconnect,omitempty" json:"Reconnect,omitempty"`
	// ConnectOnStart makes the desktop client connect this profile when it
	// starts. The terminal client ignores it.
	ConnectOnStart bool `toml:"connect_on_start,omitempty" json:"ConnectOnStart,omitempty"`
	// PublicOnly is set when a relay guest chose the address.
	PublicOnly bool `toml:"public_only,omitempty" json:"PublicOnly,omitempty"`
}

func ProfilesPath() (string, error) {
	return ConfigPath()
}
func LoadProfiles() ([]Profile, error) {
	cfg, err := LoadConfig()
	return cfg.Profiles, err
}
func SaveProfiles(profiles []Profile) error {
	return UpdateConfig(func(cfg *Config) error {
		cfg.Profiles = profiles
		return nil
	})
}
func loadJSONProfiles(path string) ([]Profile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var profiles []Profile
	err = json.Unmarshal(data, &profiles)
	return profiles, err
}
func saveProfilesAt(path string, profiles []Profile) error {
	if filepath.Ext(path) == ".toml" {
		cfg, err := loadConfigAt(path)
		if err != nil && !MissingProfiles(err) {
			return err
		}
		cfg.Profiles = profiles
		return saveConfigAt(path, cfg)
	}
	var e error
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	data, e := json.MarshalIndent(profiles, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".connections-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(data)
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func MissingProfiles(err error) bool { return errors.Is(err, os.ErrNotExist) }
