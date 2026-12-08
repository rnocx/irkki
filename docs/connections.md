# Connections

Open Connections with `Ctrl+N`. Profiles live in [config.toml](configuration.md#files), which never holds passwords, API tokens, or one-time codes.

## Direct IRC

Enter `host:port`, a nickname and, if you have one, an account username and password. With a password set, Irkki authenticates over SASL PLAIN. If SASL fails the connection stops, and Irkki won't join unauthenticated. Autojoin channels and the reconnect choice are stored in the profile, and Irkki rejoins up to 20 saved channels.

## Connection loss and reconnecting

When an IRC, bouncer, relay, or SSH connection drops, both clients put a notice at the top of the main window with the failure and the retry status. It stays up with the network sidebar collapsed, and while you read another network.

Channel and query buffers disappear until the network is back. Only its Server buffer stays. Membership, nicklists, topics, and typing indicators are cleared, while drafts and bounded history stay in memory and return after a successful connection. Losing a bouncer control connection takes its child networks offline too.

With **Reconnect after connection loss** on, Irkki retries after 1, 2, 4, 8, 16, then 32 seconds, and stays at 32 for every later attempt. A rejected login stops the retries. `/disconnect` cancels a pending retry and `/reconnect` starts a fresh connection.

A silently dead network takes a timeout to notice. SSH sends a keepalive every 15 seconds and tolerates two missed replies. IRC pings every 30 seconds and gives up after 90 seconds without incoming traffic. A closed socket or an IRC `ERROR` message is caught immediately.

## TLS

**Enable TLS** is on by default for every backend. Irkki always verifies certificates and hostnames, and there is no bypass. For a private CA, point **More… → SSH / TLS** at a PEM file (1 MiB max) and set a TLS server name if needed. Unticking TLS gives you plain IRC or `ws://`. If you see "first record does not look like a TLS handshake", the TLS setting doesn't match the listener.

## soju and ZNC

Pick **soju (all networks)** or **ZNC (all networks)**, enter the bouncer's address and your bouncer account, and leave `/network` off the username. Irkki lists your upstream networks and opens a connection for each one, up to 32. Each gets its own buffers, history, drafts and unread state. The account connection stays behind as a control group, and `/networks` refreshes the list. Disconnecting the control connection takes its children down too.

soju discovery uses `soju.im/bouncer-networks` or its draft equivalent. Children authenticate and bind to their network before registration finishes. On a connected soju account, the GUI and `/networks` can create, edit and delete upstream networks using soju's `BOUNCER ADDNETWORK`, `CHANGENETWORK` and `DELNETWORK` messages. ZNC uses PASS authentication with a separate control login for discovery and replays history through `znc.in/playback` where it's available. ZNC can't push changes to its network list, so run `/networks` after you edit it.

To use a single network, choose Direct IRC and enter that network's login.

## Choosing the local address

If the machine has several addresses, set **More… → SSH / TLS → Bind IP / interface** (desktop: **Connect from IP / interface**) to pick the one Irkki connects from. Enter an IP address such as `203.0.113.5`, or an interface name such as `eth1`, which stands for that interface's current addresses (IPv4 first, link-local addresses skipped). Leave it blank to let the system choose.

It applies to direct IRC, bouncers, WeeChat Relay and Injected. Through an SSH tunnel it sets the address OpenSSH connects to the SSH host from (`ssh -b`), so give an IP address or an interface with an address. Bouncer networks inherit it from their account connection.

Irkki never falls back. If the address isn't on this machine, or can't reach the server (for example an IPv4 address for an IPv6-only server), the connection fails with an error naming the address, rather than leaving from another one. Looking up the server's name still uses the system resolver. Uploads and link previews aren't affected.

## SSH tunnels

Under **More… → SSH / TLS**, set an SSH host or a `~/.ssh/config` alias. Irkki runs your system OpenSSH with stdio forwarding (`-W`), so it opens no local port. Agents, `IdentityFile` and `ProxyJump` all work. You can also set a port, a key file, a known-hosts file and a password or passphrase.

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

With TOTP on, Irkki asks for a fresh code on every connect and never stores it. Buffers, history, nicklists and read state all come from WeeChat, and slash commands Irkki doesn't know get forwarded to it. The `fset.fset` buffer is rendered as a typed settings table in the terminal; Irkki temporarily requests a machine-readable fset format and restores your original format when you leave it. `/script` remains a normal WeeChat command buffer. Irkki works with WeeChat 4.3 and later, including the development branch. `/otr` goes to WeeChat's own OTR plugin, which exists only in the development branch (see [OTR](otr.md#weechat-relay-development-branch-only)). It offers hashed passwords (`pbkdf2+sha512`, `pbkdf2+sha256`, `sha512`, `sha256`) and falls back to `plain` only over TLS or when you allow an unencrypted connection. Typing notifications need WeeChat 5.0. Irkki loads at most 512 buffers up front and keeps 1,000 lines per buffer.

## Injected

Choose **Injected** and paste an API token from Injected's **Account settings → API tokens**. Irkki uses Injected's documented REST and SSE API, so it never sees your account password. Use the GUI's **manage Injected networks** action or `/networks` in the TUI to create, edit, delete, connect, disconnect and reconnect remote network configurations. OTR private conversations work here with Irkki's own `/otr` (see [OTR](otr.md#injected)).

Profiles saved by older versions for the browser-session transport are switched to the API on load. The old session token is dropped, so the next connect asks for an API token. Everything else (name, networks, buffer order, read markers) carries over.

API tokens need `read` access to connect. Add `send` for messages, joins, typing, and shared read markers, and `manage` to change networks. A read-only token can browse chat; reading in Irkki does not move the account's shared read markers.

Injected's API lists every nick you've ever exchanged messages with, but not which conversations you left open. On connect Irkki opens a private conversation only if it has unread messages or its last message is under a week old. Older ones come back when the person writes to you or you run `/query`. Irkki loads server messages and chat history after opening the live stream. **Load earlier messages** follows Injected's history cursor, up to Irkki's 1,000-line display limit. Requests are paced to Injected's limits, and rate-limit responses delay subsequent requests. Typing updates are throttled because they share the IRC send limit with messages.

Network edits preserve hidden passwords and perform commands unless you replace them. Changing the host or port, disabling TLS, or enabling invalid certificates causes Injected to discard stored secrets unless you supply them again. A network can be saved even when its initial connection fails; Irkki reports that distinction.

## Saved passwords

Tick **Save password in OS keychain** to use macOS Keychain, Windows Credential Manager or a Linux Secret Service such as GNOME Keyring or KWallet. Without it, secrets stay in memory for the session. A field reading "Saved in Keychain, leave blank to reuse" is fine empty. Secrets are tied to the profile's destination, so changing the server means entering them again.

Irkki has no plaintext fallback. If the vault is unavailable you get an error, and you can still connect with storage turned off. **Forget secrets** and deleting a profile both remove the stored entries.

### No keychain? Use the encrypted file

On a machine with no keychain service, such as a server or a minimal Linux install without a Secret Service, the terminal client keeps saved passwords in an encrypted file instead. The checkbox then reads **Save password in encrypted file**.

- **Choosing the store.** `credential_store` in `config.toml` is `"auto"` (the default), `"keychain"` or `"file"`. Auto uses the keychain when it answers and the file when it does not. Set `"file"` to use the file even where a keychain exists. Passwords already in the keychain are not moved across; enter them once more.
- **Master password.** The first time you save a password Irkki asks you to create a master password. After that it asks once per session, when a save, connect, reconnect or delete needs the file, and then carries on with what you were doing. Pressing **Save** or **Connect** on a profile with a remembered password writes that profile's entry.
- **Where.** `credentials.enc`, next to `config.toml`, readable only by you. It is AES-256-GCM, with the key derived from the master password by Argon2id. Only secrets go in it; servers and nicknames stay in `config.toml`.
- **Commands.** `/vault` shows its state, `/vault lock` forgets the key until you enter it again, `/vault unlock` asks now, and `/vault passwd` changes the master password.
- **Forgotten master password.** It cannot be recovered. Delete `credentials.enc` and enter your passwords again.

The desktop app does not use the encrypted file yet.
