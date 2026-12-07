# Configuration

Everything lives behind `F2` or `/settings`. The terminal client opens one screen with the sections down the left (Appearance, Chat, Layout, Notifications, Keyboard shortcuts, Connections, File sharing, History) and the chosen section's settings on the right. Move through the sections with the arrow keys, press Right or Enter to change a setting, and Esc steps back out. Toggles take effect as you change them, and Irkki writes the config file once when you close the screen.

Jump to a section with `/settings chat`, `/settings layout` and so on. The older menu with a separate dialog per section is still there as `/settings classic`.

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

In terminal appearance settings, turn off **Use terminal background** to use the selected palette’s background. This is useful when the palette and your terminal use different light or dark backgrounds.

The **Terminal** theme uses your terminal's own colors. When Irkki starts it asks the terminal for its foreground, background and 16 palette colors (the standard OSC 10, 11 and 4 queries, which Ghostty, kitty, iTerm2, GNOME Terminal and other VTE terminals, Konsole and PuTTY can answer) and builds the theme from them. The background is left to the terminal, so transparency stays. Colors are read once at startup, so restart Irkki after changing the terminal's color scheme. If the terminal doesn't answer, for example inside some multiplexers, the theme falls back to Irkki's stock colors and says so. Set `IRKKI_NO_TERMQUERY=1` to skip the query. The graphical client doesn't have this theme.

By default Irkki uses your terminal's own background, so wallpaper and transparency show through. Untick **Use terminal background** to use the theme's background instead. Font and opacity belong to your terminal emulator.

Tick **Classic WeeChat/irssi look** for a flatter layout in the terminal UI: borderless panes divided by `│`, a topic bar above the chat, a flat numbered buffer list, a nicklist without headings, `HH:MM:SS  nick │ text` chat lines with a right-aligned nick column, an infobar like `[09:10] [me] [3:libera/#go] [Act: 1!,4,5!,7]` (the numbers match `/go N` and `Alt+N` / `Option+N`, and `!` marks highlights) and a one-row input. It applies immediately, needs no restart and can be switched off again. The setting is `classic_layout` in `[theme]`. It's off by default, and the graphical client ignores it.

![Classic layout](screenshots/tui-classic.svg)

## Shared TOML configuration

The complete file format is shown in [`config.toml.example`](../config.toml.example). Copy it to Irkki's configuration directory to start from the built-in defaults, then edit the values you need. You can also let Irkki create the file by changing a setting or running `/save`.

`bind_host` sets the local address or interface for connections whose profile does not define `bind_address`. `highlight_keywords` adds words that should mark incoming messages in addition to your nickname. Profile passwords, API tokens, TOTP codes, and SSH secrets are stored in the operating system's credential store, not in TOML.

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

`/keybinds` edits every binding. Separate alternatives with commas, like `Ctrl+P, F3`, and leave a field blank to disable an action. The defaults appear in the [README](../README.md#first-five-minutes) and the [usage guide](usage.md#navigation).

## Layout

`/width buffers 25` and `/width nicks 18` set the sidebar widths, from 10 to 60 columns. Irkki remembers widths and visibility. **Number buffers** in the same dialog, or `/numbers on`, shows each buffer's number in the sidebar.

## Files

Irkki keeps its files in a `irkki` folder under Go's `os.UserConfigDir()`. That's `~/Library/Application Support/irkki/` on macOS, `~/.config/irkki/` (or `$XDG_CONFIG_HOME`) on Linux and `%AppData%\irkki\` on Windows.

| File | Contents |
| --- | --- |
| `config.toml` | Profiles, bind host, highlight keywords, theme/layout choices, buffer order, closed buffers, and read markers |
| `terminal-keybindings.json` | Custom key bindings |
| `history.db` | Searchable log of chat lines from direct IRC networks (SQLite, mode `0600`). See [Chat history](#chat-history) |

Writes are atomic and, on Unix, use mode `0600`. Passwords, API tokens, TOTP codes, and SSH secrets never touch disk. Chat lines are saved to `history.db` unless you turn that off. Existing `connections.json` and `terminal-appearance.json` files are read as a compatibility fallback; new writes use `config.toml`.

What Irkki remembers as you use it (buffer order, closed, hidden, muted and quiet buffers, and read positions) is kept apart in `state.toml` beside this file, so `config.toml` only holds settings. Nothing in `state.toml` needs editing by hand, and deleting it only resets those. A `config.toml` written by an older version that still holds this state is read as before and cleaned up the next time Irkki saves.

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
backend = "irc"
address = "irc.libera.chat:6697"
nick = "irkki"
reconnect = true
```

### Passwords

**Use the OS keychain or the encrypted vault.** Tick *Remember password* in the connection editor and Irkki stores it in the system keychain, or in the encrypted vault file when no keychain is available (`credential_store` picks one). Nothing readable ends up on disk, and the password never appears in `config.toml`.

If you would rather keep it in the file, add a `password` to the profile:

```toml
[[profiles]]
id = "libera"
name = "Libera"
address = "irc.libera.chat:6697"
sasl_user = "irkki"
password = "correct horse battery staple"
```

It is plain text. Anyone who can read `config.toml`, or a backup or sync copy of it, can read the password, so keep the file private (Irkki writes it with mode `0600` on Unix) and out of version control. Irkki uses it for the account password, the relay password or the Injected API token whenever you connect without typing one. A password you type, or one saved with *Remember password*, takes priority. The connection editor never fills the field in or changes it, so the value is only ever edited in the file. The desktop client picks up the change on the next connect, and the terminal client the next time it reads the file.

### Nick style

Two keys in `[theme]` change how a name reads in chat, and they live in the file only, with no settings field:

```toml
[theme]
nick_prefix = "<"
nick_suffix = ">"
show_modes = true
```

`nick_prefix` and `nick_suffix` wrap the name, up to four characters each. `show_modes` puts the person's highest status symbol first, so an owner reads `<~alex>` and an operator `<@alex>`. `show_modes` is also a checkbox under Chat in the desktop settings and in the terminal client's appearance form, and they stay in step. The terminal client keeps its usual `<nick>` brackets when neither prefix nor suffix is set, so `show_modes` alone gives `<@alex>` there and `@alex` in the desktop client. In the terminal client a muted buffer also shows `· muted` after its name in the buffer list, and the key changes apply after a restart.

Click the cogwheel and choose **Open config file** to edit `config.toml` in your text editor. The desktop client checks the file every couple of seconds and applies a saved change to highlight words, the nick style and the theme without a restart. A file with a syntax error is ignored until it parses again, and a notice appears in the status line. Connections are read at startup, so changes to `[[profiles]]` need a restart.

The terminal client writes the complete configuration with `/save` (the desktop client has it too); settings and connection changes are also saved automatically. The desktop client uses the same profiles, theme, and highlight settings.
