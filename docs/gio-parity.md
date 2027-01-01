# Desktop client parity: Fyne (86d7035) and Gio

The desktop client moved from Fyne to [Gio](https://gioui.org). This table compares every user-facing piece of the old client (`git show 86d7035:internal/ui/<file>`) with `internal/gioui` and `internal/session`. It was written from the Fyne sources and checked against the Gio code and tests.

Status: **Done** works like the old client or better. **Partial** works with a stated difference. **Missing** has no Gio counterpart yet. **n/a** cannot exist with Gio or does not apply.

## Intentional differences

**The sidebar lists only networks that are in use.** Fyne showed every saved profile, connected or not. Gio shows a network only while it is connected, connecting, or waiting to reconnect after an unexpected drop, plus the bouncer networks and relay servers under a live connection. Saved profiles that are offline live in the Connections window (`Ctrl+N`), a two-pane list and editor that shows each profile's state (online, connecting, retrying, paused, offline), edits it as you type, and connects it.

- A network leaves the sidebar when you `/disconnect`, close its Server buffer (`Ctrl+W`), or disconnect it in the Connections window, and when a connection ends with reconnect switched off. Closing the Server buffer of a network under an Injected account takes only that network out of the sidebar, without disconnecting it. A dropped connection with reconnect on keeps its row, with a yellow status dot, until the retry succeeds or you disconnect.
- Its buffers are not deleted. Transcripts, closed/hidden flags and the saved order stay in memory and in `state.toml`, and everything is back when the network connects again. While it is gone, `Ctrl+Up/Down`, the buffer switcher and `Ctrl+K` skip its buffers. Mentions, Catch up and `/search` still read them.
- If the selected buffer belonged to the network that left, the window moves to the next listed network's Server buffer, or to Mentions when none is left.
- A bouncer child you disconnect leaves the sidebar and stays off until its parent connects again. Disconnecting a relay group disconnects the relay.
- With nothing connected the sidebar shows a hint. Saved profiles do not connect by themselves unless you turn on **Connect when Irkki starts** for them (`connect_on_start`, new in Gio; the Fyne client had no such option). The window opens Connections at start only when no profile does.
- *Connections window.* Fyne's form had Save and Cancel buttons. Gio's has none: edits save as you type (600 ms after the last change, never while a value is invalid), a new profile is saved once it has a name and server, and a connected profile keeps running on its old settings until it connects again.

**Smaller differences that are on purpose.**

- *Nick brackets.* Fyne drew `<nick>` when `nick_prefix` and `nick_suffix` were empty. Gio draws the bare nick in its own column and takes brackets from the two settings, so `nick_prefix = "<"` and `nick_suffix = ">"` reproduce Fyne. The terminal client keeps its own `<nick>` default.
- *Tabbed sidebar.* Fyne's non-unified mode gave every network its own tab with a separate buffer list. Gio has one sidebar; Settings, Sidebar can open one network's buffers at a time (the others fold to their header, and clicking a header opens that network), which is the same idea without per-network windows. Fyne's "list a connection's networks beside it, not under it" is Settings, Sidebar, "List a connection's networks level with it" (`flat_network_list`); the default keeps them indented under their connection.
- *Scrollback.* Both Fyne and the first Gio builds kept 1,000 lines per buffer. Gio keeps `scrollback_lines` (default 10,000, 100 to 100000; Settings, Layout), applied live and trimming open buffers when lowered. The terminal client is unchanged at 1,000.
- *Timestamps.* Fyne showed `HH:MM` and had no format setting. Gio shows `HH:MM:SS` and can switch the column off; there is no format option because Fyne had none.

## Gaps, by user impact


1. ~~Connection form lacks SSH tunnel, custom CA and TLS server name~~ (Done). The Connections window has an SSH & TLS tab (SSH host, port, authentication, key file, secret optionally saved in the credential store, known hosts, trusted CA file, TLS server name and a Test tunnel button) and an Advanced tab with the bind address. Everything goes through `core.Transport`, like the terminal client.
2. ~~IRC colours and styles are stripped~~ (Done). Bold, italic, underline, strike-through, reverse, mIRC colours (`^C`), hex colours (`^D`) and reset are drawn, through the shared `internal/appearance` parser. A line with codes is laid out word by word, so it cannot be selected by character (whole-line selection and copy work, and copy leaves the codes out). Bold is drawn by double-striking and italic by shearing, because the bundled fonts ship Regular only. Settings, Layout can switch it off (`plain_chat` in `[desktop]`).
3. ~~Join/part/quit grouping and "quiet" mode~~ (Done). Runs of two or more join, part and quit lines fold into one row ("3 joins · 1 part"); click it to open the run. A run never crosses a chat line, a highlight, a day change or the New messages marker. `/events [on|off|grouped|individual|hidden|expand|collapse]` and Settings, Layout choose the mode; `/quiet` limits the lines to people who spoke in the last five minutes (the roster stays right). Stored as `individual_events` and `quiet_events` in `[desktop]`.
4. ~~Draft recovery~~ (Done). Each buffer keeps its unsent text across buffer switches. A chat line submitted while its network is down stays in the input ("Draft kept · nothing sent"). Once the network is back, Enter does not send a held draft; the buffer shows an "Unsent draft" bar with Send and Keep editing. The per-channel missed-line tracking is done too (`internal/session/recovery.go`, the shared `core.Recovery`): a drop marks each buffer's newest line, the chathistory or playback replay after the reconnect is counted against it, and a buffer with no history support, a failed request or no answer within 30 s is flagged as a possible gap. A bar under the header summarises it (Details, Dismiss) and `/netstatus` lists the buffers with Review buttons that jump to the first recovered line. Not tracked: WeeChat Relay networks, whose history the relay owns.
5. ~~Unified/tab sidebar and panel toggles~~ (Done). Settings, Sidebar has "open one network at a time" (`sidebar_tabs`) and switches for the Mentions, Catch up, Saved and script-window rows (`hide_*_row`), all in `[desktop]`. Resizable panels are done: drag the divider next to the sidebar or nicklist (double-click restores the default); widths are saved in `[desktop]` (`sidebar_width`, `nicklist_width`, dp). A narrow window squeezes the panels, not the transcript (it keeps 280 dp, and 460 dp while the panels can give it), with the same rules as Fyne's `panelLayout`, and never overwrites the saved width. `Ctrl+B` and `Ctrl+U` still hide the panels.
6. **Appearance extras** (Done, except opacity). Ghostty theme import (Settings, Appearance, "Import theme file…", up to 20, saved in `[theme]` like the terminal client), a custom font file (TTF or OTF, up to 10 MiB, saved as `font_file` in `[desktop]`) and the wallpaper-adaptive palette (`adaptive_palette`, `adaptive_image`). Fyne made the window translucent so the wallpaper showed through; Gio windows cannot be translucent (n/a), so only the colours are ported: the wallpaper (GNOME gsettings, KDE Plasma, macOS System Events, the Windows desktop setting) or a chosen image is sampled through `internal/wallpaper`, the dominant colour tints a dark background and the most saturated one becomes the accent. It is re-checked every 30 s, picking a theme turns it off, and where the wallpaper cannot be found Settings says so and offers an image file. Window opacity itself is not possible.
7. ~~Sharing settings tab~~ (Done). Settings, Sharing holds the default upload service and the Jirafeau, Litterbox and PrivateBin servers, validated with `core.ValidateSharing` and saved to `[sharing]`.
8. ~~Right-click menus~~ (Done). `widget.Clickable` answers only the primary button, so a pointer handler laid over the widget (with `pointer.PassOp`, so left clicks still reach the Clickable) reads `pointer.ButtonSecondary`. Right-click opens a menu at the pointer on: a nickname (transcript and member list), a buffer row (mark read, mute, hide join/part, move, hide, leave), a network header (reconnect, disconnect, status, settings) and a chat line (copy, save, message, search, open link). Left click is unchanged, including the nickname menu.
9. **Native menu bar** (n/a, not possible). Gio has no menu API on any platform. Everything the Fyne menus held is reachable through keys, slash commands, Settings (`F2`) and the right-click menus.
10. **Drag and drop of files to upload** (n/a). Gio v0.10.3 and `gioui.org/x` have no file-drop support on any platform: `io/transfer` carries data inside the window only, and the Wayland code only implements drag sources. Uploads go through the attach button and `/share`.
11. **Window icon at run time** (n/a). Gio has no API for it; see [Packaging](#packaging).

## Files in `internal/ui`

| Fyne file | Feature | Gio | Notes |
| --- | --- | --- | --- |
| adaptive.go | Wallpaper-adaptive palette | Done | Colours only; no translucent window (gap 6). `internal/gioui/adaptive.go`. |
| appearance.go | Opacity, theme preview | Partial | Theme switching and import work (Settings, Appearance). Opacity is n/a. |
| bouncer.go | soju/ZNC network discovery and children | Done | `internal/session/bouncer.go`. |
| buffer_flags.go | Mute and hide-events per buffer | Done | `/mute`, `/hideevents`. |
| buffers.go | Buffer order, hide, close, manage | Done | `/move`, `/hide`, `/close`, `/buffer` menu, a right-click menu, and drag to reorder within a network (`internal/gioui/reorder.go`), saved through `BufferOrder`. |
| catchup.go | Catch up settings and `/catchup filter` | Done | Same shared `[theme]` keys. |
| channel_browser.go | `/list` browser | Done | New: `internal/session/list.go`, `browser.go`. Search, min users, sort, hide joined, click to join. |
| chat.go | Transcript, timestamps, nick column, link chips | Done | Timestamps can be switched off (Settings, Layout; `HH:MM:SS`, no format option, see the differences above). IRC formatting is drawn (Layout turns it off). Link open/preview chips done. |
| client.go, transport.go, relay_client.go | Client interface, transports | Done | `internal/session`. |
| close_network.go | Close a network | Done | Right-click the network header, or `/disconnect`; delete the profile in the Connections window (it asks first). |
| commands.go | Command dispatch | Done | See the command table. |
| config_file.go | Open config file, settings menu | Done | `/config` opens `config.toml` in the default editor (`/config path` prints it); there is no menu (gap 9). The file is re-read while running (`internal/gioui/configwatch.go`): a 3 s poll compares the content, and our own saves are recognised through `core.OnConfigWrite`, so they never re-apply. Applied live: theme, `[desktop]`, highlight words, ignore rules, typing, quiet events, Catch up, key bindings. Not live: profiles, history, credential store. |
| connection_state.go | Status line | Done | Footer shows status and script status items. |
| connections.go, network_dialog.go | Connection and profile editor | Done | Redesigned as a two-pane window with autosave (see the differences above). SSH & TLS tab, TOTP prompt, vault, soju/ZNC/relay/Injected kinds, duplicate, delete with confirmation, resume retry and disconnect. |
| crash.go | Crash report on next start | Done | |
| credentials.go, vault.go | Keychain and encrypted file | Done | `/vault lock|unlock`, prompt on start. |
| desktop_style.go, theme.go, fonts.go | Theme, fonts | Done | Bundled themes and fonts, size, theme import, custom font file. |
| diagnostics.go | `/netstatus` pages, ping graph | Done | An overlay with Overview, Capabilities, Server log and Report pages, a network picker, connection buttons (Disconnect or Cancel retry, Reconnect, Server, Dismiss notice) and a latency graph drawn with a Gio path. **Cancel retry** pauses the countdown and keeps the network listed (`Network.CancelRetry`); **Resume retry** continues it (`ResumeRetry`); **Disconnect** is separate. `internal/gioui/netstatus.go`. |
| event_groups.go | Grouped join/part/quit | Done | `internal/gioui/events.go`. |
| filtering.go | Ignore rules | Done | `/ignore`, `/unignore`, settings dialog, nick menu. |
| formatting.go | mIRC formatting | Done | `internal/gioui/formatting.go`. |
| history_search.go | `/search` over the saved log | Done | Overlay with `from:`, `in:`, `net:`. |
| injected_networks.go | Injected groups | Done | Session layer. |
| input.go, send_chat.go | Input, completion, history, paste guard | Done | Tab completion, input history, paste review, upload review. |
| keybindings.go | Key binding editor | Done | New: `/keybinds`, Settings, Layout. Stored in `desktop-keybindings.json`. |
| mentions_buffer.go | Mentions pane, panes in the list | Done | Mentions, Saved, Catch up and script windows are sidebar rows. Closing a pane row is not supported. |
| navigation.go, unified_navigation.go | Next/previous, jump, unread | Done | |
| nick_groups.go | Group nicklist by rank | Done | Settings, Layout: "Group the nicklist by rank" and "Colour nicknames in the nicklist" (`flat_nicklist`, `plain_nicklist` in `[desktop]`). Fyne kept these in its own preferences, so they were not migrated. |
| nick_style.go | `nick_prefix`, `nick_suffix`, `show_modes` | Done | Settings, Layout (two fields and a toggle), shared `[theme]` keys. Bare nick when both are empty (see the differences above). |
| otr.go, padlock.go | OTR padlocks and controls | Done | libotr builds. |
| panels.go, resize.go, workspace.go | Panels, dividers, workspace | Done | `internal/gioui/panels.go`: drag dividers, saved widths, narrow-window clamp. |
| presence.go | MONITOR presence | Done | Session layer. |
| previews.go | Link previews | Done | |
| privatebin.go, sharing.go | PrivateBin and uploads | Done | |
| profile_repository.go | Profile storage | Done | `internal/core`. |
| recovery.go | Draft recovery, missed lines | Done | `internal/gioui/draft.go` (drafts, review bar, recovery bar) and `internal/session/recovery.go` (tracking). Relay networks are not tracked. |
| relay.go | WeeChat relay and Injected | Done | Including script message filtering (new). |
| review_pane.go | Unread, Mentions, Saved, Search review | Done | Unread and Mentions in Catch up; Saved view new; Search is the overlay. No "back to results" button. |
| row_selection.go, transcript_selection.go | Row and text selection | Done | Per-row text selection, multi-row line selection, Ctrl+C, right-click menu on a line. |
| script_tools.go, scripts.go | Scripts studio, hooks, key bindings | Done | Local, Browse, Editor, Events, Settings tabs; script commands; status items. |
| scriptwin.go | Script windows | Done | New, with buttons. |
| settings.go, sharing_settings.go | Settings dialog | Done | Appearance, Layout, Sidebar, Notifications, Sharing, History. Highlight words and ignores, key bindings, Catch up channels are dialogs. |
| soju_networks.go | soju network list, add, edit, delete | Done | Connections, Networks tab, and the sidebar menus (`internal/gioui/bouncer.go`). |
| timeline.go | Read markers, history | Done | Session layer. |
| tools.go | Channel tools (`/op`, `/kick`, `/ctcp`) | Done | Also in the nickname menu. |
| transcript_cache.go | Row cache | n/a | Gio draws only visible rows. |
| typing.go | Typing indicators | Done | |
| unified_sidebar.go | Unified sidebar | Done | The sidebar is the unified tree; Settings, Sidebar adds the one-network-at-a-time mode and row toggles (gap 5). Settings, Sidebar: the flat network list (`flat_network_list`). |
| user_info.go | User info | Done | `/userinfo`, nickname menu. |
| view_menu.go | View menu | n/a | See gap 9. |
| window.go | Window, shortcuts, title | Done | The title shows `(N mentions, M unread) Irkki`, set only when the counts change. |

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
| Last buffer (`Alt+L`, `Alt+/`; `Cmd+L`, `Ctrl+L` on macOS) | yes | Done | Configurable. |
| `Super` / `Cmd` variants | yes | Partial | Mapped to Gio's Super (Linux, Windows) and Command (macOS). Not run on macOS. |
| `Ctrl+G` / `Ctrl+Y` next unread / next mention | terminal | Done | Fixed in Gio, like the terminal keys. |
| `Ctrl+Q`, `F4`, `Page Up` select, `Esc` digit, `last`, `nick_actions` | terminal | n/a | Not in the desktop defaults. The window close button quits. |
| Copy selected lines (`Ctrl+C`) | yes | Done | Cmd on macOS. |
| Copy the whole buffer (`Ctrl+Shift+L`) | no | Done | Gio only. It was `Ctrl+Shift+C` until that became the Connections default. |

## Commands flagged GUI or Both in `internal/command`

Done: `/config /join /part /query /msg /me /version /nick /whois /userinfo /topic /clear /help /mentions /share /paste /list /buffer /hide /close /move /ignore /unignore /events /script /catchup /saved /find /search /typing /notify /mute /hideevents /cap /history /networks /reconnect /settings /keybinds /save /op /deop /voice /devoice /kick /ban /unban /ctcp /quiet`.

Partial: `/save` tells you everything is saved already.

Missing: none. `/config` (GUI only) is new.

## Settings sections and dialogs

| Fyne | Gio |
| --- | --- |
| Appearance: theme, import, custom font, size, opacity, wallpaper | Theme, import, bundled and custom fonts, size, wallpaper colours. Opacity cannot be done (see gap 6). |
| Chat: sidebar mode, rows, Catch up channels, nick grouping and colours, ignores, event mode, quiet, status symbols, typing, highlight words, alerts, timestamps | Layout: panel visibility, event grouping, quiet events, nick colours, IRC formatting, previews, typing, timestamps, status symbols and nick prefix/suffix. Sidebar tab: one network at a time and the four rows. Notifications tab: alerts. Catch up channels, highlight words and ignores are dialogs. Nicklist grouping and colours and the flat network list are in Layout and Sidebar. |
| Sharing | Done (Sharing tab). |
| Keybindings | Done (dialog). |
| History | Done (History tab, shared `[history]` key). |
| Relay host's networks beside your own | Done. A disconnected remote leaves the sidebar, where the terminal keeps its chats until `/close`. |
| Dialogs: connect, vault unlock, TOTP, paste review, upload review, OTR verify, crash report, Catch up filter, channel browser, diagnostics, user info, nick menu, buffer manager, scripts studio, install review, key bindings | All present. The connect dialog has the SSH and TLS options on its own tab, and diagnostics is the paged `/netstatus` overlay. |

## Packaging

| Platform | Icon source | Notes |
| --- | --- | --- |
| Linux | Desktop entry plus `hicolor` icons, `StartupWMClass=local.irkki.irc` (matches `app.ID`; Gio sets the X11 class and the Wayland app id from it) | `scripts/install.sh` and `scripts/build-appimage.sh`. Checked by running `install.sh` into a temporary prefix. |
| macOS | `packaging/irkki.icns` in `Irkki.app` | `scripts/install.sh`, used by `release.yml`. Not run here. A bare binary (not in the bundle) asks macOS for a Dock icon and the front on its first frame (`internal/gioui/activate_darwin.go`); it was added after a bare binary started from a background shell showed no window. |
| Windows | `cmd/irkki/rsrc_windows_amd64.syso`, generated from `packaging/irkki.ico` by `go generate ./cmd/irkki` | Linked into every Windows build, including the terminal-only one. Checked by cross-building and looking for the resource strings. Not run on Windows. |
