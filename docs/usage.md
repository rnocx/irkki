# Using Irkki

## Navigation

| Key | Action |
| --- | --- |
| `Ctrl+P` | Open the buffer switcher |
| `/layout` or `/split` | Open the Classic buffer layout manager |
| `F4` or `/focus` | Switch to the other writable pane |
| `Ctrl+T` | In a merged Irkki window, type to the next host |
| `/unsplit` | Keep the active buffer and close the split |
| `Ctrl+F`, `/find [words]` | Find messages in the current buffer in Classic or on desktop |
| `Ctrl+N` | Open Connections in either client. On desktop `Ctrl+Shift+C` does the same |
| `Alt+1` to `Alt+9`, `Alt+0` | Jump to buffer 1 to 9, and 10. `Esc` then the digit works too |
| `Alt+Left` / `Alt+Right`, `F5` / `F6` | Previous / next buffer, wrapping at the ends. On desktop `Ctrl+Up` / `Ctrl+Down` do the same |
| `Alt+/`, `Alt+L`, bare `/go` | Back to the buffer you were just in. On desktop under macOS the keys are `Cmd+L` and `Ctrl+L` |
| `/go 12`, `/go libera #chan` | Jump to buffer 12, or to the best match for a name |
| `Ctrl+G`, `Alt+A`, `/next` | Next unread buffer. On desktop `Ctrl+G` and `Ctrl+K` |
| `Ctrl+Y`, `/mentions` | Next buffer with a mention or private message. On desktop `/mentions` and `Ctrl+Shift+M` open the Mentions view |
| `Ctrl+W`, `/close` | Close the buffer. On a Server buffer this closes the network |
| `Shift+Tab` | Focus the buffer tree |
| `Page Up/Down` | Scroll the chat. New messages won't drag you back down, and scrolling to the bottom follows them again |
| `Ctrl+End` | Follow live messages again |
| `Ctrl+B` or `Alt+B`, `Ctrl+U` | Toggle the buffer list and the nicklist |
| `F2`, `Ctrl+,` (`Cmd+,` on macOS) | Open Settings on desktop |
| `Ctrl+C`, `Ctrl+Shift+L` | On desktop: copy the selected lines (`Cmd+C` on macOS), or copy the whole buffer to the clipboard |
| `Up/Down` | Recall the last 100 inputs in this buffer |
| `Tab` | Complete nicks, channels, commands and emoji. `Shift+Tab` cycles backward |

Buffers are numbered in the order the buffer list shows them, with the Irkki, Mentions and network Server rows included. Folding a network never renumbers anything. Classic always shows numbers. The desktop sidebar numbers network and chat rows only, so `Irkki`, Mentions and the other rows above the networks have no number there. In the bordered layout, turn on **Number buffers** in `/settings layout` or run `/numbers on`. The `Alt+number` keys work either way. Past 10, use `/go N`, `Alt+Left/Right` or `Ctrl+P`.

Drafts survive buffer switches but live in memory only, as does input history. Closing a channel parts it, and it stays closed across reconnects until you `/join` or `/query` it again. `/move 1` puts the current buffer first, and the order is saved per network.

On desktop, click a network name to open its Server buffer. In tree view, click the arrow beside the name to fold or expand the network without switching buffers. Right-click the name for network actions.

On desktop the member list shows in every channel. `Ctrl+U` hides or shows it and `Ctrl+B` does the same for the sidebar; both are also under **Settings → Layout**. Drag the divider beside a panel to resize it (double-click the divider to restore the default width). Irkki remembers the widths and which panels are hidden. In a narrow window the panels give way before the transcript does, but the sidebar stays wide enough for its names (up to the width you gave it) while the transcript keeps its minimum, which matters at large font sizes. Resting the pointer on a button or padlock that is only a picture shows its name. `Ctrl+N` opens Connections and `Ctrl+U` toggles the nicklist in both clients. The desktop client also takes `Cmd+N` and `Cmd+U` on macOS, and `Super+N` and `Super+U` elsewhere. The desktop client has no menu bar, so everything that was in a menu is on a key, a slash command, **Settings** (`F2`) or a right-click menu. `/keybinds` edits the desktop keys, which are kept in `desktop-keybindings.json`.

