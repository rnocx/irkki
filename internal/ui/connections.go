package ui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"fyne.io/fyne/v2/container"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/irc"
)

type connectionProfile = core.Profile

func profileID() string                    { b := make([]byte, 8); _, _ = rand.Read(b); return hex.EncodeToString(b) }
func retryDelay(attempt int) time.Duration { return core.ReconnectDelay(attempt) }
func (v *view) saveProfiles() bool {
	if v.workspace != nil && v.workspace.profileRepository != nil {
		s := v.workspace
		merged, err := s.profileRepository.Merge(v.profileBase, v.profiles)
		if err != nil {
			dialog.ShowError(err, v.w)
			v.profiles = core.CloneProfiles(v.profileBase)
			return false
		}
		v.profiles = merged
		v.profileBase = core.CloneProfiles(merged)
		return true
	}
	data, _ := json.Marshal(v.profiles)
	v.app.Preferences().SetString("connections", string(data))
	return true
}
func (v *view) storeProfile(p connectionProfile) bool {
	if v.workspace != nil && v.workspace.profileRepository != nil && v.profileBase == nil {
		if err := v.reloadProfiles(); err != nil {
			dialog.ShowError(err, v.w)
			return false
		}
	}
	for i, old := range v.profiles {
		if old.ID == p.ID {
			if v.workspace != nil && v.workspace.profileRepository != nil {
				p.BufferOrder = old.BufferOrder
				p.ClosedBuffers = old.ClosedBuffers
				p.HiddenBuffers = old.HiddenBuffers
				p.MutedBuffers, p.QuietBuffers = old.MutedBuffers, old.QuietBuffers
				p.ReadMarkers = old.ReadMarkers
				p.NetworkSettings = old.NetworkSettings
			}
			v.profiles[i] = p
			return v.saveProfiles()
		}
	}
	v.profiles = append(v.profiles, p)
	return v.saveProfiles()
}
func (v *view) connectDialog() { v.showConnections(false) }
func (v *view) showConnections(preferNew bool) {
	if v.relayOwner != nil {
		v.relayOwner.showConnections(preferNew)
		return
	}
	if v.workspace != nil && v.workspace.profileRepository != nil {
		if v.workspace.keychain == nil {
			v.resolveCredentials(func() { v.showConnections(preferNew) })
			return
		}
		if err := v.reloadProfiles(); err != nil {
			dialog.ShowError(err, v.w)
			return
		}
	} else {
		v.profiles = nil
		_ = json.Unmarshal([]byte(v.app.Preferences().String("connections")), &v.profiles)
	}

	names := []string{"New connection"}
	for _, p := range v.profiles {
		names = append(names, p.Name)
	}
	choice := widget.NewSelect(names, nil)
	account := widget.NewEntry()
	name, address, nick, user, password, channels := widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewPasswordEntry(), widget.NewEntry()
	rememberPassword := widget.NewCheck("Save password in "+v.credentialStoreName(), nil)
	rememberSSH := widget.NewCheck("Save SSH secret in "+v.credentialStoreName(), nil)
	reconnect := widget.NewCheck("Reconnect after connection loss", nil)
	reconnect.SetChecked(true)
	backend := widget.NewSelect([]string{"Direct IRC", "soju (all networks)", "ZNC (all networks)", "WeeChat Relay", "Injected", "Injected API"}, nil)
	backend.SetSelected("Direct IRC")
	sshEnabled := widget.NewCheck("Connect through SSH", nil)
	enableTLS := widget.NewCheck("Enable TLS", nil)
	enableTLS.SetChecked(true)
	sshHost, sshPort, sshKey, sshKnown, caPath, tlsName := widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry(), widget.NewEntry()
	bindAddress := widget.NewEntry()
	bindAddress.SetPlaceHolder("Local IP or interface, blank = system choice")
	sshHost.SetPlaceHolder("user@host or SSH config alias")
	sshPort.SetPlaceHolder("Use SSH config / 22")
	sshMode := widget.NewSelect([]string{"Agent / SSH config", "Key file", "Password"}, nil)
	sshMode.SetSelected("Agent / SSH config")
	sshSecret := widget.NewPasswordEntry()
	refreshCredentialHints := func() {}
	var selected connectionProfile
	load := func(p connectionProfile) {
		selected = p
		account.SetText(p.AccountName)
		enableTLS.SetChecked(!p.DisableTLS)
		sshEnabled.SetChecked(p.SSHHost != "")
		sshHost.SetText(p.SSHHost)
		sshPort.SetText("")
		if p.SSHPort > 0 {
			sshPort.SetText(strconv.Itoa(p.SSHPort))
		}
		sshKey.SetText(p.SSHKey)
		sshKnown.SetText(p.SSHKnownHosts)
		caPath.SetText(p.CAFile)
		tlsName.SetText(p.TLSName)
		bindAddress.SetText(p.BindAddress)
		sshSecret.SetText("")
		rememberPassword.SetChecked(p.RememberPassword)
		rememberSSH.SetChecked(p.RememberSSH)
		sshMode.SetSelected("Agent / SSH config")
		if p.SSHAuth == "key" {
			sshMode.SetSelected("Key file")
		}
		if p.SSHAuth == "password" {
			sshMode.SetSelected("Password")
		}
		backend.SetSelected("Direct IRC")
		if p.Bouncer == "soju" {
			backend.SetSelected("soju (all networks)")
		}
		if p.Bouncer == "znc" {
			backend.SetSelected("ZNC (all networks)")
		}
		if p.Backend == "weechat" {
			backend.SetSelected("WeeChat Relay")
		}
		if p.Backend == "injected" {
			backend.SetSelected("Injected")
		}
		if p.Backend == "injected-api" {
			backend.SetSelected("Injected API")
		}
		name.SetText(p.Name)
		address.SetText(p.Address)
		nick.SetText(p.Nick)
		user.SetText(p.SASLUser)
		channels.SetText(strings.Join(p.Channels, " "))
		password.SetText("")
		reconnect.SetChecked(p.Reconnect)
		refreshCredentialHints()
	}
	choice.OnChanged = func(s string) {
		if s == "New connection" {
			load(connectionProfile{Name: "New network", Address: "irc.libera.chat:6697", Nick: "irkki_guest", Reconnect: true})
			return
		}
		for _, p := range v.profiles {
			if p.Name == s {
				load(p)
				return
			}
		}
	}
	choice.SetSelected("New connection")
	if !preferNew && v.profile.ID != "" {
		for _, p := range v.profiles {
			if p.ID == v.profile.ID {
				choice.SetSelected(p.Name)
				break
			}
		}
	}
	busy := false
	var deleteProfile func()
	deleteProfile = func() {
		if busy {
			return
		}
		id := selected.ID
		if id == "" {
			return
		}
		if v.workspace != nil {
			for _, network := range v.workspace.networks {
				other := network.view
				if other.profile.ID == id && (other.ready || (other.sessionContext != nil && other.sessionContext.Err() == nil)) {
					dialog.ShowInformation("Connection active", "Disconnect that network before deleting its saved profile.", v.w)
					return
				}
			}
		} else if v.profile.ID == id && v.ready {
			dialog.ShowInformation("Connection active", "Disconnect before deleting this profile.", v.w)
			return
		}
		if v.workspace != nil && v.workspace.vault != nil && !v.workspace.vault.Unlocked() && (selected.RememberPassword || selected.RememberSSH) {
			busy = true
			v.unlockCredentials(func(ok bool) {
				busy = false
				if ok {
					deleteProfile()
				}
			})
			return
		}
		profile := selected
		busy = true
		store := v.credentialStore()
		go func() {
			for _, ssh := range []bool{false, true} {
				if (ssh && profile.RememberSSH) || (!ssh && profile.RememberPassword) {
					if err := store.Delete(credentialKey(profile, ssh)); err != nil {
						fyne.Do(func() { busy = false; dialog.ShowError(fmt.Errorf("cannot delete saved credential: %w", err), v.w) })
						return
					}
				}
			}
			fyne.Do(func() {
				busy = false
				out := []connectionProfile{}
				options := []string{"New connection"}
				for _, p := range v.profiles {
					if p.ID != id {
						out = append(out, p)
						options = append(options, p.Name)
					}
				}
				v.profiles = out
				if !v.saveProfiles() {
					return
				}
				choice.Options = options
				choice.Refresh()
				choice.SetSelected("New connection")
			})
		}()
	}
	deleteSaved := flatButton("[delete selected profile]", deleteProfile)
	info := widget.NewLabel("TLS is optional for all connection types. Use bouncer account credentials for soju/ZNC.\nSASL PLAIN is required for direct IRC/soju credentials.\nPasswords stay in memory unless saved-password storage is enabled.")
	info.Wrapping = fyne.TextWrapWord
	connectionForm := widget.NewForm(widget.NewFormItem("Saved", choice), widget.NewFormItem("", deleteSaved), widget.NewFormItem("Name", name), widget.NewFormItem("Connection type", backend), widget.NewFormItem("", enableTLS), widget.NewFormItem("Host:port / relay URL", address), widget.NewFormItem("Nickname", nick), widget.NewFormItem("Account username", user), widget.NewFormItem("Account password", password), widget.NewFormItem("", rememberPassword), widget.NewFormItem("Autojoin", channels), widget.NewFormItem("", reconnect), widget.NewFormItem("", info))
	importSession := flatButton("[import Injected session]", func() {
		v.importInjected(func(session injected.ImportedSession) {
			account.SetText(session.Username)
			password.SetText(session.Token)
			address.SetText("injected-irc.com:443")
			enableTLS.SetChecked(true)
		})
	})
	manageNetworks := flatButton("[manage Injected networks]", func() { v.manageInjectedNetworks() })
	manageSojuNetworks := flatButton("[manage soju networks]", func() { v.manageSojuNetworks() })
	accountItem := widget.NewFormItem("Account name", account)
	importItem := widget.NewFormItem("", importSession)
	baseItems := append([]*widget.FormItem(nil), connectionForm.Items...)
	lastBackend := ""
	updateBackendFields := func(selected string) {
		if selected != lastBackend {
			password.SetText("")
		}
		lastBackend = selected
		connectionForm.Items = nil
		for _, item := range baseItems {
			if ((selected == "WeeChat Relay" || selected == "Injected" || selected == "Injected API") && item.Widget == user) || ((selected == "Injected" || selected == "Injected API") && (item.Widget == nick || item.Widget == channels)) {
				continue
			}
			if item.Widget == password {
				item.Text = "Account password"
				if selected == "WeeChat Relay" {
					item.Text = "Relay password"
				} else if selected == "Injected" {
					item.Text = "Session token"
				} else if selected == "Injected API" {
					item.Text = "API token"
				}
			}
			connectionForm.Items = append(connectionForm.Items, item)
		}
		if (selected == "Injected" || selected == "Injected API") && (address.Text == "" || address.Text == "irc.libera.chat:6697") {
			address.SetText("injected-irc.com:443")
		}
		rememberPassword.Text = "Save password in " + v.credentialStoreName()
		if selected == "Injected" {
			rememberPassword.Text = "Save session token in " + v.credentialStoreName()
		} else if selected == "Injected API" {
			rememberPassword.Text = "Save API token in " + v.credentialStoreName()
		}
		rememberPassword.Refresh()
		if selected == "Injected" || selected == "Injected API" {
			connectionForm.Items = append(connectionForm.Items, accountItem, importItem)
			connectionForm.Items = append(connectionForm.Items, widget.NewFormItem("", manageNetworks))
			if selected == "Injected API" {
				info.SetText("Use an Injected API token with read, send, and manage access. Irkki uses Injected's documented REST and SSE API. Use injected-irc.com:443 with TLS.")
			} else {
				info.SetText("Injected session mode uses the existing browser or desktop session token. Use Injected API mode for documented REST and SSE integration.")
			}
		} else if selected == "soju (all networks)" {
			connectionForm.Items = append(connectionForm.Items, widget.NewFormItem("", manageSojuNetworks))
			info.SetText("Connect to the soju account, then manage upstream networks here or with /networks. Changes are sent through soju's BOUNCER protocol.")
		} else if selected == "WeeChat Relay" {
			info.SetText("Irkki checks whether a fresh TOTP code is required when connecting.\nThe relay does not use an account username. Password storage is optional.")
		} else {
			info.SetText("TLS is optional for all connection types. Use bouncer account credentials for soju/ZNC.\nSASL PLAIN is required for direct IRC/soju credentials.\nPasswords stay in memory unless saved-password storage is enabled.")
		}
		connectionForm.Refresh()
		refreshCredentialHints()
	}
	backend.OnChanged = updateBackendFields
	updateBackendFields(backend.Selected)
	refreshCredentialHints = func() {
		p := selected
		p.Address, p.SASLUser = strings.TrimSpace(address.Text), strings.TrimSpace(user.Text)
		p.DisableTLS = !enableTLS.Checked
		p.CAFile, p.TLSName = strings.TrimSpace(caPath.Text), strings.TrimSpace(tlsName.Text)
		p.Backend, p.Bouncer = "", ""
		switch backend.Selected {
		case "Injected":
			p.Backend = "injected"
			p.SASLUser = ""
		case "Injected API":
			p.Backend = "injected-api"
			p.SASLUser = ""
		case "WeeChat Relay":
			p.Backend = "weechat"
			p.SASLUser = ""
			if u, err := url.Parse(p.Address); err == nil {
				if p.DisableTLS {
					u.Scheme = "ws"
				} else {
					u.Scheme = "wss"
				}
				p.Address = u.String()
			}
		case "soju (all networks)":
			p.Bouncer = "soju"
		case "ZNC (all networks)":
			p.Bouncer = "znc"
		}
		password.SetPlaceHolder(v.credentialHint(selected, p, false))
		p.SSHHost, p.SSHKey, p.SSHKnownHosts, p.SSHAuth, p.SSHPort = "", "", "", "", 0
		if sshEnabled.Checked {
			p.SSHHost, p.SSHKey, p.SSHKnownHosts = strings.TrimSpace(sshHost.Text), strings.TrimSpace(sshKey.Text), strings.TrimSpace(sshKnown.Text)
			p.SSHPort, _ = strconv.Atoi(sshPort.Text)
			p.SSHAuth = "agent"
			if sshMode.Selected == "Key file" {
				p.SSHAuth = "key"
			}
			if sshMode.Selected == "Password" {
				p.SSHAuth = "password"
			}
		}
		sshSecret.SetPlaceHolder(v.credentialHint(selected, p, true))
	}
	for _, entry := range []*widget.Entry{address, user, caPath, tlsName, sshHost, sshPort, sshKey, sshKnown} {
		entry.OnChanged = func(string) { refreshCredentialHints() }
	}
	enableTLS.OnChanged = func(bool) { refreshCredentialHints() }
	sshEnabled.OnChanged = func(bool) { refreshCredentialHints() }
	// An SSH host that is typed in but not switched on would be dropped when the
	// profile is saved, so the connection would quietly go direct.
	sshHost.OnChanged = func(text string) {
		if strings.TrimSpace(text) != "" && !sshEnabled.Checked {
			sshEnabled.SetChecked(true)
		}
		refreshCredentialHints()
	}
	sshMode.OnChanged = func(string) { refreshCredentialHints() }
	refreshCredentialHints()
	sshForm := widget.NewForm(widget.NewFormItem("", sshEnabled), widget.NewFormItem("SSH host / alias", sshHost), widget.NewFormItem("SSH port", sshPort), widget.NewFormItem("Authentication", sshMode), widget.NewFormItem("Private key file", sshKey), widget.NewFormItem("SSH password / key passphrase", sshSecret), widget.NewFormItem("", rememberSSH), widget.NewFormItem("Known hosts file (optional)", sshKnown), widget.NewFormItem("Trusted CA file (optional)", caPath), widget.NewFormItem("TLS server name (optional)", tlsName), widget.NewFormItem("Connect from IP / interface (optional)", bindAddress))
	testButton := flatButton("[test tunnel]", nil)
	testResult := widget.NewLabel("")
	testResult.Wrapping = fyne.TextWrapWord
	testButton.OnTapped = func() {
		v.testTunnelFromForm(address.Text, sshHost.Text, sshPort.Text, sshKey.Text, sshKnown.Text, sshMode.Selected, sshSecret.Text, testButton, testResult)
	}
	transportInfo := widget.NewLabel("OpenSSH must know the verified host key. SSH secrets are saved only when saved-password storage is enabled.\nEnable TLS on the Connection tab to encrypt and verify the destination.")
	transportInfo.Wrapping = fyne.TextWrapWord
	tabs := container.NewAppTabs(container.NewTabItem("Connection", container.NewVScroll(connectionForm)), container.NewTabItem("SSH & TLS", container.NewVScroll(container.NewVBox(sshForm, container.NewHBox(testButton), testResult, transportInfo))))
	var form dialog.Dialog
	closed := false
	var saveOnly, connectButton *widget.Button
	var submit func(bool)
	submit = func(connect bool) {
		if busy || closed {
			return
		}
		if v.workspace != nil && v.workspace.vault != nil && !v.workspace.vault.Unlocked() && (rememberPassword.Checked || rememberSSH.Checked || selected.RememberPassword || selected.RememberSSH) {
			busy = true
			v.unlockCredentials(func(ok bool) {
				busy = false
				if ok {
					submit(connect)
				}
			})
			return
		}
		p := connectionProfile{ID: selected.ID, Name: strings.TrimSpace(name.Text), Address: strings.TrimSpace(address.Text), Nick: strings.TrimSpace(nick.Text), SASLUser: strings.TrimSpace(user.Text), Channels: strings.Fields(strings.ReplaceAll(channels.Text, ",", " ")), Reconnect: reconnect.Checked}
		if backend.Selected == "soju (all networks)" {
			p.Bouncer = "soju"
		}
		if backend.Selected == "ZNC (all networks)" {
			p.Bouncer = "znc"
		}
		p.Backend = ""
		if backend.Selected == "WeeChat Relay" {
			p.Backend = "weechat"
		}
		p.BufferOrder = selected.BufferOrder
		p.ClosedBuffers = selected.ClosedBuffers
		p.HiddenBuffers = selected.HiddenBuffers
		p.MutedBuffers, p.QuietBuffers = selected.MutedBuffers, selected.QuietBuffers
		p.Password = selected.Password // only config.toml sets it
		p.ReadMarkers = selected.ReadMarkers
		p.NetworkSettings = selected.NetworkSettings
		if backend.Selected == "Injected" || backend.Selected == "Injected API" {
			p.Backend = "injected"
			if backend.Selected == "Injected API" {
				p.Backend = "injected-api"
			}
			p.AccountName = strings.TrimSpace(account.Text)
			p.SASLUser = ""
			p.Channels = nil
			if p.Nick == "" {
				p.Nick = "irkki"
			}
			if p.Address == "" {
				p.Address = "injected-irc.com:443"
			}
		}
		p.DisableTLS = !enableTLS.Checked
		p.CAFile = strings.TrimSpace(caPath.Text)
		p.TLSName = strings.TrimSpace(tlsName.Text)
		p.BindAddress = strings.TrimSpace(bindAddress.Text)
		if e := core.ValidateBind(p.BindAddress); e != nil {
			dialog.ShowError(e, v.w)
			return
		}
		if sshEnabled.Checked {
			p.SSHHost = strings.TrimSpace(sshHost.Text)
			p.SSHKey = strings.TrimSpace(sshKey.Text)
			p.SSHKnownHosts = strings.TrimSpace(sshKnown.Text)
			p.SSHSecret = sshSecret.Text
			p.SSHAuth = "agent"
			if sshMode.Selected == "Key file" {
				p.SSHAuth = "key"
			}
			if sshMode.Selected == "Password" {
				p.SSHAuth = "password"
			}
			if sshPort.Text != "" {
				n, e := core.ParseSSHPort(sshPort.Text)
				if e != nil {
					dialog.ShowError(e, v.w)
					return
				}
				p.SSHPort = n
			}
			if p.SSHHost == "" {
				dialog.ShowError(fmt.Errorf("enter an SSH host or alias"), v.w)
				return
			}
		}
		if p.Backend == "weechat" {
			u, e := url.Parse(p.Address)
			if e != nil || u.Hostname() == "" || (u.Scheme != "wss" && u.Scheme != "ws") || u.User != nil {
				dialog.ShowError(fmt.Errorf("enter a ws://host:port/api or wss://host:port/api relay URL"), v.w)
				return
			}

			if p.DisableTLS {
				u.Scheme = "ws"
			} else {
				u.Scheme = "wss"
			}
			p.Address = u.String()
			p.SASLUser = ""
			p.Channels = nil
			if p.Nick == "" {
				p.Nick = "irkki"
			}
		}
		if p.Bouncer != "" && (p.SASLUser == "" || strings.ContainsAny(p.SASLUser, "/ \r\n\x00:")) {
			dialog.ShowError(fmt.Errorf("enter the bouncer username without /network and its password"), v.w)
			return
		}
		if _, _, err := net.SplitHostPort(p.Address); (err != nil && p.Backend != "weechat") || p.Name == "" || strings.ContainsAny(p.Nick, " \r\n\x00:") || p.Nick == "" {
			dialog.ShowError(fmt.Errorf("enter a name, host:port and valid nickname"), v.w)
			return
		}
		for _, old := range v.profiles {
			if old.ID != p.ID && strings.EqualFold(old.Name, p.Name) {
				dialog.ShowError(fmt.Errorf("choose a unique connection name"), v.w)
				return
			}
		}

		if len(p.Channels) > 20 {
			dialog.ShowError(fmt.Errorf("up to 20 autojoin channels are supported"), v.w)
			return
		}
		for _, ch := range p.Channels {
			if !isChannel(ch) || strings.ContainsAny(ch, " \r\n\x00:") {
				dialog.ShowError(fmt.Errorf("invalid autojoin channel %s", ch), v.w)
				return
			}
		}
		if p.ID == "" {
			p.ID = profileID()
		}
		p.RememberPassword, p.RememberSSH = rememberPassword.Checked, rememberSSH.Checked && sshEnabled.Checked
		secret, old := password.Text, selected
		busy = true
		saveOnly.Disable()
		connectButton.Disable()
		store := v.credentialStore()
		go func() {
			change, err := core.StageCredentials(store, old, &p, &secret, connect)
			saveFailed := false
			if err == nil {
				fyne.DoAndWait(func() { saveFailed = !v.storeProfile(p) })
				if saveFailed {
					err = change.Rollback()
				} else {
					err = change.Commit()
				}
			}
			fyne.Do(func() {
				busy = false
				saveOnly.Enable()
				connectButton.Enable()
				if err != nil {
					dialog.ShowError(err, v.w)
					return
				}
				if saveFailed {
					return
				}
				shouldConnect := connect && !closed
				if form != nil {
					form.Hide()
				}
				if shouldConnect {
					v.startProfile(p, secret)
				}
			})
		}()
	}
	saveOnly = flatButton("[save without connecting]", func() { submit(false) })
	connectButton = flatButton("[save & connect]", func() { submit(true) })
	connectButton.Importance = widget.HighImportance
	connectButton.SetIcon(theme.LoginIcon())
	form = dialog.NewCustom("Connections", "Cancel", container.NewBorder(nil, container.NewHBox(saveOnly, connectButton), nil, nil, tabs), v.w)

	form.SetOnClosed(func() {
		closed = true
		if v.tunnelTestCancel != nil {
			v.tunnelTestCancel()
			v.tunnelTestCancel = nil
		}
	})
	form.Resize(fyne.NewSize(700, 540))
	form.Show()
}
func (v *view) resetSessionData() {
	v.offlineChannels = nil
	v.resumeBuffer = ""
	v.rowCache = nil
	v.closedBuffers = nil
	v.timeline = timelineState{}
	v.initTimeline()
	v.lastSpoke = map[string]time.Time{}
	v.history = map[string][]chatLine{}
	v.inputHistory = map[string][]string{}
	v.historyIndex = -1
	v.historyScratch = ""
	v.completion = nil
	v.divider = 0
	v.mentionSeenThrough = v.nextID
	v.counts.Reset()
	v.lastRead = map[string]uint64{}
	v.drafts = map[string]string{}
	v.topics = map[string]string{}
	v.mentions = nil
	v.mentionsUnseen = 0
	v.updateMentionButton()
	v.input.setTextAtEnd("")
	v.channels = []string{"Server"}
	v.target = "Server"
	v.hidden = map[string]bool{}
	v.closing = map[string]bool{}
	v.loadBufferState()
	v.refreshBufferList()
}
func (v *view) startProfile(p connectionProfile, password string) {
	if v.workspace != nil {
		v.workspace.connect(p, password, v)
		return
	}
	v.startProfileHere(p, password)
}
func (v *view) startProfileHere(p connectionProfile, password string) {
	same := v.profile.ID == p.ID && v.profile.Address == p.Address && v.profile.Bouncer == p.Bouncer && v.profile.Backend == p.Backend
	if v.workspace != nil && !same {
		v.workspace.removeBouncerChildren(v)
	}
	v.disconnect()
	if password == "" && p.Password != "" {
		password = p.Password // written in config.toml
	}
	v.profile = p
	v.sessionPassword = password
	v.retry.Reset()
	if !same {
		v.connectionError = ""
		v.resetSessionData()
		v.suspendConnectionBuffers()
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.sessionContext = ctx
	v.cancel = cancel
	v.nick = p.Nick
	v.dialSession(ctx, v.sessionID)
}
func (v *view) dialSession(ctx context.Context, sessionID int) {
	if ctx.Err() != nil || sessionID != v.sessionID {
		return
	}
	v.generation++
	gen := v.generation
	status := "Connecting · " + v.profile.Name
	if v.connectionError != "" {
		status = "Reconnecting · " + v.profile.Name
	}
	v.setConnectionStatus(status)
	cfg := irc.Config{Debugf: core.Debugf, Bouncer: v.profile.Bouncer, BindNetwork: v.profile.NetworkID, Address: v.profile.Address, Nick: v.nick, User: v.profile.Nick, RealName: "Irkki IRC", SASLUser: v.profile.SASLUser, SASLPassword: v.sessionPassword}
	if v.profile.Bouncer == "znc" {
		login := zncLogin(v.profile.SASLUser, v.profile.NetworkID)
		cfg.ServerPassword = login + ":" + v.sessionPassword
		cfg.SASLUser = ""
		cfg.SASLPassword = ""
		cfg.BindNetwork = ""
	}
	dial, tlsConfig, transportErr := profileTransport(v.profile)
	if transportErr != nil {
		v.connectionLost(&irc.AuthError{Reason: transportErr.Error()})
		return
	}
	cfg.Plain = v.profile.DisableTLS
	cfg.DialContext = dial
	cfg.TLSConfig = tlsConfig
	runCtx, stop := context.WithCancel(ctx)
	v.connectionCancel = stop
	v.connectionContext = runCtx
	if v.isRelay() {
		settings := relay.Config{URL: v.profile.Address, Password: v.sessionPassword, TOTP: v.profile.RelayTOTP, AllowPlain: v.profile.DisableTLS, TLS: tlsConfig, DialContext: dial}
		v.profile.RelayTOTP = ""
		v.dialRelay(runCtx, gen, sessionID, settings)
		return
	}
	go func() {
		c, err := irc.Connect(runCtx, cfg)
		fyne.Do(func() {
			if gen != v.generation || sessionID != v.sessionID || ctx.Err() != nil {
				if c != nil {
					c.Close()
				}
				return
			}
			if err != nil {
				v.connectionLost(err)
				return
			}
			v.client = c
			v.setConnectionStatus("Registering · " + v.profile.Name)
			events := make(chan irc.Event, 64)
			go c.Run(runCtx, events)
			scripts, netID := v.workspace, v.profile.ID
			go v.pumpIRC(events, scripts, netID, gen, sessionID)
		})
	}()
}

// pumpIRC hands each event from the connection to the window, until the
// connection ends. It runs on its own goroutine, never the UI one.
func (v *view) pumpIRC(events <-chan irc.Event, scripts *workspace, netID string, gen, sessionID int) {
	for e := range events {
		// Script filters run here, so a slow script can never stall the window.
		// A dropped line goes no further.
		if cmd := e.Message.Command; (cmd == "PRIVMSG" || cmd == "NOTICE") && e.Err == nil {
			var drop bool
			if e.Message, drop = scripts.filterIRC(netID, e.Message); drop {
				continue
			}
		}
		fyne.DoAndWait(func() {
			if gen == v.generation && sessionID == v.sessionID {
				v.event(e)
			}
		})
	}
	fyne.DoAndWait(func() {
		if gen == v.generation && sessionID == v.sessionID && v.connectionContext != nil && v.connectionContext.Err() == nil {
			v.connectionLost(errors.New("IRC event stream closed"))
		}
	})
}
func (v *view) connectionLost(err error) {
	v.closeSojuNetworksDialog()
	v.connectionError = err.Error()
	if v.ready {
		v.emitScript("disconnect")
	}
	v.stopConnectionChildren()
	v.cancelPreviews()
	v.append("Server", err.Error())
	v.timeline.pending = nil
	v.discovery = nil
	v.updateHistoryButton()
	v.cancelTransfers()
	if v.client != nil {
		v.client.Close()
	}
	if v.connectionCancel != nil {
		v.connectionCancel()
	}
	v.generation++
	v.ready = false
	v.client = nil
	v.roster = irc.NewRoster()
	v.connectionError = err.Error()
	v.suspendConnectionBuffers()
	v.refreshMembers()
	v.updateComposer()
	v.stopBrowser()
	var relayAuth *relay.AuthError
	if errors.As(err, &relayAuth) {
		if relayAuth.TOTP {
			v.promptRelayTOTP()
			return
		}
		err = &irc.AuthError{Reason: relayAuth.Reason}
	}
	if core.AuthFailed(err) {
		v.setConnectionStatus("Authentication failed · reconnect stopped")
		if v.workspace != nil {
			v.workspace.refreshTab(v)
		}
		if v.cancel != nil {
			v.cancel()
		}
		return
	}
	if v.sessionContext == nil || v.sessionContext.Err() != nil {
		v.setConnectionStatus("Offline · connection lost")
		if v.workspace != nil {
			v.workspace.refreshTab(v)
		}
		return
	}
	decision, delay := v.retry.Next(err, v.profile.Reconnect)
	if decision != core.ReconnectRetry {
		v.setConnectionStatus("Offline · connection lost")
		if v.workspace != nil {
			v.workspace.refreshTab(v)
		}
		return
	}
	ctx, id, generation := v.sessionContext, v.sessionID, v.generation
	v.setConnectionStatus(fmt.Sprintf("Disconnected · reconnect in %ds · %s", int(delay.Seconds()), v.profile.Name))
	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		fyne.Do(func() {
			if id == v.sessionID && generation == v.generation && ctx.Err() == nil {
				v.dialSession(ctx, id)
			}
		})
	}()
}
func (v *view) autojoin() {
	if v.client == nil {
		return
	}
	client, ctx, gen := v.client, v.connectionContext, v.generation
	channels := []string{}
	keys := map[string]string{}
	for _, ch := range v.profile.Channels {
		if !v.closedBuffers.Has(v.roster, ch) {
			channels = append(channels, ch)
			keys[ch] = v.joinKeys[strings.ToLower(ch)]
		}
	}
	if ctx == nil {
		return
	}
	go func() {
		for i, ch := range channels {
			if i > 0 {
				timer := time.NewTimer(600 * time.Millisecond)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
			if ctx.Err() != nil {
				return
			}
			if err := client.JoinKey(ch, keys[ch]); err != nil {
				fyne.Do(func() {
					if gen == v.generation {
						v.append("Server", err.Error())
					}
				})
				return
			}
		}
	}()
}

// rememberJoinKey keeps a key for the rest of the session. It is never written
// to disk.
func (v *view) rememberJoinKey(channel, key string) {
	if v.joinKeys == nil {
		v.joinKeys = map[string]string{}
	}
	// JOIN takes comma-separated channels and keys in the same order.
	keys := strings.Split(key, ",")
	for i, ch := range strings.Split(channel, ",") {
		if i < len(keys) && keys[i] != "" {
			v.joinKeys[strings.ToLower(ch)] = keys[i]
		}
	}
}
func (v *view) rememberChannel(ch string, joined bool) {
	if v.profile.ID == "" || v.profile.ParentID != "" {
		return
	}
	out := []string{}
	found := false
	for _, old := range v.profile.Channels {
		if v.roster.Same(old, ch) {
			found = true
			if !joined {
				continue
			}
		}
		out = append(out, old)
	}
	if joined && !found && len(out) < 20 {
		out = append(out, ch)
	}
	v.profile.Channels = out
	v.storeProfile(v.profile)
}
