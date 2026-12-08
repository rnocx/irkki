# Using Irkki

## Navigation

| Key | Action |
| --- | --- |
| `Ctrl+P` | Fuzzy buffer switcher. It searches buffer names, not message text |
| `Ctrl+N` | Open Connections in either client |
| `Alt+1` to `Alt+9`, `Alt+0` | Jump to buffer 1 to 9, and 10. `Esc` then the digit works too |
| `Alt+Left` / `Alt+Right`, `F5` / `F6` | Previous / next buffer, wrapping at the ends |
| `Alt+/`, `Alt+L`, bare `/go` | Back to the buffer you were just in |
| `/go 12`, `/go libera #chan` | Jump to buffer 12, or to the best match for a name |
| `Ctrl+G`, `Alt+A`, `/next` | Next unread buffer |
| `Ctrl+Y`, `/mentions` | Next buffer with a mention or private message |
| `Ctrl+W`, `/close` | Close the buffer. On a Server buffer this closes the network |
| `Shift+Tab` | Focus the buffer tree |
| `Page Up/Down` | Scroll the chat. New messages won't drag you back down |
| `Ctrl+End` | Follow live messages again |
| `Ctrl+B` or `Alt+B`, `Ctrl+U` | Toggle the buffer list and the nicklist |
| `Up/Down` | Recall the last 100 inputs in this buffer |
| `Tab` | Complete nicks, channels, commands and emoji. `Shift+Tab` cycles backward |

Buffers are numbered in the order the buffer list shows them, with every network's Server and Mentions rows included. Folding a network never renumbers anything. To see the numbers, turn on **Number buffers** in `/settings layout` or run `/numbers on`. The `Alt+number` keys work either way. Past 10, use `/go N`, `Alt+Left/Right` or `Ctrl+P`.

Drafts survive buffer switches but live in memory only, as does input history. Closing a channel parts it, and it stays closed across reconnects until you `/join` or `/query` it again. `/move 1` puts the current buffer first, and the order is saved per network.

In the desktop client, open **View → Show Networks** or **View → Show Members** to toggle either sidebar. The menu shows the active keyboard shortcuts. The members sidebar is available in channels. `Ctrl+N` opens Connections and `Ctrl+U` toggles the nicklist in both clients. The desktop client also takes `Cmd+N` and `Cmd+U` on macOS, and `Super+N` and `Super+U` elsewhere.

## When Alt doesn't work

Alt shortcuts depend on your terminal sending an Alt key, and many don't by default. macOS Terminal.app and iTerm2 type a special character when you press Option, and GNOME Terminal uses `Alt+1` to `Alt+9` to switch its own tabs.

Irkki has a fallback that needs no setup. Press `Esc`, release it, then press the key within a second. `Esc` then `3` does what `Alt+3` does, `Esc` then `/` jumps to the last buffer, and `Esc` then `B` toggles the buffer list. This works for every Alt shortcut in Irkki. Any key that isn't a shortcut types normally after `Esc`, so nothing else changes. `F5` and `F6` also step through buffers, and `Ctrl+P` and `/go` need no Alt at all.

To get real Alt keys on macOS, tick **Use Option as Meta key** in Terminal.app's profile keyboard settings, or set the Option key to "Esc+" in iTerm2.

## Inside tmux or screen

- tmux's `escape-time` has to be short, or `Alt+3` can look like `Esc` followed by `3`. Recent tmux versions default to 10 ms (3.7 does), while older ones default to 500 ms. If `Alt` keys misbehave, run `set -g escape-time 10`.
- `Ctrl+B` is tmux's default prefix. Use `Alt+B` (or `Esc`, `B`) to toggle the buffer list there. GNU screen's `Ctrl+A` prefix doesn't collide with anything in Irkki.
- `Alt+Left` and `Alt+Right` need a terminal type that reports modified arrows. They work with `TERM=xterm-256color` or `tmux-256color`. Under `TERM=screen` or `screen-256color`, which is the default in screen and in older tmux setups, use `F5` and `F6` instead, or set `default-terminal "tmux-256color"` in tmux.

All of these are editable in `/keybinds`, except `Alt+1` to `Alt+0`, which are fixed.

## Commands

`/help` opens a scrollable list grouped by topic, and `/help join` describes one command. These cover most days:

