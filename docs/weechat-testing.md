# Testing the WeeChat integration

Use a test channel on each of the [stable](https://weechat.org/files/doc/stable/weechat_relay_api.en.html) and [development](https://weechat.org/files/doc/devel/weechat_relay_api.en.html) API relays. Keep a second client open to confirm what changes remotely. Use a disposable instance for settings changes, disconnections and upgrades.

On macOS, launch the desktop bundle or run the terminal binary from the repository root. This build uses the usual Irkki config. Close an older Irkki process first to avoid duplicate connections and competing read updates.

```sh
open dist/weechat-stage56/Irkki.app
# Alternatively, for terminal testing
dist/weechat-stage56/irkki --tui
```

## Quick checks

1. Connect and run `/netstatus`. Check the WeeChat version and API version. Open an IRC channel, run `/cap`, and compare the member list with WeeChat.
2. Run `/irkki help join` and `/wc help join`. Each should show help from its own client. Use Tab on `/wc he` and on a nickname. Check `/script weechat` against the loaded scripts on the server.
3. Run `/settings weechat`, enable local completion, save and reopen the dialog. Check the same profile after restarting Irkki. Toggle it back when finished.
4. Close a channel with `/close` and confirm that WeeChat stays joined. Reopen with `/join #channel`. Run `/clear` and confirm that the second client still has history.
5. On a background channel, receive two messages and a highlight. Read from the second client and allow one Irkki hotlist refresh (about five seconds). Send another message to the background channel, then open it in Irkki. Refresh the second client and verify both its unread badge and read marker. Repeat with local reads enabled and check that opening the channel in Irkki leaves the remote hotlist alone.
6. Merge two test buffers in WeeChat. Check source labels in both transcripts. Send a distinct message to each selected target and verify its destination. Unmerge, reorder and hide a buffer. Check the two sidebar preferences separately.
7. Open `/networks` and choose **Show /server list**. Compare the full list with the open server buffers. Only try reconnect on an isolated test network.
8. Open **Manage** in `/settings weechat` on a test channel. Change a topic, verify it in the second client and restore it. Check the target when switching between two servers with the same channel name.
9. Try `/search from:alice words` with a known sender and message. Search another channel using `in:#channel` and confirm that the search alone leaves its hotlist untouched.
10. Disconnect, send a highlight from another IRC account, then reconnect. Open the channel while other buffers are loading. Check for missing or duplicate lines. Compare the hotlist time and read confirmation in `/netstatus` and its server log.

11. In a disposable session, change the display name and notification level from **Manage** → **Buffer**. Check the second client and restore the old settings.
12. Open **Remote options** → **Hotlist and read markers** and compare a setting with WeeChat. On API 0.7, test an external edit while the dialog is open.
13. Run `/script weechat`. Pick a disposable script, reload it and refresh. Unload the script from another client and check that a stale action is rejected.

## Automated checks

Run `python3 scripts/test-weechat.py --offline` to check read markers, the hotlist, notification levels and buffer layout in a disposable WeeChat home with Lua. Run `python3 scripts/test-weechat.py` for the additional loopback IRC and two-client relay test, including an offline message and reconnection. This requires Go, WeeChat headless with IRC, Lua and relay plugins, and permission to bind loopback ports. Use `--binary /path/to/weechat-headless` to select a build. The WeeChat API relay workflow builds the newest stable release and upstream main separately.

## Version-specific checks

| Test | Stable 4.10.6 / API 0.6 | Development 5.0.0-dev / API 0.7 |
| --- | --- | --- |
| Remote options | A selection requests the value through WeeChat’s own command interface | The editor reads the current value. An external edit before Apply should cause a conflict |
| Clock | Local formatting | Enable clock sync. Change the remote format to `%H:%M`, verify the display and restore the original value |
| Typing | No typing request | Check incoming typing with a compatible peer. Enable sending only if desired |
| Roster | Join, rename, change prefix and part without duplicate members | Repeat the same sequence |
| Upgrade | Confirm reconnect if the connection drops | On a surviving socket, confirm refreshed buffers and working input with no replayed sends |

If a check fails, record the client mode, both version numbers from `/netstatus`, the action, the selected buffer and what the second client saw. Remove passwords, TOTP codes, private messages and server details before sharing logs.
