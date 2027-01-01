# Changelog

## [0.6.0](https://github.com/rnocx/irkki/releases/tag/v0.6.0) · 2027-01-01

### Terminal and desktop

- Signal-protocol private messages are gone, and no download is AGPL-3.0 any more. A contact you used Signal with stays protected until you run `/otr start`, which moves them to OTR, or `/otr off`. See [OTR](docs/otr.md#signal-is-gone).
- Irkki is now licensed under GPL-3.0. Version 0.5.0 and earlier stay under the MIT license.
- `/disconnect NAME` disconnects a saved server by name, also from the `Irkki` window.

### Desktop

- There is now one desktop download, `irkki-desktop`, and on macOS and Linux it includes OTR. The `irkki-desktop-otr` downloads are gone. The Homebrew cask `irkki-desktop-otr` now installs the same app and is deprecated, so nothing breaks. To switch, run `brew uninstall --cask irkki-desktop-otr` and then `brew install --cask rnocx/irkki/irkki-desktop`. If you use the Linux `.tar.gz`, keep its `lib` folder beside `irkki` when you move it. The AppImage needs nothing extra. Windows still has no OTR.
- Changing ignore rules or highlight words twice in quick succession can no longer save them out of order in the desktop app, and quitting waits for the save.

## [0.5.0](https://github.com/rnocx/irkki/releases/tag/v0.5.0) · 2027-01-01

### Terminal and desktop

- Long messages are no longer split after about 150 bytes. Irkki now uses your real hostmask to work out what fits in one line, and cuts at a space when it has to split. Pasting one long line no longer opens the paste review unless it would take more than three messages, or is over 400 bytes on Injected.
- A build from source now names itself after the last release and its commit, such as `0.4.1-dev-f78841c`, instead of plain `dev`.

### Certificates

- `/server cert NAME` shows a server's certificate and can pin it, so an expired or self-signed one can be trusted on purpose. `/server unpin NAME` removes the pin, and `tls_pin` in `config.toml` does the same by hand. A connection you start that is refused over its certificate offers this. Both apps have it.
- A relay guest can do the same for the host's saved servers with `/server cert` and `/server unpin`. The host reads the certificate, and only one it has just shown that guest can be pinned. Both the host and the guest need this version.

### Desktop

- `/vault passwd` changes the master password, and `/debug` writes the same kind of trace as in the terminal.
- `Cmd+L` on macOS and `Alt+L` elsewhere go back to the last buffer, and bare `/go` can now return to views such as `Irkki` and Mentions.
- `/numbers on` shows each buffer's number in the sidebar. `/go`, the number shortcuts and next or previous now follow the sidebar order, which can change the numbers under a bouncer or relay.
- The desktop app can be a guest of an Irkki relay. Add one with `/remote add` or from **Irkki relays…** in the Connections window, then read and chat in the host's channels and private chats. It has its own autoconnect setting. WHOIS, the nickname menu, moderation and the other chat commands work through the relay, and typing notices are shown. OTR can be started, checked and verified on the host, and half-written messages come back after the host restarts. The host's `Irkki` window is there too, for its relay reports, networks and `/server`. The desktop app also has an `Irkki` window of its own for `/remote` output, and `/remote run` works in it. It can show relay hosts' `Irkki` windows too, with `Ctrl+T` to switch which computer you type to. `/server` adds, edits and removes this computer's saved servers there too.
- Relay errors no longer show the host's address, and a part, topic change or delayed send can no longer reach the wrong chat when the host renames one.
- When something moves the view on its own, such as a connection finishing or a buffer closing, the next `Enter` can no longer send a line you typed or left somewhere else. Your own join no longer takes you away from a half-typed line, and a nickname menu does nothing if the view changed while it was open.
- A relay host's networks are listed beside your own, under their network names, as in the terminal. The relay has no row of its own while the `Irkki` window is shown, and its notices go to that window.
- `/server edit` no longer puts back an SSH secret that was changed since the server connected.

### Terminal

- Links are left to your terminal, which opens them on the computer you are sitting at, also over SSH. Use Cmd-click or Ctrl-click, with Shift if your terminal needs it. Irkki used to open them itself on a plain click, on the machine it ran on.
- `/upgrade` restarts the terminal app into a newly installed build, in the same terminal. It puts back your buffers, drafts and selection and reconnects. `/upgrade check` only compares the two builds.
- A new **Irkki** window at the top of the buffer list keeps the output of `/relay`, `/web` and `/remote`, along with sign-ins and remote connections. New output only marks it unread. It takes buffer number 1, so the buffers below move down by one. You can hide it in `/settings layout`.
- From a relay guest, `/remote run NAME status|clients|logins|list` asks the host about its relay. Listeners that allow commands, which includes the default, now show guests who else is connected and recent sign-ins with their addresses.
- A relay guest that may run commands now sees the host's `Irkki` window as `Irkki @ NAME`, and can ask the host from there. This includes the default listener. The window shows sign-ins and saved remote addresses.
- A relay guest that may run commands can list, connect, disconnect and reconnect the host's saved networks. This includes the default listener, so anyone with the relay password can take your networks offline.
- `/server list`, `add`, `edit` and `remove` manage saved IRC, soju, ZNC, WeeChat and Injected servers from the input line, and relay guests can do the same for the host's.
- A relay host's networks are listed beside your own, in place of a row for the remote.
- **Merge remote Irkki windows**, off by default, shows relay hosts' `Irkki` windows in yours. `Ctrl+T` moves your input between this computer and a host.
- `/settings` has three new sections: **Relay**, **Relay access** and **Web access**.
- `/relay clients` also shows when each guest connected.
- In Classic, a guest keeps its split view when the relay restarts.
- On WeeChat, a private chat you closed now comes back when that person writes again. It used to stay hidden, with no alert.
- `/close` on a relay guest now closes the channel or private chat on the host, so it goes away for every guest. It used to fail. Channels need `-commands` and private chats need `-queries`, and both ends need this version.
- Relay guests now see each network's server buffer, with its earlier lines. It used to be empty. Saved listeners start sharing it at their next start, and it can show your IP address or hostmask and account name. Add `-no-status` to keep it on the host.
- Relay guests also get CTCPs and what services such as NickServ say to you. What you type to a service stays on the host.
- A guest on a slow connection can now receive a large state. The host waits longer for bigger updates, and the guest only gives up when nothing arrives for 45 seconds.
- Relay guests can use nicknames containing `|`, a backtick or a backslash, and join channels such as `##linux` or `#café`. WeeChat and Injected hosts still refuse a backslash in commands.
- Long messages from a guest ask for confirmation and are then sent, on WeeChat and Injected hosts too.
- A guest is told why a send failed. If the host can't tell whether a message went out, the guest says so.
- What you type to QuakeNet's `Q` or Undernet's `X` stays on the host.
- The host remembers your nicknames per network and keeps replayed lines signed with them to itself. They are saved in `relay-nicks.json` next to the config file.
- On WeeChat hosts with a custom network prefix, notices from other people reach guests again.
- A relay guest keeps your half-written message when an IRC network drops or the relay restarts. It comes back with its channel, and after a restart Irkki asks before sending or running it.
- While a guest reconnects, channels keep their names.
- A guest is told when the host has lost a directly connected IRC network, if the host uses the Classic layout and shares server buffers.
- `/ignore` on a relayed chat now says it doesn't work there. It used to say the sender was ignored.
- A refused relay password, a mistyped `/relay add` option and `/relay disconnect` now say what to do next.

## [0.4.1](https://github.com/rnocx/irkki/releases/tag/v0.4.1) · 2026-12-30

### Terminal and desktop

- `/help` opens in its own buffer instead of a popup or a long notice in chat. Type to filter the list, press Tab to switch section and Enter to take the selected command back to your chat. `/help join` opens it at `/join`, and commands added by scripts are listed in the desktop client too.
- `/connect` takes the name of a saved profile and connects to it, as in `/connect Libera`. Tab completes the name.
- Scrolling back down to the bottom of a chat follows new messages again. The terminal used to stay paused until you chose **Back to live**, and the desktop client did if you stopped a few pixels short.

### Terminal

- Added the [Irkki Relay API](docs/irkki-relay.md), a preview that connects a second terminal to a running one. Set it up with `/relay` on the host and `/remote` on the other machine.
- Relay guests can use channel, moderation and private message commands. All three are on unless you narrow them, with `-chat-only` for plain messages.
- On a relay guest, click a network's name to run commands such as `/join` and `/msg` there. `/relay remove` deletes a saved listener.
- A relay guest gets your open private chats with their recent lines, plus desktop alerts, typing indicators and the server's replies to its commands, and can message services such as NickServ.
- The relay host announces sign-ins and lists them with `/relay logins`. `/relay autostart on` starts the saved listener with Irkki, and `-trust-proxy` counts guests behind a reverse proxy separately.
- Add `-otr` to a relay listener to read, verify and reply in direct IRC OTR conversations from a guest.
- Links are shown in a color from your theme instead of underlined. A theme with no color that stands out keeps the underline.
- In the Classic layout, the divider continues beside every wrapped line, and the space under the timestamp and nickname is no longer part of a wrapped link. Copying a selection in Irkki leaves that divider out.
- Clicking any part of a wrapped link in the Classic layout opens the whole address. It used to open only the part on the first line.
- Escape keeps working in Settings and other dialogs after you click an empty spot or another section. Clicks beside a dialog no longer reach the chat behind it.
- Escape cancels the keyboard shortcut editor and the connection list.
- Tab and Shift+Tab step through Local, Browse, Editor, Events and Settings in the Classic script window, so you no longer need the mouse on systems that keep Ctrl+Left and Ctrl+Right for themselves.
- The Classic status bar now looks like irssi and WeeChat. Each item has its own brackets and activity follows the buffer name, as in `[09:10] [3:libera/#go] [Act: 5!alice,4,7]`. The **Layouts** button is gone, so use `/layout`.
- Turn off **Click status bar to switch buffers** in `/settings layout`, or set `disable_status_switcher = true` in `[theme]`, to stop status bar clicks from opening the buffer switcher.

### Desktop

- Page Up and Page Down move most of a page. They used to move less than one message.

## [0.4.0](https://github.com/rnocx/irkki/releases/tag/v0.4.0) · 2026-12-29

### Web client (preview)

- Added an opt-in [web client](docs/web.md) for a running terminal session. Use `/web password` and `/web start` to sign in locally or over an SSH tunnel. The listener binds to loopback and stays off at startup.
- Build with `-tags noweb` to omit the browser client, embedded assets and HTTP server.
- Browser sessions share channel activity and read markers. The web client includes a highlights view, saved direct IRC channel history, nickname actions, compact chat, IRC art and optional desktop alerts. New browser private chats are unencrypted and visible to all signed-in browsers.
- Open private chats from the web nicklist or with `/query` on direct IRC, Injected, WeeChat and individual soju or ZNC networks.
- The web composer reviews risky pastes and supports paced sending, encrypted PrivateBin links and file uploads through Jirafeau or Litterbox. Posting a link takes a separate click.
- The terminal announces web sign-ins. Inspect recent login attempts with `/web logins` and active browsers with `/web sessions`. Repeated failed sign-ins trigger increasing delays.

### Terminal and desktop

- `/fset` and `/set` open a searchable settings table on WeeChat. Irkki reads each value back to confirm the change, and changes affect every client on that WeeChat session.
- The sidebar shows each WeeChat buffer's notification level, which you can change from the desktop client. Merged buffers label only the messages that come from other buffers.
- Injected gained `/netstatus`, warnings before an API token expires and an IRC art option in paste review.
- On the desktop, drag to select text across timestamps, nicknames and several messages.
- `scripts/install.sh --system` installs for all users on Linux and macOS.
- Fixed messages being marked as read when they shared a timestamp with a mention you had just seen, and stale WeeChat buffer numbers.

## [0.3.0](https://github.com/rnocx/irkki/releases/tag/v0.3.0) · 2026-12-27

### Terminal and desktop

- Added WeeChat relay support, with better field handling and channel browsing.
- Expanded the Injected integration and fixed stale private buffers.
- IRC art keeps its shape, including multiline MOTD art restored from Injected history.
- Network rows in the desktop client open their server buffers, and mentions stand out from other active channels.
- The macOS downloads target macOS 26 Tahoe.

## [0.2.1](https://github.com/rnocx/irkki/releases/tag/v0.2.1) · 2026-12-25

Irkki now builds the terminal client by default, even with CGO enabled. A headless VPS no longer needs Gio, X11 or Wayland development packages to install Irkki.

### Terminal

```sh
go install github.com/rnocx/irkki/cmd/irkki@latest
irkki
```

### Desktop and terminal

**Desktop users updating with Go need to add `-tags gui`.** Both commands install the same executable, so a plain `go install` replaces a desktop build with a terminal-only one.

```sh
go install -tags gui github.com/rnocx/irkki/cmd/irkki@latest
irkki --gui
```

The desktop build requires CGO and the [Gio build dependencies](https://rnocx.github.io/irkki/development/#build-and-test). The desktop installers and prebuilt desktop downloads already include the GUI. For OTRv3 and Signal on macOS or Linux, choose `irkki-desktop-otr`.

All three macOS downloads require macOS 26 Tahoe or later and support Apple silicon and Intel. Verify your download against `SHA256SUMS-0.2.1`. The [third-party source archive](https://github.com/rnocx/irkki/releases/download/v0.2.1/irkki-third-party-sources_0.2.1.tar.gz) contains the LGPL sources and build recipes and is optional for installation.

## [0.2.0](https://github.com/rnocx/irkki/releases/tag/v0.2.0) · 2026-12-25

Irkki 0.2.0 replaces the Fyne desktop client with Gio. Classic and desktop now share tools for catching up on conversations, reviewing missed messages after a disconnect and testing Lua scripts inside Irkki.

### Before you upgrade

- **Back up your data first.** This release expects a fresh installation. It does not import settings, credentials, scripts or chat history from a previous installation. See the [installation notes](https://github.com/rnocx/irkki/blob/v0.2.0/README.md#install).
- **`/sysinfo` moved to the official Lua script.** Run `/script install sysinfo`, then `/script load sysinfo` and review the permission request. Use `/sysinfo show` to preview the summary locally before sharing it.

### Reading and navigating chat

- Enable **Catch up** and use `/catchup filter` to choose channels by network. Review unread conversations and mentions in one place.
- Click a timestamp to bookmark a line. Use `/saved` to return to it while it remains in the open buffer’s scrollback. Bookmarks last for the current session.
- Use `/find` to search the current buffer, or `/search` for saved history. On desktop, `/go` now jumps to a buffer by name or number.
- In Classic, save a pair of conversations with `/layout`, switch panes with F4 and customize the status bar with `/status`.

### Desktop

- Open **Connections** with Ctrl+N to manage profiles. Valid edits save automatically. Choose which profiles connect at startup.
- Drag buffers to reorder them, resize the sidebar and nicklist, and right-click messages or nicknames for common actions. Font size now scales the entire interface.
- Use `/config` to open the configuration file or `/config path` to locate it. The desktop client reloads changes while running.

### Networks and recovery

- Open `/netstatus` to inspect latency, negotiated IRCv3 capabilities and recent connection events. Pause or resume retries and review recovered messages where the server supports playback.
- Drafts typed during an outage stay local for review after reconnecting. Irkki never sends them automatically.
- Manage soju networks from desktop and open networks on a ZNC account in the terminal. ZNC playback now skips messages already received.
- On Injected, disconnect or reconnect a single network without dropping the account. Closing its Server buffer on desktop hides the sidebar entry while Injected stays connected.

### Lua scripting

- Open `/script` in Classic or desktop to inspect source, edit a draft and try a sample event with temporary storage. Use `/script events` to investigate callbacks and errors.
- Scripts can inspect channel members, topics and unread counts, and react to kicks, mode changes, reconnects and restored history. Joining, leaving and opening queries require the `control` permission.
- The official `nowplaying` script adds `/np`. Use `/np show` to preview track information locally. Media and system information have separate permissions.

### Known issues

The [release test run](https://github.com/rnocx/irkki/actions/runs/51770503259) reported inconsistent unread counts after viewing Mentions on Windows, a Windows profile-saving failure and desktop test timeouts involving the password vault and tooltips. Linux test runners shut down before completing. The [release builds](https://github.com/rnocx/irkki/actions/runs/51770503245) passed.

### Downloads and documentation

Choose `irkki` for the terminal or `irkki-desktop` for both interfaces. For OTRv3 and Signal support on macOS and Linux, choose `irkki-desktop-otr`. Verify downloads against `SHA256SUMS-0.2.0`.

**macOS** — All three downloads run on Apple silicon and Intel.

- [Terminal client (.tar.gz)](https://github.com/rnocx/irkki/releases/download/v0.2.0/irkki_0.2.0_macos-universal.tar.gz)
- [Desktop app (.dmg)](https://github.com/rnocx/irkki/releases/download/v0.2.0/irkki-desktop_0.2.0_macos-universal.dmg)
- [Desktop app with OTRv3 and Signal (.dmg)](https://github.com/rnocx/irkki/releases/download/v0.2.0/irkki-desktop-otr_0.2.0_macos-universal.dmg)

The [third-party source archive](https://github.com/rnocx/irkki/releases/download/v0.2.0/irkki-third-party-sources_0.2.0.tar.gz) contains the LGPL library sources, patches and build recipes for the OTR downloads. You can skip it when installing Irkki.

[Catch up and search](https://rnocx.github.io/irkki/daily/) · [Connection troubleshooting](https://rnocx.github.io/irkki/recovery/) · [Lua examples](https://rnocx.github.io/irkki/recipes/) · [Full changelog](https://github.com/rnocx/irkki/commits/v0.2.0)
