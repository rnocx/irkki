# Desktop client parity: Fyne (86d7035) and Gio

The desktop client moved from Fyne to [Gio](https://gioui.org). This table compares every user-facing piece of the old client (`git show 86d7035:internal/ui/<file>`) with `internal/gioui` and `internal/session`. It was written from the Fyne sources and checked against the Gio code and tests.

Status: **Done** works like the old client or better. **Partial** works with a stated difference. **Missing** has no Gio counterpart yet. **n/a** cannot exist with Gio or does not apply.

## Intentional differences

**The sidebar lists only networks that are in use.** Fyne showed every saved profile, connected or not. Gio shows a network only while it is connected, connecting, or waiting to reconnect after an unexpected drop, plus the bouncer networks and relay servers under a live connection. Saved profiles that are offline live in the Connections dialog (`Ctrl+N`), which shows each one's state (connected, connecting, reconnecting, offline) and connects it.

- A network leaves the sidebar when you `/disconnect`, close its Server buffer (`Ctrl+W`), or disconnect it in the Connections dialog, and when a connection ends with reconnect switched off. A dropped connection with reconnect on keeps its row, with a yellow status dot, until the retry succeeds or you disconnect.
- Its buffers are not deleted. Transcripts, closed/hidden flags and the saved order stay in memory and in `config.toml`, and everything is back when the network connects again. While it is gone, `Ctrl+Up/Down`, the buffer switcher and `Ctrl+K` skip its buffers. Mentions, Catch up and `/search` still read them.
- If the selected buffer belonged to the network that left, the window moves to the next listed network's Server buffer, or to Mentions when none is left.
- A bouncer child you disconnect leaves the sidebar and stays off until its parent connects again. Disconnecting a relay group disconnects the relay.
- With nothing connected the sidebar shows a hint, and the window opens the Connections dialog at start, because the Gio client does not connect saved profiles by itself.

## Gaps, by user impact


1. ~~Connection form lacks SSH tunnel, custom CA and TLS server name~~ (Done). The connection dialog has an SSH & TLS tab: SSH host, port, authentication, key file, secret (optionally saved in the credential store), known hosts, trusted CA file, TLS server name, bind address and a Test tunnel button. Everything goes through `core.Transport`, like the terminal client.
2. ~~IRC colours and styles are stripped~~ (Done). Bold, italic, underline, strike-through, reverse, mIRC colours (`^C`), hex colours (`^D`) and reset are drawn, through the shared `internal/appearance` parser. A line with codes is laid out word by word, so it cannot be selected by character (whole-line selection and copy work, and copy leaves the codes out). Bold is drawn by double-striking and italic by shearing, because the bundled fonts ship Regular only. Settings, Layout can switch it off (`plain_chat` in `[desktop]`).
3. ~~Join/part/quit grouping and "quiet" mode~~ (Done). Runs of two or more join, part and quit lines fold into one row ("3 joins · 1 part"); click it to open the run. A run never crosses a chat line, a highlight, a day change or the New messages marker. `/events [on|off|grouped|individual|hidden|expand|collapse]` and Settings, Layout choose the mode; `/quiet` limits the lines to people who spoke in the last five minutes (the roster stays right). Stored as `individual_events` and `quiet_events` in `[desktop]`.
4. ~~Draft recovery~~ (Done). Each buffer keeps its unsent text across buffer switches. A chat line submitted while its network is down stays in the input ("Draft kept · nothing sent"). Once the network is back, Enter does not send a held draft; the buffer shows an "Unsent draft" bar with Send and Keep editing. Not ported: the per-channel "missed lines" recovery tracking that Fyne ran next to it.
5. **Unified/tab sidebar and panel toggles for the Mentions and Scripts rows** (Missing). Resizable panels are done: drag the divider next to the sidebar or nicklist (double-click restores the default); widths are saved in `[desktop]` (`sidebar_width`, `nicklist_width`, dp). A narrow window squeezes the panels, not the transcript (it keeps 280 dp, and 460 dp while the panels can give it), with the same rules as Fyne's `panelLayout`, and never overwrites the saved width. `Ctrl+B` and `Ctrl+U` still hide the panels.
6. **Appearance extras** (Partial). Done: Ghostty theme import (Settings, Appearance, "Import theme file…", up to 20, saved in `[theme]` like the terminal client) and a custom font file (TTF or OTF, up to 10 MiB, saved as `font_file` in `[desktop]`). Not possible with Gio: window opacity (Gio windows cannot be translucent) and the wallpaper-adaptive theme, which Fyne tied to window opacity. Not ported: reading the desktop wallpaper into a palette.
7. ~~Sharing settings tab~~ (Done). Settings, Sharing holds the default upload service and the Jirafeau, Litterbox and PrivateBin servers, validated with `core.ValidateSharing` and saved to `[sharing]`.
8. ~~Right-click menus~~ (Done). `widget.Clickable` answers only the primary button, so a pointer handler laid over the widget (with `pointer.PassOp`, so left clicks still reach the Clickable) reads `pointer.ButtonSecondary`. Right-click opens a menu at the pointer on: a nickname (transcript and member list), a buffer row (mark read, mute, hide join/part, move, hide, leave), a network header (reconnect, disconnect, status, settings) and a chat line (copy, save, message, search, open link). Left click is unchanged, including the nickname menu.
9. **Native menu bar** (n/a, not possible). Gio has no menu API on any platform. Everything the Fyne menus held is reachable through keys, slash commands, Settings (`F2`) and the right-click menus.
10. **Drag and drop of files to upload** (n/a). Gio v0.10.3 and `gioui.org/x` have no file-drop support on any platform: `io/transfer` carries data inside the window only, and the Wayland code only implements drag sources. Uploads go through the attach button and `/share`.
11. **Window icon at run time** (n/a). Gio has no API for it; see [Packaging](#packaging).

## Files in `internal/ui`

| Fyne file | Feature | Gio | Notes |
| --- | --- | --- | --- |
| adaptive.go | Wallpaper-adaptive palette | Missing | |
| appearance.go | Opacity, theme preview | Partial | Theme switching and import work (Settings, Appearance). Opacity is not possible. |
| bouncer.go | soju/ZNC network discovery and children | Done | `internal/session/bouncer.go`. |
| buffer_flags.go | Mute and hide-events per buffer | Done | `/mute`, `/hideevents`. |
| buffers.go | Buffer order, hide, close, manage | Partial | `/move`, `/hide`, `/close`, `/buffer` menu and a right-click menu. No drag to reorder. |
| catchup.go | Catch up settings and `/catchup filter` | Done | Same shared `[theme]` keys. |
| channel_browser.go | `/list` browser | Done | New: `internal/session/list.go`, `browser.go`. Search, min users, sort, hide joined, click to join. |
| chat.go | Transcript, timestamps, nick column, link chips | Partial | Timestamps always on. IRC formatting is drawn (Settings, Layout turns it off). Link open/preview chips done. |
| client.go, transport.go, relay_client.go | Client interface, transports | Done | `internal/session`. |
| close_network.go | Close a network | Done | Right-click the network header, or `/disconnect`; delete the profile in the connection dialog. |
| commands.go | Command dispatch | Done | See the command table. |
| config_file.go | Open config file, settings menu | Missing | Needs the native menu bar (gap 9). Edit `config.toml` by hand. |
| connection_state.go | Status line | Done | Footer shows status and script status items. |
| connections.go, network_dialog.go | Connection and profile editor | Done | SSH & TLS tab, TOTP prompt, vault, soju/ZNC/relay/Injected kinds done. |
| crash.go | Crash report on next start | Done | |
| credentials.go, vault.go | Keychain and encrypted file | Done | `/vault lock|unlock`, prompt on start. |
| desktop_style.go, theme.go, fonts.go | Theme, fonts | Done | Bundled themes and fonts, size, theme import, custom font file. |
| diagnostics.go | `/netstatus` pages, ping graph | Partial | Text overview, latency summary and sparkline, capabilities, events, copyable report. No pages, picker or graph widget. |
| event_groups.go | Grouped join/part/quit | Done | `internal/gioui/events.go`. |
| filtering.go | Ignore rules | Done | `/ignore`, `/unignore`, settings dialog, nick menu. |
| formatting.go | mIRC formatting | Done | `internal/gioui/formatting.go`. |
| history_search.go | `/search` over the saved log | Done | Overlay with `from:`, `in:`, `net:`. |
| injected_networks.go | Injected groups | Done | Session layer. |
| input.go, send_chat.go | Input, completion, history, paste guard | Done | Tab completion, input history, paste review, upload review. |
| keybindings.go | Key binding editor | Done | New: `/keybinds`, Settings, Layout. Stored in `desktop-keybindings.json`. |
| mentions_buffer.go | Mentions pane, panes in the list | Done | Mentions, Saved, Catch up and script windows are sidebar rows. Closing a pane row is not supported. |
| navigation.go, unified_navigation.go | Next/previous, jump, unread | Done | |
| nick_groups.go | Group nicklist by rank | Done | Always grouped. No toggle. |
| nick_style.go | `nick_prefix`, `nick_suffix`, `show_modes` | Missing | |
| otr.go, padlock.go | OTR padlocks and controls | Done | libotr builds. |
| panels.go, resize.go, workspace.go | Panels, dividers, workspace | Done | `internal/gioui/panels.go`: drag dividers, saved widths, narrow-window clamp. |
| presence.go | MONITOR presence | Done | Session layer. |
| previews.go | Link previews | Done | |
| privatebin.go, sharing.go | PrivateBin and uploads | Done | |
| profile_repository.go | Profile storage | Done | `internal/core`. |
| recovery.go | Draft recovery | Partial | `internal/gioui/draft.go`. Drafts and the review bar; no missed-line tracking. |
| relay.go | WeeChat relay and Injected | Done | Including script message filtering (new). |
| review_pane.go | Unread, Mentions, Saved, Search review | Done | Unread and Mentions in Catch up; Saved view new; Search is the overlay. No "back to results" button. |
| row_selection.go, transcript_selection.go | Row and text selection | Done | Per-row text selection, multi-row line selection, Ctrl+C, right-click menu on a line. |
| script_tools.go, scripts.go | Scripts studio, hooks, key bindings | Done | Local, Browse, Editor, Events, Settings tabs; script commands; status items. |
| scriptwin.go | Script windows | Done | New, with buttons. |
| settings.go, sharing_settings.go | Settings dialog | Partial | Appearance, Layout, Notifications, Sharing, History. Highlight words and ignores, key bindings, Catch up channels are dialogs. No timestamps toggle. |
| soju_networks.go | soju network list | Done | |
| timeline.go | Read markers, history | Done | Session layer. |
| tools.go | Channel tools (`/op`, `/kick`, `/ctcp`) | Done | Also in the nickname menu. |
| transcript_cache.go | Row cache | n/a | Gio draws only visible rows. |
| typing.go | Typing indicators | Done | |
| unified_sidebar.go | Unified sidebar | Missing | One sidebar layout (gap 5). |
| user_info.go | User info | Done | `/userinfo`, nickname menu. |
| view_menu.go | View menu | n/a | See gap 9. |
| window.go | Window, shortcuts, title | Partial | No unread count in the title. |

## Keys (README table and `internal/keybind`)

| Action | Fyne | Gio | Notes |
| --- | --- | --- | --- |
| Connections (`Ctrl+N`, `Ctrl+Shift+C`) | yes | Done | Configurable. |
| Switch buffer (`Ctrl+P`) | yes | Done | Configurable. |
| Find (`Ctrl+F`) | yes | Done | Configurable. |
| Next unread (`Ctrl+K`) | yes | Done | Configurable. |
| Previous / next buffer (`Ctrl+Up`, `Ctrl+Down`) | yes | Done | Configurable. `Alt+Left`, `Alt+Right`, `F5`, `F6` also work, fixed. |
| Mentions view (`Ctrl+Shift+M`) | yes | Done | Configurable. |
| Toggle buffers / nicklist (`Ctrl+B`, `Ctrl+U`) | yes | Done | Configurable. |
| Close buffer (`Ctrl+W`) | yes | Done | Configurable. |
| Settings (`F2`) | yes | Done | Configurable. |
| Buffer 1 to 9 (`Alt+1`..`9`) | yes | Done | Configurable. |
| `Super` / `Cmd` variants | yes | Partial | Mapped to Gio's Super (Linux, Windows) and Command (macOS). Not run on macOS. |
| `Ctrl+G` / `Ctrl+Y` next unread / next mention | terminal | Done | Fixed in Gio, like the terminal keys. |
| `Ctrl+Q`, `F4`, `Page Up` select, `Esc` digit, `last`, `nick_actions` | terminal | n/a | Not in the desktop defaults. The window close button quits. |
| Copy selected lines (`Ctrl+C`) | yes | Done | Cmd on macOS. |
| Copy the whole buffer (`Ctrl+Shift+L`) | no | Done | Gio only. It was `Ctrl+Shift+C` until that became the Connections default. |

## Commands flagged GUI or Both in `internal/command`

Done: `/join /part /query /msg /me /version /nick /whois /userinfo /topic /clear /help /mentions /share /paste /list /buffer /hide /close /move /ignore /unignore /events /script /catchup /saved /find /search /typing /notify /mute /hideevents /cap /history /networks /reconnect /settings /keybinds /save /op /deop /voice /devoice /kick /ban /unban /ctcp /quiet`.

Partial: `/netstatus` (text, see above); `/save` tells you everything is saved already.

Missing: none.

## Settings sections and dialogs

| Fyne | Gio |
| --- | --- |
| Appearance: theme, import, custom font, size, opacity, wallpaper | Theme, import, bundled and custom fonts, size. Opacity and wallpaper cannot be done (see gap 6). |
| Chat: sidebar mode, rows, Catch up channels, nick grouping and colours, ignores, event mode, quiet, status symbols, typing, highlight words, alerts, timestamps | Sidebar, nicklist, event grouping, quiet events, IRC formatting and colour toggles, typing, previews, alerts mode (Notifications tab), Catch up channels, highlight words and ignores (dialog). Rest missing. |
| Sharing | Done (Sharing tab). |
| Keybindings | Done (dialog). |
| History | Done (History tab, shared `[history]` key). |
| Dialogs: connect, vault unlock, TOTP, paste review, upload review, OTR verify, crash report, Catch up filter, channel browser, diagnostics, user info, nick menu, buffer manager, scripts studio, install review, key bindings | All present. The connect dialog has the SSH and TLS options on its own tab. |

## Packaging

| Platform | Icon source | Notes |
| --- | --- | --- |
| Linux | Desktop entry plus `hicolor` icons, `StartupWMClass=local.irkki.irc` (matches `app.ID`; Gio sets the X11 class and the Wayland app id from it) | `scripts/install.sh` and `scripts/build-appimage.sh`. Checked by running `install.sh` into a temporary prefix. |
| macOS | `packaging/irkki.icns` in `Irkki.app` | `scripts/install.sh`, used by `release.yml`. Not run here. |
| Windows | `cmd/irkki/rsrc_windows_amd64.syso`, generated from `packaging/irkki.ico` by `go generate ./cmd/irkki` | Linked into every Windows build, including the terminal-only one. Checked by cross-building and looking for the resource strings. Not run on Windows. |