On desktop, buttons, check boxes, tabs and choices can all be worked from the keyboard. `Tab` and `Shift+Tab` move between them in reading order, scrolling a page or list as needed, the one that has the keyboard is ringed, and `Space` or `Enter` presses it. In the main window, press `Tab` while the message box is empty to reach the send button, the sidebar's **+** and footer buttons, the OTR buttons of a private conversation and the attach button; `Esc` goes back to the message box. With text in the box, `Tab` completes as usual. In the Connections window `Up` and `Down` still move through the list of connections. In the script editor `Tab` belongs to the source and `Shift+Tab` leaves it.

The desktop sidebar lists the networks that are in use: connected, connecting, or waiting to reconnect after a drop, with their bouncer networks and relay servers. A saved profile that is offline is not listed. Press `Ctrl+N` to open [**Connections**](connections.md#the-desktop-connections-window), which lists every saved profile with its state, edits it as you type and connects the one you pick. Profiles with **Connect when Irkki starts** connect at launch; the window opens at start only when none does. When you `/disconnect`, close a Server buffer with `Ctrl+W`, or a connection ends with reconnect off, the network leaves the sidebar; its buffers and transcripts come back when it connects again. In **Settings → Sidebar** you can open one network's buffers at a time (the others fold to their name) and hide the Mentions, Catch up, Saved and script window rows above the networks. Right-click a network, a buffer or a nickname for its menu, and drag a buffer up or down to reorder it within its network; the order is saved.

## Desktop chat and search

The desktop transcript has three columns: the time (`14:32:05`), the nickname and the message. Messages use the monospace chat font, size 14 by default. Change the font, its size and the theme in **Settings → Appearance**; the theme list also takes Ghostty theme files, and **Choose font file…** loads a TTF or OTF font. Characters the chosen font lacks, such as Japanese, Korean or emoji, come from the fonts installed on your system. Emoji from a colour font in the COLR format can show as blank space, so Windows uses the outline shapes in Segoe UI Symbol. **Match the colours to the desktop wallpaper** replaces the theme with colours taken from your wallpaper (or from an image you choose); the window itself stays opaque, since Gio windows cannot be translucent. IRC colours and styles (bold, italic, underline, strike-through, mIRC and hex colours) are drawn; turn them off in **Settings → Layout** to see the plain text.

In **Settings → Layout**, **Show a timestamp before each line** removes the time column, **Show the speaker's status symbol** puts the highest rank (`~ & @ % +`) before each nick, and the two **Around the nick** fields add up to four characters of text before and after it. With both empty a nick is shown bare; enter `<` and `>` for `<alex>`. The same keys (`nick_prefix`, `nick_suffix`, `show_modes`) are read by the terminal client. The window title shows the number of mentions and unread lines, for example `(2 mentions, 9 unread) Irkki`.

Drag across the transcript to select text, including any visible timestamps and nicknames in the range. Both the first and last characters under the pointer are included. `Ctrl+C` (`Cmd+C` on macOS) copies the selection with a line break between messages. Soft wraps stay on the same line. To select whole messages, click one line and Shift+click another. Escape clears the selection. `Ctrl+Shift+L` copies the whole buffer. Right-click a line to copy it, save it, message its author, search for the author or open a link in it. Click or right-click a nickname, in the transcript or the member list, for the nickname menu (message, whois, user info, mention, search messages from them, copy, ignore, CTCP queries and channel actions such as op, voice, kick and ban). The input line completes nicks, channels, commands and emoji with `Tab`.

**Mentions.** Opening the Mentions view, in either client, reads each buffer up to its newest mention and clears the badge. Lines after that mention stay unread until you open the buffer. A desktop window in the background reads nothing until you return to it. WeeChat can only mark a whole buffer read, so while later lines are unread Irkki keeps the position to itself and WeeChat still counts the mention until you open the buffer.

**IRC events.** Desktop starts in **Grouped** mode. Two or more consecutive joins, parts or quits share a summary such as `2 joins · 1 part · 1 quit`. Click the summary to reveal timestamps and any supplied part or quit reasons. Click it again to fold the lines. Single events stay visible. A chat message, highlight, day boundary or the unread divider starts a new group.

Choose the mode in **Settings → Layout** or with `/events [on|off|grouped|individual|hidden|expand|collapse]`: **Grouped** folds runs, **Individual** lists every line and **Hidden** drops them. `/events expand` and `/events collapse` open or fold every group in the current channel. `/quiet` limits join, part, quit and nick lines to people who spoke in the last five minutes. The desktop remembers your choice across networks and restarts. Searching and opening a saved line reveal the matching event inside a folded group. Hidden events stay in scrollback and become searchable when shown again.

**Saved messages.** Click a timestamp to save a line. Its time changes color and becomes bold. Click it again to remove the bookmark. Open **Saved** in the sidebar or type `/saved`. Click a result to jump to the line or choose **Remove**. Bookmarks work with Catch up turned off. They last until the line leaves scrollback, you close the buffer or you quit. If timestamps are hidden, enable **Show a timestamp before each line** in **Settings → Layout** to save lines with a click, or use **Save** in a line's right-click menu.

**Catch up.** Type `/catchup filter`. Check **Enable Catch up** and save. Classic and desktop share this setting and the channel list. Catch up starts off. Open it from the **Catch up** row in the sidebar or with `/catchup`.

- **Unread** previews the first available unread line per conversation, with highlights first. A muted conversation appears only for highlights. Opening the list preserves unread counts. Picking a conversation uses normal read behavior.
- **Mentions** shows loaded highlights and incoming private messages, newest first.
- **Saved** keeps all your bookmarks regardless of the filter.

Use **Channels** to switch between all conversations, only selected channels or excluding selected channels. Each channel belongs to a specific network. **Only selected channels** excludes private messages and shows nothing if the selection is empty. The other modes include private messages. Filters leave normal unread badges, alerts and the separate Mentions view unchanged.

**Search.** Press `Ctrl+F` or type `/find reconnect` to find lines in the open buffer. A line matches when it contains every word you typed. Matches update as you type, and Enter or a click jumps to the original line. Use `/search` for the saved history of every network (see [Chat history](configuration.md#chat-history)). It takes filters, and `/search` alone shows its usage. Escape closes search.

| `/search` filter | Matches |
| --- | --- |
| `from:mira reconnect` | Lines by mira containing reconnect |
| `in:#linux net:oftc` | Lines from #linux on a network whose name contains oftc |

## Classic terminal controls

**Switch buffers.** Press `Ctrl+P` or click the topic or the destination in the status bar. The status bar click can be [turned off](configuration.md#appearance). Highlights come first, followed by unread buffers, recently visited buffers and the rest. Type part of a network or buffer name, or an exact buffer number. Use the arrows and Enter, or click a result. Click a number under `Act` to jump straight to that buffer.

**Find a message.** Press `Ctrl+F`, click **Find** or type `/find lunch`. Matches update as you type, newest first. The search covers timestamps, nicknames and text loaded in this buffer, including events inside folded groups. Enter or a click reveals the original line. Escape cancels. Use `/search` for saved history across networks.

[![Find in the Classic layout, listing the two #irkki lines that contain "lunch"](screenshots/tui-find.png)](screenshots/tui-find.png)

**Read and quote.** Click a message or press Page Up to pause at a message. Use ↑ and ↓ or `k` and `j` to move, `g` to reach the oldest loaded line and `/` to find text. Press `q` or click **Quote** to put the message before your draft. Review it before pressing Enter. Press `G`, Escape or Ctrl+End to follow live chat again. Scrolling to the bottom does the same, and so does moving down past the last message. The scrollback controls share the status bar and disappear when you return live. Drag to select text for copying as usual.

**The Irkki window.** Output from `/relay`, `/web` and `/remote` is kept in the **Irkki** window, so a long list is still there after the status bar moves on. Relay sign-ins and remote connections land there too. It only marks itself unread and never takes you away from your chat. Plain text typed in it is not sent anywhere. The window empties when you quit. While a relay allows guests to run commands, without a network, server or channel filter, they can read it too, and its title says so. Turn off **Show Irkki window** in `/settings layout` to hide it.

**Saved servers from the input line.** `/server` manages saved servers without opening Connections:

```
/server list
/server add libera irc.libera.chat -nick=alice -join=#go,#irkki
/server add home bouncer.example.org -type=soju -account=alice
/server add wc wss://relay.example.org:9001/api -type=weechat
/server add team -type=injected
/server edit libera -nick=bob
/server remove libera
```

| `-type` | Address | Signs in with |
|---|---|---|
| `irc` (default) | `host[:port]`, port 6697 | Optional `-account` |
| `soju`, `znc` | `host[:port]`, port 6697 | `-account` and its password |
| `weechat` | `wss://host:port/api`, or `host[:port]` with port 9001 | Relay password |
| `injected` | `host[:port]` or the API URL, `injected-irc.com:443` if left out | API token |

`-notls` turns TLS off for IRC, bouncers and WeeChat. Passwords and tokens are asked for in a hidden box, so never type one on the line. `-account=NAME` opens that box, as does `add` for every type but plain IRC, and `edit NAME -password` replaces a saved one. Changing a server's address or account drops the old password. `-join` is for plain IRC only, and a WeeChat relay takes no `-nick`. A server keeps the type it was added with.

`add` saves without connecting, so follow it with `/connect NAME`. `remove` asks first, then disconnects the server and deletes it with any networks inside it and its saved passwords. Relays of your own are managed with `/remote`. In a WeeChat buffer, `/server` is WeeChat's own. Both apps take the command. On desktop `/debug` in a WeeChat buffer is WeeChat's too, and `/irkki debug` is this app's. In the desktop app the answers are also kept in its `Irkki` window, and in a relay chat `/server` is refused because it would change the servers on this computer.

The `Irkki` window has no network of its own, so name the server there: `/disconnect Libera`. It works from any buffer, and `Tab` completes the name. In a WeeChat buffer the command is WeeChat's, so type `/irkki disconnect Libera` to mean a server saved in Irkki.

**A remote's networks.** While the `Irkki` window is shown, a relay host's networks are listed beside your own, by their network names. The remote has no row or `Server` buffer of its own: connection notices go to the `Irkki` window, and so do replies to commands you run in a chat. If the link drops, its chats stay listed, marked offline, and a message typed in one is kept. Manage the remote with `/remote`. After `/remote disconnect`, `/close` on one of its chats clears it from the list. Hide the `Irkki` window and the remote's own row comes back. The desktop app lists them the same way. It drops a disconnected remote's chats from the sidebar straight away, and connecting a remote leaves the chat you're in on screen.

**One window for remotes too.** Turn on **Merge remote Irkki windows** in `/settings layout`, or set `merge_irkki = true`, to show each relay host's window in yours. Its lines carry the remote's name, and the `Irkki @ NAME` rows are hidden. Press `Ctrl+T` to move your input from this computer to a host and on to the next. The prompt shows `me ❯` or `@NAME ❯`. A host takes `/networks`, `/connect`, `/disconnect`, `/reconnect`, `/join` and the `/relay` reports. Everything else is refused and your line stays put. Input returns to this computer when you leave the window or the link drops, and the next `Enter` is held if you had a line typed. To page back through a host's older lines, turn the merge off and open its own row. The desktop app has its own setting, under **Settings → Sidebar**, or `merge_irkki` under `[desktop]`. There a chip beside the input names the computer, and can be clicked instead of `Ctrl+T`.

**Catch up across networks.** This feature is off by default. Turn on **Enable Catch up** in `/settings layout`. Click **Catch up** in the status bar or run `/catchup`. **Unread** shows one row per unread buffer, with highlights first. Each row previews the first available unread line. Muted buffers appear only for highlights. **Mentions** lists loaded highlights and private messages, newest first. **Saved** lists your bookmarks. The existing `/mentions` command still jumps to the next mention.

**Choose channels.** Open `/catchup filter` or **Settings → Layout → Catch up channels**. Set **Show** to one of these modes.

- **All buffers** keeps the default behavior and remembers your selections for later.
- **Only selected** shows just the checked channels. Private messages stay out, and an empty selection shows nothing.
- **Exclude selected** hides the checked channels and keeps other channels and private messages.

Click channel rows or use Tab and Space, then choose **Save**. To follow three channels, choose **Only selected** and check those three rows. Each row includes the network, so selecting `Libera / #general` leaves `OFTC / #general` independent. Closed selections remain available for when you rejoin.

[![The catch-up filter with three channels checked across two networks](screenshots/tui-filter.png)](screenshots/tui-filter.png)

The filter applies to the Catch up count and its Unread and Mentions tabs. It leaves activity numbers, normal unread badges, alerts, the separate Mentions window and saved lines unchanged.

[![The catch-up panel open on its Unread tab](screenshots/tui-catchup.png)](screenshots/tui-catchup.png)

Use Left and Right or Tab to change tabs, Up and Down to select a result, and Enter to jump to the original message. You can also click a tab or result. Escape closes the panel. Opening the panel leaves unread buffers alone. Visiting a result uses the usual read behavior. If a relay reports unread traffic older than the loaded history, the row opens the buffer.

**Save a line.** Bookmarks work with Catch up on or off. Click its timestamp, or select the message and press `s` or click **Save**. Click the star count in the status bar or run `/saved` to return to it. Click the timestamp again, use **Unsave**, or press Delete on a saved result to remove the bookmark. Bookmarks last for this session while the buffer stays open and the message remains in scrollback. Irkki writes no separate bookmark file.

**Use nickname actions.** Click a nick in the author column or the nicklist. Choose **Address** to put `nick: ` before your draft, **Query** to open a private conversation, **WHOIS** to request server information or **Find lines** to search messages by that author in the current buffer. Use the arrow keys and Enter to choose an action or Escape to cancel. The existing `/nickmenu` still offers moderation and CTCP actions.

[![Actions for Emma under the chat: Address, Query, WHOIS and Find lines](screenshots/tui-nick.png)](screenshots/tui-nick.png)

**Toggle the nicklist and event groups.** Click the nick count to hide or show the list. Click a summary such as `+ 2 joins, 1 quit` to open it and click its first event to fold it again. [Layout settings](configuration.md) control grouping, panel widths and status fields.

## Network diagnostics in both clients

Open `/netstatus`. Choose a network and use **Overview**, **Capabilities**, **Server log** or **Report**. In Classic select **Refresh** to update the snapshot; the desktop window updates once a second. See [network diagnostics](connections.md#network-diagnostics) for the latency graph, sparkline and report contents.

For a connected network in Classic, choose **Connection** and then **Reconnect** or **Disconnect**. Desktop shows these controls in **Overview**. For a virtual desktop relay network, select the parent relay to manage its connection.

## Desktop connection recovery

After a connection drops, you can still read cached conversations. The network stays in the sidebar with a yellow dot while Irkki retries. Type in a channel or query and press Enter to keep a draft locally; the input says "Draft kept · nothing sent". Irkki never sends it automatically. Once the network is back, the buffer shows an **Unsent draft → Network / #channel** bar above the input. **Send** sends the draft once the channel has rejoined. **Keep editing** returns to normal editing, and Enter sends again.

When the connection returns, a bar under the channel header says what came back, for example `Back online · 16 recovered across 2 buffers · possible gaps since 10:51`. Irkki remembers the newest line of every buffer when the link drops and counts the lines the server replays after that (IRCv3 chat history, or ZNC playback). A server without history, a failed request, or no answer within 30 seconds marks a buffer as a possible gap. **Dismiss** clears the bar. **Details** opens `/netstatus`, where each recovered buffer has a **Review** button that jumps to its first recovered line. Relay history is not tracked.

In `/netstatus`, **Reconnect** retries at once and **Disconnect** stops the connection and takes the network out of the sidebar. **Cancel retry** (while a retry is pending) stops the countdown but leaves the network in the sidebar, offline ("Offline · retry canceled"); **Resume retry** then continues the backoff where it stopped. The Connections window (`Ctrl+N`) has the same **Resume retry** button. **Server** opens the connection messages. A relay's child networks have no controls of their own; use the parent relay.

## Connection recovery in Classic

When a connection drops, Classic keeps cached channels, queries and split
panes open. The nicklist clears until the server supplies fresh membership.
Other networks remain usable. The banner shows the reason for the drop and
the retry countdown when automatic reconnection is enabled.

Click the banner, select the online network count or type `/netstatus` to
inspect a network. You can reconnect immediately, cancel a scheduled retry
or open its Server buffer. Canceling a retry leaves your profile settings
unchanged. **Resume retry** restarts the pending wait. Use `/reconnect` to retry the current network.

During an interruption, Enter keeps ordinary chat text in the composer.
Drafts stay in memory per buffer. After reconnecting, Enter opens a review
with **Keep editing** selected. **Send now** checks that the destination,
text and connection still match. Slash commands remain commands.

On IRC servers with history support, Classic requests recent history and
marks the first recovered line. Choose **Review** in network status to jump
to it. The count excludes duplicate message IDs and older backlog. A missing
history capability, timeout or full page of recovered messages can leave
gaps. Relay recovery cannot verify completeness. **Dismiss notice** hides
the recovery banner. Catch up is independent and remains optional.

## Desktop scripts

Type `/script`. Under **Local**, select an installed script and click **Edit**. **Browse** lets you inspect catalog entries and dependencies. In **Editor**, use **Try event** to test a draft in isolation and **Apply & reload** to save and run it. Closing the pane preserves one draft until you quit.

Press F8 from chat to open **Events**. **Settings** controls label visibility and F7–F9 assignments shared with Classic. Script windows appear as rows in the sidebar; hide them under **Settings → Sidebar**. The [Lua guide](writing-scripts.md) walks through creating a reconnect counter and a window action.

## Scripts in Classic

Open **Scripts** in the buffer tree or type `/script`. The dock sits below
the active chat. It keeps the channel nicklist and composer draft in place.
Use **+** to expand, **−** to restore and **×** or Escape to close. Closing
restores any split you were using. Catch up is independent and remains opt-in.

| Tab | What you can do |
| --- | --- |
| Local | Load, unload, reload, edit, change autoload, revoke approval or open a script window. |
| Browse | Run `/script available` to refresh. Inspect source and review dependencies before confirming an install or update. |
| Editor | Open `/script edit hello`. Try the draft with Ctrl+T. Apply and reload with Ctrl+S. |
| Events | Open `/script events` or press F8 by default. Inspect a callback, open its script or clear the session log. |
| Settings | Open `/script settings` to change script status visibility or assign a function key. |

With an empty composer, Tab and Shift+Tab step through the tabs. You can also
click one, or use Ctrl+Left and Ctrl+Right if your system leaves them to the
terminal. Tab indents in the editor, so press Shift+Tab to leave it. Use
Up and Down to pick a row, Left and Right to choose an action and Enter to
run it. In the editor, press Ctrl+Space to select an action with Left and
Right, then press Enter. You can still type chat or commands in the composer. See the
[Lua guide](writing-scripts.md) for a working example.

## Saved buffer layouts

In Classic, enter `/layout`. Choose an **Active buffer** and a **Second pane**. Both lists show the network alongside each channel or private conversation. Choose **Stacked** or **Side by side** and set the second pane’s share from 20 to 80 percent. **Apply** changes the current view. To reuse it later, enter a name under **Save as** and choose **Save**. Choose **No split** to save a single buffer.

[![The Buffer layouts dialog with #irkki and #development side by side](screenshots/tui-layouts.png)](screenshots/tui-layouts.png)

**Switch focus.** Press `F4`, type `/focus`, or click the other conversation or its **Focus** control. The buffers stay in place. The nicklist, topic and prompt follow the active conversation. Check the network and buffer beside the prompt before sending, especially when both channels have the same name. Each buffer keeps its draft during the session.

[![Two channels named #general, one on Libera and one on OFTC, side by side](screenshots/tui-split.png)](screenshots/tui-split.png)

The buffer list marks the other pane with `▸` and an unsent draft with `✎`. Messages in the other pane continue to count as unread until you visit that buffer. Click **Change** to edit the split or **×** to keep just the active conversation. On narrow screens use `/layout` and `/unsplit` if the controls do not fit.

**Reopen a view.** Select its name under **Layout** and choose **Apply**. Both buffers must already be open. If one is missing, open it on its original network or explicitly choose a replacement. **Save** updates the selected layout under the same name. **Remove** forgets the selected layout and leaves the conversations open.

For a quick split, use `/split horizontal 4` to stack buffer 4 with the active conversation or `/split vertical 4` for side by side. A buffer number disambiguates repeated names. The global Mentions buffer remains read-only in `/split mentions`.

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

`/help` opens a Help buffer with every command and shortcut, grouped by topic. `/help join` opens it at `/join`.

- Type to filter. The counts beside each section show where the matches are.
- Up, Down, Page Up and Page Down move through the list. The selected command is described in full underneath.
- Tab and Shift+Tab switch section.
- Enter goes back to your chat with the command in the message box, ready for you to finish and send.
- Escape clears the filter. Press it again to go back to your chat.
- `Ctrl+W` closes the buffer.

With the mouse, click a command to select it and click it again to use it. Everything you type in Help filters the list, slashes included, so to run a command there, type it with its arguments and press Enter twice: once to carry it to your chat and once to send it. Commands added by scripts get a section of their own.

These cover most days:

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
| `/networks` | Manage [Injected](connections.md#injected-networks) or soju networks, or refresh bouncer networks |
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

The terminal client opens a read-only Search window with the newest hit at the bottom. The desktop client lists the hits in a search window; click one to open its buffer. Irkki starts saving when you first connect after updating, so older conversations aren't searchable unless the server replays them. See [Chat history](configuration.md#chat-history) for what is stored and how to turn it off.

## Typing notifications

Irkki shows who is typing in a channel or private chat. In the terminal client
it appears in the status bar above the input ("alice is typing…", up to three
names, then a count) and the previous text returns when they stop. A message such as an
error keeps the bar for a few seconds first. In the desktop client it appears in a row above the input.
A notification clears when the person sends a message, leaves, or stops for a few
seconds.

Telling other people when you are typing is off by default, since it reveals when
you are writing a message. Turn it on with `/typing send on` or in the layout
(terminal) or **Settings → Layout** (desktop) settings. Irkki then sends a notification while you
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

Links in chat are OSC 8 hyperlinks, and your terminal opens them on the computer you are sitting at, also over SSH. Cmd-click or Ctrl-click, depending on your terminal. Some need Shift as well, because Irkki uses the mouse. A plain click does nothing.

## Long messages

A line of chat can carry about 400 bytes of text. Irkki works that out from your hostmask, which it learns once you join a channel. Before that it may split at about 150 bytes. A longer message is split between words, and the terminal and browser ask before sending more than three parts.

## Pasting

A single line goes into your input box as if you had typed it. Irkki reviews a paste with several lines, one that starts with a slash, or one line long enough to take more than three messages. The browser's limit for one line is 1,200 bytes and Injected's is 400. Nothing goes out until you choose.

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

Irkki strips terminal control sequences from server text before drawing it, so a message can't inject escape codes. It renders IRC styles, mIRC colors and ANSI colors. The desktop client can preview a link when you press its **preview** button and fetches nothing before that. **Settings → Layout** can remove the buttons. The terminal client has no previews.
