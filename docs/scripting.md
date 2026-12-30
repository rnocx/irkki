# Lua scripting reference

[Try the worked Lua examples](recipes.md) to test a message handler, store a count and debug a shortcut.

See [Writing your first script](writing-scripts.md) for a working example.
Irkki scripts can react to IRC events, filter chat lines, register commands,
publish status items and keep their own state.

## Goals

- Power users and the public can write scripts for auto-replies, highlight
  rules, reformatting, logging and custom commands.
- One engine, shared by the terminal client and the desktop client.
- A broken or hostile script can't freeze the UI, read files it wasn't given,
  or reach the network without the user agreeing first.
- The TUI keeps building without CGO on macOS, Linux and Windows.

## Non-goals

- Running existing irssi or WeeChat scripts. Their APIs differ and porting is
  manual.
- Running programs (`exec`). Left out of the first version.
- Installing scripts from a URL. See [Distribution](#distribution).
- Arbitrary access to Irkki's internals. Scripts see the `irkki` module and
  nothing else.

## Language and engine

Lua 5.1 through [gopher-lua](https://github.com/yuin/gopher-lua), a pure Go
implementation. HexChat and WeeChat both ship Lua, so many authors already know
it. The `os`, `io`, `debug`, `package` and `dofile`/`loadfile` globals are never
opened. Everything a script may do goes through `irkki.*`.

The engine lives in `internal/script`, not `internal/tui`, so both clients use
it. The parts of the wiring that do not depend on a client (turning a chat line
into an event, applying a script's answer, parsing `/script`, the approval text)
live in `internal/scripthost`, so a script behaves the same in either. Both
clients read the same scripts folder, so autoload choices and approvals are
shared.

## Where scripts live

```
<config dir>/irkki/scripts/
  autoreply.lua
  autoload/                  scripts in here load at every start
    greeter.lua
  highlights/
    init.lua
    script.toml
  data/<script name>/        per-script storage
  logs/<script name>/        files written with the log permission
```

`<config dir>` is the same folder as `config.toml`. `autoload` is a reserved name. Scripts are never
loaded from the working directory or from inside a repository.

A script has a header, either a `script.toml` next to `init.lua` or a comment
block at the top of a single file:

```lua
--[[irkki
name = "autoreply"
version = "1.0"
author = "someone"
description = "Reply when I'm away"
permissions = ["log"]
]]
```

## Isolation

- Each script runs in its own Lua state. Globals never leak between scripts.
- Every handler call has a time limit (default 250 ms; the top level of a script
  gets 1 s). gopher-lua has no instruction counter, so the time limit is the
  budget. When it is exceeded the call is cancelled, an error is printed to the
  Server buffer, and after three failures in a row the script is disabled.
- A script can hold at most 16 timers and 64 registered handlers.
- Irkki cancels calls that grow the process heap by more than 64 MB. Lua stack
  and string limits provide additional bounds. The heap check counts the whole
  process, so it is not an exact per-script quota.
- String functions accept and return strings up to 1 MiB. Patterns are
  limited to 256 bytes, 4,096 matches per operation, 512 nested matching calls,
  and 1,048,576 matching steps. Matching and replacement stop when cancelled.
  `string.format` uses literal widths and precision; dynamic widths and argument
  indexes are unavailable. `table.concat` also limits its output to 1 MiB.
- Scripts run off the UI goroutine. Every effect (printing, sending, hiding a
  line) is queued back to the UI through the existing `post` path, so tview state
  is only touched on the UI goroutine.

## Permissions

Reading incoming messages and sending as the user is what scripting means, so it
needs no permission. Everything else is off until the user approves it.

| Permission | Grants |
|---|---|
| `media` | Read local media metadata through `irkki.nowplaying`; does not control playback. |
| `sysinfo` | Read OS, CPU, GPUs, total RAM and system uptime through `irkki.sysinfo`; no hostname, username or IP addresses. |
| `log` | Append lines to files under `logs/<script name>/` through `irkki.log`. |
| `net` | HTTP and HTTPS requests through `irkki.http`. |
| `encryption` | Control OTR sessions and fingerprint trust, including explicitly allowing plaintext through `irkki.otr`. |
| `control` | Switch the buffer on screen, change the ignore list and per-buffer mute and hide-events settings, join and leave channels, open private conversations and set your away message through `irkki.switch`, `irkki.ignore`, `irkki.unignore`, `irkki.join`, `irkki.part`, `irkki.query` and `irkki.away`. |

Requested permissions are listed in the header. A script that asks for none
loads without a prompt. A script that asks for any is held until the user
approves it: the first `/script load`, `/script enable` or `/script reload` shows
its name, version, author, description and everything it asks for, with Cancel
as the default button. Allow saves exactly what was shown, in `approvals.json`.
Cancel saves nothing. If a later version of the script asks for more, or for a
different host, Irkki asks again; asking for less doesn't. If the file changes
between the prompt and the answer, the new file is checked against what was
approved and the prompt comes back. `exec` is deliberately absent.

Scripts in autoload that are not approved are skipped at startup with a message
in the Server buffer, because there is no screen to ask on yet. `/script revoke
name` forgets an approval and unloads the script. Until a permission is granted,
the matching function raises an error naming it.

`net` is approved per host. A script that requests `net` must also list the
hosts it talks to in the header:

```lua
permissions = ["net"]
hosts = ["api.weather.example", "example.org"]
```

The approval prompt shows every host and marks the ones that name your own
machine or network (`localhost`, IP literals in private ranges, `*.local`,
`*.lan`, `*.internal`, `*.home.arpa`). A script with `net` and no `hosts` is
refused at load.

## API

All of it is under the global `irkki` table.

### Events

```lua
irkki.on(event, function(ev) ... end)
```

| Event | Fields in `ev` | Return value |
|---|---|---|
| `message` | `network`, `buffer`, `nick`, `text`, `action`, `self`, `highlight`, `time` | `false` hides the line, a string replaces the text, nothing leaves it alone |
| `input` | `network`, `buffer`, `text` | `false` swallows what the user typed, a string replaces it |
| `join`, `part`, `quit` | `network`, `buffer`, `nick`, `reason` | none |
| `topic` | `network`, `buffer`, `nick` (who set it), `text` (empty when cleared) | none |
| `kick` | `network`, `buffer`, `nick` (the kicker), `target`, `reason` | none |
| `mode` | `network`, `buffer`, `nick` (who set it), `modes` such as `+o`, `args` as one space-separated string | none |
| `connect`, `disconnect` | `network` | none |
| `buffer` | `network`, `buffer` (the selected buffer changed) | none |
| `reconnecting` | `network`, `attempt`, `delay` in seconds when a retry is scheduled | none |
| `reconnected` | `network` after successful IRC registration or relay reconnection on retry | none |
| `history_restored` | `network`, `buffer`, `count` per target in a restored IRC history batch | none |
| `netsplit` | `network` at the start of a top-level IRCv3 netsplit batch | none |
| `away_changed` | `network`, `nick`, `away` from AWAY or local replies 305 and 306 | none |
| `layout_changed` | `buffer`, `split` (empty for one pane), `horizontal` on applying a layout, opening or closing a split | none |
| `ready` | empty table, once per script after it has loaded and the client is up | none |
| `shutdown` | empty table before the Lua manager unloads scripts | none |

Classic supplies retry, history, netsplit, away and layout notifications. The
desktop client does not send `layout_changed`, since it has no split panes. Both clients can use `shutdown` for final local storage writes.
It runs once on orderly manager close. Avoid relying on UI output or sends
during shutdown.

`topic`, `kick` and `mode` come from the server's TOPIC, KICK and channel MODE lines
on direct IRC and soju. They cover other people's actions and your own. User modes
such as `+i` on yourself produce no event. WeeChat relay and Injected deliver
these lines only when the backend forwards them, so a script that depends on `mode`
should expect silence there.

`ready` fires after a script's top-level code has run. At startup it waits until
every autoloaded script is in, so a script can count on its neighbours' commands
and windows. Loading a script by hand fires it for that script alone.

`input` is not run for slash commands. Those go to the command handlers below.
A string returned from `input` that starts with a single `/` is sent as literal
text, never run as a command.

Event delivery depends on the connection and client.

- `message` runs for live lines on direct IRC, soju, WeeChat relay and Injected
  connections. It does not run for replayed history or for lines older than a
  minute (bouncer backlog), so a script can't answer old messages. On relay and
  Injected the text is shown without colour codes, and a rewrite replaces the
  line's message with plain text. Buffer names are the relay's own names.
- Your own echoed lines reach `message` with `self = true`. They can't be hidden
  or rewritten, because the pending-send bookkeeping matches them by text. Lines
  you send are only seen by `message` when the server echoes them.
- `message` handlers run on the connection's reader goroutine, `input` handlers
  on a worker, and notifications from a queue except for shutdown. A slow handler delays that
  line or send by at most its time limit and never freezes drawing.

Several scripts can handle the same event. Handlers run in load order. A
`false` result stops the chain, and a string result is passed to the next
handler as the new text.

### Actions

```lua
irkki.send(buffer, text)        -- send a chat message to a buffer
irkki.action(buffer, text)      -- like /me
irkki.say(text)                 -- send to the selected buffer
irkki.print(text)               -- show a line to the user only, in the selected buffer
irkki.notify(text)              -- status bar message (the status line, in the desktop client)
```

`buffer` is a table `{network = "...", name = "#chan"}`, or a plain name for the
selected network. The buffer must already exist, so use `irkki.query` below to
open a conversation first. Sending to a network the script wasn't asked about is allowed, since
the user already trusts the script with their messages.

`send`, `action` and `say` send literal text, never a command. Text must be one
line and at most 2000 bytes. Each script may send 5 messages back to back and
then one per second; going over raises an error. Sends are queued and happen in
order after the handler returns, and a failed send is reported to the Server
buffer, not to the script.

### Commands

```lua
irkki.command("/away", {
  usage   = "[reason]",
  summary = "set an away reply",
}, function(args, ctx) ... end)
```

`name` is a slash and 1 to 32 lowercase letters, digits, `-` or `_`. `usage` and
`summary` are optional single lines. The handler gets the text after the name as
a string, and `ctx = {network, buffer, argv}` where `argv` is the same text split
on whitespace.

Script commands show up in a separate "Scripts" section of `/help` and in
completion, and `/help /name` opens the list at one. They are not part of the static command registry, so
`docs/commands.md` doesn't list them. A script can't replace a built-in command,
a built-in alias or another script's command. Registering a name that exists is
an error and the script fails to load. Names are released when the script
unloads, reloads or fails to load. A command counts toward the 64 handler cap.

Commands run on the same worker as `input` handlers, in the order typed, under
the usual time limit. A command from a script that has stopped after errors
reports that instead of running.

### Context

```lua
irkki.nick()        irkki.network()      irkki.buffer()
irkki.networks()    irkki.buffers()      irkki.version
irkki.members(buffer)    irkki.topic(buffer)    irkki.unread(buffer)
irkki.is_away([network]) irkki.is_connected([network])
```

All read-only, all return plain tables and strings. `buffer` is a name or
`{network=, name=}`, and the network defaults to the selected one.

- `irkki.members` lists `{nick, prefix, away}` for a channel, with the highest
  status symbol such as `@` or `+` in `prefix`. A buffer that is not a channel
  gives an empty list. Very large channels are cut at 2000 names.
- `irkki.topic` returns the topic as the client last saw it, or `nil`.
- `irkki.unread` returns `{unread, highlights}`, or `nil` for a buffer that does
  not exist.
- `irkki.is_away` and `irkki.is_connected` take a network name. Away follows the
  server's own replies, so it can lag a moment behind a change you just made.

These read a snapshot the client refreshes about once a second, so a value can be
a second old.

### OTR session controls

`irkki.otr(buffer, operation, fingerprint)` queues a core OTR operation. It
requires the `encryption` permission; `buffer` has the same form as `irkki.send`
and must name an existing private query. Operations are `start`, `status`,
`verify`, `trust`, `stop`, and `off`. Only `verify` takes a fingerprint: the
complete 40 hexadecimal digits, or the 60-digit safety number of a Signal contact, checked over a separate
trusted channel. `trust` takes none and verifies the peer fingerprint Irkki last
showed for that query. Results are printed in the query, with negotiation notices also
appearing in Server.

The official `otr.lua` script provides `/otr` commands. Encryption runs in the
IRC transport before network writes and before incoming Lua message handlers.
Scripts never receive private keys. Unloading or disabling the script does not
remove encryption requirements; only an explicit `off` does. Starting OTR
blocks plaintext immediately while the operation is queued. See
[OTR](otr.md) for builds, commands, storage, and limits.

### Storage and timers

```lua
irkki.store.get(key)        irkki.store.set(key, value)     irkki.store.delete(key)
irkki.timer(seconds, fn)    -- returns an id; fires once
irkki.interval(seconds, fn) -- returns an id; minimum 1 second
irkki.cancel(id)
```

The store holds strings, numbers, booleans and nested tables of those. It is a
JSON file under `data/<script name>/`, written when a handler returns.

### Windows

```lua
local w = irkki.window("links")  -- open, or reuse, a read-only window
w:print("https://example.org")    -- add a line
w:clear()                         -- empty it
w:show()                          -- bring it to the front
w:close()                         -- remove it
```

A window is a row in the network list, under Scripts, that only the script
writes to. It needs no permission, because it only shows text to you. Nothing
typed in a window is sent anywhere, and `irkki.send` cannot reach one. Titles
are 1 to 40 characters with no `/`. A script can have 5 windows open, each keeps
its last 1000 lines, and a script may add about 50 lines a second (a burst of
100 first). Windows go away when the script unloads, and come back empty if it
loads again. In the tabbed layout the network list has no window rows, so a
window is reached through `w:show()` or a command the script provides; type
`/close` to remove the one on screen. The terminal client lists windows below
Scripts and `Ctrl+W` or `/close` removes one.

### Classic and desktop status and window actions

`irkki.status("Links 3")` publishes one single-line label per script, up to 64
bytes. Pass an empty string to remove it. Classic displays it when space
allows. Desktop shows script status in the sidebar footer, above the connection status; press `F8` (by default) to open Events. Users can hide all script labels.

`w:button("Clear links", "/clearlinks")` adds a clickable action to the
Classic status bar or as a button in the script window on desktop while that script window is active. Register the command first
with `irkki.command`. The command must belong to this script. The label is
limited to 32 bytes and a second call replaces the action. Other clients can
still use the slash command.

### Permissioned

```lua
irkki.sysinfo(fn)                           -- needs sysinfo, callback gets (err, summary)
irkki.log(name, line)                        -- needs log
irkki.http(url, {method, headers, body}, fn) -- needs net, callback gets (err, response)
irkki.switch(buffer)                        -- needs control, show an existing buffer
irkki.ignore(mask)                          -- needs control, nick or nick!user@host with * and ?
irkki.unignore(mask)                        -- needs control
irkki.ignores()                             -- the rules in force, as a list (no permission)
irkki.setting(buffer, key)                  -- read a per-buffer setting: "mute" or "hide_events"
irkki.setting(buffer, key, on)              -- needs control, change it
irkki.join(channel [, key])                 -- needs control, same as /join
irkki.part(channel [, reason])              -- needs control, same as /part
irkki.query(nick)                           -- needs control, open and show a private conversation
irkki.away(reason [, network])              -- needs control, an empty reason clears it
```

The four room calls take the same buffer forms as `irkki.switch`, so `irkki.join({network="oftc", name="#x"})`
works. They run through the same code as the slash commands and never build a raw
IRC line. Channel names must start with `#`, `&`, `+` or `!`, with no spaces or
commas and at most 50 bytes. Nicknames are at most 32 bytes and cannot look like a
channel or a mask. Keys and reasons must be one line, and reasons are capped at 300
bytes. The network has to exist, and `irkki.part` needs a buffer for the channel.
`irkki.join` leaves the window where it is. `irkki.query` shows the new buffer.
On a relay or Injected connection in the terminal client, `irkki.join`,
`irkki.query` and `irkki.away` act on the server of the buffer on screen. When
that buffer has no server, the connection's only server is used. With several,
the command runs in the buffer on screen if it is on that connection, as if you
had typed it there, and otherwise the call fails. When two servers have a channel
of the same name, `irkki.part` leaves the one on the server of the buffer on
screen, or fails.
All of them count against the same send limit as `irkki.send`, and a failure such
as a lost connection shows up as a script notice.

`irkki.setting` reads `mute` or `hide_events` for a buffer and, with `control`,
changes it for good, the same as typing `/mute` or `/hideevents` there. The Server
buffer has no settings.

`irkki.switch` takes a buffer name or `{network=, name=}` and only works for a
buffer that exists. Ignore rules are shared by every network. In the terminal
client they hide messages from direct IRC connections only; a relay or Injected
connection does its own filtering. The calls share the send rate limit.

`irkki.log` appends one line to `logs/<script name>/<name>`. The name is a plain
file name of up to 64 letters, digits, `.`, `_` and `-`, starting with a letter
or digit, with no `..`. The folder is opened as a root, so a symlink can't send a
write elsewhere. A line is at most 4000 bytes and a file at most 10 MB.

`irkki.http(url, opts, fn)` returns at once. Later `fn(err, response)` runs under
the usual limits. On success `err` is nil and `response` is `{status, headers,
body}` with lowercase header names. Anything the policy refuses arrives as
`err`, never as a request. The policy:

- Only `http` and `https`, only ports 80 and 443, no username or password in the
  URL, and only a host listed in the script's approval. A redirect is followed
  only to another approved host, at most 5 times.
- Methods `GET`, `HEAD`, `POST`, `PUT`, `PATCH` and `DELETE`. At most 16 headers,
  never `Host` or `Content-Length`, no control characters. A request body is at
  most 256 KB and a response at most 1 MB; a larger response is an error.
- 10 seconds in all, and at most 4 requests in flight per script. Unloading a
  script cancels its requests and drops their callbacks.
- Proxy settings from the environment are ignored, because a proxy would see
  past the host check.
- Irkki resolves the name itself and connects to the address it checked, so an
  answer can't change in between. Loopback, private, link-local, carrier-grade
  NAT, multicast, unspecified and NAT64 addresses are refused, including when a
  public name resolves to one. The one exception is a host the prompt marked as
  local and the user approved, and only for that host.

## Managing scripts

On desktop, `/script` or `/script list` opens the **Scripts** window.
**Local** lists installed scripts. **Browse** shows catalog entries and updates.
Use **Editor** for local changes, **Events** to inspect callbacks and **Settings**
for status labels and keys. Select a row, then **Load** or **Unload**, **Reload**, **Autoload**
or **Stop autoloading**, and **Revoke approval**. **Refresh** rereads the folder.
The buttons grey out while an operation runs, and the result appears under them.
The commands below work in both clients. A script that needs approval opens an
**Allow script?** window that lists everything it asks for, with **Cancel**
focused, so pressing Enter alone grants nothing.

In **Classic**, `/script` opens a dock beneath the current chat. The
[controls and keys](usage.md#scripts-in-classic) work alongside the nicklist.
The editor operates on a local Lua file or a folder script’s `init.lua`.
Edit a folder’s `script.toml` separately. Apply checks syntax, metadata,
dependencies, approvals and changes on disk before writing. It starts the
script even when it was off. If initialization fails, Irkki attempts to
restore the file and restart the previously running version. Side effects
already performed by a live script cannot be reversed.

Events keeps the last 200 callback and management records in memory.
It records event and script names without copying message or command
arguments. Script errors and trial output can contain script-provided text.
Try event runs a fresh copy of the draft with sample fields, temporary
storage and no live connection. It reports the last output or status.
It cannot reproduce permissioned operations or the current session’s state.

In the **bordered terminal** layout `/script` (or `/script list`) opens the **Scripts** buffer, a read-only list of
every script with its state, whether it autoloads, its version, what it needs
and its description. A row shows `loaded`, `off`, `needs ok` (asks for
something you haven't approved), `stopped` (three errors in a row) or `error`.
With the composer empty, the keys act on the highlighted row:

| Key | Does |
|---|---|
| `Up` / `Down`, `k` / `j` | move the highlight |
| `Enter` | load the script, or unload it if it is loaded |
| `l`, `u`, `r` | load, unload, reload |
| `a` | add the script to autoload, or take it out |
| `x` | forget its approved permissions and unload it |

Start typing, or begin a line with `/`, and the composer takes over again.

The buffer is not always on screen: close it with `Ctrl+W` or `/close` and its row leaves the buffer list, and Irkki remembers that (`hide_scripts` in `config.toml`, or **Show Scripts buffer** under the appearance settings). `/script` brings it back. The
same actions exist as commands:

| Command | What it does |
|---|---|
| `/script`, `/script list` | open the Classic dock, bordered buffer or desktop window. Classic and desktop open Local immediately and fetch the catalog when you open Browse if its cache is older than ten minutes |
| `/script edit name` | edit installed Lua in Classic and on desktop |
| `/script events` | inspect callbacks and errors in Classic and on desktop |
| `/script settings` | change status visibility and key assignments in Classic and on desktop |
| `/script view name` | view installed or verified catalog source |
| `/script available` | open the list after fetching the official scripts from [irkki-scripts](https://github.com/rnocx/irkki-scripts) again |
| `/script upgrade` | update every installed official script that has a newer version |
| `/script install name` | download an official script into the scripts folder. It is checked against the published SHA-256 and is not loaded or approved |
| `/script update name` | replace an installed official script with the published version, and reload it if it was loaded |
| `/script load name` | load and run a script |
| `/script unload name` | stop it and drop its handlers and timers |
| `/script reload [name]` | unload and load again |
| `/script autoload name` | move it into `autoload/`, without loading it now |
| `/script unautoload name` | move it back out of `autoload/` |
| `/script enable name`, `/script disable name` | autoload and load / unautoload and unload |
| `/script revoke name` | forget the approved permissions and unload the script |

In the bordered terminal list, the flag column follows WeeChat: `i` installed, `a` autoloads, `r` running, `N` a newer version is online. Enter on an Online script installs it, `U` updates the selected script (or all, when it has no update), and `r` fetches the online list again. The desktop window has Install, Update, Update all and Refresh buttons.

The index and the scripts come from the same repository over HTTPS, so the checksum catches a damaged or swapped download, not a compromised repository. Read what a script asks for in the approval prompt, as with any script.

Autoload is a folder, not a setting. Every script in `scripts/autoload/` loads at
startup, before any network connects, in name order. Dropping a file there by
hand works. Adding a script to autoload from Irkki moves its file or folder
into `autoload/` and `unautoload` moves it back; nothing is overwritten, and a
name that exists in both places is an error. A script that needs approval asks
when you add it to autoload, not at the next start. Errors go to the Server
buffer with the script name and line number.

## Distribution

Install a local file or use the official catalog. A script may declare
`dependencies = ["history-utils"]` in its header or folder metadata. The
catalog entry must list the same names in its JSON `dependencies` array.
Dependencies require installed scripts by name. They do not share Lua
states, grant permissions or determine startup order.

Browse in Classic and on desktop lists missing dependencies in installation order before
confirmation. Irkki checks each download against the reviewed index.
A missing entry or dependency cycle stops planning. If a download fails,
earlier successful installations remain on disk. New scripts stay off.
With the direct install and update commands, install missing dependencies
individually first.

## System information

`irkki.sysinfo(fn)` collects a one-line system summary asynchronously on macOS,
Linux and Windows. The callback runs under the normal handler limits. Only one
collection per script may be pending; another call receives a busy error.
Unavailable fields are omitted. Unloading suppresses pending callbacks.
Install the official `sysinfo` script to use `/sysinfo [show]` in either client.

## Now playing

`irkki.nowplaying(fn)` requires the `media` permission. It returns immediately,
then calls `fn(err, track)` under the script's usual limits. `err` is a string
on failure; `track` is nil when no item is available, otherwise a table with
`title`, `artist`, `album`, `player` (strings) and `playing` (boolean). A paused
track has `playing = false`. Fields are sanitized and bounded for IRC output.
Only one query per script can run at a time; concurrent requests raise a busy
error. Unloading cancels collection and suppresses callbacks. Queries time out
after six seconds. No artwork, URLs, credentials or playback controls are exposed.

macOS queries system Now Playing through private MediaRemote classes using the
system `osascript` interpreter; this may change in a future macOS release.
Linux reads MPRIS over the user's desktop D-Bus session without `playerctl`.
Windows 10 version 1809+ and Windows 11 use system media sessions through a fixed
Windows PowerShell query. Only players publishing media metadata are visible.
On Windows and Linux, a playing session is preferred over paused sessions.
Install the official `nowplaying` script to add `/np [show]` to either client.
The query runs on the machine hosting Irkki, including for relay connections.

References: [MPRIS](https://specifications.freedesktop.org/mpris/latest/),
[Windows sessions](https://learn.microsoft.com/en-us/uwp/api/windows.media.control.globalsystemmediatransportcontrolssessionmanager),
[macOS query background](https://github.com/ungive/mediaremote-adapter#useful-links).
