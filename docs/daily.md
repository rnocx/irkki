# Catch up and search

A buffer is one conversation or view in Irkki. Use `Ctrl+P` to open a buffer by name. What you do next depends on where the message lives.

| What you remember | Where to look |
| --- | --- |
| A phrase in the open conversation | `/find release` or `Ctrl+F` searches loaded lines. |
| A nickname, even if you forgot the channel | `/search from:alice release` searches saved direct IRC history. |
| A line you bookmarked today | `/saved` opens your session bookmarks. |
| You were offline when it happened | Try `/history` in the channel if your server supports playback. |

## Follow two busy channels

Suppose you want a short reading list for `#go` and `#ops` while keeping your other conversations open.

1. In Classic, turn on **Enable Catch up** under `/settings layout`. On desktop you can enable it directly in `/catchup filter`.
2. Open `/catchup filter`, choose **Only selected** and check both channels. Check the network beside each name. Two channels named `#go` on different networks are separate choices.
3. Save and run `/catchup`. **Unread** puts highlights first. Opening the list preserves unread counts until you visit a result.
4. Switch to **Mentions** for highlights in that selection. To include private messages, use **All buffers** or **Exclude selected** instead.

[![Choosing channels by network in Classic](screenshots/tui-filter.png)](screenshots/tui-filter.png)

**An empty list** can mean no channels are checked, all selected buffers are read, or a muted buffer has no highlights. Switch to **All buffers** to check. Irkki remembers your selection. Filtering leaves alerts and the separate Mentions view alone.

## Find a decision from yesterday

Start broad and add one filter at a time. Substitute the nick, channel and network from your session.

```
/search release
/search from:alice release
/search from:alice in:#go release
/search net:libera from:alice in:#go release
```

If a step loses the result, remove the last filter. Alice may have used another nick or posted in a similarly named channel on a different network. In the terminal, read the newest results at the bottom. On desktop, click a result to open its buffer.

If `/find` sees a line that `/search` misses, check [local history settings](configuration.md#chat-history) and the connection type. A relay can show scrollback that Irkki has never saved locally. A server may also have a shorter history than you expect.

## Keep a line handy

Click a timestamp, then use `/saved` to return to the line. In Classic you can also select a line and press `s`. On desktop, right-click and choose **Save** if timestamps are hidden. Click the timestamp again to remove the bookmark.

Bookmarks work even when Catch up is off. They disappear when the line leaves scrollback, the buffer closes or you quit. Copy anything you need to keep longer.

## Quiet one channel

Use `/mute on` in the noisy channel to suppress alerts and ordinary unread counts. Mentions still appear. If the problem is join and part traffic, try `/hideevents on` instead. Undo with `/mute off` or `/hideevents off` in the same channel. See the [command reference](commands.md) for desktop grouping and other controls.
