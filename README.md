# Irkki

Irkki is an IRC client for the terminal and desktop. Keep channels, private messages, and mentions from multiple networks in one window. Connect directly to IRC or bring your existing soju, ZNC, or WeeChat setup.

[Download the terminal client](https://github.com/rnocx/irkki/releases) · [Getting started](docs/getting-started.md)

![Irkki terminal client showing Libera and OFTC, unread counts, channel chat, and a nicklist grouped by rank](docs/screenshots/terminal-chat.png)

## Features

- **One workspace for every network.** Browse a shared buffer tree with unread and mention counts. Jump to a channel or private message with the fuzzy switcher on `Ctrl+P`.
- **Direct IRC and bouncers.** Connect to IRC, discover networks on soju and ZNC, or use WeeChat Relay. Supported IRCv3 capabilities include SASL, server-time, chat history, and read markers.
- **Searchable history.** Irkki saves chat from direct IRC networks to a local SQLite file, and `/search` finds it again by words, nick, channel or network. Turn it off with `[history] enabled = false`.
- **A terminal layout you can tune.** Split the chat pane, switch to the classic WeeChat/irssi layout, use the terminal palette, or import a Ghostty theme.
- **Connection and sharing controls.** Use TLS by default, add an SSH tunnel when needed, and store passwords in the OS keychain or an encrypted file. The paste guard lets you review long or multi-line text, with an encrypted PrivateBin option. File uploads require confirmation.
- **Lua scripting.** React to chat events and add your own slash commands. See the [Lua scripting guide](docs/writing-scripts.md).

## Screenshots

**Terminal split view**

![Irkki terminal with two IRC channels open side by side](docs/screenshots/terminal-split.png)

**Desktop client**

![Irkki desktop client showing channel chat, a network sidebar, and channel members](docs/screenshots/desktop-modern.png)

[Desktop light theme](docs/screenshots/desktop-light.png) · [Terminal quick switcher](docs/screenshots/tui-switch.svg) · [Classic terminal layout](docs/screenshots/tui-classic.svg)

## Install

Testers must install Irkki fresh and manually remove the previous app and its saved data. Irkki does not import previous settings, credentials, scripts, or chat history.

**Prebuilt binaries.** The [releases page](https://github.com/rnocx/irkki/releases) has archives for macOS and Linux on amd64 and arm64, and for Windows on amd64. Each platform comes in two flavors. `irkki_<version>_<os>_<arch>` is the terminal client, a single binary that needs no C compiler or graphics libraries. `irkki-desktop_<version>_<os>_<arch>` is the same program with the desktop client included, so `irkki --gui` works. The macOS desktop archive also includes `Irkki.app`, which opens the GUI when double-clicked. For macOS there are also universal disk images (`macos-universal.dmg`) that run on Apple silicon and Intel. The `irkki-desktop-otr` variants add encrypted private messages. On Linux the desktop archive also needs the OpenGL and X11 libraries installed, so pick the terminal archive for a server. Check your download against `SHA256SUMS-<version>` from the same page, unpack it and put `irkki` somewhere on your `PATH`. For example, on Linux amd64 with release 0.3.0:

```sh
mkdir -p ~/.local/bin
sha256sum -c --ignore-missing SHA256SUMS-0.3.0
tar xzf irkki_0.3.0_linux_amd64.tar.gz
install irkki_0.3.0_linux_amd64/irkki ~/.local/bin/
irkki --version
```

The binaries are not code-signed. If macOS refuses to open one you downloaded in a browser, run `xattr -d com.apple.quarantine irkki` once.

**With Go.** You need Go 1.26 or newer. Check the active toolchain before building:

```sh
go version
```

On Linux, install or select Go 1.26+ if this reports an older release. A Go release older than 1.21 may report a confusing `invalid go version` error while parsing `go.mod`.

```sh
go install github.com/rnocx/irkki/cmd/irkki@latest
irkki
```

`go install` and `go build -o irkki ./cmd/irkki` both include the desktop client when a C compiler is available. The [development notes](docs/development.md) list what Fyne needs on each system. Without a compiler, or with `CGO_ENABLED=0`, you get the terminal client alone, and `irkki --gui` says the build has no desktop client.

`irkki` opens the terminal client when run in a terminal. Desktop-enabled builds open the GUI when launched without a terminal; `irkki --gui` and `irkki --tui` explicitly select an interface. On macOS, double-click `Irkki.app` for a reliable GUI launch: Finder can open a bare executable through Terminal. From a checkout, `scripts/install.sh` builds a desktop-enabled binary and installs it with its icon: a desktop entry on Linux, `Irkki.app` in `~/Applications` on macOS. On Windows, run `scripts\install.ps1` in PowerShell for a Start Menu shortcut. Add `--uninstall` (`-Uninstall` on Windows) to remove it again.

## First five minutes

Press `Ctrl+N`, type a server such as `irc.libera.chat:6697` and a nickname, then pick **Connect**. Once you're in, `/join #channel` gets you a channel and Enter sends what you type. `Ctrl+P` jumps between buffers, `F2` opens settings, and `/help` lists every command.

| Key | Action |
| --- | --- |
| `Ctrl+N` | Connections |
| `Ctrl+P` | Quick switcher |
| `Alt+1` to `Alt+9` (`Option+1`–`9` on macOS) | Jump to buffer by number (`Esc` then the digit works without Alt/Option) |
| `Alt+Left` / `Alt+Right` (`Option+Left` / `Option+Right` on macOS) | Previous / next buffer (`F5` / `F6` work everywhere) |
| `Ctrl+G` / `Ctrl+Y` | Next unread / next mention |
| `Ctrl+B` / `Ctrl+U` | Toggle buffers / nicklist |
| `Ctrl+W` | Close buffer |
| `F2` | Settings |
| `Ctrl+Q` | Quit |

## Docs

- [Getting started](docs/getting-started.md) walks through the first connection and the screen
- [Using Irkki](docs/usage.md) covers navigation, copying, pasting and uploads
- [Commands](docs/commands.md) lists every slash command
- [Writing scripts](docs/writing-scripts.md) is a short guide to Lua scripting, with examples
- [Connections](docs/connections.md) explains bouncers, SSH, TLS, WeeChat Relay and the keychain
- [Configuration](docs/configuration.md) covers themes, key bindings, layout and the files Irkki writes
- [`config.toml.example`](config.toml.example) shows the default shared configuration
- [IRCv3 support](docs/ircv3.md)
- [Development](docs/development.md) has build, test and layout notes

## Status

Irkki is in early development. Run `irkki` for the terminal client or `irkki --gui` for the desktop one.

## License

[MIT](LICENSE). Bundled themes and fonts keep their own licenses, listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
