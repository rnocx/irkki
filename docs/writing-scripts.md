# Writing your first script

Irkki runs small Lua scripts that react to chat, change what you see, add slash commands and call web APIs. This page gets you from nothing to a working script. [scripting.md](scripting.md) is the full reference and explains the limits.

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

`/script` opens a list of every script. In the terminal client it is the **Scripts** buffer: move with the arrow keys, press `Enter` to load or unload the highlighted one, `r` to reload it and `a` to put it in autoload. In the desktop client it is a window: select a script and use the **Load**, **Reload** and **Autoload** buttons. Anything in `scripts/autoload/` loads on every start; `a` moves the file there for you (and back again), or you can drop it in yourself.

`/script reload hello` (or `r` in the list) picks up edits. Errors show in the status bar and in the Server buffer, with the script name and line number. After three errors in a row Irkki stops the script, and the Scripts list shows it as `stopped`.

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

Messages from old history or from before you connected don't trigger `message`, so a script can't answer a backlog.

## 4. Timers and storage

```lua
irkki.interval(60, function() irkki.notify("a minute passed") end)
irkki.store.set("count", (irkki.store.get("count") or 0) + 1)
```

## 5. Permissions

Reading chat and sending as you needs no permission. Writing log files and web requests do, and the header must say so:

```lua
--[[irkki
name = "weather"
permissions = ["net"]
hosts = ["wttr.in"]
]]
```

The first `/script load` shows what the script asks for. Cancel is the default, so pressing Enter alone grants nothing. A script can only reach the hosts you approved, and `/script revoke weather` takes the approval back. Read a script's header before you allow it.

## Examples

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
