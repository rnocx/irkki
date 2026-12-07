# Getting started

## Install

```sh
go install github.com/rnocx/irkki/cmd/irkki@latest
```

Go 1.26 or newer is the only requirement. Check it with `go version` before installing or building Irkki. On Linux, update the active Go installation if it reports an older release; older Go versions can report `invalid go version` while parsing Irkki's module file. Irkki runs in macOS, Linux and Windows terminals. A terminal with true color and OSC 8 hyperlinks gives the best result.

## Choose an interface

`irkki` starts the terminal client when run in a terminal. Desktop-enabled builds open the GUI when launched without a terminal, and Windows desktop builds also detect a double-click launch with a new console. `irkki --tui` and `irkki --gui` explicitly choose an interface. On macOS, double-click `Irkki.app` from the desktop release archive; Finder can open a bare executable through Terminal, where Irkki keeps the terminal default. Terminal-only release archives and `CGO_ENABLED=0` builds print an error for `--gui`. `scripts/install.sh` and `scripts/install.ps1` build a desktop-enabled binary and add a launcher. Everything below describes the terminal client.

## Connect

Press `Ctrl+N` (or type `/connect`) to open Connections.

![Connections dialog](screenshots/tui-connections.svg)

Enter the server as `host:port` and pick a nickname. If the network wants an account, add the username and password too. **Enable TLS** starts ticked. **Connect** connects and saves the profile, and **Save** keeps it for later. Under **More…** you'll find SSH and TLS options, Injected session import, forgetting saved secrets and deleting the profile. Choose **Injected API** for API-key authentication; full integration requires `read`, `send`, and `manage` access.

Profiles never connect on launch. Open Connections and choose one from **Saved** each time, or tick **Reconnect automatically** so dropped connections retry with a 1 to 32 second backoff.

Profiles and shared appearance settings are stored in `config.toml`. See the [configuration guide](configuration.md) and the repository's [`config.toml.example`](../config.toml.example) for the file location and available options.

## The screen

The left pane is a tree of networks and their buffers. Unread counts sit in brackets, and a `!` marks a mention. Enter on a network folds it. The middle pane is the chat, where each line has a local `[HH:MM:SS]` timestamp and a divider marks the first unread message. On the right, the nicklist groups people by rank. Your composer sits at the bottom and shows `[nick] >`.

`Ctrl+B` and `Ctrl+U` hide the side panels. `Tab` cycles focus, and `Shift+Tab` jumps straight to the buffer tree.

## Switching buffers

`Ctrl+P` opens a fuzzy search across every buffer on every network.

![Quick switcher](screenshots/tui-switch.svg)

`Alt+1` to `Alt+9` jump straight to a buffer by number (press `Esc` and then the digit if your terminal doesn't send Alt), and `Alt+Left` / `Alt+Right` (or `F5` / `F6`) step through them. Turn on **Number buffers** in `/settings layout` to show the numbers in the sidebar. `Ctrl+G` jumps to the next unread buffer and `Ctrl+Y` to the next mention. The **Mentions** buffer collects every highlight in one place.

## Settings

`F2`, or `/settings`, opens a single menu for appearance, key bindings, connections and layout.

![Settings menu](screenshots/tui-settings.svg)

Next up is [Using Irkki](usage.md).
