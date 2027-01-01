# Getting started

## Install

### Homebrew

Install the terminal client on macOS or Linux with [Homebrew](https://brew.sh/). The first command adds the [Irkki tap](https://github.com/rnocx/homebrew-irkki) and builds the client from a tagged source archive. Homebrew handles the Go build dependency.

```sh
brew install rnocx/irkki/irkki
irkki
```

The [web client](web.md) stays off until you start it. To omit it entirely, choose `brew install rnocx/irkki/irkki-noweb` instead. Both formulae install the same `irkki` command, so uninstall one before installing the other. If you also installed with Go, run `type -a irkki` to check which executable your shell uses.

On macOS 26 Tahoe or later, the desktop cask installs `Irkki.app`, which works on Apple silicon and Intel. You can keep a terminal formula installed alongside it.

```sh
brew install --cask rnocx/irkki/irkki-desktop
```

To update, run `brew update` followed by `brew upgrade rnocx/irkki/irkki` for the standard terminal client. For another variant, use its package name, for example `brew upgrade --cask rnocx/irkki/irkki-desktop`.

### Go and prebuilt downloads

Check `go version` for Go 1.26 or newer. You can also [download a prebuilt client](https://github.com/rnocx/irkki/releases) and follow the [installation notes](https://github.com/rnocx/irkki/blob/main/README.md#install).

On Linux and macOS, the commands below install Irkki for your account in `~/.local/bin`. If that directory is missing from your `PATH`, add this line to your shell profile and open a new terminal.

```sh
export PATH="$HOME/.local/bin:$PATH"
```

### Terminal and headless servers

Starting with v0.2.1 the default install builds the terminal client. You can leave CGO enabled on a VPS without installing graphics libraries.

```sh
GOBIN="$HOME/.local/bin" go install github.com/rnocx/irkki/cmd/irkki@latest
irkki
```

### Desktop and terminal

With CGO enabled, a C compiler and the [Gio dependencies](development.md#build-and-test) installed, use the `gui` build tag.

```sh
GOBIN="$HOME/.local/bin" go install -tags gui github.com/rnocx/irkki/cmd/irkki@latest
irkki --gui
```

Both commands install `irkki` to the same location. Keep using `-tags gui` when updating a desktop install. If `--gui` reports a terminal-only build, check that `go env CGO_ENABLED` prints `1` and reinstall with the tag.

### Desktop installer

For a CLI and a desktop launcher, install the [Gio build dependencies](development.md#build-and-test) and run one of these commands from the repository root as your regular user. The installer builds with CGO and `-tags gui` before requesting `sudo` for system-wide changes. Avoid running the script itself with `sudo`. It refuses to build as root.

| Scope | Install or update | Uninstall |
| --- | --- | --- |
| Your account | `scripts/install.sh` | `scripts/install.sh --uninstall` |
| All users | `scripts/install.sh --system` | `scripts/install.sh --system --uninstall` |

The CLI goes in `~/.local/bin` for your account or `/usr/local/bin` for all users.

- On Linux, the desktop entry and icons go under `~/.local/share` or `/usr/local/share`.
- On macOS, the installer creates `~/Applications/Irkki.app` or `/Applications/Irkki.app` and links the CLI to the binary inside it. If a standalone binary or another link already occupies the CLI path, move it first. Keep the app in place so the link works. Use the same installer command for updates.

To skip compilation, add `--binary /path/to/irkki` with a desktop-enabled executable. The installer copies that one file, so it refuses the `irkki` from a Linux desktop archive, which needs the `lib` folder beside it. On Windows, run `scripts\install.ps1` in PowerShell to add a Start Menu shortcut.

### System-wide install

For a desktop launcher, use [the desktop installer](#desktop-installer) with `--system`. The following steps install just the executable.

Avoid `sudo go install`. It runs the build as root and can leave the executable in root’s Go bin directory. For a system-wide install on Linux or macOS, build from the repository root as your regular user. Use `sudo` only to install the finished binary.

```sh
go build -o irkki ./cmd/irkki
sudo mkdir -p /usr/local/bin
sudo install -m 755 ./irkki /usr/local/bin/irkki
/usr/local/bin/irkki --version
```

For desktop support, use `go build -tags gui -o irkki ./cmd/irkki` for the first step. If you already unpacked a macOS release or the terminal archive, skip the build and run the remaining commands from the directory containing `irkki`. The Linux desktop archive needs its `lib` folder, so keep that folder whole and link to it with `sudo ln -sf "$PWD/irkki" /usr/local/bin/irkki`.

Run `command -v irkki` to check which copy your shell will launch if you have both a user and a system-wide install.

### Choose a macOS download

From v0.2.1, both downloads require macOS 26 Tahoe or later. Apple silicon and Intel Macs use the same files. Pick one from the [releases page](https://github.com/rnocx/irkki/releases).

| To use | Download |
| --- | --- |
| Irkki in Terminal | `irkki_<version>_macos-universal.tar.gz` |
| The desktop app, with [OTRv3](otr.md) | `irkki-desktop_<version>_macos-universal.dmg` |

For the disk image, open it and drag `Irkki.app` to Applications. For the terminal client, unpack the archive and put the `irkki` executable in `~/.local/bin` for your account or `/usr/local/bin` for all users. Run `irkki --version` to check the installation.

### Upgrading without quitting

The terminal app can restart into a newly installed build. Install the new version over the old one, then type:

```text
/upgrade check
/upgrade
```

`/upgrade check` compares the installed file with the running one and changes nothing. `/upgrade` restarts into it if the two differ, in the same terminal and with the same process ID. It runs the new binary once as a test before it lets go of the old one. `/upgrade -force` restarts even when the build is the same, or when something would be lost.

Server connections drop for a few seconds, because an open TLS connection can't move to a new process. Irkki sends QUIT, waits for the server to hang up and connects again. These come back:

- connected networks and their channels, and private chats
- drafts, the selected buffer and the split
- scrollback, for direct IRC and bouncer networks (relay hosts send theirs again)
- the unlocked password file and passwords typed this session, which are handed over in memory and never written to disk
- the relay and web access, if they were running

OTR conversations end, uploads stop, relay guests and web users sign in again, and Lua scripts start over. `/upgrade` refuses while an OTR conversation, upload or unsent message is open, and says which. Networks that signed in with a one-time code stay disconnected until you `/reconnect`.

Unread counts on a WeeChat connection that keeps its own read state start from zero. On macOS only a small amount can be handed over, so a long scrollback is left behind. Windows and the desktop app don't have `/upgrade`. In a WeeChat buffer `/upgrade` goes to WeeChat, and `/irkki upgrade` is Irkki's. Only someone typing at the terminal can run it.

If the new binary passes the test and then crashes, there is no automatic way back. Start the previous binary by hand.

## Choose an interface

`irkki` starts the terminal client when run in a terminal. Desktop-enabled builds open the GUI when launched without a terminal, and Windows desktop builds also detect a double-click launch with a new console. `irkki --tui` and `irkki --gui` explicitly choose an interface, and `irkki --version` (or `-v`) prints the build. On macOS, double-click `Irkki.app` in Applications; Finder can open a bare executable through Terminal, where Irkki keeps the terminal default. Terminal-only release archives and `CGO_ENABLED=0` builds print an error for `--gui`.

### Run the Linux AppImage

Download the `.AppImage` for your architecture (`amd64` or `arm64`) from the [releases page](https://github.com/rnocx/irkki/releases). It is the desktop build, with [OTR encryption](otr.md) included. In a terminal, go to the folder where you saved it and substitute its filename for `Irkki.AppImage` in both commands.

```sh
chmod +x ./Irkki.AppImage
./Irkki.AppImage --gui
```

`--gui` opens the desktop window. Running the AppImage from a terminal with no arguments opens the terminal client. Launching the executable AppImage from a graphical file manager opens the desktop window.

If the AppImage reports a FUSE error, run it in extract-and-run mode.

```sh
APPIMAGE_EXTRACT_AND_RUN=1 ./Irkki.AppImage --gui
```

### The desktop window

The desktop client opens the **Connections** window first, unless a profile is set to **Connect when Irkki starts**. Pick a saved profile and choose **Connect**, or add one with **+ New connection**; it saves as you type (the **SSH & TLS** tab holds the tunnel, certificate authority and TLS name, and **Advanced** the local address). The sidebar then lists the networks you are connected to, with their channels and private chats; `Ctrl+N` brings the dialog back for the others. `Ctrl+P` switches buffers, `F2` opens **Settings**, and `/help` lists the commands. There is no menu bar: keys, slash commands, **Settings** and right-click menus cover what menus would. [Using Irkki](usage.md#desktop-chat-and-search) describes the desktop transcript, and [Configuration](configuration.md#desktop-settings) lists its settings.

The rest of this guide describes the terminal client.

## Connect

Press `Ctrl+N` (or type `/connect`) to open Connections. Once a profile is saved, `/connect Libera` connects to it straight away. Tab completes the name, and letter case doesn't matter.

[![The Connections dialog showing the saved Libera profile](screenshots/tui-connections.png)](screenshots/tui-connections.png)

Enter the server as `host:port` and pick a nickname. If the network wants an account, add the username and password too. **Enable TLS** starts ticked. **Connect** connects and saves the profile, and **Save** keeps it for later. Under **More…** you'll find SSH and TLS options, forgetting saved secrets and deleting the profile. Choose **Injected** to sign in with an API token; it needs `read`, `send` and `manage` access for the full feature set.

Profiles never connect on launch. Open Connections and choose one from **Saved** each time, or tick **Reconnect automatically** so dropped connections retry with a 1 to 32 second backoff.

Profiles and shared appearance settings are stored in `config.toml`. See the [configuration guide](configuration.md) and the repository's [`config.toml.example`](https://github.com/rnocx/irkki/blob/main/config.toml.example) for the file location and available options.

## Join your first channel

Once the server accepts your nickname, type `/join #example` with the name of a channel on that network. Check the channel name above the conversation before typing a message. Press Enter to send it. Use `/part` to leave the channel while staying connected.

To speak privately, type `/query alice` with the other person’s nickname. Use `Ctrl+P` to return to the channel. If the connection drops, see [Troubleshooting](recovery.md). For unread conversations, see [Catch up and search](daily.md).

## The screen

Classic opens with numbered buffers on the left, chat in the middle and a channel nicklist on the right. A `!` marks highlights and a divider marks new messages. Click the nick count to toggle the list, or click a nick for **Address**, **Query**, **WHOIS** and **Find lines**. On narrow terminals the side panels make room for chat.

Optionally, turn on **Enable Catch up** in `/settings layout`, then click **Catch up** or enter `/catchup` to review unread buffers and mentions from all your networks. Click a timestamp to bookmark a line for this session, then use `/saved` to find it again.

The last two rows hold the status bar and the prompt. There is no shortcut footer. Click the clock or use `/status` to choose which details to show. Press `Ctrl+F` to find a message, then Enter to select it. Press `q` to quote it or Escape to resume live chat. See [Classic terminal controls](usage.md#classic-terminal-controls) for more.

`Ctrl+B` and `Ctrl+U` toggle the side panels. `Tab` cycles focus.

## Switching buffers

`Ctrl+P` opens the buffer switcher. Type a name or number and press Enter. Highlights, unread buffers and recent conversations appear first before you start typing.

[![The quick switcher, with highlighted and unread buffers listed first](screenshots/tui-switch.png)](screenshots/tui-switch.png)

`Alt+1` to `Alt+9` jump straight to a buffer by number (press `Esc` and then the digit if your terminal doesn't send Alt), and `Alt+Left` / `Alt+Right` (or `F5` / `F6`) step through them. `Ctrl+G` jumps to the next unread buffer and `Ctrl+Y` to the next mention. The **Mentions** buffer collects every highlight in one place.

## Watching two conversations

Enter `/layout`, select two buffers and choose **Apply**. Press `F4` to move between them. The prompt shows where your next message will go. Give the view a name and choose **Save** to [reuse the layout](usage.md#saved-buffer-layouts) later.

## Settings

`F2`, or `/settings`, opens one screen with the sections down the left, including appearance, key bindings, connections and layout.

[![The Settings screen on its Appearance section](screenshots/tui-settings.png)](screenshots/tui-settings.png)

Next up is [Using Irkki](usage.md).
