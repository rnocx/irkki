# Web client

Open your running Irkki terminal session in a browser. You can leave Irkki connected on a server, catch up from a laptop, then sign out without disconnecting from IRC.

**Preview.** You need a terminal build that includes `/web`. If you built with `-tags noweb`, rebuild without that tag. If your version doesn't recognize the command, see [Build the web client](development.md#build-the-web-client). The terminal serves the page itself. There is no separate web app to install.

## Start and sign in

1. Start Irkki in a terminal and connect to a network. Keep the terminal client running.
2. In Irkki, enter `/web password`. If Irkki asks you to unlock the encrypted password file, run `/vault unlock` first. Enter a separate web password twice in the masked form and choose **Save**. Use 12 to 1,024 bytes. Never put the password after the command or in `config.toml`.
3. Once Irkki confirms the save, enter `/web start`. On later runs, you can start here.
4. Open the **exact address** Irkki prints, normally `http://127.0.0.1:8080`. Keep the hostname and port as shown. For a remote host, use [SSH forwarding](#connect-over-ssh) or [Tailscale Serve](#connect-with-tailscale-serve).
5. Sign in with the web password and select a channel. Check the nickname and destination in the prompt before sending.

[![Irkki in a browser with two networks, a highlighted message in #radio, a typing indicator and the member list](screenshots/web-client.png)](screenshots/web-client.png)

**Anyone who signs in can act as you.** Browsers share your IRC connections, channel membership, nickname and read markers. They can send messages, read available channel history and use your operator privileges. Joining or leaving a channel changes it in the terminal too. Each tab has its own selected buffer, search, scroll position and drafts. Selecting a buffer in the browser leaves the terminal's input and focus alone.

## Connect over SSH

By default, the listener accepts connections only on the machine running Irkki. For a remote terminal session, run this command **on the computer with the browser**. Replace `you@irc-host` with your SSH destination.

```sh
ssh -N -L 127.0.0.1:8080:127.0.0.1:8080 you@irc-host
```

Leave SSH running and open `http://127.0.0.1:8080` locally. If port 8080 is busy, [change the web port](configuration.md#web-access) on the host, run `/web restart`, and use the new port in both places in the SSH command and in the browser. Irkki checks the requested host and origin.

## Connect with Tailscale Serve

Use [Tailscale Serve](https://tailscale.com/docs/features/tailscale-serve) to open Irkki from a phone or laptop on your tailnet. Serve handles HTTPS and forwards requests to Irkki on the same machine. **Keep the listener on loopback.** Tailscale Funnel would make the sign-in page public.

### Prepare the host

- Connect the Irkki host and the browser device to your tailnet. Check that your tailnet access rules allow the intended devices to reach the host on TCP port 443.
- Enable MagicDNS and [HTTPS certificates](https://tailscale.com/docs/how-to/set-up-https-certificates) for the tailnet. Serve can prompt you to finish setup. The certificate puts the machine's full DNS name in public certificate transparency logs, so check the name before proceeding.
- Start Irkki with `/web start` and confirm that `/web status` shows `http://127.0.0.1:8080`. If you chose another local port, substitute it for 8080 throughout this example.

### Set up private HTTPS

In a **shell on the Irkki host**, check existing routes first.

```sh
tailscale serve status
```

If HTTPS port 443 is already in use by Serve or Funnel, choose an unused port such as 8443 for Irkki. Use that port in both `--https` commands below and include it in `https_origin`, for example `https://chat.example-tailnet.ts.net:8443`. Serve Irkki at the root of a dedicated HTTPS hostname. Cookies can be sent to other services on the same host even if they use different ports.

For an available port 443, run the proxy in the background.

```sh
tailscale serve --bg --https=443 http://127.0.0.1:8080
tailscale serve status
```

Check that the output says the URL is available **within your tailnet** and that `/` points to `http://127.0.0.1:8080`. Copy the HTTPS address it prints. In the host's `config.toml`, edit the existing `[web]` table or add it once. Replace the example hostname with yours. Omit the trailing slash.

```toml
[web]
listen = "127.0.0.1"
port = 8080
https_origin = "https://chat.example-tailnet.ts.net"
```

By default, the terminal sees the proxy's loopback address. To distinguish devices in login records and apply delays per client IP, see [`trust_proxy_ip`](configuration.md#web-access). Enable it only if the proxy overwrites the forwarded address and you trust other processes on the host.

Back in **Irkki**, run `/web restart` and then `/web status`. Restarting signs out existing sessions. Open the reported HTTPS URL on the other device, sign in with the Irkki web password and check that the sidebar shows **Live**.

Irkki accepts one browser origin at a time. While `https_origin` is set, use the full HTTPS address even on the host. A short machine name, Tailscale IP or direct loopback URL will fail the host check. If the proxy reports a gateway error, check that Irkki is running and that the proxy target matches the local listener.

### Stop sharing

Run `/web stop` in Irkki to disconnect browsers. The background proxy has its own lifecycle. Remove its route before reusing the local port for another application. In the host shell, use the same HTTPS port and target you configured.

```sh
tailscale serve --https=443 http://127.0.0.1:8080 off
tailscale serve status
```

To return to local or SSH access, remove `https_origin` and any `trust_proxy_ip` setting from `config.toml` and run `/web start`. See the [Serve command reference](https://tailscale.com/docs/reference/tailscale-cli/serve) for other options.

## Find a conversation

The left sidebar groups buffers by network and server. A buffer is a channel or private conversation. Select a network to collapse it. Numbers show unread messages and `!` marks highlights. Muted buffers count only highlights.

| To do this | Use |
| --- | --- |
| Find a buffer by name | **Ctrl+K** or **Cmd+K**, or the magnifier beside Irkki. Try `oftc gen` to distinguish two channels named `#general`. |
| Select a search result | **Up** or **Down**, then **Enter**. **Esc** cancels. |
| Move between buffers | **Alt+Left** or **Alt+Right**. Add **Shift** to skip buffers without unread activity. |
| Review mentions across networks | Select **@ Highlights**. Select the network and channel above a message to open it in context. |
| Search the loaded messages | Select the magnifier in the channel header. Load more history first to extend the search. |
| Read a long topic or follow a link | Select the topic, or the information icon on a narrow screen. Press **Esc** to collapse it. |
| Show or hide the nicklist | Select **Members** in the header. Dimmed names indicate away users when the server reports their status. |

Selecting a buffer marks it read when the tab has focus and the latest messages are visible. If a new message arrives during the update, select the buffer again to catch up. Refreshing, searching and browsing **@ Highlights** leave the shared read markers alone.

**@ Highlights** collects up to 200 recent highlights from the transcripts available to the browser. It includes previously read highlights. The sidebar count reflects unread highlights.

## Send messages

Type a single line and press **Enter**. Each buffer keeps its draft while you switch conversations. Type part of a nickname and press **Tab** to complete it. Use **Tab** and **Shift+Tab** to cycle, or type `@` for tappable suggestions.

Use **Up** and **Down** or the clock beside the input to recall up to 50 sent lines for the current conversation. **Esc** restores an unfinished draft. Reloading, signing out or closing the tab clears drafts and input history.

### Review pasted text

Paste into the message field. Short, ordinary text goes straight into your draft. Irkki opens **Review paste** for multiple lines, long text, control characters or a possible slash command. You can edit up to 1 MiB and preview the outgoing messages before you send.

- **Insert as one line** collapses whitespace and returns to the composer. Press **Enter** when ready.
- **Send messages** skips blank lines, wraps long lines and sends up to 200 messages two seconds apart. Irkki adds `> ` before slash commands so they appear as text. **Stop** cancels the remaining queue. A message already in flight may still arrive.
- **Share as link** offers an encrypted PrivateBin paste or a plain `paste.txt` file. For PrivateBin, the browser sends the text to the terminal host, where Irkki encrypts it before upload. The link includes the key. **Burn after reading** requests deletion after the first read.

Cancelling review leaves the original draft intact. If the conversation changes, reopen the review in the intended buffer.

### Share a file

Select the paperclip beside **Send**, or drop or paste one file into the message field. Choose a nonempty file up to 32 MiB. Check the filename, service host and expiry, then choose **Upload**.

Jirafeau and Litterbox receive the file contents. A Jirafeau upload password authorizes the upload and provides no download protection. Anyone with the link can read the file.

After upload, choose **Copy link**, **Insert link** or **Post link**. Only **Post link** sends it immediately. Stopping an upload or closing the dialog cannot remove a file the service has already received.

The browser uses the terminal's `[sharing]` settings when the web listener starts. Restart the listener after changing servers. The browser can share files selected on your device and cannot choose a path on the terminal host.

### Browser commands

The browser accepts the following commands. Use the [terminal command reference](commands.md) for other commands, including scripts and network configuration.

| Command | Effect |
| --- | --- |
| `/join #channel` | Join one channel on the selected server. You can also use **+**. Use the terminal for keyed channels. |
| `/part [#channel]` | Leave the selected or named channel after confirmation. |
| `/me waves` | Send an action to the current conversation. |
| `/nick Mira` | Request a nickname change on the shared connection. |
| `/whois ann` | Look up a nickname on this server. |
| `/query ann` | Open an eligible private chat. |
| `/msg ann Hello` | Send a private message. Its text stays out of the originating buffer's sent history. |

Use simple ASCII channel names beginning with `#` or `&`. The browser accepts one nickname or channel per command. Use the terminal for other names or additional arguments.

Direct IRC asks for confirmation if a message needs more than three parts. Relay messages have a 400-byte limit. If Irkki reports uncertain delivery, check the destination before trying again. The browser does not retry automatically.

### Nickname actions and private chats

Click or right-click a nickname in chat or the member list to open a menu beside it. Choose **Mention** to insert the name, **WHOIS** for details or **Message** to open a chat. **Ignore in this tab** hides that person's channel messages on the same server until you reload or choose **Unignore** in the nicklist. It leaves shared unread counts unchanged.

Channel operators can grant or remove operator status or voice, or kick a member. Confirm the nickname and channel before proceeding. The server decides whether to accept the change. Recognized mode changes such as `+v` and `-v` appear in chat. Changes containing channel keys stay hidden.

**Treat browser private chats as unencrypted.** Select a member of the current channel and choose **Message**, or type `/query ann`. Confirm **Open chat**. The conversation opens on the channel's server, even if another server has the same nickname. You can also use `/msg ann Hello` to send a first message.

Queries work on direct IRC, Injected API, WeeChat and individual soju or ZNC networks. Injected needs a token with send access. New messages are visible in the terminal and to all signed-in browsers. Opening a relay query can reuse an existing buffer, but earlier lines and replayed history stay out of the browser. Existing direct IRC queries and known OTR conversations stay in the terminal. Reconnecting or restarting web access ends browser access to the query.

## Read older messages

Each buffer starts with up to 100 recent entries. **Load older messages** expands the view by 100 at a time, up to 1,000 retained entries. **Latest** returns to the bottom.

For a joined direct IRC channel with a saved profile, the same control can then load up to 2,000 additional messages from [local history](configuration.md#chat-history), including earlier runs. This requires history logging. Private chats, bouncers and relays use only the retained transcript. Loading older messages never requests server playback.

## Web settings

In the terminal, `/settings web` edits these and has Start, Stop and Password buttons. Stop and start web access to apply a change.

Select the **sliders** beside the session ID at the bottom of the buffer list. On a phone, open the network drawer first.

| Setting | What changes |
| --- | --- |
| Message density | **Compact** is the default. Choose **Normal** or **Relaxed** for more space. IRC art keeps its fixed grid. |
| Chat font size and timestamps | Choose 12–20 px and display minutes, seconds or no timestamps. |
| Show joins, parts and quits | Hide membership events while keeping mode changes visible. |
| Show typing indicators | See who is typing above the composer. Requires server support and **Show who is typing** in the terminal's `/settings chat`. Browser drafts send no typing notifications. |
| Restore buffer and position | Reload the same signed-in tab where you left off if the message is still available. The tab stores identifiers, a timestamp and view position, without draft or message text. |
| Offer image previews | Off by default. **Preview** beside a supported HTTPS image link loads the image directly from its host, which can see your IP address. |
| Desktop alerts in this tab | Enable background alerts for new highlights and private messages until reload. You may need to grant browser permission. |

Drag the inner edge of either sidebar to resize it, or focus the divider and use the arrow keys. Double-click to reset one width. Narrow screens use fixed-width drawers. The browser saves display preferences and widths locally. **Reset display** restores their defaults.

The browser follows the terminal palette, including live theme changes. It uses the palette background even if the terminal is transparent. IRC colors, formatting and artwork display automatically. Wide pictures scroll horizontally.

The tab title counts unread activity. A dot on the tab icon changes color for highlights or private activity, and the title adds `!`. The **bell** beside sign-out toggles desktop alerts. Alerts require a running tab and identify the conversation without showing message text. Select an alert to open its buffer.

## Manage access from the terminal

Use **Sign out** at the bottom of the buffer list to end the current browser session. Tabs sharing that session also lose access. Closing a tab alone leaves the session valid. IRC stays connected in either case.

| Terminal command | Effect |
| --- | --- |
| `/web` or `/web status` | Show the listener address and active session count, or check that access has stopped. |
| `/web password` | Set or replace the password. Saving stops web access, even if storing the new password fails. |
| `/web start` | Start the listener manually. It stays off at startup. |
| `/web sessions` | Show active IDs, browser and OS, address, login time and last activity. Match the ID to **Session** in the browser sidebar. |
| `/web logins` | Review recent sign-ins, incorrect passwords and throttled attempts. |
| `/web revoke <id>` | Sign out one session. Replace `<id>` with its displayed ID. |
| `/web revoke all` | Sign out every browser and leave the listener running. |
| `/web restart` | Reload the listener configuration and end existing sessions. |
| `/web stop` | End all sessions and stop accepting sign-ins. |
| `/web help` | Show the available terminal commands. |

Sessions expire after 30 minutes idle or 24 hours total. Locking the vault or quitting Irkki stops web access. If you lose a device, revoke its session. If the password may be known to someone else, stop access, set a new password and start the listener again.

### Review sign-ins

A successful sign-in displays a notice in the terminal with the time, browser, operating system, address and session ID. Browser and OS labels come from the browser and can be inaccurate. SSH tunnels and reverse proxies often appear as loopback. Several people behind the same address share the same login delay.

Use **Older**, **Newer** and **Refresh** in `/web sessions` or `/web logins`. Irkki keeps up to 100 login events in memory. It groups consecutive throttled or malformed requests from the same address. It records no passwords, raw browser headers or session tokens. Stopping or restarting the listener clears the history. Check it before restarting if you want to review unexpected activity.

After three incorrect passwords from one address, Irkki waits two seconds before accepting another attempt from that address. The delay doubles after each further failure, up to 60 seconds. A successful login from that address or 15 minutes without another failed check resets the delay. A separate limit of 10 password checks per minute applies across the listener.

On local HTTP and SSH connections, the root URL redirects to a path such as `/irkki/8080/`. Irkki limits the cookie to that path and gives each port a distinct cookie name. This avoids common collisions but does not isolate untrusted services on the same host. For HTTPS use a dedicated hostname, since [cookies are shared across ports](https://www.rfc-editor.org/rfc/rfc6265#section-8.5).

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| Web access requires available password storage | Finish configuring the OS keychain or encrypted password file. Unlock the vault before setting the web password. |
| Connection refused | Check `/web status`, the SSH tunnel and the configured port. The terminal must still be running. |
| Forbidden | Copy the exact address from `/web status`. Substituting `localhost` for `127.0.0.1` or changing the port fails the host check. |
| Too many attempts or sign-in unavailable | Wait for the delay shown on the login page. The listener permits up to 32 sessions. Check `/web sessions` for old sessions to revoke. |
| Read only or no input field | Check that the network is connected, you are in the channel and the relay permits sending. The Highlights view is read-only. |
| WHOIS times out | Check the network's status buffer in the terminal. Some relays omit the tags needed to match a reply. |
| Old interface after upgrading | Start the updated terminal binary and run `/web start`. Restarting the listener alone reuses the running binary's embedded files. |