| Command | Action |
| --- | --- |
| `/join #chan` | Join a channel |
| `/part [#chan] [reason]` | Leave a channel |
| `/query nick`, `/msg nick text` | Open a private conversation or send one message |
| `/me action` | Send an action |
| `/nick name` | Change your nickname |
| `/topic [text]` | Show or set the topic. `/topic -` clears it. Press Tab after `/topic ` to fill in the current topic and edit it |
| `/whois nick` | Look someone up |
| `/history` | Load older messages where the server supports it |
| `/search [from:nick] [in:#channel] [net:network] words` | Search saved chat history. See [Searching history](#searching-history) |
| `/go [number\|name]` | Jump to a buffer by number or name, or back to the last one |
| `/numbers [on\|off]` | Show or hide buffer numbers in the buffer list |
| `/networks` | Manage Injected/soju networks or refresh bouncer networks |
| `/events on\|off` | Show or hide join, part and quit lines |
| `/disconnect`, `/reconnect` | Manage the current network |
| `//text` | Send a message that starts with a slash |

The [full command reference](commands.md) has the rest, including moderation and CTCP.

## Searching history

`/search` looks through the chat Irkki has saved from your direct IRC networks. Words match as a case-insensitive substring, and `from:`, `in:` and `net:` narrow the hunt:

```
/search deploy
/search from:alice in:#go release notes
/search net:libera from:bob
```

The terminal client opens a read-only Search window with the newest hit at the bottom. The desktop client shows the hits in a dialog you can select and copy from. Irkki starts saving when you first connect after updating, so older conversations aren't searchable unless the server replays them. See [Chat history](configuration.md#chat-history) for what is stored and how to turn it off.

## Typing notifications

Irkki shows who is typing in a channel or private chat. In the terminal client
it appears in the status bar above the input ("alice is typing…", up to three
names, then a count) and the previous text returns when they stop. A message such as an
error keeps the bar for a few seconds first. In the desktop client it replaces the hint line under the composer.
A notification clears when the person sends a message, leaves, or stops for a few
seconds.

Telling other people when you are typing is off by default, since it reveals when
you are writing a message. Turn it on with `/typing send on` or in the layout
(terminal) or chat (desktop) settings. Irkki then sends a notification while you
type in a channel or query, never for slash commands and never in the Server
buffer. Showing and sending are separate:

```
/typing                 show the current settings
/typing show off        stop showing who is typing
/typing send on         let others see when you type
```

It needs a server that supports `message-tags`, and the server has to pass client
tags on. Whether soju, ZNC or your own server do so depends on their version
and settings, so turn it on and ask someone to watch.

Injected networks use Injected's own typing events instead of tags, in both directions. WeeChat Relay carries them too when the relay speaks API 0.7.0 or later (WeeChat 5.0) (`POST /api/typing` and the `typing` sync option); older relays show and send nothing.

## Selecting and copying

Drag across the chat and press `Ctrl+C`. `Esc` clears the selection. Copies keep timestamps and nicknames and drop colors. Irkki writes to the clipboard through OSC 52 and a local helper when one exists, so over SSH your terminal has to allow OSC 52. `Ctrl+C` never quits while the chat pane has focus. Use `Ctrl+Q` for that. Most terminals also let you hold Shift to select text natively.

Links in chat are OSC 8 hyperlinks. Cmd-click or Ctrl-click opens them, depending on your terminal.

## Pasting

Irkki reviews any paste that is multi-line, very long or starts with a slash. Nothing goes out until you choose.

- **Send** posts the lines literally, two seconds apart, up to 200 of them. A pasted slash command is never executed.
- **One line** flattens the text into your draft.
- **PrivateBin** makes an encrypted paste on `https://privatebin.net` by default, with optional burn-after-reading. The key stays in the URL fragment, and **Post link** shares the result.
- **Upload file** sends the text as `paste.txt`.

Past 7 lines Irkki moves PrivateBin to the front, since that much text is a lot for a channel. `/paste [text or path]` opens the same review from a command and `/cancel` stops anything still queued. Pasted text is capped at 1 MiB.

## Uploading files

Click **File** or run `/upload /path/to/file`. Quoted paths, `~/` and `file://` URLs all work. Pasting a local image path opens the same dialog, as does dragging an image into a terminal that pastes paths.

Pick Jirafeau (default `https://files.nixsec.se`) or Litterbox, an expiry and, for Jirafeau, an optional upload password. Check the filename, size and destination, then upload. The limit is 32 MiB and each transfer gets five minutes. Irkki never posts the link for you. Copy it, drop it into your draft or choose **Post link**.

The host and anyone with the link can read what you upload. Cancelling a transfer can't pull back data the service already received.

## Safety and limits

Irkki strips terminal control sequences from server text before drawing it, so a message can't inject escape codes. It renders IRC styles, mIRC colors and ANSI colors. Link previews aren't built yet.
