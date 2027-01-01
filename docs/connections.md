# Connections

Open Connections with `Ctrl+N`. Profiles live in [config.toml](configuration.md#files). Irkki never writes passwords, API tokens or one-time codes there, though you can [add a password by hand](configuration.md#passwords).

## The desktop Connections window

The window has two panes. The left one lists every saved connection under **Active** (connected, connecting, retrying, or a retry you paused) and **Saved** (offline). Each row shows the name, its type (IRC, soju, ZNC, WeeChat, Injected), `nick @ host` and its state: **Online**, **Connecting**, **Retrying**, **Paused** or **Offline**. The filter at the top matches the name, host, nickname and type. **+ New connection** at the bottom starts a new one. The subtitle counts the connections that are online and the ones that are only saved.

Select a row and the right pane edits it. The header shows the state ("Connected · 14 channels · 38 ms", "Reconnecting in 12 s · attempt 3", "Offline · disconnected 5 min ago") and two buttons:

| State | Main button | Second button |
| --- | --- | --- |
| Offline | **Connect** | **Duplicate** (a copy without passwords) |
| Online, connecting or retrying | **Open** (closes the window and shows the Server buffer) | **Disconnect** |
| Retry paused | **Resume retry** | **Disconnect**, and **Open** |

The tabs are **General** (type, name, nickname, server, port, TLS, connect when Irkki starts, reconnect), **Login** (account or bouncer login, relay password or API token, save the password), **Channels** (autojoin, one per line), for a bouncer, relay or Injected account **Networks** (the networks it serves, with their state), **SSH & TLS** and **Advanced** (the local address to connect from, the profile ID and delete).

**There is no Save button.** Edits save by themselves about 0.6 seconds after you stop typing, and the strip at the bottom says "Changes save as you type". A value that is not valid is not saved: the field shows why, its tab gets a red dot, and the strip says "Not saved". A new connection is saved once it has a name and a server. Changes to a connection that is running are saved at once but apply the next time it connects. A saved password is tied to its server, so changing the server asks for the password again. If the saved passwords are in the encrypted file and it is locked, the change waits behind an **Unlock saved passwords** button on the Login tab.

Delete a connection with **Delete profile** (it asks first). A connection that is online has to be disconnected first. Saved passwords stay in the credential store.

Keys: `Up` and `Down` move through the list, `Enter` does the main button, `Ctrl+F` (or `Cmd+F`) focuses the filter, `Esc` closes the window (or backs out of a delete). `Ctrl+N` and `Ctrl+Shift+C` open it.

**Connect when Irkki starts** makes the profile connect at launch (`connect_on_start = true` in its `[[profiles]]` block). Irkki opens this window at start only when no profile connects by itself.

## Direct IRC

Enter `host:port`, a nickname and, if you have one, an account username and password. With a password set, Irkki authenticates over SASL PLAIN. If SASL fails the connection stops, and Irkki won't join unauthenticated. Autojoin channels and the reconnect choice are stored in the profile, and Irkki rejoins up to 20 saved channels.

## Network diagnostics

Type `/netstatus` or, in Classic, select the online network count. In Classic, use **Network** and **View** to pick a connection and a page. Tab moves between controls. Enter opens a list and the arrow keys move through it. **Refresh** takes a new snapshot. On desktop the window has a button per connected network and a tab per page, and it updates once a second, so there is no Refresh. The desktop overview ends with the recovered buffers of the last reconnect (see [desktop recovery](usage.md#desktop-connection-recovery)).

- **Overview** shows the server, transport, nickname, joined or cached channel count, uptime or time offline, successful reconnects, last server reply and history support. Direct IRC reports the negotiated TLS version when available. Reconnects count successful registrations after the first in the current network session.
- **Capabilities** lists the IRCv3 features negotiated with the server and describes what they do. When offline, it shows the last available list.
- **Server log** shows up to 40 recent connection and recovery events along with keepalive results. Choose **Server** for the original server buffer.
- **Report** previews the text that **Copy report** puts on the clipboard. Review the hostname and port before sharing. The report includes connection status, transport, channel and reconnect counts, last reply age, history support, latency statistics and recognized capability names. It omits network labels, nicknames, channel names, IP addresses, credentials, URL paths and queries, raw errors, logs and chat. Copying in Classic depends on terminal or local clipboard support.

### Reading latency

Classic shows a sparkline and desktop draws a graph (a line with a dot per reply, scaled from zero to the slowest reply) of the last completed IRC keepalive checks, oldest first. Heights are relative to the highest round trip in that sample. A missed reply appears as `×` in Classic and as a red dot on the baseline with a break in the line on desktop. **High latency** means the latest reply took at least one second. A slow reply alone does not trigger a reconnect.

**Last reply** measures time since any parsed IRC server message. Latency measures the round trip of Irkki’s own keepalive. A dash means no current measurement is available. While disconnected, the graph can still show the last connection’s samples. A successful reconnect starts a new sample window. Relay services may manage history themselves and do not expose the upstream IRC connection’s ping samples or capabilities.

## Connection loss and reconnecting

When an IRC, bouncer, relay, or SSH connection drops, the terminal client puts a notice at the top of the main window with the failure and the retry status. It stays up with the network sidebar collapsed, and while you read another network. The desktop client keeps the network in its sidebar with a yellow dot, shows the retry status in the footer while you look at that network, and writes the reason and the countdown to its Server buffer.

After an unexpected drop, Classic and the desktop client keep channel and query buffers open with cached messages and unsent drafts. Live membership and typing indicators clear. Use `/netstatus` to check for recovered messages or possible gaps. See the [desktop recovery controls](usage.md#desktop-connection-recovery) and [Classic recovery controls](usage.md#connection-recovery-in-classic). Losing a bouncer control connection takes its child networks offline too.

With **Reconnect after connection loss** on, Irkki retries after 1, 2, 4, 8, 16, then 32 seconds, and stays at 32 for every later attempt. A rejected login stops the retries. `/disconnect` cancels a pending retry and `/reconnect` starts a fresh connection.

A silently dead network takes a timeout to notice. SSH sends a keepalive every 15 seconds and tolerates two missed replies. IRC pings every 30 seconds and gives up after 90 seconds without incoming traffic. A closed socket or an IRC `ERROR` message is caught immediately.

## TLS

**Enable TLS** is on by default for every backend. Irkki verifies certificates and hostnames, and the one exception is a certificate you [pin](#trusting-a-certificate-that-fails-the-checks). For a private CA, point **More… → SSH / TLS** at a PEM file (1 MiB max) and set a TLS server name if needed. Unticking TLS gives you plain IRC or `ws://`. If you see "first record does not look like a TLS handshake", the TLS setting doesn't match the listener.

### Trusting a certificate that fails the checks

Some servers present a certificate that has expired, is self-signed or names another host. `/server cert NAME` reads it without sending a password and shows who issued it, which names and dates it carries, its SHA-256 fingerprint and what is wrong with it. You are then asked whether to trust it. The terminal app wants `y` followed by `Enter`, and in the desktop app `Cancel` is the default button. A connection you start yourself that is refused over its certificate asks the same question. Retries and connections made at startup only print a line.

A pinned certificate is accepted whatever its dates, issuer and names say. Any other certificate is refused, including a valid one, and you see both fingerprints. `/server unpin NAME` goes back to the normal checks. A pin made this way belongs to the address and TLS name it was made for, so editing either one brings the normal checks back.

**Compare the fingerprint with the server's operator first.** If someone is intercepting the connection while you pin, you pin their certificate and send them your password. `openssl x509 -noout -fingerprint -sha256` prints the same value on the server.

You can also write the pin into the server's block in `config.toml`:

```toml
tls_pin = "1F:0C:F6:…"
```

Give the full 64 hex digits, with or without colons. A pin written by hand has no `tls_pin_for` line and applies to whatever address the block has. A pin made in the app stops applying when you change the address, the TLS name or the SSH server. Pins work for IRC, soju, ZNC, WeeChat and Injected, including through SSH. Saved `/remote` relays can't be pinned.

## soju and ZNC

Pick **soju** or **ZNC** as the type, enter the bouncer's address and your bouncer account, and leave `/network` off the username. Irkki lists your upstream networks and opens a connection for each one, up to 32. Each gets its own buffers, history, drafts and unread state. The account connection stays behind as a control group, and `/networks` refreshes the list. Disconnecting the control connection takes its children down too.

soju discovery uses `soju.im/bouncer-networks` or its draft equivalent. Children authenticate and bind to their network before registration finishes. On a connected soju account you can add, edit and remove upstream networks in the desktop client (the **Networks** tab of Connections, which `/networks` opens, or the right-click menu of the account and of its networks) and in the TUI (`/networks`), using soju's `BOUNCER ADDNETWORK`, `CHANGENETWORK` and `DELNETWORK` messages. The desktop client can also disconnect Irkki from one network and connect it again; that does not change the account on soju. ZNC uses PASS authentication with a separate control login for discovery and replays history through `znc.in/playback` where it's available. ZNC can't push changes to its network list, so run `/networks` after you edit it. In the TUI, choose **ZNC (all networks)** in the connection form; `/networks` lists the account's networks, where **Enter** opens one and **r** asks ZNC again.

Both clients request ZNC playback. It asks only for what was said since the newest line Irkki has seen on that network. It keeps that time in `playback.json` beside `config.toml`, so it also applies after a restart: a fresh window shows the lines you missed, not ZNC's whole buffer. With nothing saved (the first connection, or a changed address or login) it asks for everything ZNC kept. The time only moves on once a replay has arrived in full, and a replayed line that is already on screen, including one you sent from here, is not shown twice. To get the whole buffer again, delete `playback.json` while Irkki is closed.

To use a single network, choose Direct IRC and enter that network's login.

## Choosing the local address

If the machine has several addresses, set **More… → SSH / TLS → Bind IP / interface** (desktop: **Advanced** tab, **Connect from**) to pick the one Irkki connects from. Enter an IP address such as `203.0.113.5`, or an interface name such as `eth1`, which stands for that interface's current addresses (IPv4 first, link-local addresses skipped). Leave it blank to let the system choose.

It applies to direct IRC, bouncers, WeeChat Relay and Injected. Through an SSH tunnel it sets the address OpenSSH connects to the SSH host from (`ssh -b`), so give an IP address or an interface with an address. Bouncer networks inherit it from their account connection.

Irkki never falls back. If the address isn't on this machine, or can't reach the server (for example an IPv4 address for an IPv6-only server), the connection fails with an error naming the address, rather than leaving from another one. Looking up the server's name still uses the system resolver. Uploads and link previews aren't affected.

## SSH tunnels

Under **More… → SSH / TLS** (desktop: the **SSH & TLS** tab), set an SSH host or a `~/.ssh/config` alias. Irkki runs your system OpenSSH with stdio forwarding (`-W`), so it opens no local port. Agents, `IdentityFile` and `ProxyJump` all work. You can also set a port, a key file, a known-hosts file and a password or passphrase.

Irkki never auto-accepts an unknown host key, so connect once with plain `ssh` first. Secrets reach OpenSSH through an askpass helper and stay off the command line. If the tunnel fails there is no fallback to a direct connection. **Test tunnel** checks the SSH login and the destination TCP connection within 20 seconds, but it says nothing about TLS or your IRC login. Bouncer children inherit the parent's SSH and TLS settings.

Take a plain-text soju listener behind SSH. Pick soju, enter the address as the SSH host sees it, untick TLS, set the SSH host, test the tunnel and connect.

## WeeChat Relay

Irkki speaks WeeChat's API relay (JSON over WebSocket). The older binary protocol is unsupported. In WeeChat, run:

```
/relay add api 9000
/set relay.network.password "your-password"
```

Choose **WeeChat Relay**, enter the full `ws://` or `wss://` URL ending in `/api`, and the relay password. Use TLS (`tls.api` or an HTTPS proxy) for anything beyond localhost or an SSH tunnel. If you restrict WebSocket origins, allow Irkki's:

```
/set relay.network.websocket_allowed_origins "^irkki://app$"
```

On WeeChat 4.5 and newer, Irkki requests the initial buffers and subscribes to live events in one WebSocket frame. Both the desktop and terminal follow remote buffer closes, clears and line edits. On WeeChat 5.0, changing a filter refreshes the latest 1,000 lines of the affected chat without sending new alerts for restored history. Older scrollback keeps its previous visibility.

With TOTP on, Irkki asks for a fresh code on every connect and never stores it. Buffers, history, nicklists and read state all come from WeeChat, and slash commands Irkki doesn't know get forwarded to it. Use `/wc fset` for the native FSet buffer. The terminal shows that buffer in its standard format by default. The optional structured table temporarily changes the shared FSet format and requests restoration when you leave it. Irkki works with WeeChat 4.3 and later, including the development branch. `/otr` goes to WeeChat's own OTR plugin, which exists only in the development branch (see [OTR](otr.md#weechat-relay-development-branch-only)). It offers hashed passwords (`pbkdf2+sha512`, `pbkdf2+sha256`, `sha512`, `sha256`) and falls back to `plain` only over TLS or when you allow an unencrypted connection. Typing notifications need WeeChat 5.0. On API 0.6 and later, Irkki lists all WeeChat buffers first, then loads up to 1,000 lines and the nicklist for the selected buffer, merged sources and buffers with unread messages. It prioritizes highlights and reserves a request slot for the next selection.

### WeeChat profile preferences

Open `/settings weechat` on a WeeChat connection in either client. Desktop users can also right-click the network header. **Save locally** applies to the whole relay profile, including its IRC servers. Themes, drafts and local buffer flags stay in Irkki.

| Control | Default behavior | Optional behavior |
| --- | --- | --- |
| Completion | Ask WeeChat for contextual suggestions | Keep completion entirely local |
| Read state | Reconcile line IDs and hotlist totals. Clear WeeChat’s hotlist entry only after a full read | Keep read state local |
| Merged buffers | Combine transcripts by WeeChat buffer number within one connection and label only messages from other buffers | Show each transcript separately |
| Sidebar | Keep local order and visibility | Follow WeeChat order and hidden state independently |
| Highlights | Add local keywords to WeeChat highlights and nickname matches | Skip extra keywords |
| Alerts | Respect WeeChat buffer limits and muted lines | Use local alert rules alone |
| Timestamps | Keep Irkki’s clock | Follow simple WeeChat clock formats on API 0.7 or later |

Irkki checks WeeChat’s hotlist every five seconds while active. After a minute with no new lines and an empty hotlist, polling slows to about every 30 seconds. Reading a channel sends `/buffer set unread` and `/hotlist remove` in that buffer. The first command places the read marker after the newest line. The second clears the hotlist entry. WeeChat queues these commands and the relay must allow them. On API 0.6 and later, Irkki checks the returned read marker against the last displayed relay line. Other clients see the change when they refresh the marker or hotlist. The API does not broadcast a dedicated read event. Enable **Keep read state local** to stop sharing reads.

Merged views keep a separate sidebar target, draft and local read position for each source. **Check the selected target before sending.** WeeChat’s `weechat.look.hotlist_remove` setting can clear the hotlist for other merged buffers too. Timestamps follow `%H:%M`, `%H:%M:%S`, `%R` or `%T`. More complex expressions fall back to local formatting.

**Manage** opens forms for the current WeeChat buffer and shared server settings. Channel controls include modes, keys, limits and topics. Other menus cover buffer layout, server addresses, away messages, ignores, filters, highlights, aliases and installed scripts. Check the target before sending. A sent command may still be rejected by WeeChat or the IRC server. Check the server buffer for errors. Irkki checks the new display name, visibility, position and notification level when the relay exposes them.

Right-click a channel or private chat in the desktop sidebar and choose **WeeChat notifications…** to change its level for all clients sharing the WeeChat session. A checkmark shows the current level when available. **Reset to default** removes the buffer override. **Mute in Irkki** affects only Irkki.

In the desktop sidebar, a crossed-out bell means WeeChat has muted the buffer, `@` means highlights and private messages, and a speech bubble means messages and highlights. Hover over the symbol for details. The terminal shows `WC muted`, `WC @` or `WC messages`. These indicators show the WeeChat setting independently of Irkki’s local mute and alert preferences. All activity and unknown levels have no indicator.

API 0.6 omits the notification level. Use `/wc buffer notify` to check it there.

Use `/search from:alice in:#channel words` to search the latest 1,000 lines available from a WeeChat buffer. Without `in:`, Irkki searches the selected buffer. Results exclude filtered lines. This search does not save relay chat in the local database. Use `/irkki search words` for saved direct IRC history.

### WeeChat settings table

On a WeeChat connection, type `/fset` or `/set` to browse every option registered with WeeChat, including server, plugin and script settings. You can also choose **Remote options** → **Browse all options**. Start with `/fset irc.look` or `/set *highlight*` to filter by name. The table reads WeeChat’s option names and values without changing its FSet filter or format. Recognized credential names appear as masked, read-only rows. Use `/wc fset` for the native buffer. An assignment such as `/set irc.look.smart_filter on` still goes straight to WeeChat.

On desktop, click a name to read its description, edit values in the table and choose **Apply changes**. In the terminal, navigate with the arrow keys or Page Up and Page Down. Press `/` to filter, `m` for modified options, Space to toggle, Enter to edit or accept a value, and `r` to stage the default. Press Ctrl+S to apply. Esc cancels an active edit or closes the table and discards pending changes.

**Applying changes affects all clients**, including edits hidden by the current filter. Irkki checks each value before writing and verifies the result. If one change fails, earlier verified changes remain in effect. Irkki leaves the rest pending and does not issue `/save`. API 0.7 supplies descriptions and defaults. Older relays use `/set` completions for current values, so reset is unavailable and **Modified only** shows pending edits.

The **Remote options** menu also groups 40 frequently used settings for hotlists, read markers, highlights, filtering, buffers, messages and nicknames. API 0.7 uses checkboxes for boolean options. On API 0.7 or later Irkki reads the current value, checks it again before submitting a change and reads it back to verify. Use literal text, `on` or `off`, or a numeric delay as appropriate. On API 0.6, selecting an option requests its current value through WeeChat’s `/set` command. Use `/wc set` for an explicit edit. Remote changes affect all clients. Irkki does not issue `/save` on WeeChat.

Use `/networks` to choose a server with an open status buffer, enter a server name or request `/server list`. Connect, reconnect and disconnect affect the named upstream IRC server on WeeChat. Use `/cap` in a server or channel buffer to inspect negotiated capabilities when WeeChat exposes them.

Use `/netstatus` to check the latest completed sync, hotlist refresh, history queue, missing lines, latency and read verification. A stalled history load gets one automatic retry. Select the affected buffer again to retry manually. A missing hotlist response or incomplete initial sync ends the stale session so the profile’s reconnect policy can take effect.

During an in-place upgrade Irkki pauses input and refreshes the API version, buffers, subscriptions and hotlist. If the socket drops, the profile’s reconnect policy applies. A new TOTP code may be required. See the [relay test checklist](weechat-testing.md).

### Choosing where a command runs

On a WeeChat connection, use `/wc` or `/weechat` to send a command directly to the selected WeeChat buffer. Use `/irkki` to choose a built-in client command. Unknown commands under `/irkki` stay local. A command starting with `//` still sends literal text.

| Action | Irkki | WeeChat |
| --- | --- | --- |
| Read help | `/irkki help join` | `/help join` |
| Show the version | `/irkki version` | `/wc version` |
| Manage scripts | `/script` | `/script weechat` |
| Ignore a user | `/ignore nick` | `/ignore add nick server #channel` |
| List ignores | `/irkki ignore` | `/ignore list` |
| Close a conversation | `/close` | `/wc buffer close` |
| Clear the displayed transcript | `/clear` | `/wc buffer clear` |
| Disconnect | `/disconnect` closes the relay connection | `/wc disconnect libera` disconnects that IRC server for everyone using the relay |

Closing a conversation in Irkki keeps the remote buffer open. Use `/join #channel` or `/query nick` on the same network to reopen it. Use `/part` to leave a channel. Commands sent with `/wc` can affect other clients, including `/wc quit`, which exits WeeChat.

Open `/script weechat` and choose **Manage** on a script, or press Enter in the terminal list. Reload and Unload run on the shared WeeChat instance. Options opens the FSet buffer for that script. Refresh to see the updated list. To load an installed script, use **Manage** → **Scripts** in `/settings weechat`. The desktop and Classic script managers also have a **WeeChat** tab. Use `/netstatus` to inspect the connected WeeChat version, API version and typing support.

Tab requests suggestions from WeeChat for the current conversation and combines command names with Irkki’s own commands. The relay receives the current input line when completing remotely. Irkki handles `/irkki` arguments locally. Shift+Tab cycles backwards.

## Injected

Choose **Injected** and paste an API token from Injected's **Account settings → API tokens**. Irkki uses Injected's documented REST and SSE API, so it never sees your account password. The server is `injected-irc.com:443`; the API URL `https://injected-irc.com/api/v1` is accepted too. If the live stream drops, Irkki reconnects and reloads what it missed from history. You can manage the account's networks from Irkki (see [Injected networks](#injected-networks)). OTR private conversations work here with Irkki's own `/otr` (see [OTR](otr.md#injected)).

Profiles saved by older versions for the browser-session transport are switched to the API on load. The old session token is dropped, so the next connect asks for an API token. Everything else (name, networks, buffer order, read markers) carries over.

API tokens need `read` access to connect. Add `send` for messages, joins, typing, and shared read markers, and `manage` to change networks. A read-only token can browse chat; reading in Irkki does not move the account's shared read markers.

To check a token before saving, enter it and use **Login → Test connection** on desktop or **More… → Test Injected token** in the terminal. This checks the account over TLS without opening a stream or starting any IRC connections. Enter the token explicitly for this check, even if a password is saved.

Open **Networks** on desktop or press **i** in the terminal's `/networks` list to see your account, plan, token name, permissions, expiry, stream status and last sync. Irkki flags tokens that expire within seven days. With a read-only token you can still use local commands. Submitting a chat message keeps the draft.

By default, Irkki treats initial history as read when Injected has no read marker for that conversation. Enable **Count loaded history as unread** on the Login tab or **Unread history without a marker** in the terminal connection form to count those messages instead. Reconnect for the change to take effect. An existing shared marker takes precedence.

Irkki also warns you in the account's Server buffer when your token has a week left, when it has 24 hours left and when it expires. Each warning appears once per session. If you connect close to expiry, only the most urgent warning appears.

### Injected diagnostics and pastes

Open `/netstatus` on desktop or in the terminal. The desktop updates while the panel is open. In the terminal, choose **Refresh**. These measurements cover the whole Injected account. Opening the panel makes no API requests.

- **Stream**, **Sync** and **Last sync** distinguish a live connection from completed foreground synchronization. **History** counts queued, active and retrying background history jobs.
- **Last reply** and **Latency** show the latest HTTP response status and time to receive response headers. This excludes time waiting to send and does not measure IRC server ping.
- **API slots** and **Send slots** count unused slots in Irkki's rolling minute. **API window** shows the remaining request estimate and reset countdown when Injected supplies both headers. **Retry in** appears during a cooldown.
- **Send queue** counts IRC-producing requests waiting for capacity and requests in flight. Paste progress tracks the rows still to submit separately.

For a banner, choose **IRC art** in paste review. Irkki keeps spacing and colours, sends an empty row as a single space and treats a final newline as a line ending. It checks all rows before sending. If a row exceeds 400 UTF-8 bytes or the paste exceeds 200 messages, shorten it or use a file. The receiving IRC network can impose smaller limits. Review shows the minimum duration at two seconds between messages. **Cancel remaining** on desktop or `/cancel` in the terminal stops subsequent rows. A request already handed to the connection can still complete.

### Injected networks

On a connected Injected account the desktop client manages the account's networks in the **Networks** tab of Connections. `/networks` opens it and reads the list again. The right-click menu of the account in the sidebar has **Add network…**, **Networks…** and **Refresh networks**; the menu of each network under it has **Edit network…**, **Remove network…** and the actions that fit its state: **Disconnect network** and **Reconnect network** when it is connected, **Disconnect network** while it is connecting, and **Connect network** otherwise. The TUI has the same operations under `/networks`.

These act on your Injected account, so every client sees them: **Disconnect** makes Injected leave the IRC network, and **Remove** deletes the network's settings there after a confirmation. Each network shows Injected's connection state, your nickname there and its last error, and the state follows the live event stream. The network's dot in the sidebar shows that state too: green when connected, yellow while connecting, grey when disconnected and red on an error.

On a network under the account, the sidebar footer button, `/disconnect`, `/reconnect` and **Disconnect** in its Server buffer's menu act on that network only, without a confirmation. Closing its Server buffer only takes it out of the desktop client's sidebar: Injected stays connected, and **Open** in the Networks tab or reconnecting the account brings it back. On the account's own Server buffer they disconnect Irkki from the account, which leaves Injected connected to its networks.

In the TUI's `/networks` screen, `d` asks before deleting a network: `y` deletes it, `n` or Esc keeps it.

Changes made elsewhere, such as on Injected's website, show up after **Refresh networks**, after a reconnect, when a connection event names a new network or server address, and otherwise within five minutes. A renamed network keeps its place, its buffers and its hidden, muted and other buffer settings.

Both network editors let you reclaim your configured nickname and adjust flood protection by setting a burst count and interval in milliseconds. These settings apply to the network on Injected. The API request limits still apply. Joining or leaving a channel changes its auto-join setting for all clients. Remove managed ZNC networks in Injected itself.

Channel headers show modes and who set the topic and when, as available. Network details show the assigned nickname alongside the configured nickname when they differ, plus user modes, IRC operator status and channel count.

Both editors offer name, server, port, TLS, accepting an invalid certificate, nickname, username, real name, server password, SASL username and password, automatic connection, auto-join channels and perform commands. Separate auto-join channels with commas or spaces. Enter one perform command per line. Leave passwords and commands blank to keep stored values, or select the removal checkbox to clear stored commands. Only changed fields are sent.

Without the `manage` scope the list is read-only and the controls are disabled. Create a token with `manage` access and reconnect with it.

Injected lists past conversations without reporting which tabs are open in the web client. Irkki loads up to 384 buffers, prioritising recently read conversations. The desktop lists historical conversations unless you closed them. The terminal keeps read history out of the sidebar and shows unread conversations unless you closed them in Irkki. A new message or `/query nick` reopens a conversation. You can also use `/query nick` for conversations beyond the buffer limit.

Channel and server history load at connect. A private conversation's history loads when you open it, and otherwise in the background, one conversation at a time, pausing while anything else is waiting and leaving part of Injected's request limit unused. Injected doesn't say which private conversations have unread messages, only how far each was read, so their unread counts appear as their history arrives. **Load earlier messages** follows Injected's history cursor, up to Irkki's 1,000-line display limit. After reconnecting, Irkki merges the latest history in chronological order and keeps the newest 1,000 lines. Identical history messages with different Injected IDs stay separate.

**Synchronizing** means the live stream is open and foreground data is loading. **Partially synchronized** means some data could not be refreshed. Irkki retries temporary failures with increasing delays. Private history can continue loading in the background. If a read marker update fails temporarily, Irkki retries once with the same timestamp so later messages stay unread.

A single Injected connection shares a rolling allowance of 120 requests and 30 IRC-producing requests per minute across all its networks. Typing updates yield to user activity. Irkki reports longer send delays and respects server rate limits. Other sessions using the same token also consume its allowance.

Network edits preserve hidden passwords and perform commands unless you replace them. Changing the host or port, disabling TLS, or enabling invalid certificates causes Injected to discard stored secrets unless you supply them again. A network can be saved even when its initial connection fails; Irkki reports that distinction.

## Saved passwords

Tick **Save password in OS keychain** to use macOS Keychain, Windows Credential Manager or a Linux Secret Service such as GNOME Keyring or KWallet. Without it, secrets stay in memory for the session. A field reading "Saved in Keychain, leave blank to reuse" is fine empty. Secrets are tied to the profile's destination, so changing the server means entering them again.

Irkki never falls back to storing a secret in plain text. If the store is unavailable you get an error, and you can still connect with storage turned off. **Forget secrets** and deleting a profile both remove the stored entries.

### No keychain? Use the encrypted file

On a machine with no keychain service, such as a server or a minimal Linux install without a Secret Service, the terminal client keeps saved passwords in an encrypted file instead. The checkbox then reads **Save password in encrypted file**.

- **Choosing the store.** `credential_store` in `config.toml` is `"auto"` (the default), `"keychain"` or `"file"`. Auto uses the keychain when it answers and the file when it does not. Set `"file"` to use the file even where a keychain exists. Passwords already in the keychain are not moved across; enter them once more.
- **Master password.** The first time you save a password Irkki asks you to create a master password. After that it asks once per session, when a save, connect, reconnect or delete needs the file, and then carries on with what you were doing. Pressing **Save** or **Connect** on a profile with a remembered password writes that profile's entry.
- **Where.** `credentials.enc`, next to `config.toml`, readable only by you. It is AES-256-GCM, with the key derived from the master password by Argon2id. Only secrets go in it; servers and nicknames stay in `config.toml`.
- **Commands.** `/vault` shows its state, `/vault lock` forgets the key until you enter it again, `/vault unlock` asks now, and `/vault passwd` changes the master password.
- **Forgotten master password.** It cannot be recovered. Delete `credentials.enc` and enter your passwords again.

The desktop client uses the encrypted file as well. It asks for the master password when a connect needs it, and `/vault lock`, `/vault unlock` and `/vault passwd` work there too.
