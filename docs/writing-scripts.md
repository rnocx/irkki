# Writing your first script

Irkki runs small Lua scripts that react to chat, change what you see, add slash commands and call web APIs. This page gets you from nothing to a working script. [The Lua API reference](scripting.md) is the full reference and explains the limits.

## 1. Put a file in the scripts folder

The folder is `scripts/` next to `config.toml` (on macOS `~/Library/Application Support/irkki/scripts/`, on Linux `~/.config/irkki/scripts/`). Save this as `hello.lua`:

```lua
--[[irkki
name = "hello"
description = "Adds /hello"
]]

irkki.command("/hello", { summary = "greet someone locally" }, function(args, ctx)
  irkki.print("Hello, " .. (args ~= "" and args or "world") .. "!")
end)
```

The comment block at the top is the header. `name` must match the file name.

## 2. Load it

```
/script load hello
/hello Ada
```

In Classic or on desktop, type `/script` and select **hello** under **Local**. Choose
**Autoload** if you want it to start with Irkki. Both clients use `scripts/autoload/`.

### Try a change in Classic or on desktop

Open `/script edit hello` and append the following code to the command above.

```lua
local reconnects = 0
local log = irkki.window("Connections")

local function refresh()
  irkki.status("Reconnects " .. reconnects)
end

irkki.command("/resetcount", {summary = "reset reconnect count"}, function()
  reconnects = 0
  log:clear()
  refresh()
end)
log:button("Reset count", "/resetcount")

irkki.on("reconnected", function(ev)
  reconnects = reconnects + 1
  log:print("Back on " .. ev.network)
  refresh()
end)
refresh()
```

1. Choose **Try event** (Ctrl+T in Classic), select `reconnected` and run the draft.
   Look for `Back on sample`. The trial uses disposable storage and a fake
   connection. It captures output locally and has no granted permissions.
2. Choose **Apply & reload** (Ctrl+S in Classic). Look for **Reconnects 0** in the Classic status bar or beside the desktop online count.
   A real automatic IRC reconnect increments the counter. Click the counter
   to see Events or open **hello/Connections** and choose **Reset count**. On desktop the action appears in the script window header.
3. In `/script settings`, assign a free key to `hello /resetcount`. It runs
   the command with no arguments. You can also hide script status items here.

**Revert** resets your draft to the last saved text. After a successful
apply, **Previous** puts the preceding source in the editor for review.
Apply again to restore it. Closing the dock or pane keeps one draft in memory until
you exit. An external edit requires reopening the file before you can apply.

For changes made outside Irkki, run `/script reload hello`. Open
`/script events` to inspect errors. Three consecutive callback failures
stop a script. Fix it and reload to resume.

## 3. React to a trigger

Triggers are events. `irkki.on(event, fn)` registers a handler.

```lua
irkki.on("message", function(ev)
  if ev.text == "!ping" and not ev.self then
    irkki.send({ network = ev.network, name = ev.buffer }, "pong")
  end
end)
```

A `message` handler can also change the line. Return `false` to hide it, or a string to replace the text:

```lua
irkki.on("message", function(ev)
  if ev.text:find("free followers") then return false end
end)
```

| Event | When | Fields |
|---|---|---|
| `message` | a chat line arrives | `network`, `buffer`, `nick`, `text`, `action`, `self`, `highlight`, `time` |
| `input` | you type a line (not a `/command`) | `network`, `buffer`, `text` |
| `join`, `part`, `quit` | someone joins, leaves or quits | `network`, `buffer`, `nick`, `reason` |
| `connect`, `disconnect` | a network connects or drops | `network` |
| `buffer` | you switch buffer | `network`, `buffer` |
| `topic` | a channel topic changes | `network`, `buffer`, `nick`, `text` |
| `kick` | someone is kicked | `network`, `buffer`, `nick`, `target`, `reason` |
| `mode` | a channel mode changes | `network`, `buffer`, `nick`, `modes`, `args` |
| `away_changed` | someone's away state changes | `network`, `nick`, `away` |
| `ready` | once, after your script has loaded and the client is up | none |
| `reconnecting`, `reconnected` | a retry is scheduled, or succeeds | `network` (plus `attempt` and `delay` for `reconnecting`) |
| `history_restored` | a batch of IRC history arrives | `network`, `buffer`, `count` |
| `netsplit` | a netsplit starts | `network` |
| `layout_changed` | a split or saved layout changes | `buffer`, `split`, `horizontal` |
| `shutdown` | before scripts are unloaded | none |

Messages from old history or from before you connected don't trigger `message`, so a script can't answer a backlog.

## 4. Timers and storage

```lua
irkki.interval(60, function() irkki.notify("a minute passed") end)
irkki.store.set("count", (irkki.store.get("count") or 0) + 1)
```

## 5. Permissions

Reading chat and sending as you needs no permission. Anything more has to be listed in the header:

| Permission | Allows |
|---|---|
| `log` | writing log files |
| `net` | web requests to the hosts you list |
| `control` | switching buffers, ignoring, changing mute and hide-events settings, joining, leaving, opening queries and setting away |
| `encryption` | controlling OTR sessions and fingerprint trust |
| `media` | reading what is playing |
| `sysinfo` | reading OS, CPU, GPU, RAM and uptime |

A header that asks for web access looks like this:

```lua
--[[irkki
name = "weather"
permissions = ["net"]
hosts = ["wttr.in"]
]]
```

The first `/script load` shows what the script asks for. Cancel is the default, so pressing Enter alone grants nothing. A script can only reach the hosts you approved, and `/script revoke weather` takes the approval back. Read a script's header before you allow it.

## Examples

[Try two complete scripts](recipes.md) with local test steps and expected results.


These are the official scripts in the [irkki-scripts](https://github.com/rnocx/irkki-scripts) repository. `/script available` lists them, and `/script install name` downloads one into your scripts folder. Installing does not load it or grant it anything: `/script load name` shows what it asks for first.

| File | Shows |
|---|---|
| [`hello.lua`](https://github.com/rnocx/irkki-scripts/blob/main/scripts/hello.lua) | a slash command |
| [`autoreply.lua`](https://github.com/rnocx/irkki-scripts/blob/main/scripts/autoreply.lua) | reacting to a message and sending, with a rate limit |
| [`hide-spam.lua`](https://github.com/rnocx/irkki-scripts/blob/main/scripts/hide-spam.lua) | hiding and rewriting lines |
| [`shrug.lua`](https://github.com/rnocx/irkki-scripts/blob/main/scripts/shrug.lua) | rewriting what you type |
| [`mention-log.lua`](https://github.com/rnocx/irkki-scripts/blob/main/scripts/mention-log.lua) | the `log` permission |
| [`weather.lua`](https://github.com/rnocx/irkki-scripts/blob/main/scripts/weather.lua) | the `net` permission and a callback |
| [`urls.lua`](https://github.com/rnocx/irkki-scripts/blob/main/scripts/urls.lua) | a read-only script window |

## Things to know

- Each script runs on its own, with no `os`, `io` or `require`. Only `irkki.*` and the basic string, table and math functions exist.
- A handler gets 250 ms. Slow work belongs in `irkki.http`, which returns at once.
- Scripts can send as you. Only run scripts you have read.
