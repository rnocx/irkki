# Irkki Relay API

**Preview.** Live replay is bounded. Large networks use [paged snapshots](#paged-snapshots) up to 32 MiB. See the [release checklist and load test results](irkki-relay-release.md) before relying on the relay.

Connect a second Irkki terminal to a running terminal. Only the host needs an upstream IRC, bouncer, Injected API or WeeChat connection. The guest can follow channels, send messages and run IRC commands as the host. By default, reading messages on the guest leaves the host’s unread counts alone. Each terminal keeps its own selection.

**By default, the listener shares all eligible channels and allows every [guest command](#guest-commands-and-nickname-actions).** Anyone with the relay password can read recent messages, topics and nicklists, send as you, moderate where you are an operator, talk to services such as NickServ and read your [open private chats](#private-messages-and-read-markers), earlier lines included. They can also read each network's [server buffer](#server-buffers). Remote Irkki sessions, scripts and on-disk history are excluded. You can [restrict access](#restrict-access) to specific networks and channels or make the whole listener read-only. Use a separate password and share it only with someone who should have that access.

Manage the listener with `/relay` and guests with `/remote`. Relay aliases are separate from saved network profiles and never appear in the connection manager. The relay starts disabled. The host needs a regular build. A `noweb` build can be a guest. This is Irkki's own API, separate from the [web client](web.md) and WeeChat's API.

## Try it locally

In the host terminal, enter each command separately.

~~~text
/relay add api 9000
/relay password
/relay start
/relay status
~~~

Enter a password of 12 to 1024 bytes in the masked form. The host saves an Argon2id verifier in the selected credential store. The listener binds to `127.0.0.1` by default. Keep the terminal running. Irkki saves the listener address, transport choice and certificate paths. On the next launch, check `/relay list` and run `/relay start`. Saving a listener never starts it automatically. To have it start with Irkki, see [start the listener automatically](#start-the-listener-automatically).

In a second terminal, save a connection called `home`. Enter the relay password in the form and wait for confirmation before connecting.

~~~text
/remote add home http://127.0.0.1:9000
/remote connect home
~~~

Choose a channel in the buffer list. Send a normal line of text. The send endpoint rejects multiline input, and slash commands go through separate routes. The guest saves the address and password together in its OS keychain or encrypted vault. Use `/vault unlock` first if needed.

## Change the listener in settings

`/settings relay` holds the address, port, TLS files, **Start with Irkki** and the Start, Stop and Password buttons. `/settings access` holds what guests can see and do. A change is saved once the listener is valid. A running relay keeps its old settings until you restart it, and restarting disconnects everyone.

## Start the listener automatically

Run `/relay autostart on` once you're happy with the saved listener. Irkki then starts it at launch, or after your first vault unlock if you use the encrypted vault. Irkki still has to be running, and nothing unlocks the vault for you. `/relay stop` keeps the listener down for the rest of the session. `/relay autostart off` turns this off.

## Restrict access

All guests use the same password and permissions. Run `/relay networks` on the host to find profile IDs. To share only two channels from one profile, replace `PROFILE_ID` in this example with its ID.

~~~text
/relay stop
/relay add api 9000 -network=PROFILE_ID -channel=#go -channel=#help -read-only
/relay list
/relay start
~~~

- `-network=ID` matches a profile ID, even when two profiles have the same display name.
- `-server=NAME` matches a server within a grouped connection such as WeeChat. Combine it with a profile ID to distinguish servers with the same name.
- `-channel=#NAME` matches the channel label on the selected networks. It also limits which channels a guest can join.
- `-no-status` keeps [server buffers](#server-buffers) on the host.
- `-read-only` allows viewing shared channels and paging through their retained history. It cannot be combined with commands, moderation, queries or read synchronization.

Matches are exact and case-sensitive. Repeat a filter to allow several values. A buffer must match every supplied filter type. Omitted filters impose no restriction. Saving a new listener replaces all previous flags. Check `/relay list` before starting it.

## Servers on the host

A guest that may run commands can list, add, edit and remove the host's saved servers. Type `/server` in the host's `Irkki` window, or in your own with the input switched to the host, or use `/remote run NAME server list` from any buffer. The syntax is the [same as for your own](usage.md#classic-terminal-controls).

A server a guest adds or moves has limits. It uses TLS, it's named by a public host name, and Irkki refuses to open the connection if that name resolves to a loopback, private, link-local, carrier-grade NAT or other local address. `-notls` isn't accepted, and a server reached through SSH can only be moved on the host.

These limits cover every [type of server](usage.md#classic-terminal-controls). For a bouncer, WeeChat or Injected server, a guest has to send the password or token when adding it or changing its address or account, with `-password` on `edit`. A bouncer also needs `-account` again. A host running an older Irkki takes plain IRC servers only.

When a guest moves a server to another address, its account and saved password are removed unless the guest gives them again. You're never asked for your own password on behalf of an address a guest chose without being told so.

Guests see each server's name and state, never its address or account. A password typed by a guest crosses the relay and is saved in the host's password store. It isn't sent over plain HTTP unless the host is this computer. Removing a server deletes its saved passwords. The relay password counts as the owner's, so anyone who has it can remove any of these servers.

## Server buffers

The guest gets each network's server buffer by default, with the lines it already holds and new ones as they arrive. That covers the MOTD, server notices, numeric replies such as WHOIS, the server's closing error, and service notices that land there. CTCPs and notices from people are included when the listener shares private chats, so `-chat-only` and `-read-only` leave them out. It doesn't alert, and the guest can't write lines into it.

**Server lines can show your IP address or hostmask, your services account name and channels you're in.** Add `-no-status` to keep them on the host. A listener with a `-channel` filter shares no server buffers, since their lines name other channels. `-network` and `-server` filters apply to them as they do to channels.

These stay on the host:

- relay sign-in notices and script output
- notices from the terminal itself, including bouncer setup messages
- on WeeChat and Injected hosts, anything not tagged as server traffic, such as the relay client's own messages and `/notify` alerts
- what you typed, and OTR messages and notices
- channel keys reported by the server

Saved listeners start sharing server buffers at their next `/relay start`. Both host and guest need this version. An older guest connected to a newer host sees no server buffers, and a newer guest on an older host gets an empty one for typing commands.

## Guest commands and nickname actions

Start from a writable buffer on the intended network. Commands act as the host's IRC user, and the upstream server still decides whether each one succeeds.

A listener saved with no command flags allows all of them, the same as `-commands -moderate -queries`. Naming any of those three turns on only the ones you name. `-chat-only` turns all three off, and `-read-only` also blocks sending.

~~~text
/relay stop
/relay add api 9000 -chat-only
/relay start
~~~

`/relay add` replaces all earlier flags, so repeat any others you need. Listeners saved before this default change pick it up at the next `/relay start`. Reconnect the guest afterward.

| Host option | Guest commands |
| --- | --- |
| `-chat-only` | Plain text and `/me waves`. `/topic` shows the cached topic. |
| `-commands` | `/join #channel [key]`, `/part [#channel] [reason]`, `/topic new text` (`/topic -` clears it) and `/invite nick [#channel]`. |
| `-commands` without a channel filter | Also `/nick newNick`, `/away [message]` and `/whois ann` for a current member. A nick or away change affects the whole network, and WHOIS may reveal other channel names. |
| `-moderate` | `/op`, `/deop`, `/voice`, `/devoice`, `/kick nick [reason]`, `/ban mask`, `/unban mask` and `/mode [target] [modes]`. |
| `-queries` | `/query ann` and `/msg ann hello` for a current member (see [private messages](#private-messages-and-read-markers)), plus `/notice target text` and `/ctcp nick request`, where the request is VERSION, PING or TIME. |
| `-queries` without a channel filter | Also `/msg NickServ ...` and other services whose name ends in `serv`. |

Click a nickname or run `/nickmenu` to see the actions available for the current buffer, which also depend on your operator status. WHOIS results open on the requesting guest.

On a direct IRC host, the guest also sees what the server says back to mode, moderation, invite, CTCP and service commands. The host collects replies for three seconds and prints them in the guest's status bar and `Irkki` window, or in the status buffer if you typed there, so a slower answer doesn't get a reply line. The server's own line still shows in the [server buffer](#server-buffers) when the host shares it, so an answer can appear there twice. A matching reply to something the host did in those seconds can be included. WeeChat and Injected hosts don't report replies.

**Service commands act on your services account.** Anyone with the relay password can identify, change settings or change the account password. ChanServ commands work too, so leaving out `-moderate` doesn't stop a guest from moderating through it. Irkki doesn't echo the command into a host buffer. Use `-chat-only` if guests shouldn't have that access.

With a `-channel` filter, a channel named in a command has to be on the list. `/notice` and `/ctcp` can also target a member of the current channel.

Each join takes one channel. Reasons, keys, away messages and mode arguments are limited to 350 bytes. On WeeChat and Injected hosts they can't contain semicolons, dollar signs or backslashes, and apart from mode changes they can't start with a dash.

The host accepts only the commands listed here. `/quit`, `/vault`, `/script`, `/relay`, `/web` and raw IRC lines can't be sent to it, and `/masks` isn't available to guests. Commands such as `/help`, `/theme` and `/split` run in the guest's own terminal.

## Long messages and failed sends

A message that needs more than three IRC lines asks for confirmation on the guest. Direct IRC and Injected hosts split it, and WeeChat splits it itself. An Injected host takes at most six parts, about 2,400 bytes.

A failed send says why. **"May have been sent" means the host or the connection gave up after the message was already on its way.** Check the channel before sending it again.

A bouncer can replay what you sent under an earlier nickname, where it looks like someone else's message. The host remembers the nicknames you've used on each network in `relay-nicks.json`, and it doesn't share server lines or private chats signed with one. A nickname you used before this version, or while Irkki was closed or detached from the backend, isn't known. Someone who later takes one of yours is hidden from guests too.

## Drafts and offline networks

A half-written message stays with its channel when the channel drops out and comes back. Irkki matches it by network and channel name. After a listener restart it asks before sending or running it. If two buffers share that name, a message moves to the guest's `Irkki` window and a command is dropped with a note. Drafts are held in memory only.

When the host uses the Classic layout and shares server buffers, sending to a directly connected IRC network it has lost tells you so. With the Bordered layout, or with a WeeChat or Injected host, the channel may disappear until the network is back.

A guest can't `/ignore` anyone on relayed chats yet.

## Closing channels and chats

`/close` on a guest does what `/close` does when typed on the host, and the buffer leaves every guest. On direct IRC it parts the channel. On a WeeChat host it closes the buffer in Irkki and keeps WeeChat's own buffer open. A closed private chat comes back when that person writes again. `/join` in any open channel brings back a channel you closed. Channels need `-commands` and private chats need `-queries`, so **anyone with the relay password can close your chats**.

## Ask the host about itself

From a guest, `/remote run NAME status` shows the host's version, how long the relay has been up and how many are connected. `clients` lists who is connected, `logins` lists recent sign-ins and `list` shows the listener's settings. The answers appear in your own `Irkki` window.

This needs `-commands` and no `-channel` or `-server` filter, and both ends need this version. The default listener has it, so **anyone with the relay password can see who else connects and from which address**.

## The host's networks

A guest that may run commands can connect and disconnect the host's saved networks. In `Irkki @ NAME`, type `/networks` to list them, then `/connect`, `/disconnect` or `/reconnect` with a name. `/remote run NAME networks` and `/remote run NAME disconnect NETWORK` do the same from any buffer. `/join #channel` works in any of a connected network's buffers, and `/join NETWORK #channel` does it from `Irkki @ NAME`.

Irkki never opens a dialog on the host for a guest. A change is refused, and the connection left alone, when it would need someone at the host. That covers locked or missing saved passwords, including an encrypted password file not yet unlocked since Irkki started, one-time codes and a bouncer account with networks open. Remotes and a bouncer's own networks aren't listed. A `-network` filter limits the list.

On macOS the system may still ask for keychain access on the host's screen. Until that is answered, the guest is told the host is busy.

## The host's window

A guest that may run commands also gets the host's `Irkki` window, listed as `Irkki @ NAME`. It shows what the host shows there, including relay and web sign-ins, saved remote addresses and errors. Typing `/relay status`, `clients`, `logins` or `list` in it asks the host and adds the answer below. Other `/relay` and `/web` commands are refused there, so none of them acts on the wrong computer.

The window needs `-commands` and no `-network`, `-server` or `-channel` filter. Hiding the `Irkki` window on the host stops sharing it. The browser client never receives it, and neither does a guest running an older version.

## Commands from a network row

The host's networks are listed beside the guest's own. Click one to open its [server buffer](#server-buffers). You can run `/join`, `/nick`, `/away`, `/msg`, `/notice`, `/ctcp`, `/query` and `/whois` there, plus `/part`, `/mode` and `/invite` when you name the channel. With the `Irkki` window hidden, the remote has a row of its own, which works the same way when the host shares one network. Server replies appear in the buffer you typed in.

Each command travels through one of the network's shared channels, so the host's flags and filters still apply. `/msg`, `/query` and `/whois` need the person to be in one of those channels, except for services. Typing a command needs at least one shared channel on that network to carry it.

## Private messages and read markers

`-queries` is on [by default](#guest-commands-and-nickname-actions). `-sync-reads` is off until you add it to the host’s `/relay add api` or `/relay add tls.api` command. Both apply to **every authenticated guest**. To change them, stop the listener and save the complete listener command again. Check the saved options with `/relay list`.

~~~text
/relay stop
/relay add api 9000 -queries -sync-reads
/relay start
~~~

With `-queries`, select a writable channel on the guest and enter `/query ann`, using the exact nickname of a current member. Type plain text in the new buffer. The channel filter controls where a query can start. With queries enabled, all guests share the approved conversation, including replies, until the host closes it, the upstream connection changes or the listener stops. Opening a query in the browser alone does not publish it to the relay.

You don't need to open anything. Every private chat that is open on the host appears on every guest with its last 100 lines, and new ones appear as they arrive. **That includes what was said before `/relay start`, and anything you typed to a bot.** Closing a chat on the host keeps it there until a new message reopens it, and then its retained lines are shared. Use `-chat-only` to keep every private chat off the relay. A listener with a `-channel` filter shares none of them, because private chats fall outside the filter.

In chats with nicknames ending in `serv`, such as NickServ, and with `Q` or `X`, guests see only what the service says. What you type there stays on the host, since it includes your passwords, and a guest sees only a note that its own line was sent. Some services repeat a password in their reply, which guests do see. A bot or gateway with another kind of name is an ordinary chat, so anything you type to it is shared. Encrypted conversations are excluded too, unless you add [`-otr`](#otr-conversations). Private buffers have no history paging. Messages already delivered to guests cannot be recalled.

With `-sync-reads`, reaching the bottom of a channel on the guest marks the channel read on the host. This can also update the upstream read marker according to the host’s settings. The host rejects a read if a newer message has arrived. Private reads stay local.

## Alerts and typing

The guest raises desktop alerts for new mentions and private messages, following its own notification settings. Lines that were there when it connected don't alert, and neither does history the host loads later.

Who is typing shows in the guest's status bar. The host needs typing indicators turned on and a server that sends them, and so does the guest's own setting.

## Sign-ins

The host announces relay sign-ins and rejected passwords, once per address every ten minutes. `/relay logins` lists the last 100 attempts since the listener started.

Three wrong passwords from one address start a delay that grows to a minute, and 30 failures a minute pause sign-ins for everyone. A reverse proxy or Tailscale Serve makes every guest look like `127.0.0.1`, so one person guessing can delay the others. If your proxy sets `X-Forwarded-For` itself and replaces whatever the client sent, add `-trust-proxy` to count and log each client separately. The listener reads that header only from a loopback connection.

## OTR conversations

Add `-otr` to let guests read, verify and reply in OTR conversations on direct IRC. The host needs a [build with libotr](otr.md#build-and-load). The guest doesn't.

~~~text
/relay stop
/relay add api 9000 -otr
/relay start
~~~

**This hands decrypted OTR messages to anyone with the relay password, and lets them decide which fingerprint to trust.** The encryption still ends on the host, so protect the relay link with HTTPS or a private tunnel.

The conversation is on the guest like any other private chat, including a session the other person starts and the lines that came before it. To start one yourself, enter `/query ann` from a channel where ann is a member, then use these commands in the new buffer.

| Guest command | Effect |
| --- | --- |
| `/otr start` | Require encryption and begin a session. |
| `/otr status` | Print both fingerprints in the conversation. |
| `/otr verify <fingerprint>` | Trust the peer's key. Compare the full fingerprint with them another way first. |

`/otr trust`, `/otr stop` and `/otr off` work only on the host. A message typed on the guest is refused if the session changed since the guest last heard from the host. `/msg` from a channel doesn't reach OTR contacts, so type in their conversation. Padlocks appear beside each protected line, as described in [OTR private conversations](otr.md#build-and-load). Injected and WeeChat encrypted chats stay hidden. `-otr` needs `-queries` and can't be combined with `-channel`.

## Recover busy channels

If more messages arrive between live updates than fit in the 100-line window, the relay tries to recover intervening channel messages automatically. This requires a continuous incremental connection and a host that supports replay. Private conversations are excluded.

If the host no longer has the previous cursor or the update exceeds the replay budget, the guest reports a gap in its status line and `Irkki` window. Use `/history` for any messages still available. A reconnect starts with a fresh window.

## Read older channel messages

The guest opens each channel with up to 100 recent lines. Scroll to the top with Page Up or the mouse wheel to load another page, or enter `/history` in the channel. The guest keeps your reading position as it adds older lines. Live chat continues to arrive.

The guest can page through up to 1,000 lines retained in the host terminal. It cannot retrieve messages from the host’s database or ask an upstream server for more. A new connection starts with the latest window again. If the channel reconnects or its oldest messages expire during a request, the guest discards the stale page.

## Certificates of the host's servers

`/server cert NAME` and `/server unpin NAME` work for the host's saved servers too, typed wherever you run `/server` for the host: its `Irkki` window, your merged window after `Ctrl+T`, or `/remote run NAME server cert SERVER`. The host connects to the server, reads the certificate without sending a password, and reports it to you. You see the server's address, who issued the certificate, its names and dates, the fingerprint and what is wrong with it.

Trusting it pins it on the host. The host accepts only a certificate it showed your connection in the last five minutes, reads one certificate at a time with a few seconds in between, and refuses to pin over an unencrypted relay link unless the link is on the same machine or behind a proxy it trusts. It notes every pin and removal in its `Irkki` window. Pinning doesn't reconnect anything, so connect the server on the host afterwards. Anyone with the relay password can do this, and it is a bigger power than editing a server. Changing a server's address or account drops the saved password, while pinning keeps it. Someone who holds the relay password and can also intercept the host's traffic could pin their own certificate, reconnect the server and receive that password. Compare the fingerprint with the server's operator before you trust it. [Trusting a certificate](connections.md#trusting-a-certificate-that-fails-the-checks) explains what a pin does.

## The desktop app as a guest

The desktop app can be a guest too. It can't host a relay. Open the Connections window and choose **Irkki relays…**, or type `/remote add home https://irc.example.com:9000` and enter the password when asked. Saved relays are shared with the terminal app. Each app has its own autoconnect setting, so two that are open don't both join unless you ask them to.

The host's networks appear as `home / NETWORK`. You can read and send in channels and private chats, read the server buffers, load older lines, join and leave, change your nickname and mark yourself away. Unread marks and alerts work as they do in the terminal.

Commands that act on this computer are refused in a relay buffer: `/server`, `/relay` and `/remote add`, `remove` or `autoconnect`. Closing a channel or private chat closes it on the host, as `/close` does in the terminal, so a channel is left and the chat goes away for every guest. The host needs `-commands` for channels and `-queries` for private chats. **Hide from the list** takes a buffer out of your sidebar only. Closing a network's server buffer hides that network here.

`/whois`, `/notice`, `/ctcp`, `/mode` and `/invite` work in channels, and in private chats and server buffers where the host allows it, as long as you name the target there. `/op`, `/deop`, `/voice`, `/devoice`, `/kick`, `/ban` and `/unban` need a channel. The nickname menu offers what the host allows. Typing notices from the host's chats are shown. The desktop app sends none through a relay, and neither does the terminal.

In a private chat on a host with OTR, the header offers **Start OTR**, **Status** and **Verify…**, and `/otr status`, `start` and `verify` work. The host runs the session, so the header only tells you about the last message. Run `trust`, `stop` and `off` on the host.

If the host restarts or loses a network while you're writing, the text comes back to its chat and waits for a second Enter. Drafts are kept in memory only, in both apps, so quitting loses them.

The host's networks are listed beside your own, as in the terminal app. While your `Irkki` window is shown the relay has no row or server buffer, and what it reports goes to that window.

When the host shares its `Irkki` window, it appears in the sidebar as `Irkki @ NAME`. It takes `/relay status`, `clients`, `logins` and `list`, `/networks`, `/connect`, `/disconnect` and `/reconnect NETWORK`, `/join NETWORK #channel` and `/server`, all of which run on the host. `/server` asks for passwords and asks before removing. `/join` in the server buffer of a network with nothing else shared asks the host to join, for the host's own connections. Apart from a few commands that only move around your own window, such as `/go`, `/find` and `/close`, nothing typed, pasted or attached there does anything on your computer. The app's own menus and buttons, such as Settings and Disconnect, work as they do everywhere.

The desktop app has its own `Irkki` window at the top of the sidebar, where `/remote` answers and relay connections are kept until you quit. `/remote run` works there and in any chat. Nothing typed in that window is sent to a server. `/go Irkki` opens it, and `/go Irkki @ NAME` brings back a host window you closed. Turn on **Show relay hosts' Irkki windows in mine** in `/settings`, under Sidebar, to see them as one, with each line named after its computer. `Ctrl+T` or the button beside the input switches between this computer and a host, and the button and title say which. While you type to a host, only its commands work. If the link drops, or you leave the window with a line typed or for Help, Irkki holds the next Enter and says where the line would now run.

## Manage remote connections

Run `/remote list` to see saved aliases and their connection status. Use `/remote status home` for the transport, permissions advertised by the host, or the latest connection error and retry countdown. Omit the alias in a remote buffer. Older hosts may report unknown capabilities. The guest disables new command formats in that case. The configuration stores only alias names and autoconnect preferences. The URL and password stay together in the credential store. If an alias predates the list, connect by name once to register it.

~~~text
/remote autoconnect home on
/remote reconnect home
/remote autoconnect home off
~~~

Autoconnect is off by default. When enabled it runs once at terminal startup, or after the first vault unlock. It leaves the current buffer selected. Turning it off affects future starts. Use `/remote disconnect home` to end the current session. Saving a replacement address or password turns autoconnect off again.

## Choose a transport

**HTTP transmits the password, session token and chat in cleartext.** Anyone who can observe or modify an unprotected connection can read or alter it. Both endpoints require an explicit `-allow-plain` for HTTP outside loopback. Use a trusted encrypted tunnel or HTTPS for traffic between machines.

### HTTPS

Use a certificate chain trusted by the guest and a matching PEM private key. Replace the example paths and address with the host's own. Paths must have no spaces. The host uses TLS 1.3.

~~~text
/relay add tls.api 9000 /path/fullchain.pem /path/key.pem 192.0.2.10
/relay start
~~~

On the guest, use the DNS name covered by the certificate.

~~~text
/remote add home https://irc.example.com:9000
/remote connect home
~~~

The guest checks the certificate and hostname and refuses redirects. It never switches to HTTP after a TLS failure. For a reverse proxy, keep the listener on loopback, terminate TLS at the proxy, and forward the API paths, authorization and WebSocket upgrade headers. Keep credentials and request bodies out of logs.

### SSH

Keep the loopback configuration from the local example. On the guest machine, run this in a shell with a verified SSH destination. Leave it open.

~~~sh
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:9001:127.0.0.1:9000 my-host
~~~

Connect the guest terminal to `http://127.0.0.1:9001`. The SSH connection protects the traffic between the two machines.

### Tailscale or WireGuard

Bind only to the host's tunnel IP. Restrict access to trusted devices in the tunnel's access rules or firewall. Replace the example IP on both ends. The tunnel provides encryption in this configuration.

~~~text
/relay add api 9000 100.64.1.2 -allow-plain
/relay start
~~~

~~~text
/remote add home http://100.64.1.2:9000 -allow-plain
/remote connect home
~~~

## Disconnect and change access

- `/remote disconnect home` closes the guest connection. `/remote connect home` uses its saved login. `/remote remove home` disconnects and deletes that login.
- `/relay remove` stops the listener and deletes its saved settings, autostart choice and password.
- `/relay stop` shuts down the listener and invalidates its tokens. Guests may try to reconnect when the host returns. To revoke a saved password, change it with `/relay password` before restarting. Update the guest with `/remote add` again.
- Use `/relay list` for the configured listener and `/relay status` for runtime status. Stop the relay before changing its listener. Use `/relay restart` to reload the password and TLS files. Locking the host vault stops the listener.
- `/relay clients` shows active WebSocket session IDs and their peer IPs. Behind a proxy or tunnel the address may be the proxy or tunnel endpoint. `/relay disconnect ID` invalidates that session and asks the current guest to stop retrying. Someone with the password can log in again. Change the password to block future logins.
- The guest retries interrupted connections and stops on a rejected password. It never automatically resends a chat message. If a send fails, check the channel before trying again.

## API v1

`GET host/status`, `host/clients`, `host/logins` and `host/list` answer with a title and rows. A host offers them as the `host-v1` capability.

With `nets-v1`, `GET host/networks` lists networks and `POST host/connect`, `host/disconnect` and `host/reconnect` take `{"id": ...}`, and `host/join` takes `{"id": ..., "channel": ...}`. The reply's `code` is empty when the change is under way.

The API uses JSON at the root of the configured origin. Pass the session token in the `Authorization: Bearer TOKEN` header. Tokens expire after 12 hours or when the listener stops. A native incremental session also releases its token when its last socket closes. Keep tokens out of URLs. Browser cookies are rejected.

| Request | Purpose |
| --- | --- |
| `POST /api/v1/login` | HTTP Basic authentication with username `irkki` and the relay password. Returns a JSON `token` and a list of `capabilities`. Failed attempts are delayed as described under [sign-ins](#sign-ins). |
| `GET /api/v1/state` | Returns `epoch`, `revision` and `buffers`. Each buffer includes network and group IDs, ID, send target, server, name, topic, own nick, members, typing text and up to 100 lines. A server buffer has `status` set and a zero target, and its MOTD lines have `motd` set. The host includes these buffers only when the request carries `X-Irkki-Status: status-v1`, and advertises the `status-v1` capability. Each response is limited to 8 MiB. |
| `GET /api/v1/live` | Upgrade to WebSocket with the bearer header and `Origin: https://relay.irkki.invalid`. The server sends JSON revision notices, including an initial notice and idle heartbeats. Fetch state on a newer revision. |
| `POST /api/v1/history` | Retrieve up to 100 retained lines immediately before a displayed line. See [History pages](#history-pages). |
| `POST /api/v1/otr` | With `-otr`, send the private conversation’s identifiers with `name` set to `status`, `start` or `verify`, and the fingerprint in `args`. |
| `POST /api/v1/query` | With `-queries`, send the channel’s `network`, `buffer`, `target` and member `name`. On success, look for a buffer with `private` set in the same network and group. |
| `POST /api/v1/read` | With `-sync-reads`, send the channel’s `network`, `buffer` and the displayed nonzero `read_target` as `target`. A stale marker returns 409. |
| `POST /api/v1/join`, `part`, `nick`, `topic` | Send the channel’s `network`, `buffer` and `target`. Include `name` for the new channel, nick or topic. See [command arguments](#command-arguments) for part. |
| `POST /api/v1/whois` | Send the channel identifiers and member `name`. Returns a JSON array of reply lines. |
| `POST /api/v1/op`, `deop`, `voice`, `devoice`, `kick` | Send the channel identifiers and member `name`. |
| `POST /api/v1/away`, `invite`, `mode`, `notice`, `ban`, `unban`, `ctcp`, `service` | Send the channel identifiers with `name` and `args` as described under [command arguments](#command-arguments). |
| `POST /api/v1/send` | Send a JSON object with `network`, `buffer`, `target` and `text`. Use `action: true` only with the `me` capability or a `peer` nickname only with `msg`. Returns 204 on success. A zero target means read-only. A stale target or failed send returns 409. |

Never send a private message as channel text to a host that lacks the `msg` capability. An older host could ignore the peer field. With the `X-Irkki-Replies: v1` request header, `op`, `deop`, `voice`, `devoice`, `kick`, `ban`, `unban`, `mode`, `invite`, `ctcp` and `service` answer 200 with a JSON array of up to 100 reply lines, after about three seconds. Permission failures return 403. A stale or inaccessible binding returns 409 with a JSON `code`: `stale_target`, `invalid`, `confirm` or `delivery_unknown`. Resend with `"confirmed": true` after `confirm`. A successful write returns 204.

A listener accepts up to 16 live sockets and separately handles up to 16 concurrent authenticated HTTP requests. HTTP 429 means the relevant limit or a login limit was reached. Wait before retrying. Each socket writes its own updates and skips intermediate revisions as needed. A stalled write closes that stream after five seconds for a normal frame or 30 seconds for a paged snapshot.

### Command arguments

Send `args` only to a host that lists the route's capability. A join key, a part or kick reason and a named channel to part also require the `args` capability, since older hosts reject unknown fields.

| Route | `name` | `args` |
| --- | --- | --- |
| `join` | Channel | Optional key |
| `part` | Channel, or empty for the current one | Optional reason |
| `kick` | Nickname | Optional reason |
| `away` | Empty | Message, or empty to return |
| `invite` | Nickname | Channel, or empty for the current one |
| `mode` | Channel or nickname, or empty for the current channel | Modes and their parameters |
| `notice` | Channel or nickname | Text |
| `ban`, `unban` | Mask | Empty |
| `ctcp` | Nickname | `VERSION`, `PING` or `TIME` |
| `service` | Service nickname ending in `serv` | The message |

### Incremental WebSocket updates

Current Irkki guests request `X-Irkki-Updates: delta-v1` during the WebSocket upgrade. Forward this header through a proxy to enable incremental updates, and `X-Irkki-Status` to get server buffers. A client without the header gets revision notices. A new guest connected to an older host falls back to fetching state on each newer notice.

For snapshots that fit in one frame, the first incremental frame contains `revision` and an `initial` snapshot. Subsequent frames contain `revision` and a `delta` relative to the last delivered revision. The host can combine several updates. A normal new message transfers just the changed line and window position. No additional HTTP request is needed.

- An optional top-level `replay` object maps buffer IDs to intervening lines in chronological order. Apply these lines once before displaying the new live window. Keep only the normal delta result as the base for the next update. An empty array confirms adjacent windows. When the previous channel tail disappears from a window with older history and no replay is supplied for that binding, report a possible gap.
- The host checks up to 16 disjoint channels per update and sends at most 1,000 extra lines in total, subject to the 8 MiB frame limit. Replay never crosses a listener epoch or target change.
- Check that `base` equals the previous revision. Reconnect for a fresh snapshot after a mismatch.
- Install new and changed buffers from `replace`. Each entry in `lines` identifies a buffer by `id`. Discard `drop` lines from the front and append the supplied `append` array. If it includes `typing`, replace the buffer's typing text, which may be empty. If the edit includes `read_target`, replace the previous marker even when the new value is zero.
- When present, `order` is the complete new list of buffer IDs. Discard missing buffers. An `empty` value of `true` clears the list.
- A repeated revision is a heartbeat. A `disconnected` value of `true` means the host ended the session. Stop automatic retries.

### Paged snapshots

Hosts advertise `pages-v1` at login. Current guests send `X-Irkki-Pages: pages-v1` on state requests and the WebSocket upgrade. Forward this header and `X-Irkki-Next` through your proxy. Small snapshots keep their original format. Older guests remain limited to a single 8 MiB response or frame.

- **HTTP** — When a state response includes `next`, repeat the GET with the same bearer token and that value in `X-Irkki-Next`. Each continuation works once. The host retains one paged transfer per session for 30 seconds, with four transfers per listener. HTTP 409 means the continuation is invalid. Discard the partial state and start again without a continuation.
- **WebSocket** — A large initial state or oversized delta can arrive as consecutive frames with a `revision` and a `page` object. A nonempty `page.next` means another frame follows automatically. The complete snapshot replaces the previous delta base. Later changes follow on the same socket.
- **Assembly** — Each page contains whole buffers from one filtered snapshot. Require a consistent epoch and revision. The buffer `offset` defaults to zero and must equal the number of buffers already received. Install the result only when `next` is absent. Reconnect after an interrupted stream.

Each page must fit in an 8 MiB response or frame. The assembled transfer is limited to 16 pages and 32 MiB of page data. HTTP 413 or a live `too_large` notice stops automatic retries. Ask the host to narrow the listener with `-network` or `-channel` before reconnecting.

### History pages

If a buffer has `has_older` set, copy the current `epoch`, network ID, buffer ID and target from state. Use the oldest displayed line’s `cursor` as `before`. A read-only buffer uses target zero. The cursor identifies a line within this channel, including when several lines have identical timestamps and text.

~~~json
{"epoch":"EXAMPLE","network":1,"buffer":2,"target":4,"before":153,"limit":100}
~~~

Set `limit` between 1 and 100. The response echoes `before` and returns `lines` in chronological order with a `has_older` flag. Prepend the page only if the binding and first line still match. HTTP 409 means the selection or cursor is unavailable. Refresh from the current window before trying again.

### Sending messages

Treat each full state response as a complete replacement. Use the buffer's `id` as `buffer` and copy its current `network` and `target` exactly. Discard old IDs on a new epoch. An example request body follows.

~~~json
{"network":1,"buffer":2,"target":4,"text":"Hello from the second terminal"}
~~~
