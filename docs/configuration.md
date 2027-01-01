# Configuration

Open the main settings with `F2` or `/settings`. Configure [web access](#web-access) separately. The terminal client opens one screen with the sections down the left (Appearance, Chat, Layout, Notifications, Keyboard shortcuts, Connections, File sharing, History) and the chosen section's settings on the right. Move through the sections with the arrow keys, press Right or Enter to change a setting, and Esc steps back out. Toggles take effect as you change them, and Irkki writes the config file once when you close the screen.

Jump to a section with `/settings chat`, `/settings layout` and so on. The older menu with a separate dialog per section is still there as `/settings classic`.

The desktop client opens **Settings** as an overlay with the tabs **Appearance**, **Layout**, **Sidebar**, **Notifications**, **Sharing** and **History**. Every change applies at once and is saved to `config.toml`. `/settings` (or `/settings layout` and the like, which pick the tab) `F2`, `Ctrl+,` (`Cmd+,` on macOS) and the cogwheel at the bottom of the sidebar open it. The cogwheel's menu also has **Catch up channels…** and **Open config file**, which opens `config.toml` in the system's text editor; the button beside it disconnects the current network. Keyboard shortcuts, highlight words and ignores, and Catch up channels have their own dialogs (`/keybinds`, **Highlight words and ignores…** in Layout, `/catchup filter`). The desktop-only choices are listed under [Desktop settings](#desktop-settings).

## Web access

The terminal client reads the optional `[web]` table in `config.toml` when you run `/web start` or `/web restart`. Adding the table does not start a listener. The defaults work for [local access and SSH forwarding](web.md#start-and-sign-in).

```toml
[web]
listen = "127.0.0.1"
port = 8080
```

- `listen` accepts a numeric loopback address such as `127.0.0.1` or `::1`. Hostnames and public addresses are rejected.
- `port` accepts 1 through 65535. If you change it, restart the listener and use the exact address shown by `/web status`.
- `https_origin` is optional and intended for a TLS reverse proxy. Set it to the browser's exact HTTPS origin, for example `"https://irc.example.org"`, without a path or trailing slash. The proxy must terminate TLS, preserve the public Host and Origin, and forward WebSocket upgrades for `/api/v1/live`. The built-in listener still serves HTTP on loopback. See [Connect with Tailscale Serve](web.md#connect-with-tailscale-serve) for a private HTTPS example. Live proxy deployment has not been verified for this preview.
- `trust_proxy_ip` defaults to `false` and requires `https_origin`. Enable it only when the local proxy replaces `X-Forwarded-For` with a single client IP and you trust local processes that can connect directly. Irkki uses this address for login notices, access history and per-address delays. Missing, malformed or multiple values fall back to the connection address. The address never grants access.

Set the password in the terminal with `/web password`. Irkki stores a salted Argon2id verifier in the configured credential store. [Display preferences](web.md#web-settings) live in the browser. Restarting web access signs out all browser sessions.

## Chat history

Irkki saves the chat lines of direct IRC networks to `history.db` so `/search` can find them later. It stores the network, buffer, time, nick and text of each message and action. Join, part and quit lines, server notices and anything you send without `echo-message` aren't saved. WeeChat Relay and Injected networks keep their own history on the server, so Irkki doesn't copy it.

The file is plain SQLite. Anyone who can read it can read your conversations, so it gets mode `0600` and lives with your other files (see [Files](#files)). To turn history off, put this in `config.toml` and restart:

```toml
[history]
enabled = false
```

Delete `history.db` at any time to wipe it. Both clients share the file.

## Appearance

`/theme` offers 19 built-in palettes, including Irkki High Contrast, Everforest Dark, Rosé Pine Dawn, and **Terminal** (below). It also imports Ghostty theme files (up to 20 custom themes, 64 KiB each). Nickname colors switch on and off separately for chat and the nicklist. Rank headings keep their colors either way.

Irkki uses the theme background by default. Enable **Use terminal background** in **Appearance** for transparency or wallpaper. Font and opacity belong to your terminal emulator.

The **Terminal** theme uses your terminal's own colors. When Irkki starts it asks the terminal for its foreground, background and 16 palette colors (the standard OSC 10, 11 and 4 queries, which Ghostty, kitty, iTerm2, GNOME Terminal and other VTE terminals, Konsole and PuTTY can answer) and builds the theme from them. The background is left to the terminal, so transparency stays. Colors are read once at startup, so restart Irkki after changing the terminal's color scheme. If the terminal doesn't answer, for example inside some multiplexers, the theme falls back to Irkki's stock colors and says so. Set `IRKKI_NO_TERMQUERY=1` to skip the query. The graphical client doesn't have this theme.

The terminal starts in **Classic WeeChat/irssi look** with a 19-column buffer list and a 16-column nicklist in channels. Click the nick count in the topic bar or press `Ctrl+U` to toggle members. The last two rows hold the activity bar and input. For example, `[09:10] [3:libera/#go] [Act: 5!alice,4,7]` marks a highlight in buffer 5 and unread traffic in 4 and 7. Click the activity number, use `/go 5` or press `Alt+5` to jump there.

**Catch up** is off by default and shared with desktop. On desktop type `/catchup filter`. In Classic select **Enable Catch up** in `/settings layout` or set `catch_up = true` in `[theme]` to enable `/catchup` and show the unread buffer count in the status bar. Turning it off leaves activity numbers, the Mentions window and `/saved` available. The star count appears when you have bookmarks.

Use `/catchup filter` to choose channels by network. The choices persist across restarts. In `[theme]`, `catch_up_mode` accepts `"only"` or `"exclude"`. Omitting it includes all buffers. Each entry in `catch_up_channels` stores the connection profile ID and backend buffer name. The picker supplies these values for you.

**Saved buffer layouts** are managed with `/layout`. Each `[[buffer_layouts]]` entry in `config.toml` records the layout name, connection profile IDs, buffer names, pane order, orientation and proportions. It contains no messages or drafts. Reopen a layout manually after connecting. With **Make active split pane larger** enabled, the active share follows focus. The `focus_split` shortcut defaults to `F4` and can be changed in `/keybinds`.

Below 100 columns, Classic shortens timestamps to hours and minutes and caps the buffer list at 16 columns and nicklist at 13. Below 80 columns it hides the nicklist, and below 60 it hides the buffer list too. Use `Ctrl+U` or `Ctrl+B` to reveal a hidden panel temporarily. Widening the terminal restores your usual settings.

Open `/status`, click the clock or choose **Classic status bar** in `/settings layout`. **Classic** shows the clock, destination and activity. **Minimal** drops the clock. **Detailed** adds your nick, observed channel mode flags after the channel name, as in `[3:libera/#go(+nt)]`, member count and measured IRC keepalive latency when available. Choose individual fields and select **Save** to keep them. The destination stays visible. In `[theme]`, the default is `status_fields = "clock,destination,activity"`. Optional fields are `nick`, `modes`, `members` and `latency`.

Clicking the destination or an empty part of the status bar opens the buffer switcher. To stop that, turn off **Click status bar to switch buffers** in `/settings layout` or set `disable_status_switcher = true` in `[theme]`. The clock, activity numbers and other status bar buttons stay clickable. So does the topic, and `Ctrl+P` still opens the switcher.

On desktop, **IRC events** defaults to **Grouped** for runs of two or more joins, parts and quits. **Individual** shows each line. **Hidden** hides all three kinds and keeps mode changes visible. These are desktop preferences (`individual_events` in `[desktop]`). `/events off` hides the lines and `/events on` restores the previous visible mode. A channel’s `/hideevents on` still takes precedence.

The desktop **Quiet** filter is off by default. Enable it with `/quiet` or **Settings → Layout** (`quiet_events`) to skip new membership events from people who have not spoken recently. Existing explicit quiet settings are preserved. Events skipped by the filter never enter scrollback.

Classic groups three or more consecutive joins, parts and quits into one line. Click the summary to expand it or the first event to collapse it. Enable **Expand event bursts** in `/settings chat` to see each event separately. In `/settings appearance`, turn off **Classic WeeChat/irssi look** for the bordered layout. Saved settings take precedence over defaults. The corresponding TOML options are `expand_events` and `classic_layout` in `[theme]`.

[![The Classic layout, which is the default](screenshots/tui-classic.png)](screenshots/tui-classic.png)

The bordered layout is the alternative.

[![The bordered terminal layout, with boxed panes and members grouped by rank](screenshots/terminal-bordered.png)](screenshots/terminal-bordered.png)

## Shared TOML configuration

The complete file format is shown in [`config.toml.example`](https://github.com/rnocx/irkki/blob/main/config.toml.example). Copy it to Irkki's configuration directory to start from the built-in defaults, then edit the values you need. You can also let Irkki create the file by changing a setting or running `/save`.

`bind_host` sets the local address or interface for connections whose profile does not define `bind_address`. `highlight_keywords` adds words that should mark incoming messages in addition to your nickname. Irkki stores the passwords, API tokens and SSH secrets you ask it to remember in the OS keychain or an encrypted file, and does not store TOTP codes. The one exception is a `password` you [add to a profile yourself](#passwords).

## Other top-level keys

`version` is the file format, currently 1. `credential_store` is `"auto"`, `"keychain"` or `"file"` (see [Connections](connections.md#no-keychain-use-the-encrypted-file)). `ignore_rules` is the list behind `/ignore`, shared by both clients and capped at 100 entries:

```toml
ignore_rules = ["spammer", "*!*@bad.example"]
```

`[theme] notify` is the alert mode that `/notify` sets: `off`, `desktop`, `terminal` or `bell`.

## Profiles

Each `[[profiles]]` block is one connection. The connection editor writes them for you.

| Key | Meaning |
| --- | --- |
| `id`, `name` | Unique ID and display name |
| `backend` | Leave it out for direct IRC, soju and ZNC. Otherwise `"weechat"` or `"injected-api"` |
| `bouncer` | `"soju"` or `"znc"` |
| `address` | `host:port`, or the URL for a relay |
| `nick`, `sasl_user` | Nickname and account name |
| `password` | Plain text, see [Passwords](#passwords) |
| `channels` | Channels to join on connect |
| `reconnect` | Retry after a dropped connection |
| `connect_on_start` | Desktop only, connect at launch |
| `disable_tls`, `ca_file`, `tls_name` | Turn TLS off, trust a private CA (PEM file), or set the server name to verify |
| `tls_pin`, `tls_pin_for` | SHA-256 of one certificate to [trust despite failed checks](connections.md#trusting-a-certificate-that-fails-the-checks), and the route it was pinned for. Leave `tls_pin_for` out when writing a pin by hand |
| `bind_address` | Local address or interface to connect from |
| `ssh_host`, `ssh_port` | Connect through an [SSH tunnel](connections.md#ssh-tunnels) |
| `ssh_auth`, `ssh_key`, `ssh_known_hosts` | `"agent"`, `"key"` or `"password"`, the key file, and the known-hosts file |
| `remember_password`, `remember_ssh` | Set when a secret is saved in the keychain or encrypted file |

`parent_id`, `network_id` and `account_name` are filled in by Irkki.

## Saved buffer layout keys

Each `[[buffer_layouts]]` block is one layout saved from `/layout`.

| Key | Meaning |
| --- | --- |
| `name` | Name shown in the layout manager |
| `profile`, `buffer` | Profile ID and buffer name of the active conversation, which gets focus |
| `other_profile`, `other_buffer` | The other pane. Leave both out for a single buffer |
| `horizontal` | `true` stacks the panes, `false` puts them side by side |
| `other_percent` | The share of `other_buffer`, 20 to 80 |
| `active_second` | `true` puts `buffer` in the bottom or right position |

## Desktop settings

The desktop client keeps its own choices in a `[desktop]` table, so the terminal client, which rewrites `[theme]`, never drops them. Change them in **Settings**, or edit the file: the desktop client checks `config.toml` every few seconds and applies a hand edit without a restart (theme and colours, the `[desktop]` keys, highlight words, ignore rules, typing, quiet events, Catch up and the key bindings file; `[sharing]` is read when used). Profiles, history logging and the credential store are read at start, so changing those takes a restart. A file with a syntax error is ignored with a notice, and the running settings stay as they are. `/config` opens the file in your default editor, and `/config path` prints where it is.

```toml
[desktop]
font = "JetBrains Mono"        # a bundled font (JetBrains Mono, Iosevka Term, Fira Code, Cascadia Code) or "Custom: name"
font_file = "/path/to/font.ttf" # a TTF or OTF file chosen with Choose font file…
font_size = 14                 # 10 to 24; scales the whole interface
hide_link_previews = false     # true removes the preview button from links
plain_chat = false             # true draws IRC colour and style codes as plain text
individual_events = false      # true lists every join, part and quit instead of folding runs
quiet_events = false           # true keeps membership lines to people who spoke in the last 5 minutes
scrollback_lines = 10000       # lines kept per buffer, 100 to 100000 (unset means 10000)
sidebar_width = 216            # dp at font_size 14; drag the divider to change it
nicklist_width = 176
sidebar_tabs = false           # true opens one network's buffers at a time
hide_mentions_row = false      # true hides the Mentions row above the networks
hide_catchup_row = false
hide_saved_row = false
hide_scripts_row = false       # script window rows
hide_irkki_row = false         # true hides the Irkki window, which keeps /remote output
merge_irkki = false            # true shows relay hosts' Irkki windows in it
show_numbers = false           # true numbers the buffers in the sidebar
hide_timestamps = false        # true removes the time column
compact_input = false          # true swaps the rounded message box for a one-line prompt and status line
flat_nicklist = false          # true lists members without the rank headings
plain_nicklist = false         # true draws nicklist names in the text colour
flat_network_list = false      # true lists bouncer and relay networks level with their connection
adaptive_palette = false       # true takes the theme colours from the wallpaper
adaptive_image = ""            # an image to use instead of the desktop wallpaper
```

`font_size` is the size of the transcript, and everything else follows it in proportion: the sidebar, nicklist, input, dialogs and menus, their spacing and icons, the side panel widths and the smallest size of the window (640 × 400 at 14 and below, larger above it). Change it under **Settings → Appearance** or in the file; it applies at once. A value outside 10 to 24 is clamped, and removing the key goes back to 14.

`scrollback_lines` is how many lines each buffer keeps in memory (the old fixed limit was 1,000). Set it in **Settings → Layout** or in the file; it applies at once, and lowering it drops the oldest lines of open buffers immediately. A value outside 100 to 100000 is clamped. Memory grows with it, roughly in proportion to the lines kept across all buffers (see [benchmark.md](https://github.com/rnocx/irkki/blob/main/docs/benchmark.md#scrollback-measurements)). Bookmarks, search jumps and selections that point at a line that has been trimmed away are dropped or report that the line is no longer in scrollback. The terminal client keeps its own fixed limit of 1,000 lines per buffer and ignores this key; the on-disk history (`[history]`) is not affected.

Keys that are false or empty are left out of the file. The theme name, `hide_buffers`, `hide_nicks`, `hide_events`, nickname colouring, alerts, Catch up and typing indicators are the shared `[theme]` keys, so both clients stay in step. The desktop client has no window opacity setting, because Gio windows cannot be translucent; `adaptive_palette` colours the opaque window from the wallpaper instead. Key bindings live in `desktop-keybindings.json` (see [Files](#files)).

## Sharing hosts

Uploads and encrypted pastes go to a default host that you can change. Open **Settings** and pick **Sharing** in the desktop client, or **File sharing** in the terminal client (`/settings sharing`). Both write the `[sharing]` table of `config.toml`, so you can also edit the file by hand:

```toml
[sharing]
upload_service = "Litterbox"
jirafeau_server = "https://files.example.org"
litterbox_server = "https://litter.example.org"
privatebin_server = "https://paste.example.org"
```

`upload_service` is `Jirafeau` or `Litterbox`. A blank value, or a missing key, means the built-in default: Jirafeau at `https://files.nixsec.se`, the official Litterbox at `https://litterbox.catbox.moe`, and PrivateBin at `https://privatebin.net`. Every host must start with `https://`. For Litterbox you can give just the site address, and Irkki adds the standard `/resources/internals/api.php` path. A full API URL works too.

Irkki reads the file each time you open an upload or paste dialog, so a hand edit applies without a restart. The dialogs start from these values, and a host you type there applies to that one send only. The desktop client used to remember the last host you typed. It still uses that old value until you set one here.

## Key bindings

`/keybinds` edits every binding. Separate alternatives with commas, like `Ctrl+P, F3`, and leave a field blank to disable an action. The defaults appear in the [README](https://github.com/rnocx/irkki/blob/main/README.md#first-five-minutes) and the [usage guide](usage.md#navigation).

## Classic and desktop script controls

Use `/script settings` to show or hide script status items and assign F7, F8
or F9 to Events or a loaded Lua command. Each key has one assignment. Built-in
key bindings take priority. The top-level `hide_script_status` flag defaults to
false. The `script_keys` table maps `events` or a script name and its command
to a key or `off`. For example, place these lines above the first TOML section.

```toml
hide_script_status = false
script_keys = { events = "F8", "hello /hello" = "F7" }
```

## Layout

`/width buffers 25` and `/width nicks 18` set the sidebar widths, from 10 to 60 columns. Irkki remembers widths and visibility. **Number buffers** in the same dialog, or `/numbers on`, shows each buffer's number in the sidebar.

## Files

Irkki keeps its files in an `irkki` folder under Go's `os.UserConfigDir()`. That's `~/Library/Application Support/irkki/` on macOS, `~/.config/irkki/` (or `$XDG_CONFIG_HOME/irkki/`) on Linux and `%AppData%\irkki\` on Windows.

| File | Contents |
| --- | --- |
| `config.toml` | Profiles, settings and saved layouts |
| `state.toml` | Buffer order, closed, hidden, muted and quiet buffers, and read positions |
| `credentials.enc` | Saved secrets, encrypted, when the keychain isn't used |
| `terminal-keybindings.json` | Custom key bindings for the terminal client |
| `desktop-keybindings.json` | Custom key bindings for the desktop client |
| `history.db` | Searchable log of chat lines from direct IRC networks (SQLite). See [Chat history](#chat-history) |
| `playback.json` | The newest line seen on each ZNC network |
| `scripts/` | Lua scripts, their data, logs and approvals. See [scripting](scripting.md#where-scripts-live) |
| `otr/` | Encryption keys and trust. See [OTR](otr.md#storage-and-scope) |
| `debug.log` | Written only while `/debug` is on |
| `crash.log` | The desktop client's last crash report |

On Unix, `config.toml`, `history.db`, `debug.log` and `crash.log` are written with mode `0600`. Existing `connections.json` and `terminal-appearance.json` files are read as a fallback, and new writes use `config.toml`.

`state.toml` holds what Irkki remembers as you use it, so `config.toml` only holds settings. You never need to edit it by hand, and deleting it only resets those things. A `config.toml` written by an older version that still holds this state is read as before and cleaned up the next time Irkki saves.

The shared file is ordinary TOML, for example:

```toml
version = 1
bind_host = "192.0.2.10"
highlight_keywords = ["release", "incident"]

[theme]
name = "Irkki"
show_typing = true
split_horizontal = false
split_ratio = 50

[[profiles]]
id = "libera"
name = "Libera"
address = "irc.libera.chat:6697"
nick = "irkki"
reconnect = true
# connect_on_start = true   # desktop client only: connect this profile at launch
```

`connect_on_start` is set with **Connect when Irkki starts** in the desktop Connections window. The terminal client ignores it. The desktop client saves profile edits as you make them (see [Connections](connections.md#the-desktop-connections-window)), but reads profiles from `config.toml` only at start, so quit Irkki before editing them by hand.

### Passwords

**Use the OS keychain or the encrypted file.** Tick the save-password box in the connection editor and Irkki stores it in the system keychain, or in `credentials.enc` when no keychain is available (`credential_store` picks one). Nothing readable ends up on disk, and the password never appears in `config.toml`.

If you would rather keep it in the file, add a `password` to the profile:

```toml
[[profiles]]
id = "libera"
name = "Libera"
address = "irc.libera.chat:6697"
sasl_user = "irkki"
password = "correct horse battery staple"
```

It is plain text. Anyone who can read `config.toml`, or a backup or sync copy of it, can read the password, so keep the file private (Irkki writes it with mode `0600` on Unix) and out of version control. Irkki uses it for the account password, the relay password or the Injected API token whenever you connect without typing one. A password you type, or one saved from the editor, takes priority. The connection editor never fills the field in or changes it, so the value is only ever edited in the file. The desktop client picks up the change on the next connect, and the terminal client the next time it reads the file.

### Nick style

Three keys in `[theme]` change how a name reads in chat:

```toml
[theme]
nick_prefix = "<"
nick_suffix = ">"
show_modes = true
```

`nick_prefix` and `nick_suffix` wrap the name, up to four characters each. `show_modes` puts the person's highest status symbol first, so an owner reads `<~alex>` and an operator `<@alex>`. `show_modes` is also a checkbox in **Settings → Layout** on desktop, next to two **Around the nick** fields for the prefix and suffix, and in the terminal client's appearance form, and they stay in step. The terminal client uses `<nick>` brackets when neither prefix nor suffix is set, so `show_modes` alone gives `<@alex>` there. The desktop client shows a bare nick in that case, so set `nick_prefix = "<"` and `nick_suffix = ">"` there for brackets. In the terminal client a muted buffer also shows `· muted` after its name in the buffer list, and the key changes apply after a restart.

The terminal client reads `config.toml` when it starts, so close it before editing by hand. The desktop client applies most edits while it runs (see [Desktop settings](#desktop-settings)). Either client refuses to start on a file with a syntax error and says why.

The terminal client writes the complete configuration with `/save`, and it also saves settings and connection changes as you make them. The desktop client saves each change too, so its `/save` only says that everything is saved. Both use the same profiles, theme and highlight settings.
