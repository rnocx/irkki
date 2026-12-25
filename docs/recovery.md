# Troubleshoot a connection

If one network drops while the others keep working, start in a buffer on the affected network. Open `/netstatus` and check the selected network before changing anything. On desktop, manage a relay through its parent connection.

## Read the connection state

| What you see | What to do |
| --- | --- |
| Retrying | Let the countdown finish or choose **Reconnect** to try now. |
| Retry canceled | Choose **Resume retry** to continue the wait. Canceling a retry keeps the saved profile. |
| Connected but slow | Open **Overview** and check the latest keepalive replies. A single slow reply can pass without a reconnect. |
| Connected but missing lines | Check **Capabilities** and the recovery notice before assuming the channel was quiet. |
| Registration fails | Open **Server log**. For direct IRC with an account password, check the account name and SASL support. A failed SASL login stops the connection. |

Classic shows a snapshot. Select **Refresh** to see a new reading. Desktop updates once a second. For a profile you just edited on desktop, reconnect to use the saved changes.

## Check for missing messages

1. After reconnecting, look at the recovery notice. A recovered line count tells you how many messages came back. A server limit or timeout can still leave a gap.
2. Open `/netstatus` and choose **Review** for an affected buffer to jump to the first recovered line. Compare its timestamp with the last message you saw before the disconnect.
3. Run `/cap` to see negotiated features. Compare with `/cap offered` to see what the server advertised. For IRC history look for `chathistory` or `draft/chathistory`. See [IRCv3 support](ircv3.md) for related features.
4. Try `/history` in the channel if supported. Relay playback depends on the relay. Irkki cannot verify that every missing message arrived.

## Review a draft before sending

Ordinary chat entered while offline stays local. Wait for the channel to rejoin and check both the network and channel name. A slash command still runs as a command.

- **Classic** keeps a separate draft in each buffer. Press Enter after reconnecting to open the review. Choose **Keep editing** to revise it or **Send now** to send the reviewed text.
- **Desktop** shows an **Unsent draft** bar. Choose **Send** to send once or **Keep editing** to return to the composer. Enter then sends normally.

See the [Classic recovery controls](usage.md#connection-recovery-in-classic) and [desktop recovery controls](usage.md#desktop-connection-recovery) for the full behavior.

## Share a diagnostic report

In `/netstatus` open **Report**. Read the preview before choosing **Copy report**. It includes the host and port. Remove those details if the server is private. Include the approximate time of the drop, which interface you used and whether other networks stayed connected. See [network diagnostics](connections.md#network-diagnostics) for the report fields.
