# Lua examples and debugging

These scripts print locally. You can try them without posting in a channel. Save each file in [your scripts folder](scripting.md#where-scripts-live), next to any existing scripts. If you already use one of the filenames, pick a different name and change the header and load command to match.

## Count messages in one channel

Suppose you follow `#test` on two networks. This counter watches just one of them. It keeps a number between sessions without saving message text or nicknames.

Save as **tally.lua**.

```lua
--[[irkki
name = "tally"
description = "Count incoming lines in one channel"
]]

local network, channel = "sample", "#test"
local key = network .. "/" .. channel

local function report()
  irkki.print(key .. " — " .. (irkki.store.get(key) or 0) .. " received")
end

irkki.on("message", function(ev)
  if ev.self or ev.network ~= network or ev.buffer ~= channel then
    return
  end
  irkki.store.set(key, (irkki.store.get(key) or 0) + 1)
  report()
end)

irkki.command("/tally", {usage = "[reset]"}, function(args)
  if args == "reset" then irkki.store.delete(key) end
  report()
end)
```

### Test without a connection

1. In Classic or desktop, open `/script edit tally`. If you just created the file outside Irkki, refresh the Local list first.
2. Choose **Try event** and select `message`. Irkki supplies a message from `iris` in `sample/#test`. Expect `sample/#test — 1 received`.
3. Run the same trial again. The count is still one because each trial starts with empty storage. Change `#test` to `#other` and try again. Expect `Completed` because the filter skipped the message.

### Use it on your network

Replace both strings on the `local network, channel` line with the exact values from a live event. To find them, temporarily add `irkki.print(ev.network .. "/" .. ev.buffer)` **above** the filter, apply the draft and wait for an incoming message. Remove the diagnostic line when you have both names.

Choose **Apply & reload** or save externally and run `/script load tally`. If already loaded, use `/script reload tally`.

| Try this | Expected result |
| --- | --- |
| Type `/tally reset` | The selected counter reads zero. |
| Send a line yourself | The count stays at zero. |
| Receive a new line from someone else in that channel | The count reaches one. |
| Reload and type `/tally` | The stored count is still one if no more lines arrived. |

Remove the `report()` call inside the message handler for a quiet counter. Keep the one in the command so you can still check on demand. The count covers live events while the script runs. History replay does not add to it. Changing the network or channel selects a separate storage key.

## Expand a shortcut before sending

Save as **standup.lua**. This example replaces a line only when the entire input matches. The second test restricts it to the example network and channel.

```lua
--[[irkki
name = "standup"
description = "Expand a standup shortcut in one channel"
]]

irkki.on("input", function(ev)
  if ev.text ~= ";standup" then return end
  if ev.network == "sample" and ev.buffer == "#test" then
    return "Standup starts in five minutes."
  end
end)
```

Run `/script load standup` after changing the destination. **Pressing Enter sends the expanded text immediately.** In another buffer the literal `;standup` goes through unchanged. Test in a private test channel first. Slash commands bypass `input`.

A trial supplies `Hello from #test` as its input and displays the last printed output or status. To inspect the replacement locally, temporarily match that sample text and replace the string return with `irkki.print("Standup starts in five minutes.")`. Use **Try event → input**, then **Revert** before applying any changes.

## Diagnose a script

| Symptom | Check |
| --- | --- |
| The command is missing | Open `/script list`. Installing a file leaves it unloaded. Check the header name and look for a command name collision in `/script events`. |
| A trial says `no handler for message` | Choose the event the file registers. The shortcut example listens for `input`. |
| It works in chat but fails in a trial | Trials have a sample connection and no grants. Check [permissions](scripting.md#permissions) before running against a live account. |
| Events stopped arriving | Three consecutive callback errors stop a script. Inspect the error, fix the file and reload. |
| You want to stop it now | Use `/script unload tally`. If you enabled autoload, also choose **Stop autoloading** to keep it off after restart. |

Even a script with no extra permissions can read chat and send messages as you. Review source before loading. See [script management](scripting.md#managing-scripts) for approvals, editor recovery and startup behavior.
