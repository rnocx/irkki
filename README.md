# Irkki

Irkki is an IRC client for the terminal and desktop. Keep channels, private messages, and mentions from multiple networks in one window. Connect directly to IRC or bring your existing soju, ZNC, or WeeChat setup.

[Download the terminal client](https://github.com/rnocx/irkki/releases) · [Getting started](docs/getting-started.md)

[![The terminal client in the Classic layout, with numbered buffers for two networks, the #irkki channel and its nicklist](docs/screenshots/terminal-chat.png)](docs/screenshots/terminal-chat.png)

## Features

- **One workspace for every network.** Browse a shared buffer tree with unread and mention counts. The desktop sidebar lists the networks you are connected to and drags buffers into the order you like. Jump to a channel or private message with the fuzzy switcher on `Ctrl+P`.
- **[Irkki Relay API](docs/irkki-relay.md) (preview).** Attach a second terminal to your running session. Follow channels and send messages over HTTPS or use HTTP through a private tunnel.
- **[Web client](docs/web.md) (preview).** Open your running terminal session in a browser. Set a password with `/web password`, run `/web start` and open the address Irkki prints. Signing out leaves IRC connected.
- **Direct IRC and bouncers.** Connect to IRC, discover networks on soju and ZNC, use WeeChat Relay, or sign in to an Injected account and manage its networks from Irkki. Supported IRCv3 capabilities include SASL, server-time, chat history, and read markers.
- **Searchable history.** Irkki saves chat from direct IRC networks to a local SQLite file, and `/search` finds it again by words, nick, channel or network. Turn it off with `[history] enabled = false`.
- **A terminal layout you can tune.** Classic opens with numbered buffers and a channel nicklist. Enable **Catch up** in `/settings layout` to review unread buffers and mentions together. Use `/catchup filter` to include or exclude channels by network. Click a timestamp to bookmark a line and return to it with `/saved`. Click a nickname for private messages, WHOIS and author search. Customize the status bar with `/status`. Save a channel pair with `/layout` and switch focus with `F4`. You can also switch to a bordered layout, use the terminal palette, or import a Ghostty theme.
- **Upgrade without quitting.** After installing a new build, `/upgrade` restarts the terminal client into it in the same terminal, reconnects and brings back your buffers and drafts. It is not available on Windows. See [Upgrading without quitting](docs/getting-started.md#upgrading-without-quitting).
- **Connection and sharing controls.** Use TLS by default, pin a server's certificate when it can't pass the usual checks, add an SSH tunnel when needed, and store passwords in the OS keychain or an encrypted file. The paste guard lets you review long or multi-line text, with an encrypted PrivateBin option. File uploads require confirmation.
- **Encrypted private messages.** The `irkki-desktop-otr` downloads can run OTRv3 and Signal-protocol conversations, controlled by the official `otr` script. Read [what it covers and what it doesn't](docs/otr.md) before you rely on it.
- **Lua scripting.** React to IRC events and add slash commands. In Classic and on desktop, open `/script` to browse scripts, edit Lua, try sample events and inspect callbacks. See the [Lua scripting guide](docs/writing-scripts.md).

## Screenshots

**Terminal split view**

[![Two channels side by side in the terminal client](docs/screenshots/terminal-split.png)](docs/screenshots/terminal-split.png)

**Desktop client**

[![The desktop client with the network sidebar, the #irkki channel and its members](docs/screenshots/desktop-modern.png)](docs/screenshots/desktop-modern.png)

[Web client preview](docs/screenshots/web-client.png) · [Desktop light theme](docs/screenshots/desktop-light.png) · [Terminal quick switcher](docs/screenshots/tui-switch.png) · [Bordered terminal layout, the alternative to Classic](docs/screenshots/terminal-bordered.png)

## Install

**Homebrew on macOS and Linux.** Install the terminal client with the optional web interface.

```sh
brew install rnocx/irkki/irkki
irkki
```

For a smaller build without browser access, use `brew install rnocx/irkki/irkki-noweb` instead. See [Homebrew installation and upgrades](docs/getting-started.md#homebrew) for details.

The [Irkki tap](https://github.com/rnocx/homebrew-irkki) also offers two desktop apps for macOS 26 Tahoe and later. Choose one.

| Desktop app | Install command |
| --- | --- |
| Standard | `brew install --cask rnocx/irkki/irkki-desktop` |
| With OTR and Signal | `brew install --cask rnocx/irkki/irkki-desktop-otr` |

**Other installation methods**

Testers must install Irkki fresh and manually remove the previous app and its saved data. Irkki does not import previous settings, credentials, scripts, or chat history.

On Linux and macOS, the commands below install Irkki for your account in `~/.local/bin`. If that directory is missing from your `PATH`, add this line to your shell profile and open a new terminal.

```sh
export PATH="$HOME/.local/bin:$PATH"
```

**Prebuilt binaries.** Choose a download from the [releases page](https://github.com/rnocx/irkki/releases). Starting with v0.2.1, all three macOS downloads require macOS 26 Tahoe or later on Apple silicon or Intel. For Linux, choose amd64 or arm64. Windows builds are amd64.

| Client | macOS | Linux and Windows |
| --- | --- | --- |
| Terminal only | `irkki_<version>_macos-universal.tar.gz` | `irkki_<version>_<os>_<arch>` |
| Desktop | `irkki-desktop_<version>_macos-universal.dmg` | `irkki-desktop_<version>_<os>_<arch>` |
| Desktop with OTRv3 and Signal | `irkki-desktop-otr_<version>_macos-universal.dmg` | `irkki-desktop-otr_<version>_linux_<arch>` (Linux only) |

Check your download against `SHA256SUMS-<version>` from the same release. On macOS, open the disk image and drag `Irkki.app` to Applications. For the terminal client, unpack the archive and put `irkki` in `~/.local/bin`.

On Linux the desktop builds need OpenGL and X11 libraries, so pick the terminal archive for a server. On Linux amd64, set `version` to the release you downloaded.

```sh
version=X.Y.Z
mkdir -p ~/.local/bin
sha256sum -c --ignore-missing "SHA256SUMS-$version"
tar xzf "irkki_${version}_linux_amd64.tar.gz"
install "irkki_${version}_linux_amd64/irkki" ~/.local/bin/
irkki --version
```

The binaries are not notarized or signed with a developer certificate. If macOS refuses to open one you downloaded in a browser, run `xattr -d com.apple.quarantine irkki` once.

**Linux AppImage.** The AppImage is the OTR build, so it includes OTRv3 and Signal. Pass `--gui` to the AppImage to open the desktop window from a terminal. See [running the Linux AppImage](docs/getting-started.md#run-the-linux-appimage) for the commands.

**With Go.** You need Go 1.26 or newer. Check the active toolchain before building:

```sh
go version
```

On Linux, install or select Go 1.26+ if this reports an older release. A Go release older than 1.21 may report a confusing `invalid go version` error while parsing `go.mod`.

For a terminal or headless VPS, install the default client. Starting with v0.2.1 this works without graphics libraries, even when CGO is enabled.

```sh
GOBIN="$HOME/.local/bin" go install github.com/rnocx/irkki/cmd/irkki@latest
irkki
```

For both desktop and terminal support, install the [Gio build dependencies](docs/development.md#build-and-test) and enable CGO. Then run

```sh
GOBIN="$HOME/.local/bin" go install -tags gui github.com/rnocx/irkki/cmd/irkki@latest
irkki --gui
```

Both commands install the same executable name. Running the default command again replaces the desktop build with the terminal client.

**System-wide install.** Avoid `sudo go install`. It runs the build as root and can leave the executable in root’s Go bin directory. For a system-wide install on Linux or macOS, build from the repository root as your regular user. Use `sudo` only to install the finished binary.

```sh
go build -o irkki ./cmd/irkki
sudo mkdir -p /usr/local/bin
sudo install -m 755 ./irkki /usr/local/bin/irkki
/usr/local/bin/irkki --version
```

For a smaller terminal binary without the browser client or its HTTP server, use `go build -tags noweb -o irkki ./cmd/irkki`.

For desktop support, use `go build -tags gui -o irkki ./cmd/irkki` for the first step. If you already unpacked a release, skip the build and run the remaining commands from the directory containing `irkki`.

**Desktop installer.** From a checkout with the [Gio dependencies](docs/development.md#build-and-test) installed, run `scripts/install.sh` for your account or `scripts/install.sh --system` for all users. Run either command as your regular user. The installer builds first and uses `sudo` only for system-wide installation.

| Scope | CLI | Linux desktop entry and icons | macOS app |
| --- | --- | --- | --- |
| Your account | `~/.local/bin/irkki` | `~/.local/share` | `~/Applications/Irkki.app` |
| All users | `/usr/local/bin/irkki` | `/usr/local/share` | `/Applications/Irkki.app` |

On macOS, the CLI is a symlink to the executable inside the app. Move any existing standalone `irkki` at that path before installing. To uninstall, repeat the same command with `--uninstall`. See the [installer guide](docs/getting-started.md#desktop-installer) for examples. On Windows, run `scripts\install.ps1` in PowerShell for a Start Menu shortcut or add `-Uninstall` to remove it.

**Launch Irkki.** Run `irkki` in a terminal for the terminal client. Desktop builds open the GUI when launched without a terminal. Use `irkki --gui` or `irkki --tui` to choose an interface explicitly. On macOS, double-click `Irkki.app` to open the GUI.

## First five minutes

Press `Ctrl+N`, type a server such as `irc.libera.chat:6697` and a nickname, then pick **Connect**. Once you're in, `/join #channel` gets you a channel and Enter sends what you type. `Ctrl+P` jumps between buffers, `F2` or the cogwheel under the sidebar opens settings, and `/help` lists every command.

| Key | Action |
| --- | --- |
| `Ctrl+N` | Connections (`Ctrl+Shift+C` on desktop too) |
| `Ctrl+P` | Switch by buffer name or number |
| `Ctrl+F` | Find in the open buffer in Classic or on desktop |
| `Page Up` | Select a message in Classic scrollback. Press `q` to quote or `Esc` to return live |
| `Alt+1` to `Alt+9` (`Option+1`–`9` on macOS) | Jump to buffer by number (`Esc` then the digit works without Alt/Option) |
| `Alt+Left` / `Alt+Right` (`Option+Left` / `Option+Right` on macOS) | Previous / next buffer (`F5` / `F6` work everywhere) |
| `Ctrl+G` / `Ctrl+Y` | Next unread / next mention (desktop also `Ctrl+K` for next unread, `Ctrl+Shift+M` for the Mentions view) |
| `Ctrl+Up` / `Ctrl+Down` | Previous / next buffer on desktop |
| `Ctrl+B` / `Ctrl+U` | Toggle buffers / nicklist |
| `Ctrl+W` | Close buffer |
| `Ctrl+C` / `Ctrl+Shift+L` | Desktop: copy the selected lines / copy the whole buffer |
| `F2`, `Ctrl+,` / `Cmd+,` (desktop) | Settings |
| `F4` | Switch split panes in the terminal |
| `Ctrl+T` | In a merged Irkki window, type to the next relay host |
| `Ctrl+Q` | Quit |

On desktop, click a timestamp to bookmark a line or a nickname for its menu (message, whois, search by author). Open `/saved` to revisit bookmarks. Use `/catchup filter` to enable [Catch up and channel filters](docs/usage.md#desktop-chat-and-search). The desktop sidebar lists the networks you are connected to; saved profiles that are offline are in the Connections window (`Ctrl+N`), which opens when Irkki starts unless a profile has **Connect when Irkki starts** on. Right-click a network, buffer, nickname or chat line for its menu. The desktop client has no menu bar: everything is on a key, a slash command, **Settings** (`F2`) or a right-click menu.

Desktop groups consecutive joins, parts and quits by default. Click a summary to expand it, or choose individual or hidden events in **Settings → Layout** or with `/events`. The member list shows in channels and `Ctrl+U` hides it. Type `/netstatus` to check connections, see a latency graph and review recovered messages. [Desktop recovery](docs/usage.md#desktop-connection-recovery) keeps drafts for you to review before sending and tells you what came back after a reconnect. The window title shows the mention and unread counts.

In Classic and on desktop, open [network diagnostics](docs/connections.md#network-diagnostics) with `/netstatus`. Compare recent ping times, inspect negotiated IRCv3 features and copy a diagnostic report for troubleshooting.

## Docs

- [Getting started](docs/getting-started.md) walks through the first connection and the screen
- [Using Irkki](docs/usage.md) covers navigation, copying, pasting and uploads
- [Web client](docs/web.md) covers SSH forwarding, [Tailscale Serve](docs/web.md#connect-with-tailscale-serve), display settings and revoking sessions
- [Commands](docs/commands.md) lists every slash command
- [Writing scripts](docs/writing-scripts.md) is a short guide to Lua scripting, with examples
- [Scripting reference](docs/scripting.md) has every event, function and permission
- [Encrypted messages](docs/otr.md) covers OTR, Signal and their limits
- [Connections](docs/connections.md) explains bouncers, SSH, TLS, WeeChat Relay and the keychain
- [Configuration](docs/configuration.md) covers themes, key bindings, layout and the files Irkki writes
- [`config.toml.example`](config.toml.example) shows the default shared configuration
- [IRCv3 support](docs/ircv3.md)
- [Development](docs/development.md) has build, test and layout notes

## Status

Irkki is in early development. Run `irkki` for the terminal client or `irkki --gui` for the desktop one.

## License

Copyright (c) 2026 Ronny Nordstrand. Irkki is free software under the [GNU General Public License, version 3](LICENSE) (`GPL-3.0-only`), and comes with no warranty. Version 0.5.0 and earlier were released under the MIT license.

The `irkki-desktop-otr` downloads (archives, AppImage and disk image) link Signal's libsignal, so those binaries are AGPL-3.0 as a whole. Bundled themes and fonts keep their own licenses, listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
